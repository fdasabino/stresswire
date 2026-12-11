#!/usr/bin/env python3
"""Exercise the published source-install and init path with fresh local state."""

import json
import os
from pathlib import Path
import re
import socket
import subprocess
import tempfile
import time
from xml.etree import ElementTree

with tempfile.TemporaryDirectory(prefix="stresswire-onboarding-") as directory:
    work = Path(directory)
    suffix = ".exe" if os.name == "nt" else ""
    executable = work / f"stresswire{suffix}"
    app = work / f"application{suffix}"
    started = time.monotonic()
    subprocess.run(["go", "install", "-mod=readonly", "-trimpath", "./cmd/stresswire"], check=True,
                   env={**os.environ, "GOBIN": directory, "CGO_ENABLED": "0"})
    print(f"source installation (existing toolchain/cache): {time.monotonic()-started:.3f}s", flush=True)
    subprocess.run([executable, "version", "--json"], check=True)
    subprocess.run([executable, "init", "--dir", work / "project"], check=True)
    project = work / "project"
    subprocess.run([executable, "validate", "--config", project / "stresswire.yaml", "--targets",
                    project / "targets.yaml", "--suite-file", project / "suite.yaml"], check=True)
    compile_start = time.monotonic()
    subprocess.run(["go", "build", "-mod=readonly", "-o", app, "./examples/resilience"], check=True)
    print(f"fixture build: {time.monotonic()-compile_start:.3f}s", flush=True)
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = reservation.getsockname()[1]
    fixture_start = time.monotonic()
    fixture_log = work / "fixture.log"
    with fixture_log.open("wb") as output:
        fixture = subprocess.Popen([app, "-app-listen", "127.0.0.1:0", "-dependency-listen", "127.0.0.1:0",
                                    "-proxy", f"http://127.0.0.1:{port}/bank"], stdout=output)
    try:
        deadline = time.monotonic() + 5
        while True:
            readiness = fixture_log.read_text()
            match = re.fullmatch(r"application=(127\.0\.0\.1:\d+) dependency=(127\.0\.0\.1:\d+)\n", readiness)
            if match:
                break
            assert fixture.poll() is None and time.monotonic() < deadline, "banking fixture did not become ready"
            time.sleep(0.05)
        print(f"fixture process to readiness: {time.monotonic()-fixture_start:.3f}s", flush=True)
        for file, replacements in [
            ("stresswire.yaml", {"127.0.0.1:8080": f"127.0.0.1:{port}", "127.0.0.1:8092": match[2]}),
            ("targets.yaml", {"127.0.0.1:8091": match[1]}),
        ]:
            path = project / file
            content = path.read_text()
            for old, new in replacements.items():
                content = content.replace(old, new)
            path.write_text(content)
        common = [executable, "test", "--config", project / "stresswire.yaml", "--targets", project / "targets.yaml"]
        for code, suite, case in (
            (0, project / "suite.yaml", "fallback-and-recovery"),
            (1, "examples/resilience/suite.yaml", "deliberately-wrong-contract"),
        ):
            report = project / f"{case}.json"
            junit = project / f"{case}.xml"
            result = subprocess.run([*common, "--suite-file", suite, "--case", case, "--json", report,
                                     "--junit", junit], check=False, timeout=15)
            assert result.returncode == code, (case, result.returncode)
            data = json.loads(report.read_text())
            assert data["state"] == ("failed" if code else "passed") and data["cleanup"] == "released"
            assert int(ElementTree.parse(junit).getroot().get("failures")) == code
    finally:
        fixture.terminate()
        try:
            fixture.wait(timeout=5)
        except subprocess.TimeoutExpired:
            fixture.kill()
            fixture.wait()
    with socket.socket() as probe:
        assert probe.connect_ex(("127.0.0.1", port)) != 0, "standalone proxy listener survived cleanup"
    print(f"onboarding passed in {time.monotonic()-started:.3f}s with fresh files and report paths", flush=True)
