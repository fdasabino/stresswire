"""Run each verified banking recipe twice through the standalone CLI."""

import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
from xml.etree import ElementTree


# Expected active observation, CLI exit, and non-passing assertions.
CASES = {
    "outage": ("http_error", 0, {}),
    "deadline": ("latency", 0, {}),
    "rate-limit": ("rate_limit", 0, {}),
    "missing-context": (None, 3, {"fault_injected": "inconclusive", "recovered": "inconclusive"}),
    "wrong-status": ("http_error", 1, {"status_equals": "failed"}),
    "absent-fault": (None, 1, {"fault_injected": "failed", "recovered": "inconclusive"}),
}


def check_reports(name, folder, project, result):
    fault, code, exceptions = CASES[name]
    state = {0: "passed", 1: "failed", 3: "inconclusive"}[code]
    assert result.returncode == code, (name, result.returncode, result.stderr)
    run = json.loads((folder / f"{project}.json").read_text(encoding="utf-8"))
    xml = ElementTree.parse(folder / f"{project}.xml").getroot()
    props = {p.get("name"): p.get("value") for p in xml.findall("properties/property")}
    case, = run["tests"]
    assert case["definition"]["id"] == name and case["scenario_service"] == "bank"
    assert case["intent"] == props[f"case.{name}.intent"] == "verified"
    assert run["state"] == case["state"] == props["outcome"] == props[f"case.{name}.outcome"] == state
    assert run["cleanup"] == props["cleanup"] == "released"
    assert int(xml.get("failures")) == len(xml.findall("testcase/failure")) == int(code == 1)
    errors = xml.findall("testcase/error")
    # Inconclusive cases also have execution and run-level JUnit errors.
    expected_errors = list(exceptions.values()).count("inconclusive") + (2 if code == 3 else 0)
    assert int(xml.get("errors")) == len(errors) == expected_errors
    assert all(error.get("type") == "inconclusive" for error in errors)
    junit = {item.get("name"): item for item in xml.findall("testcase")}

    steps = case["steps"]
    assert [s["kind"] for s in steps] == ["baseline", "activate", "request", "deactivate", "verify"]
    assert steps[1]["state"] == steps[3]["state"] == "passed"
    guidance = {item["code"]: item["guidance"] for item in run["diagnostic_guidance"]}
    meaning = []
    for step in steps[::2]:
        phase = step["kind"]
        active = phase == "request"
        evidence = step["evidence"]
        assert evidence["status"] == 200 and "capture" not in evidence
        count = 0 if active and name == "missing-context" else 1
        assert evidence["correlated"] == len(evidence["observations"]) == count
        expected_fault = fault if active else None
        observations = []
        for sample in evidence["observations"]:
            assert sample["service"] == "bank" and sample.get("fault") == expected_fault
            assert sample["forwarded"] == sample["upstream_responded"] == (expected_fault is None)
            assert not sample["upstream_error"]
            outcome = {None: "forwarded", "latency": "cancelled"}.get(expected_fault, "injected")
            assert sample["outcome"] == outcome
            observations.append((sample.get("fault"), sample["outcome"]))

        assertions = step["assertions"]
        required = {"baseline": {"dependency_received", "status_equals"},
                    "request": {"fault_injected", "status_equals"}, "verify": {"recovered"}}
        if active and count:
            required[phase].update(("requests_min", "requests_max"))
        assert required[phase] <= {a["type"] for a in assertions}
        for assertion in assertions:
            kind = assertion["type"]
            expected = exceptions.get(kind, "passed") if phase != "baseline" else "passed"
            assert assertion["state"] == expected, (name, phase, assertion)
            item = junit[f"{phase} {step['index'] + 1} · {kind} {assertion['index'] + 1}"]
            assert (item.find("failure") is not None) == (expected == "failed")
            assert (item.find("error") is not None) == (expected == "inconclusive")
            if kind == "status_equals":
                assert assertion["observed_status"] == 200

        diagnostics = evidence.get("diagnostics", [])
        expected_codes = []
        if name in ("missing-context", "absent-fault") and phase != "baseline":
            expected_codes = ["missing_fault_or_restored_dependency_evidence"]
            if active:
                expected_codes = ["no_correlated_service_requests" if not count else "expected_fault_not_observed"]
        assert [d["code"] for d in diagnostics] == expected_codes
        if diagnostics:
            key = f"case.{name}.step.{step['index'] + 1}.diagnostics"
            assert json.loads(props[key]) == dict(phase=phase, correlated=count, samples=count, diagnostics=diagnostics)
            for diagnostic in diagnostics:
                reason = diagnostic["code"]
                assert diagnostic["expected_service"] == "bank"
                assert diagnostic["expected_service_observations"] == count
                if reason == "expected_fault_not_observed":
                    assert diagnostic["expected_fault"] == "http_error"
                assert reason in result.stderr and guidance[reason] in result.stderr
                assert props[f"diagnostic_guidance.{reason}"] == guidance[reason]
        # No run/request IDs, timestamps, elapsed durations or fault offsets.
        meaning.append((phase, step["state"], assertions, observations, diagnostics))
    return meaning


def execute(name, address):
    project = "recipes" if CASES[name][1] == 0 else "controls"
    with tempfile.TemporaryDirectory(prefix="stresswire-recipe-") as directory:
        result = subprocess.run(
            ["sh", "examples/ci/run.sh", project, directory, "--case", name],
            env={**os.environ, "STRESSWIRE_CI_PROXY_PORT": str(address[1])},
            capture_output=True, text=True, timeout=60, check=False,
        )
        with socket.socket() as probe:
            probe.settimeout(1)
            assert probe.connect_ex(address) != 0, "standalone listener still active"
        return check_reports(name, Path(directory), project, result)


if __name__ == "__main__":
    for name, (_, code, _) in CASES.items():
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            address = listener.getsockname()
        first = execute(name, address)
        second = execute(name, address)
        assert first == second, f"{name} semantic mismatch"
        print(f"{name} · exit {code} twice · matching evidence, JSON/JUnit and cleanup", flush=True)
