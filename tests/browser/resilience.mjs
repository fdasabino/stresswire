import assert from "node:assert/strict";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

export async function exerciseResilience({
  api, button, click, command, contains, evaluate, screenshotDir, scratch, select, set, until,
}) {
  const app = "/app/resilience";
  const draft = app + "/suites/browser-draft";
  const suite = app + "/suites/account-resilience";
  const fixture = await readFile("examples/resilience/suite.yaml", "utf8");
  const downloadPath = join(scratch, "downloads");

  async function capture(name) {
    if (!screenshotDir) return;
    await mkdir(screenshotDir, { recursive: true });
    const { cssContentSize: { width, height } } = await command("Page.getLayoutMetrics");
    const screenshot = await command("Page.captureScreenshot", {
      format: "png", captureBeyondViewport: true, clip: { x: 0, y: 0, width, height, scale: 1 },
    });
    await writeFile(join(screenshotDir, name + ".png"), Buffer.from(screenshot.data, "base64"));
  }

  async function readSuite(id = "account-resilience") {
    const response = await api("/test-suites/" + id);
    assert.equal(response.status, 200);
    return { suite: JSON.parse(response.body).data.suite, etag: response.headers.etag };
  }

  async function replaceSuite(current) {
    const result = await api("/test-suites/" + current.suite.id, "PUT", {
      "If-Match": current.etag, "Content-Type": "application/json",
    }, JSON.stringify(current.suite));
    assert.equal(result.status, 200, "operator suite replacement");
  }

  async function status(expected) {
    await until("run " + expected, () => evaluate(
      `document.querySelector('[aria-label="Run state"]')?.textContent.trim() === ${JSON.stringify(expected)}`));
  }

  async function currentID() {
    return await evaluate("Number(location.pathname.split('/').at(-1))");
  }

  async function runCase(id, expected) {
    await click(`a[href="${suite}/tests/${id}"]`);
    await button("Run test");
    await status(expected);
    return currentID();
  }

  await click(`nav a[href="${app}"]`);
  await contains("empty suites", "No saved suites");
  await click(`a[href="${app}/history"]`);
  await contains("empty history", "No runs have been recorded");
  await click(`nav a[href="${app}"]`);
  await button("New suite");
  await set("Suite ID", "browser-draft");
  await button("Create suite");
  await contains("empty authored suite", "This suite is empty");
  await click(`a[href="${draft}/new-test"]`);
  await set("Test ID", "case-one");
  await select("Application under test", "account-application");
  await select("Dependency scenario", "banking-outage");
  await set("Application path", "/balance?secret=synthetic-secret");
  await button("Create test");
  await contains("invalid application path", "canonical application path");
  await set("Application path", "/balance");
  await button("Create test");
  await contains("created test plan", "Execution plan");
  await click(`a[href="${draft}/tests/case-one/edit"]`);
  await set("Test timeout", "4s");
  await replaceSuite(await readSuite("browser-draft"));
  await button("Save changes");
  await contains("case revision conflict", "The suite revision changed");
  assert.equal(await evaluate('[...document.querySelectorAll("label")].find(n => n.firstChild.textContent.trim() === "Test timeout").querySelector("input").value'), "4s");
  await button("Review latest revision");
  await button("Reapply draft to revised suite");
  await button("Save changes");
  await contains("case draft preserved", "4s");
  const updated = await readSuite("browser-draft");
  assert.equal(updated.suite.tests[0].timeout, "4s");
  await click(`a[href="${draft}"]`);
  await click(`a[href="${draft}/edit"]`);
  await contains("suite order screen", "Execution order");
  await click(`a[href="${draft}"]`);
  await click('button[aria-label="Delete test case-one"]');
  await button("Delete test");
  await contains("case removed", "This suite is empty");
  await button("Delete suite");
  await click("dialog .danger");
  await contains("suite removed", "No saved suites");
  await click(`nav a[href="${app}"]`);

  await click(`a[href="${app}/transfer"]`);
  await set("Test definition YAML", "version: [wrong");
  await button("Validate YAML");
  await contains("invalid YAML", "Definition validation failed");
  await set("Test definition YAML", fixture);
  await button("Validate YAML");
  await contains("valid YAML", "Definition is valid");
  await button("Import suite");
  await contains("imported fixture", "fallback-and-recovery", 'table[aria-label="Test cases"]');
  const original = await readSuite();
  await command("Browser.setDownloadBehavior", { behavior: "allow", downloadPath });
  await button("Export YAML");
  await until("YAML download", async () =>
    (await readFile(join(downloadPath, "account-resilience.yaml"), "utf8")).includes("fallback-and-recovery"));
  await click(`nav a[href="${app}"]`);
  await click(`a[href="${app}/transfer"]`);
  await set("Test definition YAML", fixture);
  await button("Validate YAML");
  await contains("replacement validated", "Definition is valid");
  await select("Saved suite to replace", "account-resilience");
  await button("Review replacement");
  await button("Replace suite");
  await contains("YAML replacement saved", "fallback-and-recovery", 'table[aria-label="Test cases"]');
  assert.notEqual((await readSuite()).etag, original.etag);
  await click(`a[href="${suite}/edit"]`);
  await click('button[aria-label="Move deliberately-wrong-contract up"]');
  await button("Save case order");
  await until("saved suite order", async () =>
    (await readSuite()).suite.tests[0].id === "deliberately-wrong-contract");
  await click(`a[href="${suite}/edit"]`);
  await click('button[aria-label="Move fallback-and-recovery up"]');
  await button("Save case order");
  await until("restored suite order", async () =>
    (await readSuite()).suite.tests[0].id === "fallback-and-recovery");

  const passed = await runCase("fallback-and-recovery", "Passed");
  await contains("recovery assertion", "Recovery verification");
  await click(`nav a[href="${app}"]`);
  await click(`a[href="${suite}"]`);
  const failed = await runCase("deliberately-wrong-contract", "Failed");
  await contains("failed application assertion", "Observed HTTP 200");
  await contains("independent fault evidence", "HTTP error injected");
  const expectedReport = await api("/test-runs/" + failed + "/report");
  assert.equal(expectedReport.status, 200);
  await button("Download JSON");
  const report = await until("JSON report download", async () =>
    JSON.parse(await readFile(join(downloadPath, "stresswire-run-" + failed + ".json"), "utf8")));
  assert.equal(report.id, failed);
  assert.equal(report.state, "failed");
  assert.equal(report.cleanup, "released");
  assert.equal(report.tests[0].definition.id, "deliberately-wrong-contract");
  assert.deepEqual(report, JSON.parse(expectedReport.body));
  await capture("desktop-failed-run");

  await click(`nav a[href="${app}"]`);
  await click(`a[href="${suite}"]`);
  await button("Run suite");
  await status("Failed");
  await contains("suite case selection", "Recorded test case");

  const current = await readSuite();
  const base = current.suite.tests[0];
  const noContext = structuredClone(base);
  noContext.id = "missing-propagation";
  noContext.target = "unpropagated-application";
  noContext.steps[0].assertions = [{ type: "status_equals", status: 200 }];
  noContext.steps[2].assertions = [{ type: "status_equals", status: 200 }, { type: "fault_injected", service: "bank", fault: "http_error" }];
  noContext.steps.at(-1).assertions = [{ type: "recovered", statuses: [200] }];
  const slow = structuredClone(base);
  slow.id = "cancel-during-recovery";
  slow.timeout = "12s";
  slow.steps.find(step => step.kind === "wait").duration = "8s";
  current.suite.tests.push(noContext, slow);
  await replaceSuite(current);

  await click(`nav a[href="${app}"]`);
  await click(`a[href="${suite}"]`);
  const inconclusive = await runCase(noContext.id, "Inconclusive");
  await contains("missing capability evidence", "No attributed dependency calls");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: false });
  await until("compact layout", () => evaluate("document.documentElement.clientWidth === 390"));
  assert.equal(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), true, "compact run overflow");
  await capture("compact-inconclusive-run");
  await command("Emulation.clearDeviceMetricsOverride");

  await click(`nav a[href="${app}"]`);
  await click(`a[href="${suite}"]`);
  await click(`a[href="${suite}/tests/${slow.id}"]`);
  await button("Run test");
  await status("Running");
  await contains("persisted progress", "steps saved");
  await until("run stream can disconnect", () => evaluate("typeof window.stresswireSmokeDisconnect === 'function'"));
  const connections = await evaluate("window.stresswireSmokeConnections");
  await evaluate("window.stresswireSmokeDisconnect()");
  await contains("stream disconnected", "Live updates disconnected");
  await until("stream reopened", () => evaluate(`window.stresswireSmokeConnections > ${connections}`));
  await contains("stream resumed", "Connected", ".topbar");
  assert.equal(await evaluate("window.stresswireSmokeResumed"), true, "stream did not resume with a saved cursor");
  await capture("desktop-running");
  const competing = await api("/test-suites/account-resilience/run", "POST", { "If-Match": (await readSuite()).etag });
  assert.equal(competing.status, 409);
  await button("Cancel run");
  await button("Request cancellation");
  await status("Cancelled");
  const cancelled = await currentID();

  await click(`a[href="${app}/history"]`);
  await contains("retained history", "Latest 64 persisted runs");
  await contains("run assertions in history", "1 failed");
  await click(`a[aria-label="Open run ${passed}"]`);
  await status("Passed");
  await contains("original case remains available", "fallback-and-recovery");
  await click(`a[href="${app}/history"]`);
  await click(`a[aria-label="Open run ${inconclusive}"]`);
  await status("Inconclusive");
  await click('nav a[href="/app/"]');
  await contains("overview shows a persisted run", "Run #" + cancelled);
  await click(`nav a[href="${app}"]`);
  await click(`a[href="${suite}"]`);
  await click(`a[href="${suite}/tests/fallback-and-recovery"]`);
  await click(`a[href="${suite}/tests/fallback-and-recovery/edit"]`);
  await contains("editor guidance visible", "Propagate the test context");
  await capture("desktop-test-editor");
  await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: false });
  await until("compact editor layout", () => evaluate("document.documentElement.clientWidth === 390"));
  assert.equal(await evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth"), true, "compact editor overflow");
  await capture("compact-test-editor");
  await command("Emulation.clearDeviceMetricsOverride");

  await evaluate('document.querySelector("main").focus()');
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Tab", code: "Tab", windowsVirtualKeyCode: 9 });
  assert.equal(await evaluate('document.activeElement?.matches(":focus-visible")'), true, "visible keyboard focus");
  await button("View local integration example");
  await contains("accessible modal", "Local integration example", 'dialog[open]');
  await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
  await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
  await until("Escape dismisses dialog", () => evaluate('!document.querySelector("dialog[open]")'));
  const config = await api("/config");
  const scenario = JSON.parse(config.body).data.scenarios.find(scenario => scenario.name === "banking-outage");
  assert.equal(scenario.enabled, false, "isolated run changed operator activation");

  console.log("Resilience browser smoke passed: suite and case authoring, stale drafts, YAML validate/import/replace/export, passed, failed, inconclusive and cancelled runs, persisted progress, JSON report, keyboard navigation, compact layout, stream reconnection and operator isolation.");
}
