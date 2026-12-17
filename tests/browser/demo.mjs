// Exercise the packaged demo through the existing authenticated console.
import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import http from "node:http";
import { once } from "node:events";
import { mkdtemp, mkdir, readFile, readdir, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { promisify } from "node:util";

const { chromium } = createRequire(new URL("./compat/package.json", import.meta.url))("playwright");
const binary = resolve(process.env.STRESSWIRE_BINARY || "./bin/stresswire");
const capture = process.env.STRESSWIRE_CAPTURE_DIR;
const browser = await chromium.launch({ channel: process.env.STRESSWIRE_BROWSER_ENGINE === "chromium" ? undefined : "chrome" });

async function demo(id) {
  const root = await mkdtemp(join(tmpdir(), "demo test "));
  const proc = spawn(binary, ["demo", "--case", id, "--console", "--json", "run.json", "--junit", "run.xml"],
    { cwd: root, env: { ...process.env, TMPDIR: root } });
  const exit = once(proc, "exit");
  let log = "";
  proc.stderr.on("data", data => { log += data; });
  try {
    for (let i = 0; i < 200 && !log.includes("Open Run history"); i++) {
      assert.equal(proc.exitCode, null, log);
      await sleep(50);
    }
    const match = /--management (127\.0\.0\.1:\d+) --token-file '([^']+)'/.exec(log);
    assert(match && !log.includes("One-time code"), "expected credential-free renewal instructions");
    const [, management, file] = match;
    const base = "http://" + management;
    const token = (await readFile(file, "utf8")).trim();
    assert(!log.includes(token));
    const report = JSON.parse(await readFile(join(root, "run.json"), "utf8"));
    assert.equal(report.state, id === "outage" ? "passed" : "inconclusive");
    assert.equal(report.cleanup, "released");
    for (const suffix of ["", "/junit"]) {
      const url = base + "/api/v1/test-runs/" + report.id + "/report" + suffix;
      const [r] = await once(http.get(url, { signal: AbortSignal.timeout(3000) }), "response");
      r.resume();
      assert.equal(r.statusCode, 401);
    }
    for (const [layout, width, height] of [["desktop",1440,960], ["compact",390,844]]) {
      const { stdout } = await promisify(execFile)(binary, ["ui","--no-open","--management",management,"--token-file",file]);
      const code = stdout.trim().split(" ").at(-1);
      const page = await browser.newPage({ viewport: { width, height } });
      page.setDefaultTimeout(8000);
      const link = path => page.locator('a[href="/app' + path + '"]:visible').first().click();
      const shot = async name => {
        await page.evaluate(async () => { await document.fonts.ready; window.scrollTo(0,0); });
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
        const html = await page.content();
        assert(!html.includes(token) && !html.includes(code));
        if (capture) {
          await mkdir(capture, { recursive: true });
          await page.screenshot({path:join(capture,layout+"-"+name+".png"), fullPage:true, animations:"disabled"});
        }
      };
      await page.goto(base + "/app/");
      await page.getByLabel("Bootstrap code").fill(code);
      await page.keyboard.press("Enter");
      await page.getByText("Connected").first().waitFor();
      await link("/resilience");
      await link("/resilience/history");
      await page.getByRole("link", {name:"Open run "+report.id,exact:true}).waitFor();
      if (id === "outage") await shot("history");
      await link("/resilience/runs/"+report.id);
      await page.getByRole("button",{name:"Download JSON"}).waitFor();
      await shot(id);
      for (const [name, ext] of [["JSON","json"],["JUnit","xml"]]) {
        const ready = page.waitForEvent("download");
        await page.getByRole("button",{name:"Download "+name}).click();
        const body = await readFile(await (await ready).path(),"utf8");
        const original = await readFile(join(root,"run."+ext),"utf8");
        if (ext === "json") assert.deepEqual(JSON.parse(body), report);
        else assert.equal(body, original);
      }
      await page.close();
      console.log(layout, id, "authenticated history, report, JSON and JUnit passed");
    }
  } finally {
    if (proc.exitCode === null) proc.kill("SIGINT");
    const timer = setTimeout(() => proc.kill("SIGKILL"), 15000);
    const [status] = await exit;
    clearTimeout(timer);
    const residue = (await readdir(root)).filter(name => !["run.json","run.xml"].includes(name));
    await rm(root,{recursive:true,force:true});
    assert.deepEqual(residue,[]);
    assert.equal(status,130);
  }
}

try {
  await demo("outage");
  await demo("missing-context");
} finally {
  await browser.close();
}
