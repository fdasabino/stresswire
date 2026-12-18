"""Reconcile synthetic in-flight work after interruption on private database copies."""
from contextlib import closing, contextmanager
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import tempfile
import threading
import time

from capacity import wait_until
from fixture import BINARY, Managed, check_database, check_network
from traffic import HOST

CONFIG = """server: {listen: '127.0.0.1:8080', shutdown_timeout: 2s}
services:
  - {name: bank, route: /bank, upstream: 'http://127.0.0.1:8092'}
  - {name: other, route: /other, upstream: 'http://127.0.0.1:8092'}
scenarios:
  - name: delay
    enabled: true
    service: bank
    rules:
      - match: {path: /delay}
        fault: {type: latency, duration: 4s}
  - name: unrelated
    service: other
    rules:
      - fault: {type: http_error, status: 502}
"""
SUITE = """version: 1
id: interrupt
tests:
  - id: observe
    intent: application_only
    target: gate
    scenario: delay
    timeout: 8s
    steps:
      - {kind: baseline, method: GET, path: /ready, timeout: 1s, assertions: [{type: status_equals, status: 200}]}
      - {kind: activate}
      - kind: request
        method: GET
        path: /check
        timeout: TIMEOUT
        assertions: [{type: status_equals, status: 200}]
      - {kind: deactivate}
      - {kind: verify, method: GET, path: /ready, timeout: 1s, assertions: [{type: status_equals, status: 200}]}
"""
TARGETS = "version: 1\ntargets: [{id: gate, base_url: 'http://127.0.0.1:8091'}]\n"
START = "/test-suites/interrupt/run"
HEADER = "X-Stresswire-Test-Context"
PHASES = ("cancel-delay", "cancel-dispatch", "deadline", "graceful", "kill", "lost", "terminal")


def call(path, token=None):
    with closing(http.client.HTTPConnection(HOST, 8080, timeout=5)) as conn:
        conn.request("GET", "/bank/" + path, headers={HEADER: token} if token else {})
        response = conn.getresponse()
        response.read()
        return response.status


class Barrier(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        gate = self.server.gate
        try:
            if self.path == "/check":
                gate.calls += 1
                gate.capability = self.headers[HEADER]
                gate.entered.set()
                if call(gate.route, gate.capability) != 200:
                    return
            elif self.path != "/ready":
                if self.headers.get(HEADER) or self.path == "/delay":
                    gate.bad_dispatch.set()
                if self.path == "/block":
                    gate.dispatches += 1
                    gate.dispatched.set()
                    gate.release.wait(6)
            self.send_response(200)
            self.end_headers()
        except (BrokenPipeError, ConnectionResetError, http.client.RemoteDisconnected):
            # The proxy tears down both scoped exchanges on interruption.
            pass


@contextmanager
def process(root, state):
    with tempfile.TemporaryFile(dir=root) as log:
        proc = subprocess.Popen([BINARY, "-db", state / "catalog.db", "-config", root / "config",
                                 "-targets", root / "targets"], stdout=log, stderr=log)
        try:
            def ready():
                assert proc.poll() is None
                with socket.socket() as sock:
                    return sock.connect_ex((HOST, 8082)) == 0 and (state / "management.token").exists()

            wait_until(ready)
            api = Managed(state)
            yield api, proc
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    assert proc.wait(15) == 0
                finally:
                    if proc.poll() is None:
                        proc.kill()
                        proc.wait()
        log.seek(0)
        api.safe(log.read())


def install_failure(state, install):
    # A disposable trigger fails only the final update. Install and remove
    # while stopped, without modifying a running catalog or the executable.
    with closing(sqlite3.connect(state / "catalog.db")) as db:
        db.execute("""CREATE TRIGGER stop_terminal BEFORE UPDATE ON resilience_runs
                     WHEN NEW.state NOT IN ('running','queued')
                     BEGIN SELECT raise(ABORT,'synthetic'); END""" if install else "DROP TRIGGER stop_terminal")


def admit(service, lost=False):
    if lost:
        # Wait for acknowledgement, discard the response body and reconcile once by history.
        with closing(http.client.HTTPConnection(HOST, 8082, timeout=3)) as conn:
            conn.request("POST", "/api/v1" + START, b"", {**service.headers, "If-Match": '"suite-1"'})
            response = conn.getresponse()
            assert response.status == 202
            response.close()
        return service.api("/test-runs")["items"][0]["id"]
    return service.api(START, b"", 202, '"suite-1"')["id"]


def reset(service, old):
    with closing(http.client.HTTPConnection(HOST, 8082, timeout=3)) as conn:
        conn.request("GET", "/api/v1/events/stream", headers={**service.headers, "Last-Event-ID": old + ":0"})
        response = conn.getresponse()
        assert response.status == 200 and response.readline().startswith(b"id: ")
        assert response.readline() == b"event: reset\n"
        assert json.loads(response.readline()[6:])["reason"] == "process_changed"
        response.close()


@contextmanager
def background():
    stop = threading.Event()
    calls = []

    def traffic():
        while not stop.is_set():
            try:
                calls.append(call("ping"))
            except (OSError, http.client.HTTPException):
                break
            stop.wait(.01)

    worker = threading.Thread(target=traffic)
    worker.start()
    try:
        wait_until(lambda: len(calls) >= 3)
        yield calls
    finally:
        stop.set()
        worker.join(6)
        assert not worker.is_alive() and set(calls) == {200}


def trial(root, gate, phase):
    state = root / "state"
    state.mkdir(mode=0o700)
    (root / "config").write_text(CONFIG)
    (root / "targets").write_text(TARGETS)
    with process(root, state) as (service, _):
        timeout = "300ms" if phase == "deadline" else "6s"
        service.api("/test-definitions/import", SUITE.replace("TIMEOUT", timeout).encode(), 201)
        service.edit(1)
    if phase == "terminal":
        install_failure(state, True)
    gate.calls = gate.dispatches = 0
    gate.entered, gate.dispatched, gate.release, gate.bad_dispatch = (threading.Event() for _ in range(4))
    gate.route = "delay" if phase == "cancel-delay" else "block"
    with process(root, state) as (service, proc), background() as calls:
        old = service.api("/status")["process_id"]
        assert admit(service, phase == "lost") == 1
        assert gate.entered.wait(2)
        if gate.route == "block":
            assert gate.dispatched.wait(2)
        start = len(calls)
        wait_until(lambda: len(calls) >= start + 3)
        capability = gate.capability
        assert capability
        if phase.startswith("cancel"):
            service.api("/test-runs/1/cancel", b"", 202)
        if phase in ("kill", "graceful"):
            if phase == "kill":
                proc.kill()
                assert proc.wait(15) == -9
            else:
                proc.terminate()
                assert proc.wait(15) == 0
        else:
            if phase in ("terminal", "lost"):
                gate.release.set()
            def complete():
                run = service.api("/test-runs/1")
                return run["cleanup"] != "pending"

            wait_until(complete)
            if phase == "terminal":
                assert service.api("/test-runs/1")["cleanup"] == "recovery_required"
                service.api(START, b"", 409, '"suite-1"')
            assert call("ping", capability) == 403
            if phase == "cancel-delay":
                wait_until(lambda: service.api("/metrics")["injected_faults"] == 1)
        gate.release.set()
    if phase == "terminal":
        install_failure(state, False)
    gate.route = "ping"
    with process(root, state) as (service, _):
        start = time.monotonic()
        reset(service, old)
        assert service.api("/status")["revision"] == 2
        assert call("ping", capability) == 403
        assert len(service.api("/test-runs")["items"]) == 1
        run = service.api("/test-runs/1")
        if phase in ("kill", "terminal"):
            assert (run["state"], run["reason"], run["cleanup"]) == (
                "execution_error", "process_interrupted", "released_on_restart")
        else:
            expected = {"deadline": "timed_out", "lost": "passed"}.get(phase, "cancelled")
            assert (run["state"], run["cleanup"]) == (expected, "released"), (phase, run["state"], run["cleanup"])
        assert gate.calls == 1 and gate.dispatches == int(phase != "cancel-delay")
        assert not gate.bad_dispatch.is_set()
        assert admit(service) == 2
        wait_until(lambda: service.api("/test-runs/2")["state"] == "passed")
        assert gate.calls == 2 and service.api("/test-runs/1") == run
        elapsed = time.monotonic() - start
        assert elapsed <= 30
    check_database(state)
    print("PASS", phase, run["state"], run["cleanup"], "live", len(calls), "next", round(elapsed, 3))


def check():
    if not __debug__:
        raise RuntimeError("Python checks required")
    os.umask(0o077)
    check_network()
    with ThreadingHTTPServer((HOST, 8092), Barrier) as gate, ThreadingHTTPServer((HOST, 8091), Barrier) as app:
        workers = []
        for server in (gate, app):
            server.gate = gate
            worker = threading.Thread(target=server.serve_forever)
            worker.start()
            workers.append(worker)
        try:
            for _ in range(10):
                for phase in PHASES:
                    with tempfile.TemporaryDirectory() as work:
                        trial(Path(work), gate, phase)
        finally:
            gate.shutdown()
            app.shutdown()
            for worker in workers:
                worker.join()


if __name__ == "__main__":
    check()
