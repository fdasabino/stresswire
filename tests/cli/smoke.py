"""Verify the documented synthetic projects end to end using the compiled CLI."""

import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
from xml.etree import ElementTree

fixtures = [
    ("banking", ("--case", "fallback-and-recovery"), 0, "http_error"),
    ("banking", ("--case", "deliberately-wrong-contract"), 1, "http_error"),
    ("ecommerce", (), 0, "http_error"),
    ("fintech", (), 0, "malformed_json"),
    ("ai-fallback", (), 0, "rate_limit"),
]

with tempfile.TemporaryDirectory(prefix="stresswire-cli-smoke-") as home:
    for name, flags, expected, fault in fixtures:
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            port = listener.getsockname()[1]
        with tempfile.TemporaryDirectory(dir=home) as out:
            result = subprocess.run(
                ["sh", "examples/ci/run.sh", name, out, *flags],
                env={**os.environ, "STRESSWIRE_CI_PROXY_PORT": str(port)},
                timeout=60, check=False,
            )
            assert result.returncode == expected, (name, result.returncode)
            report = Path(out, name + ".json").read_text(encoding="utf-8")
            assert "X-Stresswire-Test-Context" not in report
            run = json.loads(report)
            assert run["cleanup"] == "released"
            assert run["state"] == ("passed" if expected == 0 else "failed")
            assert any(
                sample.get("fault") == fault
                for test in run["tests"]
                for step in test["steps"]
                for sample in step.get("evidence", {}).get("observations", [])
            )
            assert any(
                assertion["type"] == "recovered" and assertion["state"] == "passed"
                for test in run["tests"]
                for step in test["steps"]
                for assertion in step["assertions"]
            )
            junit = ElementTree.parse(Path(out, name + ".xml")).getroot()
            assert junit.tag == "testsuite"
            assert int(junit.attrib["tests"]) == len(junit.findall("testcase"))
            assert int(junit.attrib["failures"]) == expected
            assert int(junit.attrib["errors"]) == 0
            print(f"{name} · {run['state']} · fault {fault} · JSON and JUnit verified", flush=True)
