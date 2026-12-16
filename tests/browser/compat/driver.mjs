import { execFile } from "node:child_process";
import { mkdir, mkdtemp, symlink, writeFile } from "node:fs/promises";
import { basename, join } from "node:path";
import { promisify } from "node:util";
import { chromium, firefox, webkit } from "playwright";

const run = promisify(execFile);

export async function openCompatibleBrowser(engine, address, errors, scratch) {
  const engines = { chromium, firefox, webkit };
  if (!Object.hasOwn(engines, engine)) throw new Error("Expected chromium, firefox or webkit");
  const options = { headless: true };
  let firefoxHome;
  if (engine === "firefox") {
    const downloadsPath = await mkdtemp(join(scratch, "firefox-downloads-"));
    options.downloadsPath = downloadsPath;
    options.firefoxUserPrefs = {
      "browser.download.folderList": 2,
      "browser.download.dir": downloadsPath,
      "browser.download.useDownloadDir": true,
    };
    if (process.platform === "darwin") {
      // Keep the bundled browser away from macOS-protected user profiles.
      firefoxHome = await mkdtemp(join(scratch, "firefox-home-"));
      await symlink(downloadsPath, join(firefoxHome, "Downloads"), "dir");
      options.env = { ...process.env, CFFIXED_USER_HOME: firefoxHome };
    }
  }
  async function clearFixtureACL() {
    if (firefoxHome) {
      // macOS adds deny-delete ACLs to default folders under this disposable
      // home. Remove only those fixture ACLs, without following symlinks.
      await run("/bin/chmod", ["-R", "-P", "-N", firefoxHome]);
    }
  }
  const desktop = { width: 1440, height: 940 };
  let context, zoomWorker;
  if (engine === "chromium") {
    // A disposable extension uses browser zoom, which changes CSS layout as
    // well as rendering. Device scale and pinch zoom only change rendering.
    const extension = await mkdtemp(join(scratch, "zoom-extension-"));
    await writeFile(join(extension, "manifest.json"), JSON.stringify({
      manifest_version: 3, name: "Stresswire test zoom", version: "1.0", permissions: ["tabs"],
      background: { service_worker: "worker.js" },
    }));
    await writeFile(join(extension, "worker.js"), "chrome.runtime.onInstalled.addListener(() => {});");
    context = await chromium.launchPersistentContext(join(scratch, "zoom-profile"), {
      ...options, channel: "chromium", viewport: null, acceptDownloads: true,
      args: ["--window-size=1440,940", "--disable-extensions-except=" + extension, "--load-extension=" + extension],
    });
    try {
      zoomWorker = context.serviceWorkers()[0] ??
        await context.waitForEvent("serviceworker", { timeout: 5000 });
    } catch (error) {
      await context.close();
      throw error;
    }
  }
  const browser = context?.browser() ?? await engines[engine].launch(options).catch(async error => {
    await clearFixtureACL();
    throw error;
  });
  const page = context ? context.pages()[0] : await browser.newPage({ viewport: desktop, acceptDownloads: true });
  const cdp = await context?.newCDPSession(page);
  page.on("pageerror", () => errors.push("Unhandled browser exception"));
  await page.addInitScript(() => {
    window.stresswireCSPViolations = [];
    window.addEventListener("securitypolicyviolation", event => {
      if (window.stresswireCSPViolations.length >= 10) return;
      const { effectiveDirective, blockedURI } = event;
      const source = /^https?:/.test(blockedURI) ?
        (new URL(blockedURI).origin === location.origin ? new URL(blockedURI).pathname : "external HTTP origin") :
        (/^(blob|data):/.test(blockedURI) ? blockedURI.split(":")[0] : blockedURI);
      // Playwright's WebKit screenshot preparation injects an empty inline
      // style element to synchronize animations. Keep CSP enforcement intact.
      if (window.stresswireScreenshotStyle && effectiveDirective === "style-src-elem" && source === "inline") {
        window.stresswireScreenshotStyle = false;
        return;
      }
      window.stresswireCSPViolations.push(effectiveDirective + " (" + source + ")");
    });
  });
  const local = new URL(address).origin;
  await page.route("**/*", route => new URL(route.request().url()).origin === local ? route.continue() : route.abort());
  await page.goto(address, { waitUntil: "load" });
  return {
    evaluate: expression => page.evaluate(expression),
    press: key => page.keyboard.press(key),
    resize: (width = desktop.width, height = desktop.height) => cdp ?
      cdp.send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false }) :
      page.setViewportSize({ width, height }),
    zoom: zoomWorker && (async factor => {
      await cdp.send("Emulation.clearDeviceMetricsOverride");
      return zoomWorker.evaluate(async ({ factor, url }) => {
        const [tab] = await chrome.tabs.query({ url });
        await chrome.tabs.setZoom(tab.id, factor);
        return chrome.tabs.getZoom(tab.id);
      }, { factor, url: new URL(page.url()).origin + "/*" });
    }),
    screenshot: async fullPage => {
      if (engine !== "webkit") return page.screenshot({ fullPage });
      await page.evaluate(() => { window.stresswireScreenshotStyle = true; });
      try {
        return await page.screenshot({ fullPage });
      } finally {
        await page.evaluate(() => new Promise(resolve => {
          setTimeout(() => { window.stresswireScreenshotStyle = false; resolve(); }, 0);
        }));
      }
    },
    version: async () => {
      for (const item of await page.evaluate(() => window.stresswireCSPViolations)) {
        // The app has no favicon. A browser-generated request for the default
        // icon is expected to be blocked by img-src's default-src fallback.
        if (item === "img-src (/favicon.ico)") continue;
        errors.push("Browser CSP violation: " + item);
      }
      return `Playwright ${engine}/${browser.version()}`;
    },
    downloadInto: async path => {
      await mkdir(path, { recursive: true });
      page.on("download", async download => {
        try {
          const filename = basename(download.suggestedFilename());
          await download.saveAs(join(path, filename));
        } catch { errors.push("Could not save an authenticated download"); }
      });
    },
    close: async () => {
      try { await (context ?? browser).close(); }
      finally { await clearFixtureACL(); }
    },
  };
}
