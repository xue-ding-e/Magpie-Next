// Run with Node's test runner and Playwright on the module path; see README.md.
// #929 (yetone/magpie): with a dozen agents in range, Usage → Sessions' agent
// filter grew wider than the window, so the whole page scrolled sideways and
// the last agent's filter was only reachable by dragging the page itself. A
// menu now replaces the strip. Reach both ends with real clicks, including
// long labels, without moving the page. Check the neighbouring filters and
// the unrelated strips too. English and Chinese, Chromium and WebKit.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const at = (min) => new Date(Date.now() - min * 60e3).toISOString();
// Names that together overflowed the old 866px strip.
const NAMES = ["Trae CN Agent", "Kilo Code Agent", "Pi", "WorkBuddy",
  "DeepSeek Harness Agent", "Claude Code", "Codex", "omp", "OpenCode Agent", "Qoder Code", "ZCode Agent"];
const NARROW = { width: 866, height: 800 };
const WIDE = { width: 1600, height: 800 };

const sess = (agent, name, k) => ({
  agent, id: `${agent}-${k}`, cwd: `/work/${agent}/part${k}`, title: `task ${k} on ${name}`, start: at(20), last: at(10),
  models: [{ model: k ? "m-two" : "m-one", input: 1000, output: 100, cache_read: 500, cache_write: 0, cost: 0.5, priced: true }],
  input: 1000, output: 100, cache_read: 500, cache_write: 0, cost: 0.5, unpriced: 0,
  resume: "x", path: `~/.${agent}/x/${k}.jsonl`, name, icon: "generic",
});

function serve(lang, names) {
  const sessions = names.flatMap((name, i) => [0, 1].map((k) => sess(`ag${i}`, name, k)));
  const agents = Object.fromEntries(names.map((name, i) => [`ag${i}`, name]));
  const state = { agents: [], profiles: [], settings: { lang, theme: "light" } };
  return async (r) => {
    const url = new URL(r.request().url());
    const json = (data) => r.fulfill({ json: data });
    if (url.pathname === "/boot.js") return r.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return r.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/sessions") return json({ sessions, terminal: true, dirs: [] });
    if (url.pathname === "/api/sessions/stats") {
      const today = new Date().toISOString().slice(0, 10);
      const usage = sessions.map((s) => ({ agent: s.agent, cwd: s.cwd, model: s.models[0].model, input: s.input, output: s.output, cache_read: s.cache_read, cache_write: 0, cost: s.cost, priced: true }));
      return json({ from: today, to: today, days: [{ date: today, usage, active: [] }], agents });
    }
    if (url.pathname === "/api/sessions/overview") return json({ count: sessions.length, median: 5000, p90: 15000, days: [1], top: { tokens: [], cost: [], active: [] } });
    if (url.pathname === "/api/sessions/manage") {
      const ids = Object.keys(agents);
      const want = url.searchParams.get("agent");
      const agent = ids.includes(want) ? want : ids[0];
      return json({
        agents: ids.map((id) => ({ agent: id, count: 2, deletable: true, name: agents[id], icon: "generic" })),
        agent, sessions: sessions.filter((s) => s.agent === agent), terminal: true, trash: [], trashDir: "~/magpie/trash/sessions",
      });
    }
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    const body = await fs.readFile(file).catch(() => null);
    await (body ? r.fulfill({ body, contentType }) : r.fulfill({ status: 404, body: "" }));
  };
}

// a box's own sideways overflow, and whether it scrolls sideways at all
const box = (page, sel) => page.locator(sel).evaluate((el) => ({
  scroll: el.scrollWidth, client: el.clientWidth, overflow: getComputedStyle(el).overflowX,
}));
const inside = (page, sel, outer = "#view-usage") => page.locator(sel).evaluate((el, o) => {
  const o1 = document.querySelector(o).getBoundingClientRect();
  const r = el.getBoundingClientRect();
  return r.left >= o1.left - 1 && r.right <= o1.right + 1;
}, outer);

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh"]) {
    test(`${engine}: ${lang}: Usage → Sessions' agent menu keeps long names reachable without scrolling the page`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      const page = await (await browser.newContext({ viewport: NARROW, reducedMotion: "reduce" })).newPage();
      t.after(async () => {
        try { await page.unrouteAll({ behavior: "wait" }); }
        finally { await browser.close(); }
      });
      page.setDefaultTimeout(8000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      // Keep one handler across reloads. A file read for the page
      // being replaced must finish its own route, even on slow WebKit.
      let reply = serve(lang, NAMES);
      await page.route("**/*", (route) => reply(route));
      await page.addInitScript(() => {
        localStorage.setItem("magpie.usageTab", "sessions");
        localStorage.setItem("magpie.sessRange", "all");
        // the Usage page's own 5 s refresh would rebuild the filter between a
        // measurement and the click it measures; one read is enough here
        localStorage.setItem("magpie.usageEvery", "0");
      });
      await page.goto("http://magpie.test/?view=usage");
      const pick = page.locator("#sessAgent");
      const menu = page.locator(".pop.proto-menu.sess-menu");
      const opts = menu.locator(".pm-item .pm-name");
      await pick.waitFor();
      const all = (await pick.innerText()).trim();
      const view = await box(page, "#view-usage");
      assert.ok(view.scroll <= view.client + 1, "a dozen agent names made the page scroll horizontally");
      const open = async () => {
        await pick.click();
        await menu.waitFor();
        const labels = await opts.allInnerTexts();
        assert.equal(labels[0], all);
        assert.deepEqual(labels.slice(1).sort(), [...NAMES].sort(), "all agents are reachable");
        assert(await inside(page, ".pop.proto-menu.sess-menu", "body"), "the menu left the window");
      };
      const press = async (option) => {
        const label = await option.innerText();
        await option.click();
        await menu.waitFor({ state: "detached" });
        await page.waitForFunction((value) => document.querySelector("#sessAgent span")?.textContent === value, label);
        assert.equal(await page.locator("#view-usage").evaluate((e) => e.scrollLeft), 0);
        return label;
      };
      await open();
      const last = await press(opts.last());
      assert(NAMES.includes(last), "clicking the last agent did not select it");
      await open();
      assert.equal(await menu.locator('.pm-item[aria-checked="true"] .pm-name').innerText(), last);
      assert.equal(await press(opts.first()), all);
      await open();
      assert.equal(await press(opts.filter({ hasText: NAMES.at(-1) })), NAMES.at(-1));
      await open();
      assert.equal(await press(opts.first()), all);

      // the picks beside the agent filter stay visible and inside the window
      for (const id of ["#sessModel", "#sessFolder"]) {
        assert(await page.locator(id).isVisible(), `${id} is not visible beside the strip`);
        assert(await inside(page, id), `${id} sits outside the window`);
      }
      await page.locator("#sessModel").click();
      await page.locator(".pop.proto-menu.sess-menu").waitFor();
      await page.keyboard.press("Escape");
      await page.locator("#sessFolder").click();
      await page.locator(".pop.proto-menu.sess-menu").waitFor();
      await page.keyboard.press("Escape");
      await menu.waitFor({ state: "detached" });
      await page.setViewportSize(WIDE);
      await open();
      const wideView = await box(page, "#view-usage");
      assert.ok(wideView.scroll <= wideView.client + 1, "the wide window scrolls the page sideways");
      const widths = await opts.evaluateAll((els) => els.map((el) => [el.clientWidth, el.scrollWidth]));
      assert.ok(widths.every(([room, need]) => room > 0 && need <= room + 1), "an agent name is clipped");
      await page.keyboard.press("Escape");
      await menu.waitFor({ state: "detached" });
      assert.deepEqual(errors, []);

      // one agent: the menu stays hidden, as it was before (#929 changed
      // nothing about when the filter shows)
      reply = serve(lang, NAMES.slice(0, 1));
      await page.reload();
      await page.waitForFunction(() => !document.querySelector("#view-usage").classList.contains("loading") && document.querySelector("#sessStats").childElementCount > 0);
      assert.equal(await page.locator("#sessAgent").isVisible(), false, "one agent in range should leave the agent filter hidden");
      const one = await box(page, "#view-usage");
      assert.ok(one.scroll <= one.client + 1, "one agent in range still scrolls the page sideways");

      // the other strips are untouched: the Usage page's own tab strip and
      // range strip still don't scroll in themselves, and the regions strip
      // and Connect's still do
      reply = serve(lang, NAMES);
      await page.goto("http://magpie.test/?view=usage");
      await pick.waitFor();
      assert.equal((await box(page, "#period")).overflow, "visible", "the Usage page's range strip started scrolling in itself");
      assert.equal((await box(page, "#usageTab")).overflow, "visible", "the Usage page's tab strip started scrolling in itself");
      const others = await page.evaluate(() => {
        const out = {};
        const probe = (classes, host) => {
          const wrap = document.createElement("div");
          if (host) wrap.className = host;
          const el = document.createElement("div");
          el.className = classes;
          el.append(Object.assign(document.createElement("button"), { className: "opt", textContent: "x" }));
          wrap.append(el);
          document.body.append(wrap);
          out[host ? `${classes} in ${host}` : classes] = { overflow: getComputedStyle(el).overflowX, flex: getComputedStyle(el.firstChild).flex };
          wrap.remove();
        };
        probe("segs regions");
        probe("segs", "connect");
        return out;
      });
      assert.equal(others["segs regions"].overflow, "auto", "the regions strip stopped scrolling in itself");
      assert.equal(others["segs regions"].flex, "0 0 auto", "the regions strip's options lost their own width");
      assert.equal(others["segs in connect"].overflow, "auto", "Connect's API strip stopped scrolling in itself");
      assert.equal(others["segs in connect"].flex, "0 0 auto", "Connect's API options lost their own width");
      assert.deepEqual(errors, []);
    });
  }
}