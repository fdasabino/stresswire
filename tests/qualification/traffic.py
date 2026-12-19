"""Synthetic load and independent upstream ledger. Only used in a private network namespace."""
import hashlib
import http.client
import queue
import random
import threading
import time
from collections import Counter
from contextlib import closing
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "127.0.0.1"
MARKER = "b2-private-fixture-298"
BANK = b'{"balance":42}'
# Relative path after proxy routing, status, response and expected dispatch.
CASES = {
    "ordinary": ("/bank/balance", 200, BANK, True),
    "failure": ("/load/failure", 503, b"provider", True),
    "delay": ("/load/delay", 200, b"delayed", True),
    "error": ("/load/error", 503, b"Service Unavailable\n", False),
    "limit": ("/load/limit", 429, b"Too Many Requests\n", False),
    "replace": ("/load/replace", 201, b"replacement", False),
    "malformed": ("/load/malformed", 200, b'{"incomplete":', False),
}
MIX = ["ordinary"] * 50 + ["failure"] * 25 + list(CASES)[2:] * 5


class Provider(ThreadingHTTPServer):
    request_queue_size = 256

    def __init__(self):
        super().__init__((HOST, 8092), Handler)
        self.lock = threading.Lock()
        self.reset(0)

    def reset(self, count):
        with self.lock:
            self.ids = bytearray(count)
            self.hits = Counter()
            self.invalid = 0

    def record(self, path, slot, secret):
        with self.lock:
            if secret or path not in ("/balance", "/failure", "/delay"):
                self.invalid += 1
            elif slot is None and path == "/balance":
                self.hits["private"] += 1
            elif slot and slot.isdecimal() and int(slot) < len(self.ids) and not self.ids[int(slot)]:
                self.ids[int(slot)] = {"/balance": 1, "/failure": 2, "/delay": 3}[path]
                self.hits[path] += 1
            else:
                self.invalid += 1


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        pass

    def do_GET(self):
        path = self.path.partition("?")[0]
        self.server.record(path, self.headers.get("X-Slot"), self.headers.get("X-Stresswire-Test-Context"))
        status, body = {"/balance": (200, BANK), "/delay": (200, b"delayed"),
                        "/failure": (503, b"provider")}.get(path, (500, b"invalid"))
        self.send_response(status)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def request(client, kind, slot):
    path, status, expected, _ = CASES[kind]
    client.request("GET", path + "?marker=" + MARKER, headers={"X-Slot": str(slot), "X-Synthetic": MARKER})
    response = client.getresponse()
    body = response.read(1024)
    if response.status != status or body != expected:
        raise ValueError((slot, kind, response.status, "unexpected response"))
    if kind == "limit" and response.getheader("Retry-After") != "7":
        raise ValueError("missing rate limit delay")
    if kind == "malformed" and response.getheader("Content-Type") != "application/json":
        raise ValueError("malformed response type")


def worker(tasks, done):
    with closing(http.client.HTTPConnection(HOST, 8080, timeout=3)) as client:
        for item in iter(tasks.get, None):
            slot, kind, planned = item
            start = time.monotonic_ns()
            error = None
            try:
                request(client, kind, slot)
                if kind == "delay" and time.monotonic_ns() - start < 20_000_000:
                    raise ValueError("latency fault missing")
            except (OSError, http.client.HTTPException, ValueError) as exc:
                error = (slot, kind, type(exc).__name__)
            done.put((slot, kind, start - planned, time.monotonic_ns() - planned, error))


def generate(channel, seconds, rate, seed):
    """Maintain an absolute schedule. At most one work item per client can wait."""
    tasks, done = queue.Queue(16), queue.SimpleQueue()
    clients = [threading.Thread(target=worker, args=(tasks, done), daemon=True) for _ in range(16)]
    for thread in clients:
        thread.start()
    rng = random.Random(seed)
    ledger = bytearray(seconds * rate)
    batches = {}
    interval = 1_000_000_000 // rate
    epoch = time.monotonic_ns() + 200_000_000
    channel.send(("start", epoch))
    completed = 0

    def consume(row):
        nonlocal completed
        slot, kind, lag, latency, error = row
        if error:
            raise RuntimeError(error)
        minute = slot // (60 * rate)
        batch = batches.setdefault(minute, {name: [] for name in (*CASES, "lag")})
        if slot * interval + lag >= min(seconds, (minute + 1) * 60) * 1_000_000_000:
            raise RuntimeError(("missed slot", slot, lag))
        batch["lag"].append(lag // 1000)
        batch[kind].append(latency // 1000)
        completed += 1
        if len(batch["lag"]) == min(60, seconds - minute * 60) * rate:
            channel.send(("minute", minute, {k: dict(Counter(v)) for k, v in batch.items()}))
            del batches[minute]

    for second in range(seconds):
        order = MIX * (rate // 100)
        rng.shuffle(order)
        for offset, kind in enumerate(order):
            slot = second * rate + offset
            if CASES[kind][3]:
                ledger[slot] = {"ordinary": 1, "failure": 2, "delay": 3}[kind]
            planned = epoch + slot * interval
            while not done.empty():
                consume(done.get())
            remaining = planned - time.monotonic_ns()
            if remaining > 0:
                time.sleep(remaining / 1e9)
            try:
                tasks.put_nowait((slot, kind, planned))
            except queue.Full as exc:
                lag_ms = (time.monotonic_ns() - planned) / 1e6
                raise RuntimeError(f"generator backlog at slot {slot}, lag {lag_ms:.1f} ms") from exc
    deadline = epoch + (seconds + 10) * 1_000_000_000
    while completed < len(ledger):
        consume(done.get(timeout=max(0, (deadline - time.monotonic_ns()) / 1e9)))
    for _ in clients:
        tasks.put(None)
    for thread in clients:
        thread.join(timeout=3)
        assert not thread.is_alive()
    channel.send(("end", completed, hashlib.sha256(ledger).hexdigest()))
