import assert from "node:assert/strict";
import { test } from "node:test";
import { summaryDuration } from "../src/duration.ts";

test("rounds run and request summaries across measurement units", () => {
  for (const [exact, summary] of [
    [undefined, "—"], ["0s", "0 s"], ["1ns", "1 ns"], ["999ns", "999 ns"],
    ["12.345µs", "12.3 µs"], ["999.999µs", "1 ms"], ["784.23987ms", "784 ms"],
    ["999.999ms", "1 s"], ["2.34567s", "2.35 s"], ["59.999s", "1 min"],
    ["1m2.345s", "1 min 2.3 s"], ["1h0m59.999s", "1 h 1 min"],
    ["—", "—"],
  ]) {
    assert.equal(summaryDuration(exact), summary, exact);
  }
});
