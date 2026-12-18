"""Run inside a fresh Linux network namespace. A phase never resumes partial evidence."""
import argparse
import contextlib
import hashlib
import json
import multiprocessing
import os
from pathlib import Path
import platform
import resource
import signal
import subprocess
import tempfile
import time

from fixture import BINARY, Reader, fixture
from traffic import generate

OUT = Path("/out")
SEED = 42
PHASES = {"smoke": [(10, 100)], "headroom": [(300, 200)], "pilot": [(1500, 100), (300, 200)],
          "soak": [(900, 100), (86400, 100)]}


def save(name, value):
    # Fewer than 3,000 files across both soak phases. A 512 KiB ceiling on
    # each interval keeps the combined evidence under 2 GiB without eviction.
    raw = json.dumps(value, separators=(",", ":")) + "\n"
    assert len(raw) <= 512 * 1024
    with (OUT / name).open("x") as f:
        f.write(raw)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def manifest(mode, companion):
    files = [BINARY, Path("/tools/example"), Path("tests/cli/upgrade.py"),
             *Path("tests/qualification").glob("*.py"),
             *Path("examples/resilience/recipes").glob("*.yaml"), Path("examples/resilience/targets.yaml")]
    if companion:
        files.append(Path("/tools/companion"))
    version = json.loads(subprocess.check_output([BINARY, "version", "--json"]))
    if mode == "soak":
        assert platform.machine() == "x86_64" and version["platform"] == "linux/amd64"
        assert not version["modified"]
    return dict(mode=mode, companion=companion, phases=PHASES[mode], seed=SEED, clients=16, version=version,
                files={str(f): digest(f) for f in files}, kernel=platform.release(),
                machine=platform.machine(), python=platform.python_version(),
                clock=str(time.get_clock_info("monotonic")), started=time.time(),
                fd_limit=resource.getrlimit(resource.RLIMIT_NOFILE),
                cpus=sorted(os.sched_getaffinity(0)), request_logs=False,
                filesystem=subprocess.check_output(["stat", "-f", "-c", "%T", "/tmp"], text=True).strip(),
                limits={k: Path("/sys/fs/cgroup", k).read_text().strip()
                        for k in ("cpu.max", "memory.max", "pids.max")})


def runtime_sample(proc, root):
    log, = (p for p in root.glob("*/startup") if b"management listening" in p.read_bytes())
    with log.open("rb") as stream:
        stream.seek(0, os.SEEK_END)
        os.kill(int(proc.name), signal.SIGUSR1)
        deadline = time.monotonic() + .5
        while time.monotonic() < deadline:
            line = stream.readline()
            if line.startswith(b"sample "):
                _, live, goroutines, cost = line.split()
                return dict(heap=int(live), goroutines=int(goroutines), read_ns=int(cost))
            time.sleep(.005)
    raise TimeoutError("companion did not sample")


def sample(proc, root):
    runtime = runtime_sample(proc, root) if (proc / "comm").read_text().strip() == "companion" else {}
    fds = set()
    for fd in (proc / "fd").iterdir():
        with contextlib.suppress(FileNotFoundError):
            fds.add(os.readlink(fd))
    stats = (proc / "stat").read_text().split()
    files = {f.name: f.stat().st_size for f in root.rglob("*") if f.is_file()}
    listeners = sum(1 for line in (proc / "net/tcp").read_text().splitlines()[1:]
                    if line.split()[3] == "0A" and "socket:[" + line.split()[9] + "]" in fds)
    assert listeners == 2, listeners
    return dict(**runtime, time=time.monotonic(), rss=int(stats[23]) * os.sysconf("SC_PAGE_SIZE"),
                cpu=(int(stats[13]) + int(stats[14])) / os.sysconf("SC_CLK_TCK"),
                descriptors=len(list((proc / "fd").iterdir())), listeners=listeners,
                db=files.pop("catalog.db"), wal=files.pop("catalog.db-wal", 0), other=sum(files.values()))


def reconcile(n, cases, before, after, provider, expected_digest):
    assert provider.invalid == 0, "unexpected or duplicate dispatch"
    assert hashlib.sha256(provider.ids).hexdigest() == expected_digest
    assert provider.hits == {"/balance": n // 2, "/failure": n // 4, "/delay": n // 20, "private": 2 * cases}
    delta = {key: value - before[key] for key, value in after.items()}
    assert delta == dict(total_requests=n + 3 * cases, forwarded_requests=n * 4 // 5 + 2 * cases,
                         injected_faults=n // 4 + cases, upstream_errors=n // 4, cancelled_requests=0), delta
    return dict(metrics=delta, provider=provider.hits, slot_digest=expected_digest, duplicate_or_invalid=0)


def phase(managed, provider, root, readers, seconds, rate):
    label = str(seconds)
    proc, = (p.parent for p in Path("/proc").glob("[0-9]*/comm")
             if p.read_text().strip() in {"stresswire", "companion"})
    provider.reset(seconds * rate)
    before = managed.api("/metrics")
    revision = managed.api("/status")["revision"]
    ctx = multiprocessing.get_context("spawn")
    recv, send = ctx.Pipe(False)
    child = ctx.Process(target=generate, args=(send, seconds, rate, SEED))
    child.start()
    send.close()
    try:
        assert recv.poll(10)
        message, epoch = recv.recv()
        assert message == "start"
        epoch /= 1e9
        initial = sample(proc, root)
        save(label + "-start.json", initial)
        cases, samples, batches = [], [], set()
        end = epoch + seconds
        finished = None
        while finished is None or len(samples) < (seconds + 59) // 60:
            now = time.monotonic()
            assert now < end + 10, "drain timeout"
            for reader in readers:
                reader.check()
            assert not provider.invalid, "unrecognized dispatch"
            if now >= epoch + 60 * len(cases) + 1 and len(cases) * 60 < seconds:
                run = managed.case()
                revision = managed.edit(revision)
                cases.append((run, revision))
            if len(samples) * 60 < seconds and now >= min(end, epoch + 60 * (len(samples) + 1)):
                reading = sample(proc, root)
                assert reading["time"] - min(end, epoch + 60 * (len(samples) + 1)) < 1
                save(f"{label}-resource-{len(samples):04}.json", reading)
                samples.append(reading)
            if finished:
                time.sleep(.005)
                continue
            if not recv.poll(.025):
                continue
            try:
                kind, count, data = recv.recv()
            except EOFError as exc:
                raise RuntimeError("generator stopped without a complete dispatch ledger") from exc
            if kind == "end":
                assert count == seconds * rate
                finished = data
                continue
            assert kind == "minute" and count not in batches
            batches.add(count)
            n = min(60, seconds - count * 60) * rate
            for key, histogram in data.items():
                share = {"lag": 100, "ordinary": 50, "failure": 25}.get(key, 5)
                assert sum(histogram.values()) == n * share // 100
            save(f"{label}-latency-{count:04}.json", data)
            lag = data["lag"]
            print(label, "interval", count + 1, "requests", n, "max_lag_us", max(lag), flush=True)
        child.join(3)
        assert child.exitcode == 0 and len(cases) == len(samples) == len(batches)
        assert managed.api("/status")["revision"] == revision
        result = reconcile(seconds * rate, len(cases), before, managed.api("/metrics"), provider, finished)
        result["runs_and_revisions"] = cases
        result["epoch"] = epoch
        result["elapsed"] = time.monotonic() - epoch
        assert result["elapsed"] <= seconds + 10
        save(label + "-ledger.json", result)
        print("reconciled", result["metrics"], flush=True)
        return end
    finally:
        if child.is_alive():
            child.kill()
            child.join()
        recv.close()


def run(mode, companion=False):
    if not __debug__:
        raise RuntimeError("Python optimization disables checks")
    os.umask(0o077)
    assert not any(OUT.glob("*.json")), "use a fresh evidence directory"
    metadata = manifest(mode, companion)
    save("manifest.json", metadata)
    with tempfile.TemporaryDirectory() as work:
        root = Path(work)
        with fixture(root, companion) as (service, provider), contextlib.ExitStack() as cleanup:
            service.case("wrong-status", 1)
            service.case("missing-context", 3)
            readers = [Reader(service, i == 3) for i in range(4)]
            for reader in readers:
                reader.start()
                cleanup.callback(reader.close)
                assert reader.ready.wait(3)
            for seconds, rate in PHASES[mode]:
                end = phase(service, provider, root, readers, seconds, rate)
            tail = service.api("/events?limit=1")["latest"]
            deadline = end + 10
            # Keep the consumer slow throughout load. Drain the buffered frames
            # at normal speed once producers finish, within the original budget.
            print("backlog at drain", [tail - r.position for r in readers], flush=True)
            for reader in readers:
                reader.draining.set()
            for reader in readers:
                while reader.position != tail and time.monotonic() < deadline:
                    reader.check()
                    time.sleep(.01)
                assert tail == reader.position == reader.first + reader.events + reader.missing, (
                    reader.slow, tail, reader.position, reader.events, reader.missing)
            assert time.monotonic() <= deadline
            print("drained seconds", time.monotonic() - end, flush=True)
            save("streams.json", [dict(events=r.events, missing=r.missing, reconnects=r.reconnects,
                                       downtime=r.downtime, first=r.first, last=r.position) for r in readers])
    assert not root.exists()
    assert manifest(mode, companion)["files"] == metadata["files"]
    assert sum(p.stat().st_size for p in OUT.iterdir()) < 2 * 1024**3
    save("complete.json", dict(ended=time.time(), integrity="ok", listeners_released=True))
    print("completed", mode, metadata["machine"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=PHASES)
    parser.add_argument("--companion", action="store_true")
    run(**vars(parser.parse_args()))
