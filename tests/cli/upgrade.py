"""Check v0.4.0 CLI compatibility, a stopped database upgrade and backup restore."""

from contextlib import contextmanager
import contextlib
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
from xml.etree import ElementTree


EXAMPLES = Path("examples/resilience")
SOURCE = "07bb59bbf24bd7123c69e961413388f474771938"


def address():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return f"127.0.0.1:{sock.getsockname()[1]}"


def command(binary, *args, expected=0):
    result = subprocess.run([binary, *args], capture_output=True, timeout=20)
    assert result.returncode == expected, (args[0], result.returncode, expected)
    return result.stdout


@contextmanager
def private_workspace(root):
    if os.name != "nt":
        yield None
        return
    from demo_windows import check, kernel, private_root

    sid = private_root(root)
    # A hosted runner need not have a console. Give the fixture and server
    # their own process groups in a private console for targeted CTRL_BREAK.
    kernel.FreeConsole()
    check(kernel.AllocConsole())
    try:
        yield sid
    finally:
        kernel.FreeConsole()


def check_database(state):
    # Inspect a disposable, stopped copy. Opening a WAL database for reading
    # can itself create sidecars, so leave the original backup untouched.
    with tempfile.TemporaryDirectory(dir=state.parent) as folder:
        for name in snapshot(state):
            shutil.copyfile(state / name, Path(folder, name))
        with contextlib.closing(sqlite3.connect(Path(folder, "catalog.db"))) as db:
            assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
            assert not db.execute("PRAGMA foreign_key_check").fetchall()
            assert db.execute("PRAGMA application_id").fetchone() == (0x53575245,)
            assert db.execute("PRAGMA user_version").fetchone() == (2,)
    print("PASS", state.name, "SQLite integrity, foreign keys, application ID and schema 2", flush=True)


@contextmanager
def process(root, args, ready):
    # CTRL_BREAK targets only the child process group in a Windows console.
    flags = subprocess.CREATE_NEW_PROCESS_GROUP if os.name == "nt" else 0
    with tempfile.TemporaryDirectory(dir=root) as logs:
        path = Path(logs, "startup")
        with path.open("wb") as stream:
            child = subprocess.Popen(args, stdout=stream, stderr=stream, creationflags=flags)
        try:
            deadline = time.monotonic() + 10
            while time.monotonic() < deadline:
                assert child.poll() is None, ("startup", child.returncode)
                match = re.search(ready, path.read_bytes())
                if match:
                    yield match
                    return
                time.sleep(0.05)
            raise TimeoutError("startup")
        finally:
            try:
                child.send_signal(signal.CTRL_BREAK_EVENT if os.name == "nt" else signal.SIGTERM)
                assert child.wait(timeout=12) == 0, ("shutdown", child.returncode)
            finally:
                if child.poll() is None:
                    child.kill()
                    child.wait()


@contextmanager
def instance(binary, state, root, proxy, sid):
    manager = address()
    while manager == proxy:
        manager = address()
    args = [binary, "-db", state / "catalog.db", "-config", root / "config.yaml",
            "-test-targets", root / "targets.yaml", "-management-listen", manager]
    token_file = state / "management.token"
    with process(root, args, b"management listening"):
        if sid is not None:
            from demo_windows import inspect_private_files

            assert (state / "catalog.db-wal").is_file()
            inspect_private_files(state, sid)
        token = token_file.read_text().strip()

        def api(path, body=None, expected=200, tag=None):
            headers = {"Authorization": "Bearer " + token}
            if tag:
                headers["If-Match"] = tag
            if isinstance(body, bytes):
                if body:
                    headers["Content-Type"] = "application/yaml"
            elif body is not None:
                headers["Content-Type"] = "application/json"
                body = json.dumps(body).encode()
            conn = http.client.HTTPConnection(manager, timeout=5)
            try:
                conn.request("GET" if body is None else "POST", "/api/v1" + path, body, headers)
                response = conn.getresponse()
                data = response.read()
                assert response.status == expected, (path, response.status, expected)
                assert token.encode() not in data
                if expected < 400:
                    return json.loads(data)["data"]
            finally:
                conn.close()

        yield api, ["--management", manager, "--token-file", token_file]
    check_database(state)
    for addr in (manager, proxy):
        with socket.socket() as sock:
            sock.settimeout(1)
            assert sock.connect_ex(("127.0.0.1", int(addr.split(":")[1]))) != 0


def inventory(api, client, flags, ids):
    status = json.loads(command(client, "status", *flags, "--json"))["data"]
    assert status["mode"] == "managed"
    catalog = (status["revision"], api("/config"))
    suites = [api("/test-suites/" + name) for name in ("bank-recipes", "bank-controls", "mixed")]
    reports = []
    for run_id in ids:
        args = ["report", *flags, "--run", str(run_id)]
        run = json.loads(command(client, *args))
        xml = ElementTree.fromstring(command(client, *args, "--format", "junit"))
        props = {p.get("name"): p.get("value") for p in xml.findall("properties/property")}
        assert run["id"] == run_id and run["state"] == props["outcome"]
        assert run["cleanup"] == props["cleanup"] == "released"
        for case in run["tests"]:
            key = "case." + case["definition"]["id"]
            assert case["intent"] == props[key + ".intent"]
            assert case["state"] == props[key + ".outcome"]
        cases = [(c.get("classname"), c.get("name"), [(e.tag, e.get("type")) for e in c])
                 for c in xml.findall("testcase")]
        assert len(cases) == int(xml.get("tests")) > 0
        reports.append((run, props, cases))
    return catalog, suites, reports


def snapshot(folder):
    files = [p for p in folder.iterdir() if p.name in
             {"catalog.db", "catalog.db-wal", "catalog.db-shm", "catalog.db-journal"}]
    assert (folder / "catalog.db") in files
    return {p.name: hashlib.sha256(p.read_bytes()).digest() for p in files}


def exercise(root, proxy, old, current, sid):
    original, upgraded, restore = (root / name for name in ("original", "upgrade", "restore"))
    original.mkdir(mode=0o700)
    outage = ["--suite", "bank-recipes", "--case", "outage"]
    with instance(old, original, root, proxy, sid) as (api, flags):
        for name in ("recipes.yaml", "controls.yaml"):
            api("/test-definitions/import", (EXAMPLES / "recipes" / name).read_bytes(), 201)
        first = api("/test-suites/bank-recipes")["suite"]["tests"][0]
        legacy = dict(first, id="original")
        del legacy["intent"]
        direct = dict(id="direct", target=first["target"], intent="application_only", timeout="3s",
                      steps=[dict(kind="request", method="GET", path="/snapshot", timeout="1s",
                                  assertions=[dict(type="status_equals", status=200)])])
        api("/test-suites", dict(version=1, id="mixed", tests=[first, direct, legacy]), 201)
        api("/scenarios/never-inject/activate", b"", tag='"rev-1"')
        ids = []
        for args, code, outcome in [
            (outage, 0, "passed"),
            (["--suite", "bank-controls", "--case", "wrong-status"], 1, "failed"),
            (["--suite", "bank-controls", "--case", "missing-context"], 3, "inconclusive"),
            (["--suite", "mixed"], 0, "passed"),
        ]:
            run = json.loads(command(old, "test", *flags, *args, expected=code))
            assert run["state"] == outcome and run["catalog_revision"] == 2
            print("Historical run", run["id"], outcome, [case["intent"] for case in run["tests"]], flush=True)
            ids.append(run["id"])
        assert [case["intent"] for case in run["tests"]] == ["verified", "application_only", "legacy"]
        before = inventory(api, old, flags, ids)

    saved = snapshot(original)
    for folder in (upgraded, restore):
        folder.mkdir(mode=0o700)
        for name in saved:
            shutil.copyfile(original / name, folder / name)
        assert snapshot(folder) == saved

    with instance(current, upgraded, root, proxy, sid) as (api, flags):
        for client in (old, current):
            assert inventory(api, client, flags, ids) == before
        api("/scenarios/never-inject/deactivate", b"", 412, '"rev-1"')
        assert api("/config") == before[0][1]
        assert api("/scenarios/never-inject/deactivate", b"", tag='"rev-2"')["revision"] == 3
        latest = json.loads(command(current, "test", *flags, *outage))
        assert latest["id"] > max(ids) and latest["catalog_revision"] == 3
        assert latest["state"] == "passed" and latest["cleanup"] == "released"
        ids.append(latest["id"])
        after = inventory(api, current, flags, ids)
        assert before[0][0] == 2 and after[0][0] == 3 and before[0][1] != after[0][1]
        assert after[1] == before[1] and after[2][:-1] == before[2]
    with instance(current, upgraded, root, proxy, sid) as (api, flags):
        assert inventory(api, current, flags, ids) == after
    with instance(old, restore, root, proxy, sid) as (api, flags):
        assert inventory(api, old, flags, ids[:-1]) == before
        assert api("/test-runs")["items"][0]["id"] == ids[-2]
    assert snapshot(original) == saved
    print("PASS old and current report clients, three suites, four retained runs, stale write,",
          "new revision and run, restart, original backup restore and listener cleanup")


def check_project(old, current, root):
    project = root / "legacy"
    command(old, "init", "--dir", project)
    flags = [("--config", "stresswire.yaml"), ("--targets", "targets.yaml"), ("--suite-file", "suite.yaml")]
    for binary in (old, current):
        command(binary, "validate", *(arg for flag, name in flags for arg in (flag, project / name)))
        for flag, name in flags:
            raw = (project / name).read_text()
            bad = root / name
            bad.write_text("version: 1\n" + raw if flag == "--config" else raw.replace("version: 1", "version: 2", 1))
            command(binary, "validate", flag, bad, expected=2)
    print("PASS released init project, unversioned config and v1 targets and suite boundaries")


def options(binary, name):
    help_text = command(binary, "help", name)
    flags = set(re.findall(rb"^  -([a-z-]+)\b", help_text, re.MULTILINE))
    assert flags, name
    return flags


def main(old, current, fixture):
    if not __debug__:
        raise RuntimeError("run without Python optimization")
    os.umask(0o077)
    source = json.loads(command(old, "version", "--json"))
    assert source["version"] == "v0.4.0" and source["revision"] == SOURCE and not source["modified"]
    print("From", source, "to", json.loads(command(current, "version", "--json")), flush=True)
    for name in ("init", "start", "validate", "status", "ui", "test", "report", "demo", "version"):
        assert options(old, name) <= options(current, name), name

    proxy = address()
    args = [fixture, "-app-listen", "127.0.0.1:0", "-dependency-listen", "127.0.0.1:0",
            "-proxy", "http://" + proxy + "/bank"]
    with tempfile.TemporaryDirectory() as home, private_workspace(Path(home)) as sid:
        root = Path(home)
        check_project(old, current, root)
        with process(root, args, rb"application=(\S+) dependency=(\S+)\s") as match:
            app, bank = (value.decode() for value in match.groups())
            config = (EXAMPLES / "recipes/stresswire.yaml").read_text()
            targets = (EXAMPLES / "targets.yaml").read_text()
            (root / "config.yaml").write_text(config.replace("127.0.0.1:8080", proxy).replace("127.0.0.1:8092", bank))
            (root / "targets.yaml").write_text(targets.replace("127.0.0.1:8091", app))
            exercise(root, proxy, old, current, sid)
        for addr in (app, bank):
            with socket.socket() as sock:
                sock.settimeout(1)
                assert sock.connect_ex(("127.0.0.1", int(addr.split(":")[1]))) != 0
    assert not root.exists()
    print("PASS fixture listeners released and private workspace removed")


if __name__ == "__main__":
    main(*(Path(arg).resolve() for arg in sys.argv[1:]))
