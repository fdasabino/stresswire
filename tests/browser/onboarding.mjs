// Run from the repository root after make build and npm ci in tests/browser/compat.
// Set STRESSWIRE_CAPTURE_DIR to save full-page evidence, or pass --baseline
// with STRESSWIRE_BINARY pointing at v0.2.0 to record the same pre-U1 states.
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
const before = process.argv.includes("--baseline");
const host = "127.0.0.1";

async function listen(server) {
  server.listen(0, host);
  await once(server, "listening");
  return host + ":" + server.address().port;
}

async function port() {
  const temp = http.createServer();
  const address = await listen(temp);
  await new Promise(resolve => temp.close(resolve));
  return address;
}

async function journey(browser, width, height, layout) {
  const folder = await mkdtemp(join(tmpdir(), "u1-"));
  const marker = "synthetic-private-value";
  let calls = 0;
  const bank = http.createServer((req, res) => {
    calls++;
    res.writeHead(req.url === "/v1/outage" ? 503 : req.url.startsWith("/v1/") ? 200 : 404);
    res.end(marker);
  });
  const upstream = "http://" + await listen(bank) + "/v1";
  const proxy = await port();
  const management = await port();
  const base = "http://" + management;
  const bankURL = "http://" + proxy + "/bank";
  const config = join(folder, "stresswire.yaml");
  const file = join(folder, "management.token");
  await writeFile(config, 'server: {listen: "' + proxy + '"}\n');
  const app = spawn(binary, ["start", "--management-listen", management, "--db", join(folder, "catalog.db"), "--config", config],
    { stdio: "ignore" });
  const ctx = await browser.newContext({ viewport: { width, height } });
  if (!before) await ctx.grantPermissions(["clipboard-read", "clipboard-write"], { origin: base });
  const page = await ctx.newPage();
  const errors = [];
  page.on("pageerror", error => errors.push(error.name));
  page.setDefaultTimeout(6500);
  const text = s => page.getByText(s, { exact: false }).first().waitFor();
  const btn = name => page.getByRole("button", { name, exact: true }).first();
  const nav = path => page.locator('nav a[href="/app' + path + '"]').click();
  const link = path => page.locator('a[href="/app' + path + '"]:visible').first().click();
  const field = name => page.locator("label").filter({ hasText: new RegExp("^" + name) }).locator("input,select").first();
  const secrets = [marker];
  async function shot(name) {
    if (name.endsWith("-overview") || name === "13b-first-forward") await text("No recent run to show.");
    await page.evaluate(async () => { await document.fonts.ready; window.scrollTo(0, 0); });
    const result = await page.evaluate(() => ({
      width: document.documentElement.scrollWidth,
      html: document.body.innerHTML,
      stored: localStorage.length + sessionStorage.length + document.cookie.length,
    }));
    assert.equal(result.stored, 0);
    for (const secret of secrets) assert(!result.html.includes(secret), "sensitive value in rendered markup");
    if (!before) {
      assert.equal(result.width, width, "overflow on " + name);
      assert(await page.locator(".table-frame").evaluateAll(tables => tables.every(t => t.scrollWidth <= t.clientWidth)),
        "table overflow on " + name);
    }
    if (capture) {
      const dir = join(capture, layout);
      await mkdir(dir, { recursive: true });
      await page.screenshot({ path: join(dir, name + ".png"), fullPage: !await page.locator("dialog[open]").count(), animations: "disabled", caret: "hide" });
    }
    console.log(layout, name);
  }
  async function operator(path, method = "GET", json, tag) {
    return await new Promise((resolve, reject) => {
      const req = http.request(base + "/api/v1" + path, { method, headers: {
        Authorization: "Bearer " + secrets[1], ...(tag ? { "If-Match": tag, "Content-Type": "application/json" } : {}),
      } }, res => {
        if (res.statusCode >= 300) reject(new Error("operator HTTP " + res.statusCode));
        res.resume();
        res.on("end", () => resolve(res.headers.etag));
      });
      req.on("error", reject);
      req.end(json && JSON.stringify(json));
    });
  }
  async function tabTo(locator) {
    await locator.waitFor();
    for (let i = 0; i < 36; i++) {
      if (await locator.evaluate(el => el === document.activeElement && el.matches(":focus-visible"))) return;
      await page.keyboard.press("Tab");
    }
    throw new Error("Unreachable keyboard control " + locator);
  }
  async function enter(locator) {
    await tabTo(locator);
    await page.keyboard.press("Enter");
  }
  async function login() {
    const { stdout } = await run(binary, ["ui", "--no-open", "--management", management, "--token-file", file]);
    const code = stdout.trim().split(" ").at(-1);
    secrets.push(code);
    if (!before) await tabTo(field("Bootstrap code"));
    await field("Bootstrap code").fill(code);
    await page.keyboard.press("Enter");
    await text("Connected");
    assert.equal(await field("Bootstrap code").count(), 0);
  }
  async function openBank() {
    await nav("/services");
    await page.getByLabel("Open bank", { exact: true }).click();
    await text("Delete service");
  }
  async function request(path, status) {
    const code = await new Promise((resolve, reject) => {
      http.get(bankURL + path, { headers: { "X-Fixture": marker }, signal: AbortSignal.timeout(4000) }, res => {
        res.resume();
        res.on("end", () => resolve(res.statusCode));
      }).on("error", reject);
    });
    assert.equal(code, status);
  }
  async function saveDraft(id, route) {
    await field("Service ID").fill(id);
    await field("Upstream URL").fill(upstream);
    await field("Proxy route").fill(route);
    await field("Timeout").fill("3s");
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
    secrets.push((await readFile(file, "utf8")).trim());
    if (!before) await page.clock.install();
    await page.goto(base + "/app/");
    await text("Connect to Stresswire");
    await shot("01-sign-in");
    if (!before) await page.locator("summary").click();
    await shot("02-manual-bootstrap");
    if (!before) await page.locator("summary").click();
    await login();
    if (!before) await text("Add first service");
    await shot("03-empty-overview");
    if (!before) {
      await enter(btn("Bank example"));
      await text("Try a local bank");
      await shot("03b-bank-example");
      await page.keyboard.press("Escape");
      assert(await btn("Bank example").evaluate(el => el === document.activeElement));
      await enter(page.locator('a[href="/app/services/create/new"]'));
      await text("Create service");
      await enter(page.getByRole("link", { name: "Cancel", exact: true }));
      await text("No services");
    }
    await nav("/traffic");
    await text("Live stream");
    await shot("04-empty-traffic");
    await nav("/services");
    await text("No services");
    await shot("05-empty-services");
    if (before) {
      await link("/services/create/new");
      await saveDraft("bank", "/bank");
    } else {
      await enter(page.locator('a[href="/app/services/create/new"]'));
      for (const [label, value] of [["Service ID", "bank"], ["Upstream URL", upstream], ["Proxy route", "/bank"], ["Timeout", "3s"]]) {
        await tabTo(field(label));
        await page.keyboard.insertText(value);
      }
      await tabTo(btn("Create service"));
    }
    await shot("06-add-service");
    await btn("Create service").press("Enter");
    if (before) await page.getByLabel("Open bank", { exact: true }).click();
    await text("Delete service");
    if (!before) {
      await text("No request in the loaded window");
      await enter(btn("Copy proxy URL"));
      assert.equal(await page.evaluate(() => navigator.clipboard.readText()), bankURL);
      await btn("Copy proxy URL").blur();
    }
    await shot("07-unobserved");
    if (!before) await page.locator("summary").press("Enter");
    await shot("08-manual-get");
    assert.equal(calls, 0, "Opening routing instructions sent a request");
    await nav("/");
    if (!before) await text("View routing instructions");
    await shot("09-partial-overview");
    await nav("/traffic");
    await text("Service created");
    if (!before) await text("Find your service’s proxy URL");
    await shot("09b-configuration-only");
    await nav("/services");
    await link("/services/create/new");
    await saveDraft("ledger", "/bank");
    await btn("Create service").click();
    await text(before ? "duplicates another route" : "Already used by bank");
    if (!before) assert(await field("Proxy route").evaluate(el => el === document.activeElement && el.getAttribute("aria-invalid") === "true"));
    assert.equal(await field("Upstream URL").inputValue(), upstream);
    await shot("10-duplicate-route");
    await field("Proxy route").fill("/ledger");
    await btn("Create service").click();
    await text(before ? "ledger" : "Delete service");
    await openBank();
    await link("/services/bank/edit");
    await field("Timeout").fill("4s");
    await shot("11-edit-service");
    const tag = await operator("/config");
    await operator("/services/bank", "PUT", { name: "bank", route: "/bank", upstream, timeout: "2s" }, tag);
    await btn("Save changes").click();
    await text("Configuration revision changed");
    await btn("Review latest").click();
    await text("Keep draft on this revision");
    await shot("12-stale-draft");
    await btn("Keep draft on this revision").click();
    assert.equal(await field("Timeout").inputValue(), "4s");
    await btn("Save changes").click();
    await text("Delete service");
    await text("4s");
    assert.equal(calls, 0);
    if (!before) {
      await page.locator("summary").click();
      await btn("Copy test command").click();
      assert.equal(await page.evaluate(() => navigator.clipboard.readText()),
        "curl -q --noproxy '*' -sS -o /dev/null -w 'HTTP %{http_code}\\n' '" + bankURL + "'");
      await page.locator("summary").click();
    }
    const { stdout } = await run("curl", ["-q", "--noproxy", "*", "-sS", "-o", "/dev/null", "-w", "HTTP %{http_code}\\n", bankURL]);
    assert.equal(stdout.trim(), "HTTP 200");
    assert.equal(calls, 1);
    if (!before) await text("HTTP 200");
    await shot("13-forwarded");
    await nav("/");
    await text("Forwarded");
    await text("Recent outcomes");
    if (!before) {
      await text("Totals read at");
      assert.equal(await page.locator(".setup,.overview-tip").count(), 0);
    }
    await shot("13b-first-forward");
    await request("/" + marker + "?demo=" + marker, 200);
    await nav("/services");
    if (!before) {
      await text("HTTP 200");
      assert(await page.locator(".service-table").evaluate(el => el.clientWidth === el.scrollWidth));
    }
    await shot("14-service-catalog");
    await nav("/scenarios");
    await link("/scenarios/create/new");
    await field("Scenario ID").fill("bank-outage");
    await field("Target service").selectOption("bank");
    await field("Method").fill("GET");
    await field("Service-relative path").fill("/balance");
    await field("Fault type").selectOption("http_error");
    await field("Status code").fill("503");
    await btn("Create scenario").click();
    await btn("Activate bank-outage").click();
    await page.getByText("Active on bank", { exact: true }).waitFor();
    await request("/balance", 503);
    assert.equal(calls, 2, "Injected response reached the fixture");
    await openBank();
    if (!before) await text("HTTP error injected");
    await shot("15-injected-503");
    await request("/outage", 503);
    assert.equal(calls, 3);
    if (!before) await text("Upstream error");
    await shot("16-upstream-503");
    if (!before) {
      await page.getByText("Inspect request #", { exact: false }).click();
      await text("Genuine upstream error");
      await text("Yes");
    }
    await nav("/");
    await text("Recent outcomes");
    await text("HTTP error injected");
    await text("Upstream error");
    if (!before) assert.equal(await page.locator(".setup,.overview-tip").count(), 0);
    await shot("17-operational-overview");
    await nav("/traffic");
    await text("HTTP error injected");
    if (!before) assert(await page.locator(".event-table").evaluate(el => el.scrollWidth === el.clientWidth));
    await shot("17b-traffic");
    await nav("/resilience");
    await text("No saved suites");
    await btn("New suite").click();
    await field("Suite ID").fill("bank-checks");
    await btn("Create suite").click();
    await text("This suite is empty");
    await shot("18-target-required");
    await link("/resilience/suites/bank-checks/new-test");
    await text("Configure an application target");
    await shot("19-missing-allowlist");
    await nav("/services");
    await link("/services/ledger");
    await btn("Delete service").click();
    await page.keyboard.press("Escape");
    assert(await btn("Delete service").evaluate(el => el === document.activeElement));
    await btn("Delete service").click();
    await page.locator("dialog .danger").click();
    await text(before ? "1 services" : "1 service");
    if (before) await operator("/browser/session", "DELETE");
    else await page.clock.fastForward(31 * 60 * 1000);
    await text("Session expired");
    await shot("20-session-expired");
    if (!before) await page.clock.setSystemTime(new Date());
    await login();
    await openBank();
    if (!before) await text("Upstream error");
    await link("/services/bank/edit");
    await field("Timeout").fill("5s");
    await btn("Save changes").click();
    await text("Delete service");
    if (!before) await text("historical only");
    await shot("21-older-revision");
    await request("/recovery", 200);
    if (!before) await text("HTTP 200");
    await sleep(250);
    assert.equal(calls, 4, "Unexpected automatic upstream requests");
    if (!before && layout === "compact") {
      const route = "/" + "syntheticroute".repeat(17);
      const destination = upstream + "/" + "syntheticupstream".repeat(14);
      const proxyURL = "http://" + proxy + route;
      async function checkWrappedURL(code, value) {
        assert.equal(await code.innerText(), value);
        assert(await code.evaluate(el => {
          const range = document.createRange();
          range.selectNodeContents(el);
          const lines = [...range.getClientRects()];
          const viewport = document.documentElement.clientWidth;
          return new Set(lines.map(rect => rect.top)).size > 1 &&
            lines.every(rect => rect.left >= 0 && rect.right <= viewport + 1) &&
            document.documentElement.scrollWidth <= viewport + 1;
        }), "Long URL did not wrap inside the viewport");
      }
      await nav("/services");
      await link("/services/create/new");
      await field("Service ID").fill("long-url");
      await field("Upstream URL").fill(destination);
      await field("Proxy route").fill(route);
      for (const compactWidth of [390, 320]) {
        await page.setViewportSize({ width: compactWidth, height });
        const timeout = field("Timeout");
        await timeout.evaluate(el => el.scrollIntoView({ block: "start" }));
        const bar = await page.locator(".service-save").boundingBox();
        const control = await timeout.boundingBox();
        assert(bar && control && bar.y + bar.height <= control.y + 1 && control.y + control.height <= height,
          "Service save bar covered the timeout control");
        await checkWrappedURL(page.locator(".route-preview .copy-value code"), proxyURL);
      }
      await btn("Create service").click();
      await text("Last observed request");
      for (const compactWidth of [390, 320]) {
        await page.setViewportSize({ width: compactWidth, height });
        await checkWrappedURL(page.locator(".routing .copy-value code").first(), proxyURL);
        await checkWrappedURL(page.locator(".routing .route-target code"), destination);
      }
      await btn("Copy proxy URL").click();
      assert.equal(await page.evaluate(() => navigator.clipboard.readText()), proxyURL);
      await page.setViewportSize({ width, height });
      await shot("long-urls");
      assert.equal(calls, 4, "URL review made an upstream request");
      console.log("compact", "service action bar and long URLs verified at 320px and 390px", proxyURL.length, destination.length, "characters");
    }
    app.kill("SIGTERM");
    await text("Reconnecting");
    await sleep(5200);
    await shot("22-disconnected");
    if (!before) await text("may be stale");
    assert.deepEqual(errors, []);
    console.log(layout, "PASS · 4 upstream requests · no automatic probes");
  } finally {
    await ctx.close();
    if (app.exitCode === null && !app.signalCode) {
      app.kill("SIGTERM");
      await Promise.race([once(app, "exit"), sleep(1800)]);
      if (app.exitCode === null && !app.signalCode) app.kill("SIGKILL");
    }
    bank.closeAllConnections();
    bank.close();
    await rm(folder, { recursive: true, force: true });
  }
}

const channel = process.env.STRESSWIRE_BROWSER_ENGINE === "chromium" ? "chromium" : "chrome";
const browser = await chromium.launch({ channel, headless: true });
try {
  console.log(channel, browser.version());
  await journey(browser, 1440, 960, "desktop");
  await journey(browser, 390, 844, "compact");
} finally {
  await browser.close();
}
