"""Offline B2 checks. This tool cannot qualify a partial run or grant release approval."""
import argparse
from collections import Counter
import json
from pathlib import Path
from statistics import median

from traffic import CASES

WINDOW = 60
SCORED = 24 * WINDOW


def read(path):
    return json.loads(path.read_bytes())


def percentiles(histogram):
    total = sum(histogram.values())
    assert total > 0 and min(histogram) >= 0 and min(histogram.values()) > 0
    count, result = 0, {}
    for value, amount in sorted(histogram.items()):
        count += amount
        for cut in (50, 95, 99):
            if count * 100 >= cut * total:
                result.setdefault("p" + str(cut), value)
    return result


def compare(series, additive=False):
    first, last = series[0], series[-1]
    exceeded = last > first + 5 if additive else last * 5 > first * 6
    trend = all(x < y for x, y in zip(series[-6:], series[-5:])) if len(series) >= 6 else False
    return dict(first=first, last=last, exceeded=exceeded, review_growth=trend)


def summarize(folder, duration, rate, meta):
    ledger = read(folder / f"{duration}-ledger.json")
    minutes = (duration + 59) // 60
    total = duration * rate
    expect = dict(total_requests=total + 3 * minutes, forwarded_requests=total * 4 // 5 + 2 * minutes,
                  injected_faults=total // 4 + minutes, upstream_errors=total // 4, cancelled_requests=0)
    assert ledger["metrics"] == expect and ledger["duplicate_or_invalid"] == 0
    assert ledger["provider"] == {"/balance": total // 2, "/delay": total // 20, "/failure": total // 4,
                                  "private": 2 * minutes}
    assert duration <= ledger["elapsed"] <= duration + 10
    pairs = ledger["runs_and_revisions"]
    assert len(pairs) == minutes
    for a, b in zip(pairs, pairs[1:]):
        assert b == [a[0] + 1, a[1] + 1]
    quota, period = meta["limits"]["cpu.max"].split()
    cpus = len(meta["cpus"])
    if quota != "max":
        cpus = min(cpus, int(quota) / int(period))
    previous = read(folder / f"{duration}-start.json")
    keys = ["rss", "descriptors", "cpu_per_1000", "db", "wal", "other"]
    if meta.get("companion"):
        keys.extend(["heap", "goroutines", "read_ns"])
    hours = []
    hot = max_hot = late = 0
    peaks = Counter()
    for start in range(0, minutes, WINDOW):
        rows = []
        hist = {name: Counter() for name in (*CASES, "lag")}
        for i in range(start, min(start + WINDOW, minutes)):
            row = read(folder / f"{duration}-resource-{i:04}.json")
            elapsed = row["time"] - previous["time"]
            expected = min(duration, (i + 1) * 60)
            assert abs(row["time"] - ledger["epoch"] - expected) < 1 and elapsed > 0
            assert row["listeners"] == 2 and row["db"] <= 48 * 1024**2
            volume = min(60, duration - 60 * i) * rate
            cpu = row["cpu"] - previous["cpu"]
            assert cpu >= 0
            row["cpu_per_1000"] = cpu * 1000 / (volume + 3)
            row["cpu_share"] = cpu / (cpus * elapsed)
            hot = hot + 1 if row["cpu_share"] > .8 else 0
            max_hot = max(hot, max_hot)
            previous = row
            rows.append(row)
            for key in keys + ["cpu_share"]:
                peaks[key] = max(peaks[key], row[key])
            latency = read(folder / f"{duration}-latency-{i:04}.json")
            assert latency.keys() == hist.keys()
            for key, counts in latency.items():
                counts = {int(k): v for k, v in counts.items()}
                ratio = {"ordinary": 50, "failure": 25, "lag": 100}.get(key, 5)
                assert sum(counts.values()) == volume * ratio // 100
                if key == "lag":
                    late += sum(v for k, v in counts.items() if k >= 1_000_000 // rate)
                hist[key].update(counts)
        hours.append(dict(medians={k: median(r[k] for r in rows) for k in keys},
                          latency_us={k: percentiles(v) for k, v in hist.items()}))
    result = dict(ledger=ledger, intervals=minutes, peaks=peaks, windows=hours,
                  starts_late_by_at_least_one_period=late, longest_cpu_excess=max_hot)
    if duration == 86400:
        assert len(hours) == 24 and minutes == SCORED
        checks = {}
        for key in keys:
            if key in {"db", "wal", "other", "read_ns"}:
                continue
            checks[key] = compare([h["medians"][key] for h in hours], key in {"goroutines", "descriptors"})
        for key in CASES:
            checks[key + "_p95"] = compare([h["latency_us"][key]["p95"] for h in hours])
        result["lag_p95_us"] = [h["latency_us"]["lag"]["p95"] for h in hours]
        result["checks"] = checks
        result["blocked"] = max_hot >= 5 or any(c["exceeded"] or c["review_growth"] for c in checks.values())
    return result


def assess(folder):
    assert read(folder / "complete.json")["integrity"] == "ok"
    meta = read(folder / "manifest.json")
    streams = read(folder / "streams.json")
    assert len(streams) == 4
    for reader in streams:
        assert reader["events"] > 0 and reader["last"] == reader["first"] + reader["events"] + reader["missing"]
    phases = meta["phases"]
    if meta["mode"] == "soak":
        assert phases == [[900, 100], [86400, 100]]
        assert meta["machine"] == "x86_64" and meta["version"]["platform"] == "linux/amd64"
    elif meta["mode"] == "pilot":
        assert phases == [[1500, 100], [300, 200]]
    elif meta["mode"] == "headroom":
        assert phases == [[300, 200]]
    else:
        assert meta["mode"] == "smoke" and phases == [[10, 100]]
    return {duration: summarize(folder, duration, rate, meta) for duration, rate in phases}


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("Python checks required")
    parser = argparse.ArgumentParser()
    parser.add_argument("folder", type=Path)
    reports = assess(parser.parse_args().folder)
    print(json.dumps(reports, indent=2))
    if any(v.get("blocked") for v in reports.values()):
        raise SystemExit("threshold exceeded or growth needs review")
