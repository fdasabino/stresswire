import assert from "node:assert/strict";
import { test } from "node:test";
import { retainedEntries } from "../src/stream.ts";
import { observations, proxyURL, sampleCommand } from "../src/serviceEvidence.ts";

const event = (fields = {}) => ({ kind: "request_completed", request: {
  service: "bank", revision: 1, status: 200, forwarded: true, outcome: "forwarded", ...fields,
} });
const edit = (revision, action, resource) => ({ kind: "configuration_changed", change: { revision, action, resource } });

test("only observed, fault-free forwarded 2xx responses count toward setup", () => {
  const unrelated = event({ service: "other" });
  assert.equal(observations([unrelated], 1).get("bank"), undefined);
  for (const fields of [
    { status: 304 }, { status: 404 }, { status: 503, outcome: "upstream_error", upstream_error: true },
    { forwarded: false, outcome: "injected", fault: "response_replacement" },
    { outcome: "response_interrupted" }, { outcome: "cancelled" }, { outcome: "deadline_exceeded" },
    { fault: "latency" }, { forwarded: false }, { upstream_error: true },
  ]) {
    const last = event(fields);
    const success = event({ status: 204 });
    assert.deepEqual(observations([last], 1).get("bank"), { latest: last });
    assert.deepEqual(observations([success, last, unrelated], 1).get("bank"), { latest: last, success });
  }
});

test("route evidence survives unrelated catalog work and stops at edits, imports and gaps", () => {
  const first = event();
  const recent = event({ revision: 4, status: 503, outcome: "injected", forwarded: false, fault: "http_error" });
  const unrelated = [edit(2, "service_updated", "other"), edit(3, "scenario_activated", "outage")];
  assert.equal(observations([first, ...unrelated], 3).get("bank").success, first);
  for (const changes of [
    [edit(4, "service_updated", "bank")], [edit(4, "imported")], [],
    [edit(4, "service_created", "bank")], [edit(4, "unknown")],
  ]) {
    assert.deepEqual(observations([first, ...unrelated, ...changes], 4).get("bank"), { previous: first });
    assert.deepEqual(observations([...unrelated, ...changes, recent, first], 4).get("bank"),
      { latest: recent, previous: first });
  }
  assert.equal(observations([recent], 3).get("bank").previous, recent);
  assert.equal(observations([], 4).size, 0);
});

test("proxy bases use configured IPv4 and IPv6 listeners and local equivalents for wildcards", () => {
  assert.equal(proxyURL("127.0.0.1:9812", "/api/v2"), "http://127.0.0.1:9812/api/v2");
  assert.equal(proxyURL("[::1]:8080", "/"), "http://[::1]:8080/");
  assert.equal(proxyURL("0.0.0.0:9000", "/bank"), "http://127.0.0.1:9000/bank");
  assert.equal(proxyURL("[::]:9001", "/bank"), "http://[::1]:9001/bank");
  assert.equal(proxyURL("192.0.2.4:8000", "/bank"), "http://192.0.2.4:8000/bank");
  for (const path of ["", "bank", "//x", "/x//y", "/x/", "/x/..", "/a/./b", "/a?b", "/a#b", "/a'b"]) {
    assert.equal(proxyURL("127.0.0.1:8080", path), undefined);
  }
});

test("manual GET example requires loopback on both sides and contains only the proxy URL", () => {
  const proxy = "http://127.0.0.1:8000/bank";
  const upstream = "https://[::1]:8190/private";
  const remote = "https://example.test";
  assert.equal(sampleCommand(proxy, remote), undefined);
  assert.equal(sampleCommand(remote, upstream), undefined);
  assert.equal(sampleCommand(proxy, "http://127.0.0.1.example.test/"), undefined);
  assert.equal(sampleCommand(proxy, "http://127.0.0.1@other.example.test/"), undefined);
  assert(sampleCommand(proxy, upstream).endsWith("'" + proxy + "'"));
  assert(!sampleCommand(proxy, upstream).includes("private"));
});

test("evicted forwards stop counting even when newer events are only run notifications", () => {
  const events = [{ ...event(), sequence: 1 }, { ...event({ status: 404 }), sequence: 5 }];
  const retained = retainedEntries(events, 5);
  assert.deepEqual(observations(retained, 1).get("bank"), { latest: events[1] });
  assert.equal(observations(retainedEntries(events, 6), 1).size, 0);
});
