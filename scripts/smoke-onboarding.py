#!/usr/bin/env python3
"""Exercise source installation or a native candidate archive with fresh local state."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile
import time
from xml.etree import ElementTree

from verify_release import contents, filenames, identity, manifest, require


def install_archive(path, executable, revision, version, manifest_sha):
    host = subprocess.check_output(["go", "env", "GOHOSTOS", "GOHOSTARCH"], text=True).splitlines()
    target = "-".join(host)
    # Older local invocations only supplied the archive path and revision.
    if version is None:
        match = re.match(r"stresswire-(v[0-9.]+)-", path.name)
        version = match[1] if match else ""
    names = filenames(revision, version)
    require(path.name == names[target], "archive does not match the requested platform or version")
    rows = manifest(path.parent, names, manifest_sha)
    files = contents(path, target, rows[path.name])
    name, metadata = identity(files, target, revision, version)
    executable.write_bytes(files[name])
    executable.chmod(0o700)
    actual = json.loads(subprocess.check_output([executable, "version", "--json"], text=True, timeout=15))
    require(actual["platform"] == "/".join(host) and actual["revision"] == revision and
            actual["modified"] is False and actual["go"] == metadata["go"] and
            actual.get("version", "") == version, "unexpected native executable metadata")
    print(f"verified {path.name} at {revision} version={version} go={actual['go']}", flush=True)


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--archive", type=Path, help="native archive with SHA256SUMS beside it")
parser.add_argument("--revision", help="expected full build revision for --archive")
parser.add_argument("--version", help="expected release version (empty for commit-named packages)")
parser.add_argument("--manifest-sha256", help="expected SHA-256 from the independent package job")
args = parser.parse_args()
if not __debug__:
    parser.error("smoke checks require Python assertions")
if not args.archive and (args.version is not None or args.manifest_sha256 is not None):
    parser.error("version and manifest pin require --archive")
if bool(args.archive) != bool(args.revision):
    parser.error("--archive and --revision must be supplied together")

with tempfile.TemporaryDirectory(prefix="stresswire-onboarding-") as directory:
    work = Path(directory)
    suffix = ".exe" if os.name == "nt" else ""
    executable = work / f"stresswire{suffix}"
    app = work / f"application{suffix}"
    started = time.monotonic()
    if args.archive:
        install_archive(args.archive, executable, args.revision, args.version, args.manifest_sha256)
        installed = time.monotonic()
        # The first demonstration uses only the packaged executable. Exclude
        # download time and keep the external harness out of the measured path.
        first = subprocess.run([executable, "demo"], cwd=work, env={**os.environ, "PATH": ""},
                               capture_output=True, encoding="utf-8", timeout=40, check=True)
        finished = time.monotonic()
        assert not first.stdout and "Verified resilience passed" in first.stderr
        assert "cleanup released" in first.stderr and list(work.iterdir()) == [executable]
        print(first.stderr, flush=True)
        print(f"D1 rehearsal {args.archive.name} sha256={hashlib.sha256(executable.read_bytes()).hexdigest()} "
              f"install={installed-started:.3f}s execution={finished-installed:.3f}s "
              f"first_verified={finished-started:.3f}s", flush=True)
        checks = [sys.executable, "-B", "tests/cli/demo.py", executable]
        # Restrict only the packaged rehearsals on disposable hosted runners.
        if os.environ.get("RUNNER_ENVIRONMENT") == "github-hosted":
            if sys.platform == "linux":
                # Set up loopback in a fresh network namespace, then drop privileges
                # before starting either the harness or the candidate.
                setup = ('/usr/sbin/ip link set lo up; '
                         'exec /usr/bin/setpriv --reuid "$1" --regid "$2" --clear-groups '
                         '--no-new-privs "$3" -B "$4" "$5"')
                checks = ["sudo", "-n", "unshare", "--net", "--", "/bin/sh", "-ec", setup,
                          "offline", str(os.getuid()), str(os.getgid()), sys.executable,
                          "tests/cli/demo.py", executable]
                print("D1 Linux isolated network namespace with only loopback", flush=True)
            elif sys.platform == "darwin":
                profile = '(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))'
                checks = ["/usr/bin/sandbox-exec", "-p", profile, *checks]
                print("D1 macOS sandbox denying non-loopback outbound sockets", flush=True)
        subprocess.run(checks, check=True)
        if os.name == "nt":
            subprocess.run([sys.executable, "-B", "tests/cli/demo_windows.py", executable], check=True, timeout=110)
    else:
        subprocess.run(["go", "install", "-mod=readonly", "-trimpath", "./cmd/stresswire"], check=True,
                       env={**os.environ, "GOBIN": directory, "CGO_ENABLED": "0"})
        print(f"source installation (existing toolchain/cache): {time.monotonic()-started:.3f}s", flush=True)
    subprocess.run([executable, "version", "--json"], check=True)
    invalid = subprocess.run([executable, "test", "--bad-flag"], capture_output=True, timeout=10)
    require(invalid.returncode == 2, "invalid invocation did not exit 2")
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
