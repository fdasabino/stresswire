"""Authenticated local capacity bursts against disposable synthetic fixtures."""
from contextlib import ExitStack, closing
import http.client
import os
from pathlib import Path
import socket
import tempfile
import time

from fixture import EXAMPLES, Reader, fixture
from traffic import BANK, HOST

START = "/test-suites/bank-recipes/tests/outage/run"


def wait_until(check):
    deadline = time.monotonic() + 5
    while not check():
        if time.monotonic() > deadline:
            raise TimeoutError("capacity barrier")
        time.sleep(.01)


def proxy_burst(service):
    before = service.api("/metrics")
    with ExitStack() as stack:
        for _ in range(128):
            conn = stack.enter_context(closing(http.client.HTTPConnection(HOST, 8080, timeout=3)))
            conn.request("GET", "/load/hold")
        wait_until(lambda: service.api("/metrics")["total_requests"] == before["total_requests"] + 128)
        with closing(http.client.HTTPConnection(HOST, 8080, timeout=2)) as conn:
            conn.request("GET", "/bank/balance")
            response = conn.getresponse()
            assert response.status == 503 and b"concurrency limit" in response.read()
    wait_until(lambda: service.api("/metrics")["cancelled_requests"] == before["cancelled_requests"] + 128)
    after = service.api("/metrics")
    assert after["forwarded_requests"] == before["forwarded_requests"]
    assert after["injected_faults"] == before["injected_faults"] + 128


def management_burst(service):
    # 100 Continue proves admission to readBody. Hold there without issuing writes.
    with ExitStack() as stack:
        for _ in range(16):
            sock = stack.enter_context(socket.create_connection((HOST, 8082), timeout=2))
            sock.sendall(("POST /api/v1/config/validate HTTP/1.1\r\nHost: 127.0.0.1:8082\r\n"
                          f"Authorization: Bearer {service.token}\r\nExpect: 100-continue\r\n"
                          "Content-Type: application/yaml\r\nContent-Length: 4\r\n\r\n").encode())
            stream = stack.enter_context(sock.makefile("rb"))
            assert stream.readline().startswith(b"HTTP/1.1 100 ")
        service.api("/status", status=503)


def stream_burst(service):
    with ExitStack() as stack:
        for _ in range(4):
            reader = Reader(service, False)
            reader.start()
            stack.callback(reader.close)
            assert reader.ready.wait(3)
            reader.check()
        service.api("/events/stream", status=503)
        service.api("/status")


def runs(service):
    rev = service.api("/status")["revision"]
    service.api("/scenarios/unrelated/activate", b"", 412, f'"rev-{rev+1}"')
    assert service.api("/status")["revision"] == rev
    tag = '"suite-1"'
    service.api(START, b"", 412, '"suite-2"')
    first = service.api(START, b"", 202, tag)["id"]
    service.api(START, b"", 409, tag)
    wait_until(lambda: service.api(f"/test-runs/{first}")["state"] == "passed")
    assert service.api("/test-runs?limit=1")["items"][0]["id"] == first


def replay(service):
    start = service.api("/events?limit=1")["latest"]
    proc = service.api("/status")["process_id"]
    with closing(http.client.HTTPConnection(HOST, 8080, timeout=3)) as conn:
        for _ in range(1100):
            conn.request("GET", "/load/error")
            response = conn.getresponse()
            assert response.status == 503 and response.read() == b"Service Unavailable\n"
    end = service.api("/events?limit=1")
    assert end["latest"] - start == 1100 and end["earliest"] == start + 77
    reader = Reader(service, False)
    reader.first = reader.position = start
    reader.proc = proc
    reader.start()
    try:
        wait_until(lambda: reader.position == end["latest"])
        reader.check()
        assert reader.missing == 76 and reader.events == 1024
    finally:
        reader.close()


def check():
    if not __debug__:
        raise RuntimeError("Python checks required")
    os.umask(0o077)
    for i in range(10):
        with tempfile.TemporaryDirectory() as work, fixture(Path(work), capacity=True) as (service, provider):
            raw = (EXAMPLES / "recipes/recipes.yaml").read_bytes()
            for n in (32767, 32768, 32769):
                service.api("/test-definitions/validate", raw.ljust(n), 413 if n > 32768 else 200)
            for burst in (proxy_burst, management_burst, stream_burst, runs):
                burst(service)
                start = time.monotonic()
                with closing(http.client.HTTPConnection(HOST, 8080, timeout=3)) as conn:
                    conn.request("GET", "/bank/balance")
                    response = conn.getresponse()
                    assert response.status == 200 and response.read() == BANK
                service.case()
                elapsed = time.monotonic() - start
                assert elapsed <= 30
                print(i + 1, burst.__name__, "recovered seconds", round(elapsed, 3))
            replay(service)
            assert provider.invalid == 0
            print(i + 1, "PASS exact replay gap and definition boundaries")


if __name__ == "__main__":
    check()
