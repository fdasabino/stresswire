"""Small deterministic controls for the qualification tooling. No load or listeners."""
import hashlib
from pathlib import Path
import sys
import unittest
from types import SimpleNamespace

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from assess import compare, percentiles
from fixture import Reader
from run import reconcile
from traffic import Provider


class EvidenceChecks(unittest.TestCase):
    def test_growth_boundaries(self):
        for additive, limit in ((False, 120), (True, 105)):
            self.assertFalse(compare([100, limit], additive)["exceeded"])
            self.assertTrue(compare([100, limit + 1], additive)["exceeded"])
        self.assertTrue(compare([99, 90, 91, 92, 93, 94, 95])["review_growth"])
        self.assertFalse(compare([90, 91, 92, 93, 93, 94])["review_growth"])

    def test_nearest_rank_for_merged_histograms(self):
        self.assertEqual(percentiles({1000: 1, 15: 50, 900: 4, 20: 45}),
                         {"p50": 15, "p95": 20, "p99": 900})

    def test_gap_requires_exact_inclusive_range(self):
        reader = Reader(SimpleNamespace(safe=lambda _: None), False)
        reader.frame("test:19", "ready", b"{}")
        gap = b'{"first_missing":20,"last_missing":39,"earliest":40}'
        reader.frame("test:39", "gap", gap)
        reader.frame("test:40", "request_completed", b"{}")
        self.assertEqual((reader.events, reader.missing), (1, 20))
        for cursor, kind in (("test:39", "gap"), ("test:40", "request_completed"),
                             ("test:42", "request_completed"), ("other:41", "ready")):
            with self.assertRaises(AssertionError):
                reader.frame(cursor, kind, gap)

    def test_independent_dispatch_and_metric_checks(self):
        # 100 live calls include 5 delays. Add the three scoped calls separately.
        ids = bytes([1] * 50 + [2] * 25 + [3] * 5 + [0] * 20)
        fixture = SimpleNamespace(ids=ids, hits={"/balance": 50, "/failure": 25, "/delay": 5, "private": 2},
                                  invalid=0)
        after = dict(total_requests=103, forwarded_requests=82, injected_faults=26, upstream_errors=25,
                     cancelled_requests=0)
        before = dict.fromkeys(after, 0)
        expected = hashlib.sha256(ids).hexdigest()
        reconcile(100, 1, before, after, fixture, expected)
        for key in after:
            with self.assertRaises(AssertionError):
                reconcile(100, 1, before, {**after, key: after[key] + 1}, fixture, expected)
        with self.assertRaises(AssertionError):
            reconcile(100, 1, before, after, fixture, hashlib.sha256(ids[::-1]).hexdigest())
        fixture.invalid = 1
        with self.assertRaises(AssertionError):
            reconcile(100, 1, before, after, fixture, expected)

    def test_duplicate_slot_stays_visible(self):
        import threading
        fixture = SimpleNamespace(lock=threading.Lock())
        Provider.reset(fixture, 2)
        for _ in range(2):
            Provider.record(fixture, "/balance", "1", None)
        self.assertEqual(fixture.invalid, 1)
        self.assertEqual(fixture.hits, {"/balance": 1})
