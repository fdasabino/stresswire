"""Synthetic account service with request-scoped Stresswire context forwarding."""

from http.client import HTTPConnection, HTTPException
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import sys
import threading
from urllib.parse import urlsplit

CONTEXT_HEADER = "X-Stresswire-Test-Context"
route = urlsplit(sys.argv[1])
if (route.scheme != "http" or route.hostname != "127.0.0.1" or not route.port
        or route.username or route.password or route.query or route.fragment):
    raise SystemExit("Expected a fixed numeric loopback proxy URL")


class FixtureHandler(BaseHTTPRequestHandler):
    def log_message(self, _format, *args):
        # Keep synthetic traffic, headers and paths out of fixture diagnostics.
        pass

    def send_json(self, status, value):
        body = json.dumps(value).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class Bank(FixtureHandler):
    def do_GET(self):
        if self.path != "/ledger" or self.headers.get(CONTEXT_HEADER):
            self.send_json(400, {})
            return
        self.send_json(200, {"available": 42})


class Account(FixtureHandler):
    def do_GET(self):
        if self.path != "/balance":
            self.send_json(404, {})
            return
        values = self.headers.get_all(CONTEXT_HEADER, [])
        # This connection and these headers belong to a single incoming request.
        outbound = {CONTEXT_HEADER: values[0]} if len(values) == 1 else {}
        client = HTTPConnection(route.hostname, route.port, timeout=0.2)
        try:
            client.request("GET", route.path, headers=outbound)
            response = client.getresponse()
            data = json.loads(response.read(1024))
            if response.status != 200 or type(data.get("available")) is not int:
                raise ValueError("unavailable")
            outcome = {"mode": "live", "balance": data["available"]}
        except (ValueError, AttributeError, OSError, HTTPException):
            outcome = {"mode": "fallback", "balance": 40}
        finally:
            client.close()
        self.send_json(200, outcome)


with ThreadingHTTPServer(("127.0.0.1", int(sys.argv[2])), Account) as application:
    with ThreadingHTTPServer(("127.0.0.1", int(sys.argv[3])), Bank) as bank:
        worker = threading.Thread(target=bank.serve_forever)
        worker.start()
        print(f"application=127.0.0.1:{application.server_port} "
              f"dependency=127.0.0.1:{bank.server_port}", flush=True)
        try:
            application.serve_forever()
        finally:
            bank.shutdown()
            worker.join()
