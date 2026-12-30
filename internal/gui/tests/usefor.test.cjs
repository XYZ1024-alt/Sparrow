// Run with Node's test runner and Playwright on the module path; see README.md.
// Direct page visibility picker (usefor.js, usefor.go): lets the user tick
// which optional pages (routing, groups, gateway, usage) stay in the sidebar
// while unticked pages wait under "More features".
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = process.env.SPARROW_ASSETS ? path.resolve(process.env.SPARROW_ASSETS) : path.resolve(__dirname, "../assets");
const langs = process.env.LANGS ? process.env.LANGS.split(",") : ["en", "zh"];

const OPTIONAL = ["routing", "groups", "gateway", "usage"];
const ALL = ["providers", "routing", "groups", "gateway", "usage", "plugins"];
const hiddenOf = (w) => {
  if (!w.chosen || w.pages.includes("all")) return [];
  const want = new Set([...w.pages, ...w.shown]);
  return OPTIONAL.filter((v) => !want.has(v) && !w.back.includes(v));
};

const newWorld = (x = {}) => ({ chosen: false, pages: [], shown: [], hintOff: false, back: [], served: 0, wired: false, builtins: [], ...x });

function server(lang, w, posts, { ask = true } = {}) {
  const settings = () => ({
    lang, theme: w.theme || "light", web: w.web, version: "0.1.400", gateway: "http://127.0.0.1:3425", visionModels: [], imageGenModels: [], lanURLs: [],
    useFor: w.pages, useForChosen: w.chosen || undefined, useForShown: w.shown, useForHintOff: w.hintOff || undefined,
    useForHidden: hiddenOf(w), useForBack: w.back, builtins: w.builtins,
  });
  const raw = () => ({ lang, theme: w.theme || "light", useFor: w.pages, useForChosen: w.chosen || undefined, useForShown: w.shown, useForHintOff: w.hintOff || undefined });
  const agents = () => [{ id: "codex", name: "Codex", icon: "generic", path: "/fixture/codex", wired: w.wired, fields: [{ key: "model", label: "model", value: "", options: [{ value: "gpt-5.4", label: "GPT-5.4" }] }] }];
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (d) => route.fulfill({ json: d });
    if (url.pathname === "/boot.js") {
      const boot = { lang, theme: w.theme || "light", web: !!w.web, gateway: !!w.gateway, featuresOff: w.builtins.filter((f) => !f.on).map((f) => f.id), useForHidden: hiddenOf(w), useForBack: w.back, ...(ask ? { useForAsk: !w.chosen && !w.hintOff } : {}) };
      return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = ${JSON.stringify(boot)};` });
    }
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (req.method() === "POST" && url.pathname.startsWith("/api/usefor")) posts.push([url.pathname, req.postDataJSON()]);
    if (url.pathname === "/api/usefor") {
      const body = req.postDataJSON();
      w.pages = body.pages ?? body.goals ?? [];
      w.chosen = true;
      w.hintOff = true;
      w.shown = [];
      w.back = [];
      return json(settings());
    }
    if (url.pathname === "/api/usefor/show") {
      w.shown = [...new Set([...w.shown, ...req.postDataJSON().pages])];
      w.back = w.back.filter((v) => !w.shown.includes(v));
      return json(settings());
    }
    if (url.pathname === "/api/usefor/hint") {
      w.hintOff = true;
      return json(settings());
    }
    if (url.pathname === "/api/state") return json({ agents: agents(), profiles: [], served: w.served, gatewayMode: w.web ? !!w.gateway : undefined, settings: raw() });
    if (url.pathname === "/api/settings") return json(settings());
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [], models: [], pools: [], templates: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/plugin-pages") return json([]);
    if (url.pathname === "/api/plugin-panels") return json([]);
    if (url.pathname === "/api/window/fit") return route.fulfill({ status: 204 });
    if (url.pathname.startsWith("/api/") || url.pathname.startsWith("/_sparrow/")) return json({});
    if (url.host !== "sparrow.test") return route.fulfill({ status: 404, body: "" });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

async function opened(browser, lang, w, { width = 1200, at = "/", ask } = {}) {
  const context = await browser.newContext({ viewport: { width, height: 860 }, reducedMotion: "reduce" });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [], posts = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", server(lang, w, posts, { ask }));
  await page.goto("http://sparrow.test" + at);
  return { context, page, errors, posts };
}

const inNav = (page) => page.evaluate(() => [...document.querySelectorAll("#nav > button[data-view]")].filter((b) => !b.hidden && getComputedStyle(b).display !== "none").map((b) => b.dataset.view));
const pagesOn = (page) => page.locator(".uf-goal.on").evaluateAll((ls) => ls.map((l) => l.dataset.page));

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: user directly ticks which pages to show`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());

    for (const lang of langs) await t.test(lang, async () => {
      const w = newWorld();
      const { context, page, errors, posts } = await opened(browser, lang, w);
      await page.locator(".uf-sheet").waitFor();
      assert.deepEqual(await pagesOn(page), OPTIONAL);
      await page.locator('.uf-goal[data-page="groups"]').click();
      await page.locator('.uf-goal[data-page="usage"]').click();
      assert.deepEqual(await pagesOn(page), ["routing", "gateway"]);
      await page.locator(".uf-sheet .bar .primary").click();
      await page.locator(".uf-sheet").waitFor({ state: "detached" });
      assert.deepEqual(posts, [["/api/usefor", { pages: ["routing", "gateway"] }]]);
      await page.waitForFunction(() => !document.querySelector('#nav button[data-view="usage"]').offsetParent);
      assert.deepEqual(await inNav(page), ["providers", "routing", "gateway", "plugins"]);
      assert.equal(await page.locator(".uf-more-h em").innerText(), "2");

      // Reopen from Settings › General: currently shown pages stay ticked
      await page.evaluate(() => window.show("settings"));
      await page.locator("#useForRow:not([hidden]) button").click();
      await page.locator(".uf-sheet").waitFor();
      assert.deepEqual(await pagesOn(page), ["routing", "gateway"]);
      await page.locator(".uf-sheet .bar button").first().click(); // Select all
      assert.deepEqual(await pagesOn(page), OPTIONAL);
      await page.locator(".uf-sheet .bar .primary").click();
      await page.locator(".uf-sheet").waitFor({ state: "detached" });
      assert.deepEqual(posts.at(-1), ["/api/usefor", { pages: ["all"] }]);
      assert.deepEqual(await inNav(page), ALL);
      assert.deepEqual(errors, []);
      await context.close();
    });
  });
}
