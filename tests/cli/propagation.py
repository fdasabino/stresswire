"""Exercise the three runnable recipes with overlapping tagged and untagged calls."""

from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import re
import selectors
import subprocess
import tempfile
import threading

HEADER = "X-Stresswire-Test-Context"
CASES = [("a" * 43,), ("b" * 43,), (), ("c" * 43, "d" * 43)]


def verify(name, command, application_path, dependency_path):
    received = []
    barrier = threading.Barrier(len(CASES))

    class FixedRoute(BaseHTTPRequestHandler):
        def log_message(self, _format, *args):
            pass

        def do_GET(self):
            if self.path != dependency_path:
                self.send_error(404)
                return
            received.append(tuple(self.headers.get_all(HEADER, [])))
            if len(received) <= len(CASES):
                try:
                    barrier.wait(timeout=1)
                except threading.BrokenBarrierError:
                    pass
            body = b'{"available":42}'
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    with ThreadingHTTPServer(("127.0.0.1", 0), FixedRoute) as proxy:
        thread = threading.Thread(target=proxy.serve_forever)
        thread.start()
        child = subprocess.Popen(
            command(f"http://127.0.0.1:{proxy.server_port}{dependency_path}"),
            stdout=subprocess.PIPE,
            text=True,
        )
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(child.stdout, selectors.EVENT_READ)
                assert selector.select(5), "fixture readiness timed out"
                readiness = child.stdout.readline()
            match = re.fullmatch(r"application=127\.0\.0\.1:(\d+) dependency=127\.0\.0\.1:\d+\n", readiness)
            assert match, f"{name} fixture readiness failed"
            port = int(match[1])

            def send(values):
                connection = HTTPConnection("127.0.0.1", port, timeout=2)
                try:
                    connection.putrequest("GET", application_path)
                    for value in values:
                        connection.putheader(HEADER, value)
                    connection.endheaders()
                    reply = connection.getresponse()
                    reply.read()
                    assert reply.status == 200
                finally:
                    connection.close()

            with ThreadPoolExecutor(max_workers=len(CASES)) as workers:
                list(workers.map(send, CASES))
            assert not barrier.broken and barrier.n_waiting == 0, f"{name} did not overlap its calls"
            assert Counter(received) == Counter([CASES[0], CASES[1], (), ()]), f"{name} capability routing mismatch"
            send(())
            assert len(received) == 5 and received[-1] == (), f"{name} retained a prior capability"
        finally:
            child.terminate()
            try:
                child.wait(timeout=3)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()
            child.stdout.close()
            proxy.shutdown()
            thread.join()
    print(f"{name} · concurrent forwarding, duplicate rejection and request isolation verified", flush=True)


with tempfile.TemporaryDirectory(prefix="stresswire-recipe-") as work:
    binary = str(Path(work, "checkout"))
    subprocess.run([os.environ.get("GO", "go"), "build", "-o", binary, "./examples/ecommerce"], check=True, timeout=60)
    verify("Go", lambda target: [binary, target, "127.0.0.1:0", "127.0.0.1:0"], "/checkout", "/payments/authorize")
    verify("Node.js / TypeScript", lambda target: [os.environ.get("NODE", "node"), "examples/ai-fallback/server.ts", target, "0", "0"], "/answer", "/provider/generate")
    verify("Python", lambda target: [os.environ.get("PYTHON", "python3"), "examples/fintech/server.py", target, "0", "0"], "/balance", "/bank/ledger")
