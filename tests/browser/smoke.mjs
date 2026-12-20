import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import http from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { exerciseResilience } from "./resilience.mjs";

const chrome = process.env.STRESSWIRE_CHROME ??
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const scratch = await mkdtemp(join(tmpdir(), "stresswire-c1-browser-"));
const children = [];
let browser;
const upstream = http.createServer((_, res) => res.end("synthetic response"));
const unpropagated = http.createServer((_, res) => {
  res.setHeader("Content-Type", "application/json");
  res.end('{"mode":"live","balance":42}');
});
unpropagated.listen(0, "127.0.0.1");
await once(unpropagated, "listening");
upstream.listen(0, "127.0.0.1");
await once(upstream, "listening");

async function freePort() {
  const temp = http.createServer().listen(0, "127.0.0.1");
  await once(temp, "listening");
  const port = temp.address().port;
  await new Promise((resolve) => temp.close(resolve));
  return port;
}

async function until(label, probe) {
  const end = Date.now() + 10000;
  while (Date.now() < end) {
    try {
      const result = await probe();
      if (result) return result;
    } catch { /* Startup and browser navigation are asynchronous. */ }
    await sleep(50);
  }
  throw new Error("Timed out waiting for " + label);
}

// Use a CLI-style client for operator requests. Node fetch adds
// Sec-Fetch-Mode, which correctly fails the server's CLI policy.
function operatorRequest(url, method = "GET", headers = {}, body) {
  return new Promise((resolve, reject) => {
    const request = http.request(url, {
      method,
      headers,
      signal: AbortSignal.timeout(2000),
    }, async (response) => {
      try {
        response.setEncoding("utf8");
        let body = "";
        for await (const chunk of response) body += chunk;
        resolve({ status: response.statusCode, body, headers: response.headers });
      } catch (error) {
        reject(error);
      }
    });
    request.once("error", reject);
    request.end(body);
  });
}

function child(exe, args, stdio = "ignore") {
  const proc = spawn(exe, args, { stdio });
  const done = once(proc, "close").catch(() => undefined);
  children.push({ proc, done });
  return proc;
}

async function openChrome(management, browserErrors) {
  const profile = join(scratch, "chrome");
  child(chrome, [
    "--headless", "--window-size=1440,940", "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
    "--disable-component-update", "--disable-sync", "--password-store=basic", "--no-proxy-server",
    "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
    "--remote-debugging-port=0", "--user-data-dir=" + profile, management + "/app/",
  ]);
  const port = await until("Chrome DevTools", async () =>
    Number((await readFile(join(profile, "DevToolsActivePort"), "utf8")).split("\n")[0]));
  const tab = await until("Stresswire browser tab", async () => {
    const tabs = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json();
    return tabs.find((entry) => entry.url === management + "/app/");
  });
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await Promise.race([once(ws, "open"), sleep(2000).then(() => { throw new Error("DevTools connection timed out"); })]);
  let next = 0;
  const pending = new Map();
  ws.addEventListener("message", (event) => {
    const frame = JSON.parse(event.data);
    pending.get(frame.id)?.(frame);
    if (frame.method === "Log.entryAdded" && frame.params.entry.source === "security") {
      browserErrors.push(frame.params.entry.text);
    }
  });
  async function command(method, params = {}) {
    const id = ++next;
    const frame = await new Promise((resolve, reject) => {
      const timeout = setTimeout(() => {
        pending.delete(id);
        reject(new Error("Chrome evaluation timed out"));
      }, 2000);
      pending.set(id, (reply) => { clearTimeout(timeout); pending.delete(id); resolve(reply); });
      ws.send(JSON.stringify({ id, method, params }));
    });
    if (frame.error || frame.result.exceptionDetails) throw new Error("Chrome command failed: " + method);
    return frame.result;
  }
  await command("Log.enable");
  return {
    evaluate: async expression => (await command("Runtime.evaluate", { expression, returnByValue: true })).result.value,
    press: async key => {
      const codes = { Tab: 9, Escape: 27, Enter: 13 };
      for (const type of ["keyDown", "keyUp"]) {
        await command("Input.dispatchKeyEvent", { type, key, code: key, windowsVirtualKeyCode: codes[key] });
      }
    },
    resize: (width, height) => width ? command("Emulation.setDeviceMetricsOverride", {
      width, height, deviceScaleFactor: 1, mobile: false,
    }) : command("Emulation.clearDeviceMetricsOverride"),
    screenshot: async fullPage => {
      const options = { format: "png" };
      if (fullPage) {
        const { cssContentSize: { width, height } } = await command("Page.getLayoutMetrics");
        options.captureBeyondViewport = true;
        options.clip = { x: 0, y: 0, width, height, scale: 1 };
      }
      return Buffer.from((await command("Page.captureScreenshot", options)).data, "base64");
    },
    downloadInto: downloadPath => command("Browser.setDownloadBehavior", { behavior: "allow", downloadPath }),
    version: async () => (await (await fetch("http://127.0.0.1:" + port + "/json/version")).json()).Browser,
    close: () => ws.close(),
  };
}

try {
  const managementPort = await freePort();
  let proxyPort;
  do { proxyPort = await freePort(); } while (proxyPort === managementPort);
  const management = "http://127.0.0.1:" + managementPort;
  const proxy = "http://127.0.0.1:" + proxyPort;
  const example = join(scratch, "account-application");
  const compiler = child(process.env.GO ?? "go", ["build", "-o", example, "./examples/resilience"], "inherit");
  const [compiled] = await once(compiler, "exit");
  if (compiled !== 0) throw new Error("The synthetic application build failed");
  const app = child(example, [
    "-app-listen", "127.0.0.1:0", "-dependency-listen", "127.0.0.1:0", "-proxy", proxy + "/bank",
  ], ["ignore", "pipe", "inherit"]);
  let listeners = "";
  app.stdout.setEncoding("utf8").on("data", chunk => { listeners += chunk; });
  const [, appHost, bankHost] = await until("synthetic application listeners", () =>
    /application=(127\.0\.0\.1:\d+) dependency=(127\.0\.0\.1:\d+)/.exec(listeners));
  const targets = join(scratch, "targets.yaml");
  await writeFile(targets, [
    "version: 1", "targets:",
    "  - id: account-application", "    base_url: http://" + appHost,
    "  - id: unpropagated-application", "    base_url: http://127.0.0.1:" + unpropagated.address().port,
  ].join("\n"));
  const config = join(scratch, "test.yaml");
  await writeFile(config, [
    'server: {listen: "127.0.0.1:' + proxyPort + '"}',
    "services:",
    '  - {name: demo, route: /demo, upstream: "http://127.0.0.1:' + upstream.address().port + '"}',
    '  - {name: bank, route: /bank, upstream: "http://' + bankHost + '"}',
    'scenarios:',
    '  - name: outage',
    '    service: demo',
    '    rules: [{fault: {type: http_error, status: 503}}]',
    '  - name: banking-outage',
    '    service: bank',
    '    rules: [{fault: {type: http_error, status: 503}}]',
  ].join("\n"));
  const launch = () => child("./bin/stresswire", ["-config", config, "-db", join(scratch, "stresswire.db"),
    "-management-listen", "127.0.0.1:" + managementPort, "-test-targets", targets]);
  let instance = launch();
  const ready = () => until("management liveness", async () =>
    (await operatorRequest(management + "/api/v1/health")).status === 401);
  await ready();
  const token = (await readFile(join(scratch, "management.token"), "utf8")).trim();
  const bootstrap = await operatorRequest(management + "/api/v1/browser/bootstrap", "POST", {
    Authorization: "Bearer " + token,
  });
  if (bootstrap.status !== 201) {
    throw new Error("Bootstrap endpoint returned HTTP " + bootstrap.status);
  }
  const { data: { code } } = JSON.parse(bootstrap.body);
  const browserErrors = [];
  const engine = process.env.STRESSWIRE_BROWSER_ENGINE;
  browser = engine
    ? await (await import("./compat/driver.mjs")).openCompatibleBrowser(engine, management + "/app/", browserErrors, scratch)
    : await openChrome(management, browserErrors);
  const { evaluate } = browser;
  async function click(selector) {
    await until(selector, () => evaluate(`Boolean(document.querySelector(${JSON.stringify(selector)}))`));
    await evaluate(`document.querySelector(${JSON.stringify(selector)}).click()`);
  }
  async function button(label) {
    const find = `[...document.querySelectorAll("button")].find(node => node.textContent.trim() === ${JSON.stringify(label)} && !node.disabled)`;
    await until(label, () => evaluate("Boolean(" + find + ")"));
    await evaluate(find + ".click()");
  }
  async function set(label, value) {
    const field = `[...document.querySelectorAll("label")].find(node => node.firstChild.textContent.trim() === ${JSON.stringify(label)}).querySelector("input,textarea")`;
    await evaluate(`(() => {
      const field = ${field};
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), "value").set.call(field, ${JSON.stringify(value)});
      field.dispatchEvent(new Event("input", { bubbles: true }));
    })()`);
  }
  async function select(label, value) {
    const field = `[...document.querySelectorAll("label")].find(node => node.firstChild.textContent.trim() === ${JSON.stringify(label)})?.querySelector("select")`;
    await until(label, () => evaluate(`Array.from((${field})?.options ?? []).some(option => option.value === ${JSON.stringify(value)})`));
    await evaluate(`(() => {
      const field = ${field};
      field.value = ${JSON.stringify(value)};
      field.dispatchEvent(new Event("change", { bubbles: true }));
    })()`);
  }
  function api(path, method = "GET", headers = {}, body) {
    return operatorRequest(management + "/api/v1" + path, method, {
      Authorization: "Bearer " + token, ...headers,
      ...(body === undefined ? {} : { "Content-Length": Buffer.byteLength(body) }),
    }, body);
  }
  async function contains(label, copy, selector = "main") {
    await until(label, () => evaluate(`document.querySelector(${JSON.stringify(selector)})?.textContent.includes(${JSON.stringify(copy)})`));
  }
  async function proxied(expected) {
    const response = await fetch(proxy + "/demo/accounts?secret=synthetic-secret", { signal: AbortSignal.timeout(2000) });
    await response.text();
    if (response.status !== expected) throw new Error("Unexpected proxy status " + response.status);
  }
  await until("embedded React application", () => evaluate('document.readyState === "complete" && Boolean(document.querySelector("input[type=password]"))'));
  await evaluate(`(() => {
    const fetch = window.fetch.bind(window);
    window.fetch = (input, init) => {
      if (input !== "/api/v1/events/stream") return fetch(input, init);
      const controller = new AbortController();
      window.stresswireSmokeDisconnect = () => controller.abort();
      window.stresswireSmokeConnections = (window.stresswireSmokeConnections ?? 0) + 1;
      window.stresswireSmokeResumed = Boolean(new Headers(init.headers).get("Last-Event-ID"));
      return fetch(input, { ...init, signal: AbortSignal.any([init.signal, controller.signal]) });
    };
  })()`);
  const refinementCaptures = process.env.STRESSWIRE_U4_SCREENSHOTS;
  const shellHeights = new Map();
  async function checkFieldContrast(label) {
    // Composite the browser's resolved colors, including translucent placeholders.
    const checks = await evaluate(`(() => {
      const ctx = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
      function luminance(background, foreground, opacity = 1) {
        ctx.globalAlpha = 1;
        ctx.fillStyle = background;
        ctx.fillRect(0, 0, 1, 1);
        ctx.globalAlpha = opacity;
        ctx.fillStyle = foreground;
        ctx.fillRect(0, 0, 1, 1);
        return Array.from(ctx.getImageData(0, 0, 1, 1).data.slice(0, 3), c => c / 255)
          .map(c => c <= .04045 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4)
          .reduce((sum, c, i) => sum + c * [.2126, .7152, .0722][i], 0);
      }
      const checks = [];
      function check(kind, minimum, background, foreground, opacity) {
        const a = luminance(background, background);
        const b = luminance(background, foreground, opacity);
        checks.push({ kind, minimum, ratio: (Math.max(a, b) + .05) / (Math.min(a, b) + .05) });
      }
      for (const field of document.querySelectorAll("input[placeholder],textarea")) {
        if (!field.getClientRects().length || field.disabled) continue;
        const style = getComputedStyle(field);
        if (field.matches("textarea.code")) {
          let parent = field.parentElement;
          while (parent && getComputedStyle(parent).backgroundColor === "rgba(0, 0, 0, 0)") parent = parent.parentElement;
          check("YAML border", 3, getComputedStyle(parent).backgroundColor, style.borderTopColor);
        }
        if (field.placeholder) {
          const hint = getComputedStyle(field, "::placeholder");
          check("placeholder", 4.5, style.backgroundColor, hint.color, Number(hint.opacity));
        }
      }
      return checks;
    })()`);
    if (!checks.length || checks.some(c => !(c.ratio >= c.minimum))) {
      throw new Error(label + " field contrast failed: " + JSON.stringify(checks));
    }
    console.log(label, checks.map(c => c.kind + " " + c.ratio.toFixed(2)).join(", "));
  }
  async function checkReflow(label, authenticated = true) {
    try {
      const widths = [1440, 1024, 900, 768, 390, 320];
      const layouts = widths.map(width => ({ width, zoom: false }));
      if (browser.zoom) layouts.push({ width: 720, zoom: true });
      for (const { width, zoom } of layouts) {
        await browser.resize(zoom ? 1440 : width, width === 1440 || zoom ? 960 : 844);
        if (zoom) {
          if (await browser.zoom(2) !== 2) throw new Error("Chromium did not apply 200% browser zoom");
          await until("200% zoom rendered", () => evaluate("window.innerWidth < 1440 && devicePixelRatio === 2"));
        }
        const layout = await evaluate(`(() => {
          const viewport = document.documentElement.clientWidth;
          const navigation = document.querySelectorAll("nav[aria-label='Main navigation'] a");
          const wideTables = [...document.querySelectorAll(".table-frame")].filter(
            table => table.clientWidth && table.scrollWidth > table.clientWidth + 1
          );
          const inspector = document.querySelector(".traffic-split .inspector");
          const records = document.querySelector(".traffic-split .traffic-list");
          const processBar = document.querySelector(".topbar");
          const signIn = document.querySelector(".connect-form");
          const endSession = document.querySelector(".session-tools button");
          return {
            viewport,
            windowWidth: window.innerWidth,
            pixelRatio: devicePixelRatio,
            scrollWidth: document.documentElement.scrollWidth,
            wideTables: wideTables.map(table => table.querySelector("table")?.getAttribute("aria-label")),
            navHeight: processBar ? Math.round(processBar.getBoundingClientRect().bottom + scrollY) : 0,
            destinationsInBounds: [...navigation].filter(a => a.getBoundingClientRect().right <= viewport).length,
            canEndSession: Boolean(endSession && endSession.getBoundingClientRect().right <= viewport),
            canStartSession: Boolean(signIn && signIn.querySelector("button").getBoundingClientRect().bottom + scrollY < 600),
            inspectorBeforeRecords: viewport > 1120 || !inspector || !records ||
              inspector.getBoundingClientRect().bottom <= records.getBoundingClientRect().top,
          };
        })()`);
        const shellFits = authenticated ? layout.destinationsInBounds === 7 && layout.canEndSession &&
          (width > 760 || layout.navHeight <= 155) : layout.canStartSession;
        if (layout.windowWidth !== width || layout.scrollWidth > layout.viewport || (zoom && layout.pixelRatio !== 2) ||
            layout.wideTables.length ||
            !shellFits || !layout.inspectorBeforeRecords) {
          throw new Error(label + " at " + width + "px" + (zoom ? " (200% browser zoom)" : "") + ": " + JSON.stringify(layout));
        }
        if (width <= 760 && authenticated) shellHeights.set(width, Math.max(layout.navHeight, shellHeights.get(width) ?? 0));
        if (refinementCaptures && (width === 1440 || width === 390)) {
          await mkdir(refinementCaptures, { recursive: true });
          await evaluate("window.scrollTo(0, 0)");
          const file = label.toLowerCase().replaceAll(" ", "-") + "-" + width + ".png";
          await writeFile(join(refinementCaptures, file), await browser.screenshot(false));
        }
      }
    } finally {
      if (browser.zoom) {
        if (await browser.zoom(1) !== 1) throw new Error("Chromium did not restore 100% browser zoom");
        await until("100% zoom restored", () => evaluate("window.innerWidth === 1440 && devicePixelRatio === 1"));
      }
      await browser.resize();
    }
  }
  await checkReflow("Sign in", false);
  await set("Bootstrap code", "synthetic-invalid-code");
  await button("Start session");
  await contains("auth error", "Could not start session");
  await until("auth error is associated with the focused code field", () => evaluate(`(() => {
    const field = document.activeElement;
    return field?.type === "password" && field.getAttribute("aria-invalid") === "true" &&
      document.getElementById(field.getAttribute("aria-describedby"))?.textContent.includes("Could not start session");
  })()`));
  await set("Bootstrap code", code);
  await button("Start session");
  await contains("authenticated SSE", "Connected", ".topbar");
  await until("embedded styles and local fonts", async () => {
    return evaluate(`getComputedStyle(document.querySelector(".sidebar")).backgroundColor === "rgb(21, 38, 34)" &&
      document.fonts.check('400 14px "IBM Plex Sans"')`);
  });
  await checkReflow("Overview and navigation");
  await evaluate('document.querySelector(".skip").focus()');
  await until("visible skip link", () => evaluate('document.activeElement?.matches(".skip:focus-visible")'));
  await browser.press("Enter");
  await until("skip link moves focus to main", () => evaluate('document.activeElement === document.querySelector("main")'));
  const contrast = await evaluate(`(() => {
    const styles = getComputedStyle(document.documentElement);
    const color = name => styles.getPropertyValue("--" + name).trim();
    function luminance(hex) {
      const channels = hex.length === 4 ? [...hex.slice(1)].map(channel => channel.repeat(2)) : hex.slice(1).match(/../g);
      return channels.map(channel => parseInt(channel, 16) / 255)
        .map(level => level <= .04045 ? level / 12.92 : ((level + .055) / 1.055) ** 2.4)
        .reduce((sum, level, index) => sum + level * [.2126, .7152, .0722][index], 0);
    }
    return [["muted", "canvas", 4.5], ["white", "primary", 4.5], ["rail-text", "rail", 4.5],
      ["control-border", "white", 3], ["focus", "white", 3]].map(([front, back, minimum]) => {
        const [dark, light] = [luminance(color(front)), luminance(color(back))].sort((a, b) => a - b);
        return { front, back, minimum, ratio: (light + .05) / (dark + .05) };
      });
  })()`);
  if (contrast.some(pair => !(pair.ratio >= pair.minimum))) throw new Error("Insufficient sampled contrast: " + JSON.stringify(contrast));
  console.log("Contrast passed: " + contrast.map(pair => pair.front + "/" + pair.back + " " + pair.ratio.toFixed(2)).join(", "));

  await click('nav a[href="/app/services"]');
  await contains("retrieved service", "demo", 'table[aria-label="Service catalog"]');
  await until("navigation focuses main content", () => evaluate('document.activeElement === document.querySelector("main")'));
  await checkReflow("Services catalog");
  await click('a[href="/app/services/create/new"]');
  await checkReflow("New service");
  await checkFieldContrast("New service");
  await set("Service ID", "inventory");
  await set("Proxy route", "/inventory");
  await set("Upstream URL", "http://127.0.0.1:" + upstream.address().port);
  await button("Create service");
  await contains("created proxy URL", proxy + "/inventory", ".routing");
  await click('a[href="/app/services"].button');
  await contains("created service", "inventory", 'table[aria-label="Service catalog"]');
  await click('a[aria-label="Open inventory"]');
  await checkReflow("Service details");
  await click('a[href="/app/services/inventory/edit"]');
  await set("Timeout", "3s");
  const configResponse = await operatorRequest(management + "/api/v1/config", "GET", { Authorization: "Bearer " + token });
  const edit = JSON.stringify({ name: "demo", route: "/demo", upstream: "http://127.0.0.1:" + upstream.address().port, timeout: "2s" });
  const concurrentEdit = await operatorRequest(management + "/api/v1/services/demo", "PUT", {
    Authorization: "Bearer " + token, "If-Match": configResponse.headers.etag, "Content-Type": "application/json",
    "Content-Length": Buffer.byteLength(edit),
  }, edit);
  if (concurrentEdit.status !== 200) throw new Error("Synthetic concurrent edit failed");
  await button("Save changes");
  await contains("stale revision", "Configuration revision changed");
  await button("Review latest");
  await button("Keep draft on this revision");
  // Focus the trigger as soon as the saved details mount, before the next
  // animation frame. A delayed navigation callback must not reclaim focus.
  await evaluate(`(() => {
    const observer = new MutationObserver(() => {
      const trigger = document.querySelector(".service-removal button");
      if (!trigger) return;
      observer.disconnect();
      trigger.focus();
      requestAnimationFrame(() => { window.stresswireSmokeDetailsFrame = true; });
    });
    observer.observe(document.querySelector("main"), { childList: true, subtree: true });
  })()`);
  await button("Save changes");
  await contains("saved service timeout", "3s");
  await until("first service details frame", () => evaluate("window.stresswireSmokeDetailsFrame"));
  if (!await evaluate('document.activeElement?.textContent.trim() === "Delete service"')) {
    throw new Error("Navigation stole focus from Delete service");
  }
  await button("Delete service");
  await until("confirmation directs focus to Cancel", () => evaluate('document.activeElement?.textContent.trim() === "Cancel"'));
  await browser.press("Escape");
  await until("confirmation restores focus", () => evaluate('document.activeElement?.textContent.trim() === "Delete service"'));
  await button("Delete service");
  await click("dialog .danger");
  await contains("service removed", "2 services", ".table-footer");

  await click('nav a[href="/app/scenarios"]');
  await click('button[aria-label="Activate outage"]');
  await contains("activated scenario", "Active on demo");
  await click('a[href="/app/scenarios/create/new"]');
  await set("Scenario ID", "second-outage");
  await set("Status code", "502");
  await button("Create scenario");
  await contains("updated scenario catalog", "second-outage", 'table[aria-label="Scenario catalog"]');
  await checkReflow("Scenario catalog");
  await click('button[aria-label="Activate second-outage"]');
  await contains("activation conflict", "This service already has an active scenario");
  await click('a[href="/app/scenarios/outage"]');
  await contains("existing active scenario", "Scenario settings");
  await checkReflow("Scenario editor");
  await click('nav a[href="/app/scenarios"]');
  await click('a[aria-label="Edit scenario second-outage"]');
  await set("Status code", "504");
  await button("Save changes");
  await contains("saved fault status", "HTTP error · 504");
  await click('a[aria-label="Edit scenario second-outage"]');
  await button("Delete scenario");
  await click("dialog .danger");
  await contains("scenario removed", "2 scenarios", ".table-footer");
  await proxied(503);
  await click('nav a[href="/app/traffic"]');
  await contains("live injected request", "HTTP error injected", 'table[aria-label="Traffic events"]');
  await click('table[aria-label="Traffic events"] a[aria-label^="Inspect request"]');
  await contains("request inspector", "Captured revision");
  await checkReflow("Traffic with a selected request");
  await click('a[href$="/details"]');
  await contains("request details", "HTTP 503");
  await checkReflow("Request details");
  if (await evaluate('document.body.textContent.includes("synthetic-secret")')) {
    throw new Error("The browser displayed a sensitive query value");
  }
  await click('nav a[href="/app/scenarios"]');
  await click('button[aria-label="Deactivate outage"]');
  await contains("deactivated scenario", "Inactive on demo");
  await proxied(200);
  await click('nav a[href="/app/configuration"]');
  await contains("revision history", "Scenario deactivated", 'table[aria-label="Revision history"]');
  await checkReflow("Configuration revisions");
  await click('a[href="/app/configuration/yaml"]');
  await checkReflow("YAML transfer");
  await checkFieldContrast("Configuration YAML");
  await set("YAML preview", "services: [}");
  await button("Validate YAML");
  await contains("invalid YAML", "Validation failed");
  const exported = await operatorRequest(management + "/api/v1/config/export", "GET", { Authorization: "Bearer " + token });
  if (exported.status !== 200) throw new Error("Could not export fixture YAML");
  await set("YAML preview", exported.body);
  await button("Validate YAML");
  await contains("valid YAML", "Configuration is valid");
  await button("Import and replace catalog");
  await click("dialog .primary");
  await contains("import confirmation", "Catalog imported");
  await click('nav a[href="/app/settings"]');
  await contains("session settings", "Session expires (UTC)");
  await checkReflow("Settings");
  await exerciseResilience({
    api, browser, button, checkFieldContrast, checkReflow, click, contains, evaluate, select, set, until, scratch,
    screenshotDir: process.env.STRESSWIRE_RESILIENCE_SCREENSHOTS,
  });
  console.log("Console reflow passed at 1440, 1024, 900, 768, and " + [...shellHeights].map(([width, height]) =>
    width + "px (" + height + "px shell)").join(" and ") +
    (browser.zoom ? ", and at 200% Chromium browser zoom (720 CSS px)" : ""));
  const revoked = await api("/browser/session", "DELETE");
  if (revoked.status !== 204) throw new Error("Operator could not expire the isolated browser session");
  await contains("revoked session returns to sign in", "Session expired");
  const nextBootstrap = await api("/browser/bootstrap", "POST");
  if (nextBootstrap.status !== 201) throw new Error("Could not issue a replacement browser code");
  await set("Bootstrap code", JSON.parse(nextBootstrap.body).data.code);
  await button("Start session");
  await contains("session returns to the same route", "Edit test");
  const stopped = once(instance, "exit");
  instance.kill("SIGTERM");
  const [exitStatus] = await stopped;
  if (exitStatus !== 0) throw new Error("Managed instance did not exit cleanly before browser restart check");
  instance = launch();
  await ready();
  await contains("restarted process invalidates the old session", "Session expired");
  const restartBootstrap = await api("/browser/bootstrap", "POST");
  if (restartBootstrap.status !== 201) throw new Error("Could not reconnect after process restart");
  await set("Bootstrap code", JSON.parse(restartBootstrap.body).data.code);
  await button("Start session");
  await click('nav a[href="/app/resilience"]');
  await click('a[href="/app/resilience/history"]');
  await contains("retained execution after process restart", "account-resilience");
  if (await evaluate("localStorage.length !== 0 || sessionStorage.length !== 0 || document.cookie !== ''")) {
    throw new Error("Browser stored persistent session state");
  }
  const screenshotPath = process.env.STRESSWIRE_SCREENSHOT;
  if (screenshotPath) {
    await click('nav a[href="/app/"]');
    await contains("overview", "Recent outcomes");
    await until("chart description", () => evaluate('Boolean(document.getElementById(document.querySelector("svg[aria-describedby]")?.getAttribute("aria-describedby")))'));
    await writeFile(screenshotPath, await browser.screenshot(false));
  }
  console.log(await browser.version());
  await button("End session");
  await contains("browser logout", "Connect to Stresswire");
  if (browserErrors.length) throw new Error("Browser security errors: " + browserErrors.join("; "));
  console.log("Browser smoke passed: embedded styling, login, service and scenario CRUD, stale revisions, activation conflicts, traffic details, deactivation, YAML validate/import, completed run retention across process restart, and logout.");

} finally {
  await browser?.close();
  for (const { proc, done } of children.reverse()) {
    proc.kill("SIGTERM");
    await Promise.race([done, sleep(1500)]);
    if (proc.exitCode === null && proc.signalCode === null) proc.kill("SIGKILL");
  }
  upstream.closeAllConnections();
  upstream.close();
  unpropagated.closeAllConnections();
  unpropagated.close();
  await rm(scratch, { recursive: true, force: true });
}
