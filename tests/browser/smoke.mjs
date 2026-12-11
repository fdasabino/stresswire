import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import http from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const chrome = process.env.STRESSWIRE_CHROME ??
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const scratch = await mkdtemp(join(tmpdir(), "stresswire-c1-browser-"));
const children = [];
let ws;
const upstream = http.createServer((_, res) => res.end("synthetic response"));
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
function operatorRequest(url, method = "GET", headers = {}) {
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
        resolve({ status: response.statusCode, body });
      } catch (error) {
        reject(error);
      }
    });
    request.once("error", reject);
    request.end();
  });
}

function child(exe, args) {
  const proc = spawn(exe, args, { stdio: "ignore" });
  const done = once(proc, "close").catch(() => undefined);
  children.push({ proc, done });
  return proc;
}

try {
  const managementPort = await freePort();
  let proxyPort;
  do { proxyPort = await freePort(); } while (proxyPort === managementPort);
  const management = "http://127.0.0.1:" + managementPort;
  const proxy = "http://127.0.0.1:" + proxyPort;
  const config = join(scratch, "test.yaml");
  await writeFile(config, [
    'server: {listen: "127.0.0.1:' + proxyPort + '"}',
    'services: [{name: demo, route: /demo, upstream: "http://127.0.0.1:' + upstream.address().port + '"}]',
    'scenarios:',
    '  - name: outage',
    '    service: demo',
    '    rules: [{fault: {type: http_error, status: 503}}]',
  ].join("\n"));
  child("./bin/stresswire", ["-config", config, "-db", join(scratch, "stresswire.db"),
    "-management-listen", "127.0.0.1:" + managementPort]);
  await until("management liveness", async () =>
    (await operatorRequest(management + "/api/v1/health")).status === 401);
  const token = (await readFile(join(scratch, "management.token"), "utf8")).trim();
  const bootstrap = await operatorRequest(management + "/api/v1/browser/bootstrap", "POST", {
    Authorization: "Bearer " + token,
  });
  if (bootstrap.status !== 201) {
    throw new Error("Bootstrap endpoint returned HTTP " + bootstrap.status);
  }
  const { data: { code } } = JSON.parse(bootstrap.body);
  const profile = join(scratch, "chrome");
  child(chrome, [
    "--headless", "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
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
  ws = new WebSocket(tab.webSocketDebuggerUrl);
  await Promise.race([once(ws, "open"), sleep(2000).then(() => { throw new Error("DevTools connection timed out"); })]);
  let next = 0;
  const pending = new Map();
  ws.addEventListener("message", (event) => {
    const frame = JSON.parse(event.data);
    pending.get(frame.id)?.(frame);
  });
  async function evaluate(expression) {
    const id = ++next;
    const frame = await new Promise((resolve, reject) => {
      const timeout = setTimeout(() => {
        pending.delete(id);
        reject(new Error("Chrome evaluation timed out"));
      }, 2000);
      pending.set(id, (reply) => { clearTimeout(timeout); pending.delete(id); resolve(reply); });
      ws.send(JSON.stringify({ id, method: "Runtime.evaluate", params: { expression, returnByValue: true } }));
    });
    if (frame.error || frame.result.exceptionDetails) throw new Error("Chrome evaluation failed");
    return frame.result.result.value;
  }
  await until("embedded harness", () => evaluate('document.readyState === "complete" && !!document.querySelector("#session-form")'));
  await evaluate(`document.querySelector("#code").value = ${JSON.stringify(code)}; document.querySelector("#session-form").requestSubmit()`);
  await until("same-origin browser session", () => evaluate('!document.querySelector("#commands").disabled'));
  await until("authenticated SSE", () => evaluate('document.querySelector("#stream-status").textContent === "Stream connected"'));
  await evaluate('document.querySelector("#services").click()');
  await until("retrieved service", () => evaluate('document.querySelector("#result").textContent.includes("\\"demo\\"")'));
  await evaluate('document.querySelector("#scenario").value = "outage"; document.querySelector("#activate").click()');
  await until("scenario activation", () => evaluate('document.querySelector("#result").textContent.includes("\\"revision\\": 2")'));
  const traffic = await fetch(proxy + "/demo/accounts", { signal: AbortSignal.timeout(2000) });
  await traffic.text();
  if (traffic.status !== 503) throw new Error("Activated scenario did not affect the proxy");
  await until("live injected request", () => evaluate('document.querySelector("#event").textContent.includes("\\"fault\\": \\"http_error\\"")'));
  await evaluate('document.querySelector("#logout").click()');
  await until("browser logout", () => evaluate('document.querySelector("#session-status").textContent === "Session ended"'));
  console.log((await (await fetch("http://127.0.0.1:" + port + "/json/version")).json()).Browser);
  console.log("Browser smoke passed: embedded module, one-time code, same-origin session, service retrieval, SSE, scenario activation, injected 503, logout.");
} finally {
  ws?.close();
  for (const { proc, done } of children.reverse()) {
    proc.kill("SIGTERM");
    await Promise.race([done, sleep(1500)]);
    if (proc.exitCode === null && proc.signalCode === null) proc.kill("SIGKILL");
  }
  upstream.closeAllConnections();
  upstream.close();
  await rm(scratch, { recursive: true, force: true });
}
