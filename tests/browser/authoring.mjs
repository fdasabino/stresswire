// Build the embedded console and install tests/browser/compat first. Use
// --baseline for pre-U2 authoring or --before-results for U2 reports,
// with STRESSWIRE_BINARY set to the comparison build.
import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import http from "node:http";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { promisify } from "node:util";

const { chromium } = createRequire(new URL("./compat/package.json", import.meta.url))("playwright");
const run = promisify(execFile);
const binary = process.env.STRESSWIRE_BINARY || "./bin/stresswire";
const capture = process.env.STRESSWIRE_CAPTURE_DIR;
const beforeResults = process.argv.includes("--before-results");
const before = process.argv.includes("--baseline");
const root = await mkdtemp(join(tmpdir(), "stresswire-authoring-"));
const example = join(root, "fixture");

async function address() {
  const temp = http.createServer();
  temp.listen(0, "127.0.0.1");
  await once(temp, "listening");
  const port = temp.address().port;
  await new Promise(resolve => temp.close(resolve));
  return "127.0.0.1:" + port;
}

async function journey(browser, width, height, layout) {
  const folder = await mkdtemp(join(root, layout));
  const [management, proxy, app, bank] = await Promise.all(Array.from({ length: 4 }, address));
  const base = "http://" + management;
  const config = join(folder, "stresswire.yaml");
  const targets = join(folder, "targets.yaml");
  const file = join(folder, "management.token");
  await writeFile(config, (await readFile("examples/resilience/recipes/stresswire.yaml", "utf8"))
    .replace("127.0.0.1:8080", proxy).replace("127.0.0.1:8092", bank));
  await writeFile(targets, (await readFile("examples/resilience/targets.yaml", "utf8")).replace("127.0.0.1:8091", app));
  const proc = spawn(binary, ["start", "--management-listen", management, "--db", join(folder, "catalog.db"),
    "--config", config, "--targets", targets], { stdio: "ignore" });
  const ctx = await browser.newContext({ viewport: { width, height } });
  const page = await ctx.newPage();
  const errors = [];
  const writes = [];
  const runReads = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("request", r => {
    const url = new URL(r.url());
    if (r.method() !== "GET") writes.push(url.pathname);
    else if (url.pathname.startsWith("/api/v1/test-runs")) runReads.push(url.pathname + url.search);
  });
  page.setDefaultTimeout(6000);
  const text = s => page.getByText(s, { exact: false }).first().waitFor();
  const btn = name => page.getByRole("button", { name, exact: true }).first();
  const nav = path => page.locator('nav a[href="/app' + path + '"]').click();
  const link = path => page.locator('a[href="/app' + path + '"]:visible').first().click();
  const field = name => page.locator("label").filter({ hasText: new RegExp("^" + name) }).locator("input,select").first();
  const suite = "/resilience/suites/guided";
  let token, fixture;
  async function api(path, method = "GET", body, tag, yaml = false) {
    return new Promise((resolve, reject) => {
      const req = http.request(base + "/api/v1" + path, { method, signal: AbortSignal.timeout(6000),
        headers: { Authorization: "Bearer " + token, "Content-Type": yaml ? "application/yaml" : "application/json",
          ...(tag && { "If-Match": tag }) },
      }, res => {
        let raw = "";
        res.setEncoding("utf8");
        res.on("data", chunk => { raw += chunk; });
        res.on("end", () => {
          if (res.statusCode >= 300) return reject(new Error(path + " HTTP " + res.statusCode));
          try {
            const parsed = JSON.parse(raw);
            resolve({ data: path.endsWith("/report") ? parsed : parsed.data, tag: res.headers.etag });
          } catch (error) { reject(error); }
        });
      });
      req.on("error", reject);
      req.end(yaml ? body : JSON.stringify(body));
    });
  }
  async function shot(name) {
    await page.evaluate(async () => { await document.fonts.ready; window.scrollTo(0, 0); });
    assert(!await page.content().then(html => html.includes(token)));
    if (!before) assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width, name);
    if (capture) {
      const dir = join(capture, layout);
      await mkdir(dir, { recursive: true });
      const dialog = page.locator("dialog[open]");
      const modal = Boolean(await dialog.count());
      const options = { animations: "disabled", caret: "hide" };
      if (modal) {
        assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth));
      } else if (await page.locator(".author-footer").count()) {
        // Preserve the actual sticky controls at the test viewport, then
        // extend only the height for a clean, unobscured whole-page view.
        await page.screenshot({ ...options, path: join(dir, name + "-viewport.png") });
        const fullHeight = await page.evaluate(() => document.documentElement.scrollHeight);
        await page.setViewportSize({ width, height: fullHeight });
      }
      await page.screenshot({ ...options, path: join(dir, name + ".png"), fullPage: !modal });
      await page.setViewportSize({ width, height });
    }
    console.log(layout, name);
  }

  async function checkCompactActions(name, control, footer) {
    if (layout !== "compact" || beforeResults) return;
    for (const compactWidth of [390, 320]) {
      await page.setViewportSize({ width: compactWidth, height });
      await control.evaluate(el => {
        el.scrollIntoView({ block: "end" });
        if (el.matches("button, input, select")) el.focus({ preventScroll: true });
      });
      const box = await footer.boundingBox();
      const target = await control.boundingBox();
      assert(box && target && box.y + box.height <= height + 1, name + " action bar outside viewport");
      assert(target.y >= 0 && target.y + target.height <= box.y + 1, name + " covered by action bar at " + compactWidth + "px");
      assert(await control.evaluate(el => {
        const { x, y, width, height } = el.getBoundingClientRect();
        return el.contains(document.elementFromPoint(x + width / 2, y + height / 2));
      }), name + " not reachable at " + compactWidth + "px");
      if (capture && compactWidth === 390) {
        await mkdir(join(capture, layout), { recursive: true });
        await page.screenshot({ path: join(capture, layout, name + "-actions.png"), animations: "disabled", caret: "hide" });
      }
    }
    await page.setViewportSize({ width, height });
    console.log("compact", name, "action bar verified at 320px and 390px");
  }
  try {
    for (let i = 0; i < 80; i++) {
      if (await new Promise(resolve => {
        http.get(base + "/api/v1/health", { signal: AbortSignal.timeout(1000) }, res => {
          res.resume();
          resolve(res.statusCode === 401);
        }).on("error", () => resolve(false));
      })) break;
      await sleep(60);
    }
    token = (await readFile(file, "utf8")).trim();
    const { stdout } = await run(binary, ["ui", "--no-open", "--management", management, "--token-file", file]);
    await page.goto(base + "/app/");
    await field("Bootstrap code").fill(stdout.trim().split(" ").at(-1));
    await page.keyboard.press("Enter");
    await text("Connected");
    await nav("/scenarios");
    await link("/scenarios/create/new");
    await field("Scenario ID").fill("outage");
    await field("Method").fill("GET");
    await field("Service-relative path").fill("/balance");
    if (!before) {
      await field("Probability").fill("38");
      for (const [name, type] of [["Slow dependency", "latency"], ["Rate limit", "rate_limit"],
        ["Malformed JSON", "malformed_json"], ["Service outage", "http_error"]]) {
        await page.locator(".presets button").filter({ hasText: name }).click();
        assert.equal(await field("Fault type").inputValue(), type);
        assert.equal(await field("Probability").inputValue(), "38");
        assert.equal(await field("Method").inputValue(), "GET");
        assert.equal(await field("Service-relative path").inputValue(), "/balance");
        if (type === "latency") assert.equal(await field("Delay").inputValue(), "2s");
        if (type === "rate_limit") assert.equal(await field("Retry-After").inputValue(), "7");
      }
      await field("Probability").fill("100");
      await checkCompactActions("scenario-editor", field("Probability"), page.locator(".scenario-footer"));
    }
    await shot("01-scenario");
    await btn("Create scenario").click();
    await text("Inactive on bank");
    await nav("/resilience");
    await btn("New suite").click();
    await field("Suite ID").fill("guided");
    await btn("Create suite").click();
    await link(suite + "/new-test");
    await text("New test");
    if (before) {
      await field("Test ID").fill("outage");
      await field("Application under test").selectOption("account-application");
      await field("Dependency scenario").selectOption("outage");
      await field("Application path").fill("/snapshot");
      await shot("02-intent");
      if (layout === "compact") await field("Selected step").selectOption("2");
      else await page.getByText("Request under fault", { exact: false }).first().click();
      await field("Application path").fill("/snapshot");
      await shot("03-expectations");
      await btn("Create test").click();
      await text("Execution plan");
      await shot("04-review");
      return;
    }
    const cases = "/test-suites/guided";
    const saved = async () => (await api(cases)).data.suite.tests;
    const steps = async n => {
      for (let i = 0; i < n; i++) await btn("Next step").click();
    };
    async function keyboard(locator, key = "Enter") {
      await locator.waitFor();
      for (let i = 0; i < 80; i++) {
        if (await locator.evaluate(node => node === document.activeElement)) {
          await page.keyboard.press(key);
          return;
        }
        await page.keyboard.press("Tab");
      }
      throw new Error("Keyboard could not reach " + locator);
    }
    async function keyboardStep(index) {
      // The editor moves focus on the next animation frame. Wait for that
      // transition before the next simulated keystroke.
      const editorFocus = page.locator(".author-anchor:focus");
      await editorFocus.waitFor();
      await keyboard(btn("Next step"));
      await page.locator(".step-navigator").getByText(new RegExp("^Step " + (index + 1) + " of ")).waitFor();
      await editorFocus.waitFor();
    }
    async function edit(id, scenario, recipe = false) {
      await nav("/resilience");
      await link(suite);
      await link(suite + "/new-test");
      await page.locator(".author-options button").nth(scenario ? 0 : 1).click();
      await field("Test ID").fill(id);
      if (scenario) await field("Dependency scenario").selectOption(scenario);
      await btn(recipe ? "Use banking recipe" : "Configure requests").click();
    }
    async function save(label = "Create test") {
      await btn("Review test").click();
      await page.locator("dialog").waitFor();
      assert(await btn(label).isDisabled());
      await page.getByRole("checkbox").check();
      await btn(label).click();
    }
    async function checkDownload(report) {
      const downloading = page.waitForEvent("download");
      await btn("Download JSON").click();
      const download = await downloading;
      assert.deepEqual(JSON.parse(await readFile(await download.path(), "utf8")), report);
    }
    async function checkJUnit(report) {
      const downloading = page.waitForEvent("download");
      const downloadResponse = page.waitForResponse(r => r.url().endsWith("/test-runs/" + report.id + "/report/junit"));
      await btn("Download JUnit").click();
      const [download, response] = await Promise.all([downloading, downloadResponse]);
      assert.equal(response.status(), 200);
      assert.equal(response.headers()["content-type"], "application/xml");
      assert.equal(download.suggestedFilename(), "stresswire-run-" + report.id + ".xml");
      const { stdout } = await run(binary, ["report", "--run", String(report.id), "--format", "junit",
        "--management", management, "--token-file", file]);
      assert.equal(await readFile(await download.path(), "utf8"), stdout);
      console.log(layout, "JUnit download matches CLI for run", report.id, report.state);
    }
    async function execute(id, state, keyboardOnly = false) {
      await text("Execution plan");
      const click = locator => keyboardOnly ? keyboard(locator) : locator.click();
      const starts = writes.filter(path => path.endsWith("/run")).length;
      await click(btn("Review and run"));
      await page.locator("dialog").waitFor();
      assert.equal(writes.filter(path => path.endsWith("/run")).length, starts);
      if (id === "outage") {
        assert.equal(await page.locator("dialog").evaluate(el => el.scrollTop), 0);
        await shot("04-review");
        if (layout === "compact") {
          await page.locator("dialog").evaluate(el => { el.scrollTop = el.scrollHeight; });
          await shot("04b-outcomes");
          await checkCompactActions("execution-confirmation", page.locator("dialog .outcomes p").last(), page.locator("dialog .author-footer"));
        }
        assert.match(await page.locator("dialog").innerText(), /same dependency/);
      }
      await click(btn("Run test"));
      await page.locator('[aria-label="Run state"]').filter({ hasText: new RegExp("^" + state + "$", "i") }).waitFor();
      const { data: report } = await api("/test-runs/" + page.url().split("/").at(-1) + "/report");
      assert.equal(report.state, state);
      assert.equal(report.cleanup, "released");
      const [result] = report.tests;
      assert.equal(result.definition.id, id);
      const intent = id === "direct" ? "application_only" : id === "original" ? "legacy" : "verified";
      assert.equal(result.intent, intent);
      console.log(layout, id, result.state, report.cleanup);
      await shot("result-" + id);
      if (!beforeResults) {
        const card = page.locator(".case-evidence");
        const overview = await page.locator(".run-overview").innerText();
        const intentLabel = { application_only: "Application only", legacy: "Legacy", verified: "Verify fault and recovery" }[intent];
        assert.equal((await page.locator(".run-overview .test-intent").innerText()).replace(/\s+/g, " "), "Test intent " + intentLabel);
        assert.equal(await page.locator('[aria-label="Run state"] .badge').innerText(), state[0].toUpperCase() + state.slice(1));
        if (intent === "verified") {
          assert.equal(/the intended fault and recovery were verified/.test(await card.innerText()), state === "passed");
        }
        assert(overview.includes("Cleanup · Released"));
        const visible = await card.innerText();
        assert.equal(await card.locator("details[open]").count(), 0);
        if (intent === "application_only") {
          assert.match(visible, /Application request/);
          assert.doesNotMatch(visible, /under fault|Recovery verification/);
        } else {
          assert.match(visible, /Recovery verification/);
        }
        if (id === "original") assert.match(visible, /Legacy checks passed/);
        if (id === "missing-context") {
          assert.equal(visible.split("The cause is unknown.").length, 2);
          assert.match(visible, /proxy route, test context forwarding, and observation window/);
          assert.match(visible, /Recovery evidence is incomplete/);
        }
        if (id === "absent-fault") assert.match(visible, /without the expected fault/);
        for (const step of result.steps.filter(s => s.evidence)) {
          const row = card.locator("ol > li").nth(step.index);
          const summary = await row.locator("summary").innerText();
          const evidence = step.evidence;
          assert(summary.includes("Observed HTTP " + evidence.status));
          assert(summary.includes(evidence.correlated + " captured · " + evidence.observations.length + " sample"));
          assert(summary.toLowerCase().includes(step.state));
          if (step.kind !== "request") continue;
          if (id === "wrong-status") assert.match(summary, /Expected HTTP 503/);
          const sample = evidence.observations[0];
          if (sample) {
            assert(summary.includes(sample.forwarded ? "Forwarded" : "Not forwarded"));
            if (sample.outcome === "cancelled") assert(summary.includes("Cancelled"));
            console.log(layout, id, sample.outcome, "forwarded", sample.forwarded);
          }
          await keyboard(row.locator("summary"));
          const expanded = row.locator(".evidence-details");
          await expanded.waitFor();
          const lines = expanded.locator("section").first().locator("li");
          assert.equal(await lines.count(), step.assertions.length);
          for (const [index, check] of step.assertions.entries()) {
            const line = await lines.nth(index).innerText();
            assert(line.toLowerCase().includes(check.state));
            if (check.observed_status !== undefined) assert(line.includes("Observed HTTP " + check.observed_status));
            if (check.observed_count !== undefined) assert(line.includes("Observed " + check.observed_count + " attributed"));
          }
          if (id === "rate-limit") {
            assert.match(await expanded.innerText(), /retry_after = 7/);
            assert.match(await expanded.innerText(), /cannot establish retry timing or backoff/);
          }
          if (id === "outage" && sample) {
            const lookup = page.waitForResponse(r => r.url().endsWith("/traffic/" + sample.request_id));
            await keyboard(expanded.getByRole("button", { name: "Look up traffic for request " + sample.request_id }));
            const response = await lookup;
            assert.equal(response.status(), 200);
            const { data: event } = await response.json();
            assert.equal(event.request.request_id, sample.request_id);
            assert.equal(event.request.outcome, sample.outcome);
            await expanded.getByText("Retained traffic event #" + event.sequence).waitFor();
            assert.match(await expanded.innerText(), /GET \/bank\/\[redacted\]/);
            console.log(layout, "Retained request", sample.request_id, "matched event", event.sequence);
          }
          if (id === "outage" || id === "rate-limit") await shot("result-" + id + "-details");
          await keyboard(row.locator("summary"));
          await expanded.waitFor({ state: "hidden" });
        }
        await checkDownload(report);
        if (["outage", "wrong-status", "missing-context"].includes(id)) await checkJUnit(report);
      }
      return result.steps;
    }
    await text("What do you want to prove?");
    await shot("02-intent");
    assert.equal(await btn("Create test").count(), 0);
    await keyboard(page.locator(".author-options button").first());
    await keyboard(field("Test ID"), "o");
    await page.keyboard.type("utage");
    await keyboard(field("Dependency scenario"), "o");
    assert.equal(await field("Dependency scenario").inputValue(), "outage");
    await shot("05-setup");
    await keyboard(btn("Use banking recipe"));
    await keyboardStep(1);
    await keyboardStep(2);
    await shot("03-expectations");
    const editorFooter = page.locator(".resilience-editor > .author-footer");
    await checkCompactActions("guided-assertion-field", field("Expected status"), editorFooter);
    await checkCompactActions("guided-editor", btn("Remove assertion"), editorFooter);
    await keyboard(btn("Advanced editor"));
    assert.equal(await field("Application path").inputValue(), "/snapshot");
    const faultOption = field("Selected assertion").getByRole("option", { name: /Expected fault injected/ });
    await field("Selected assertion").selectOption(await faultOption.getAttribute("value"));
    if (capture) await shot("advanced-assertion");
    await checkCompactActions("advanced-assertion-field", field("Expected fault"), editorFooter);
    await checkCompactActions("advanced-editor", btn("Remove assertion"), editorFooter);
    await keyboard(btn("Guided editor"));
    await keyboardStep(3);
    await keyboardStep(4);
    await shot("06-recovery");
    assert(!writes.some(path => path.endsWith("/validate")), "Next step submitted the form");
    await keyboard(btn("Review test"));
    await checkCompactActions("save-confirmation", page.getByRole("checkbox"), page.locator("dialog .author-footer"));
    await keyboard(page.getByRole("checkbox"), "Space");
    await keyboard(btn("Create test"));
    await text("Execution plan");
    assert.equal((await api("/metrics")).data.total_requests, 0);
    assert.equal(writes.filter(path => path.endsWith("/run")).length, 0);
    const scenarios = (await api("/config")).data.scenarios;
    assert(scenarios.every(s => !s.enabled));
    assert.deepEqual(scenarios.find(s => s.name === "outage").rules, scenarios.find(s => s.name === "unavailable").rules);
    // No application or upstream is listening until authoring is complete.
    fixture = spawn(example, ["-app-listen", app, "-dependency-listen", bank, "-proxy", "http://" + proxy + "/bank"]);
    await Promise.race([once(fixture.stdout, "data"), once(fixture, "exit").then(() => { throw Error("Fixture stopped"); })]);
    const result = await execute("outage", "passed", true);
    assert.equal(result[2].evidence.observations[0].fault, "http_error");
    assert.equal(result[2].evidence.observations[0].forwarded, false);
    assert.equal(result[4].evidence.observations[0].service, "bank");
    assert.equal(result[4].evidence.observations[0].upstream_responded, true);
    assert.equal(result[4].assertions.find(a => a.type === "recovered").state, "passed");
    for (const [id, scenario] of [["deadline", "slow"], ["rate-limit", "throttled"]]) {
      await edit(id, scenario, true);
      await steps(4);
      await save();
      await execute(id, "passed");
    }
    const recipes = await api("/test-definitions/import", "POST",
      await readFile("examples/resilience/recipes/recipes.yaml", "utf8"), undefined, true);
    const originals = recipes.data.suite.tests;
    originals[0].scenario = "outage";
    assert.deepEqual(await saved(), originals);
    for (const [id, path, scenario, expected, state] of [
      ["missing-context", "/unscoped", "outage", "200", "inconclusive"],
      ["absent-fault", "/snapshot", "never-inject", "200", "failed"],
      ["wrong-status", "/snapshot", "outage", "503", "failed"],
    ]) {
      await edit(id, scenario);
      assert.equal(await field("Expected status").inputValue(), "");
      await field("Application path").fill("/snapshot");
      await field("Expected status").fill("200");
      await steps(2);
      await field("Application path").fill(path);
      await field("Expected status").fill(expected);
      await steps(2);
      await field("Application path").fill("/snapshot");
      await field("Allowed status codes").fill("200");
      await save();
      const outcome = await execute(id, state);
      const checks = outcome[2].assertions;
      assert.equal(checks.find(a => a.type === "status_equals").state, id === "wrong-status" ? "failed" : "passed");
      assert.equal(checks.find(a => a.type === "fault_injected").state, id === "wrong-status" ? "passed" : state);
      if (id !== "wrong-status") assert.equal(outcome[2].evidence.diagnostics[0].code,
        id === "missing-context" ? "no_correlated_service_requests" : "expected_fault_not_observed");
    }
    await edit("direct");
    assert.equal(await field("Dependency scenario").count(), 0);
    await field("Application path").fill("/snapshot");
    await field("Expected status").fill("200");
    await shot("07-direct");
    await save();
    await execute("direct", "passed");
    assert.equal((await saved()).at(-1).scenario, undefined);
    // A real retained suite with all three intents. Creating the old definition
    // through the API also keeps the normal authoring path explicit.
    const tests = await saved();
    const legacy = { ...tests[0], id: "original" };
    delete legacy.intent;
    await api("/test-suites", "POST", { id: "mixed", version: 1, tests: [tests[0], tests.at(-1), legacy] });
    await nav("/resilience");
    if (capture) {
      await page.locator('a[href="/app/resilience/suites/mixed"]:visible').first().waitFor();
      await shot("suite-catalog");
    }
    await link("/resilience/suites/mixed");
    await text("Saved definition");
    await shot("result-suite");
    if (!beforeResults) {
      const suiteText = await page.locator("main").innerText();
      for (const name of ["Application only", "Legacy", "Verify fault and recovery"]) assert(suiteText.includes(name));
    }
    await link("/resilience/suites/mixed/tests/original");
    await execute("original", "passed");
    await nav("/resilience");
    await link("/resilience/suites/mixed");
    await btn("Review and run").click();
    await btn("Run suite").click();
    await page.locator('[aria-label="Run state"]').filter({ hasText: "Passed" }).waitFor();
    const mixed = (await api("/test-runs/" + page.url().split("/").at(-1) + "/report")).data;
    assert.deepEqual(mixed.tests.map(item => [item.intent, item.state]),
      [["verified", "passed"], ["application_only", "passed"], ["legacy", "passed"]]);
    for (const [index, description] of ["the intended fault and recovery were verified", "Only application behaviour", "Legacy checks passed"].entries()) {
      await field("Recorded test case").selectOption(String(index));
      if (!beforeResults) {
        await text("Mixed intents");
        assert((await page.locator(".case-evidence").innerText()).includes(description));
      }
    }
    await shot("result-mixed");
    if (!beforeResults) {
      const summary = page.locator(".run-overview > .between").getByText(/^[\d.]+ (ns|µs|ms|s)$/);
      assert.match(await summary.innerText(), /^[\d.]+ (ns|µs|ms|s)$/);
      await page.getByText(/^Run details · Definition revision/).click();
      await page.locator(".run-overview details").getByText(mixed.duration, { exact: true }).waitFor();
      await page.getByText(/^Run details · Definition revision/).click();
      await checkDownload(mixed);
      await checkJUnit(mixed);
    }
    const historyPath = "/api/v1/test-runs?view=summary&limit=8";
    const firstPageResponse = beforeResults ? undefined : page.waitForResponse(r => r.url() === base + historyPath);
    const firstPageReads = runReads.length;
    await link("/resilience/history");
    await page.locator("main").getByText("guided / deadline", { exact: true }).filter({ visible: true }).waitFor();
    if (!beforeResults) {
      for (const [id, label] of [[9, "Mixed intents"], [8, "Legacy"], [7, "Application only"], [2, "Verify fault and recovery"]]) {
        const row = page.getByRole("link", { name: "Open run " + id, exact: true }).locator("xpath=ancestor::tr | ancestor::li");
        assert((await row.innerText()).includes(label));
      }
      // Wait past the former polling interval to catch deferred fan-out or idle refreshes.
      await sleep(3200);
      assert.deepEqual(runReads.slice(firstPageReads), [historyPath]);
    }
    await shot("result-history");
    const olderPageReads = runReads.length;
    const olderHistoryPath = historyPath + "&before=2";
    const olderPageResponse = beforeResults ? undefined : page.waitForResponse(r => r.url() === base + olderHistoryPath);
    await btn("Older runs").click();
    await page.locator("main").getByText("guided / outage", { exact: true }).filter({ visible: true }).waitFor();
    if (!beforeResults) {
      assert.deepEqual(runReads.slice(olderPageReads), [olderHistoryPath]);
      const sizes = [];
      for (const [response, count] of [[await firstPageResponse, 8], [await olderPageResponse, 1]]) {
        const body = await response.body();
        const { data: { items } } = JSON.parse(body);
        assert.equal(items.length, count);
        assert(items.every(item => item.history && !("tests" in item)));
        sizes.push(body.length);
      }
      console.log(layout, "Run history used one summary GET per page (" + sizes.join(" and ") + " bytes) and no run or report GETs");
    }
    await link("/resilience/runs/1");
    await text("Download JSON");
    if (!beforeResults) {
      await text("the intended fault and recovery were verified");
      await keyboard(page.locator(".run-overview summary"));
      const details = await page.locator(".run-overview").innerText();
      assert.match(details, /Definition revision 2/);
      assert.match(details, /Catalog revision/);
      assert.match(details, /Finished/);
    }
    await edit("incomplete", "outage", true);
    await steps(2);
    await page.locator(".assertion-list button").filter({ hasText: "Expected fault injected" }).click();
    await btn("Remove assertion").click();
    await btn("Advanced editor").click();
    await btn("Review test").click();
    await text("Add Expected fault injected alongside");
    await shot("08-incomplete");
    assert.equal((await saved()).length, 7);
    assert.equal(await field("Test ID").inputValue(), "incomplete");
    assert.equal(await field("Application path").inputValue(), "/snapshot");
    await edit("no-recovery", "outage", true);
    await steps(4);
    await btn("Remove assertion").click();
    await btn("Review test").click();
    await text("Add Dependency recovery in Verify recovery");
    assert.equal((await saved()).length, 7);
    assert.equal(writes.filter(path => path.endsWith("/run")).length, 9);
    assert.equal((await api("/metrics")).data.total_requests, 29);
    assert(!writes.some(path => path.endsWith("/activate")));
    assert((await api("/config")).data.scenarios.every(s => !s.enabled));
    assert.deepEqual(errors, []);
    console.log(layout, "PASS · E4 definitions, three controls, direct, mixed intents, history, invalid evidence and activation checks");
  } finally {
    await ctx.close();
    for (const child of [proc, fixture]) {
      if (!child || child.exitCode !== null || child.signalCode) continue;
      child.kill("SIGTERM");
      await Promise.race([once(child, "exit"), sleep(1800)]);
      if (child.exitCode === null && !child.signalCode) child.kill("SIGKILL");
    }
  }
}

try {
  if (!before) await run(process.env.GO || "go", ["build", "-o", example, "./examples/resilience"]);
  const channel = process.env.STRESSWIRE_BROWSER_ENGINE === "chromium" ? undefined : "chrome";
  const browser = await chromium.launch({ channel, headless: true });
  try {
    console.log("Chrome", browser.version());
    await journey(browser, 1440, 960, "desktop");
    await journey(browser, 390, 844, "compact");
  } finally {
    await browser.close();
  }
} finally {
  await rm(root, { recursive: true, force: true });
}
