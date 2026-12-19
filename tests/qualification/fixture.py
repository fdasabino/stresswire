"""Private management fixture and SSE continuity checks for the B2 campaign."""
import contextlib
import http.client
import json
from pathlib import Path
import socket
import subprocess
import sys
import threading
import time

from traffic import HOST, MARKER, Provider

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "cli"))
from upgrade import EXAMPLES, check_database, process

BINARY = Path("/tools/stresswire")
CONFIG = """
  - name: load
    service: load
    enabled: true
    seed: 42
    rules:
      - match: {path: /error}
        fault: {type: http_error, status: 503}
      - match: {path: /delay}
        fault: {type: latency, duration: 20ms}
      - match: {path: /limit}
        fault: {type: rate_limit, retry_after: 7}
      - match: {path: /replace}
        fault: {type: response_replacement, status: 201, body: replacement}
      - match: {path: /malformed}
        fault: {type: malformed_json}
  - name: unrelated
    service: other
    rules:
      - fault: {type: http_error, status: 502}
"""
SERVICES = """  - {name: load, route: /load, upstream: 'http://127.0.0.1:8092'}
  - {name: other, route: /other, upstream: 'http://127.0.0.1:8092'}
"""


class Managed:
    def __init__(self, state):
        self.state = state
        self.token_file = state / "management.token"
        self.token = self.token_file.read_text().strip()
        self.headers = {"Authorization": "Bearer " + self.token}

    def safe(self, raw):
        if MARKER.encode() in raw or self.token.encode() in raw:
            raise RuntimeError("sensitive marker in evidence")

    def api(self, path, body=None, status=200, tag=None):
        headers = self.headers.copy()
        if tag:
            headers["If-Match"] = tag
        if body:
            headers["Content-Type"] = "application/yaml"
        with contextlib.closing(http.client.HTTPConnection(HOST, 8082, timeout=5)) as conn:
            conn.request("GET" if body is None else "POST", "/api/v1" + path, body, headers)
            response = conn.getresponse()
            raw = response.read()
            self.safe(raw)
            assert response.status == status, (path, response.status, status)
            return json.loads(raw).get("data")

    def case(self, name="outage", code=0):
        suite = "bank-recipes" if code == 0 else "bank-controls"
        result = subprocess.run([BINARY, "test", "--management", HOST + ":8082", "--token-file",
                                 self.token_file, "--suite", suite, "--case", name],
                                timeout=12, capture_output=True)
        self.safe(result.stdout + result.stderr)
        assert result.returncode == code, (name, code, result.returncode)
        run = json.loads(result.stdout)
        assert run["cleanup"] == "released"
        assert run["state"] == {0: "passed", 1: "failed", 3: "inconclusive"}[code]
        if name == "outage":
            case, = run["tests"]
            assert case["intent"] == "verified" and case["state"] == "passed"
            phases = case["steps"][::2]
            assert [step["kind"] for step in phases] == ["baseline", "request", "verify"]
            for step, fault in zip(phases, [None, "http_error", None]):
                obs, = step["evidence"]["observations"]
                assert obs.get("fault") == fault and obs["forwarded"] == (fault is None)
                assert not obs["upstream_error"] and step["evidence"]["correlated"] == 1
                assert all(a["state"] == "passed" for a in step["assertions"])
                assert sum(a["type"] == "json_equals" for a in step["assertions"]) >= 2
        return run["id"]

    def edit(self, revision):
        action = "activate" if revision % 2 else "deactivate"
        new = self.api("/scenarios/unrelated/" + action, b"", tag=f'"rev-{revision}"')
        assert new["revision"] == revision + 1
        return revision + 1


class Reader(threading.Thread):
    def __init__(self, managed, slow):
        super().__init__(daemon=True)
        self.managed, self.slow = managed, slow
        self.ready, self.stop = threading.Event(), threading.Event()
        self.draining = threading.Event()
        self.position = self.first = None
        self.events = self.missing = self.reconnects = 0
        self.downtime = 0
        self.failure = None
        self.sock = None

    def frame(self, identifier, kind, raw):
        self.managed.safe(raw)
        proc, seq = identifier.rsplit(":", 1)
        seq = int(seq)
        if kind == "ready":
            if self.position is None:
                self.first = self.position = seq
                self.proc = proc
            assert (proc, seq) == (self.proc, self.position)
            self.ready.set()
            return
        assert proc == self.proc and self.position is not None
        if kind == "gap":
            gap = json.loads(raw)
            assert (gap["first_missing"], gap["last_missing"], gap["earliest"]) == (
                self.position + 1, seq, seq + 1)
            assert seq > self.position
            self.missing += seq - self.position
        else:
            assert kind in ("request_completed", "configuration_changed", "test_run_changed")
            assert seq == self.position + 1
            self.events += 1
        self.position = seq
        if self.slow and self.events % 50 == 0:
            self.draining.wait(.35)

    def run(self):
        disconnected = None
        try:
            while not self.stop.is_set():
                headers = self.managed.headers.copy()
                if self.position is not None:
                    headers["Last-Event-ID"] = f"{self.proc}:{self.position}"
                try:
                    with contextlib.closing(http.client.HTTPConnection(HOST, 8082, timeout=15)) as conn:
                        conn.request("GET", "/api/v1/events/stream", headers=headers)
                        self.sock = conn.sock
                        response = conn.getresponse()
                        assert response.status == 200
                        if disconnected:
                            self.downtime += time.monotonic() - disconnected
                            self.reconnects += 1
                            disconnected = None
                        frame = {}
                        while not self.stop.is_set():
                            line = response.readline(65536)
                            if not line:
                                break
                            if line.startswith(b":"):
                                continue
                            if line == b"\n":
                                if frame:
                                    self.frame(frame["id"].decode(), frame["event"].decode(), frame["data"])
                                    frame.clear()
                            else:
                                field, value = line.rstrip().split(b": ", 1)
                                frame[field.decode()] = value
                except (OSError, http.client.HTTPException):
                    pass
                disconnected = disconnected or time.monotonic()
                self.stop.wait(.2)
        except Exception as exc:
            self.failure = exc

    def check(self):
        if self.failure:
            raise self.failure
        assert self.is_alive() and self.ready.is_set()

    def close(self):
        self.stop.set()
        self.draining.set()
        if self.sock:
            with contextlib.suppress(OSError):
                self.sock.shutdown(socket.SHUT_RDWR)
        self.join(16)
        assert not self.is_alive()
        if self.failure:
            raise self.failure


def check_network():
    # Linux can expose inactive tunnel interfaces even with Docker networking disabled.
    up = {name for _, name in socket.if_nameindex()
          if int(Path("/sys/class/net", name, "flags").read_text(), 16) & 1}
    assert up == {"lo"}, "requires a private loopback-only namespace"


@contextlib.contextmanager
def fixture(root, companion=False, capacity=False):
    check_network()
    state = root / "state"
    state.mkdir(mode=0o700)
    config = root / "bootstrap.yaml"
    base = (EXAMPLES / "recipes/stresswire.yaml").read_text()
    rules = CONFIG
    if capacity:
        rules = rules.replace("    rules:\n", """    rules:
      - match: {path: /hold}
        fault: {type: latency, duration: 5s}
""", 1)
    config.write_text(base.replace("scenarios:", SERVICES + "scenarios:") + rules)
    args = [BINARY, "-db", state / "catalog.db", "-config", config, "-targets", EXAMPLES / "targets.yaml"]
    if companion:
        args[:1] = ["/tools/companion", "-test.run=^TestQualificationCompanion$", "--", "b2-companion"]
    app = ["/tools/example", "-app-listen", HOST + ":8091", "-dependency-listen", HOST + ":8093",
           "-proxy", "http://" + HOST + ":8080/bank"]
    with Provider() as provider:
        thread = threading.Thread(target=provider.serve_forever)
        thread.start()
        try:
            with process(root, app, b"application="):
                with process(root, args, b"management listening"):
                    managed = Managed(state)
                    for name in ("recipes.yaml", "controls.yaml"):
                        managed.api("/test-definitions/import", (EXAMPLES / "recipes" / name).read_bytes(), 201)
                    yield managed, provider
                    for log in root.glob("*/startup"):
                        managed.safe(log.read_bytes())
                    stopped = time.monotonic()
                assert time.monotonic() - stopped <= 15
        finally:
            provider.shutdown()
            thread.join()
    check_database(state)
    for file in state.glob("catalog.db*"):
        managed.safe(file.read_bytes())
    for port in (8080, 8082, 8091, 8092, 8093):
        with socket.socket() as sock:
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            sock.bind((HOST, port))
