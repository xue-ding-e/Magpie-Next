// Run with Node's test runner and Playwright on the module path; see README.md.
// cwfox67 on X: a manual group should stay under the pointer while the
// gateway is busy. Since groups moved off Routing, only the outstanding
// long poll can complete on this page. The live updates that still redraw
// the card are its accounts' quotas. Exercise both, then actually press
// the card under the pointer. Run on a phone and a desktop, in both engines.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const fs = require("node:fs/promises");
const path = require("node:path");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const now = Date.now(), iso = (ms) => new Date(ms).toISOString();
const seat = { id: "codex@me", provider: "codex", name: "ChatGPT", who: "me@example.com", kind: "account", model: "gpt-6.1-sol", known: true, plan: "Pro" };
const prompt = (n) => ({ window: 272000, tokens: 90000 + n * 8000, counted: true, turns: n, parts: [
  { kind: "system", tokens: 9000, items: [{ name: "prompt", tokens: 9000 }] },
  { kind: "files", tokens: 30000 + n * 4000, items: Array.from({length: 1 + (n % 5)}, (_, i) => ({ name: "/work/f" + i + ".js", tag: "read", tokens: 3000 })) },
  { kind: "chat", tokens: 19000 + n * 2000, items: [{ name: "turn", tag: "turns", n, tokens: 19000 + n * 2000 }] } ] });
function req(id, step) {
  const t0 = now - (400 - id) * 1000, done = step === "done";
  return { id, seq: id * 10 + ({ start: 0, read: 1, done: 2 })[step], time: iso(t0), agent: "codex", session: "019a-session", model: "gpt-6.1-sol", provider: "codex",
    order: [seat], tries: [{ id: seat.id, model: seat.model, start: iso(t0), done, ...(done ? { status: 200, ms: 4000 } : {}) }],
    done, ...(done ? { status: 200, ms: 4000, tokens: 2000, cost: 0.05, priced: true, usage: [{ in: 3000, cache_read: 87000, out: 400 }] } : {}),
    ...(step === "start" ? {} : { prompt: prompt(id - 100) }) };
}
const first = [101, 102, 103].map((i) => req(i, "done"));
const models = [{ id: "a/sol", name: "sol", providerName: "A", icon: "generic" }, { id: "b/flash", name: "flash", providerName: "B", icon: "generic" }];
const base = { members: ["a/sol", "b/flash"], ready: true, memberInfo: [{ id: "a/sol", provider: "a", name: "A", ready: true }, { id: "b/flash", provider: "b", name: "B", ready: true }], offers: [], shared: [] };
const groups = { models, pools: [], deciders: [], found: true, groups: [{ ...base, id: "hand", name: "Hand", routing: "manual", pick: "a/sol", picked: "a/sol" }, { ...base, id: "auto", name: "Auto", routing: "order" }] };
function serve(feed) {
  const state = { agents: [{ id: "codex", name: "Codex", path: "/test/codex", fields: [] }], profiles: [], settings: { lang: "en", theme: "light" } };
  return async (route) => {
    const url = new URL(route.request().url()); const json = (d) => route.fulfill({ json: d });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: 'window.bootPrefs = {lang:"en",theme:"light",web:true};' });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/gateway/trace") {
      const trace = (routes) => json({ mine: true, now: new Date().toISOString(), seq: routes.length ? routes[routes.length - 1].seq : Number(url.searchParams.get("after")), totals: { requests: 0, rerouted: 0, errors: 0 }, routes });
      if (!url.searchParams.get("wait")) return trace(first);
      return trace(await new Promise((res) => { feed.next = res; }));
    }
    if (url.pathname === "/api/gateway/history") return json({ cut: false, days: [], routes: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json(groups);
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true, url: "http://127.0.0.1:3999" } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const ct = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file).catch(() => ""), contentType: ct });
  };
}
for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: a group under the pointer stays put as requests come in`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const [w, h] of [[420, 760], [1100, 760]]) {
      await t.test(`${w}x${h}`, async () => {
        const context = await browser.newContext({ viewport: { width: w, height: h } });
        const page = await context.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        const feed = {};
        await page.route("**/*", serve(feed));
        await page.goto("http://magpie.test/?view=routing");
        await page.locator(".rt-req").nth(first.length - 1).waitFor();
        const into = page.locator("#rtToGroups");
        if (await into.isVisible()) await into.click();
        else await page.locator('#nav button[data-view="groups"]').click();
        const group = page.locator('#view-groups .rt-group[data-id="hand"]');
        await group.waitFor();
        await page.waitForFunction(() => Array.isArray(quotas));
        const update = async (amount) => {
          const line = group.locator(".rt-gquota").first();
          const old = await line.count() ? await line.innerText() : "";
          const cards = ["first", "second"].map((user) => ({
            provider: "a", name: "A", kind: "subscription", icon: "generic", user, plan: "Pro", readAt: iso(Date.now()),
            windows: [{ name: "Credits", amount, limit: 500, unit: "credits", used: 100 * amount / 500, resetsAt: iso(Date.now() + 864e5) }],
          }));
          await page.evaluate((cards) => { quotas = cards; }, cards);
          await page.waitForFunction((old) => {
            const line = document.querySelector('#view-groups .rt-group[data-id="hand"] .rt-gquota');
            return line && line.innerText && line.innerText !== old;
          }, old);
        };
        await update(400);
        await group.scrollIntoViewIfNeeded();
        const b = await group.boundingBox();
        const point = { x: b.x + 40, y: b.y + 10 };
        await page.mouse.move(point.x, point.y);
        const held = async () => {
          const card = await group.boundingBox();
          assert(Math.abs(card.y - b.y) <= 1.5, "the card moved from " + b.y + " to " + card.y);
          assert(await group.evaluate((g, p) => g.contains(document.elementFromPoint(p.x, p.y)), point), "the manual group left the pointer");
        };
        await held();
        // Complete the poll held when the reader changed pages. The
        // hidden Routing page must not start another until it is visible.
        const pending = page.waitForResponse((r) => r.url().includes("gateway/trace?") && r.url().includes("wait=1"));
        const rows = [];
        for (let id = 104; id < 112; id++) for (const step of ["start", "read", "done"]) rows.push(req(id, step));
        assert(feed.next, "Routing requested its next trace");
        feed.next(rows);
        feed.next = null;
        assert.deepEqual((await (await pending).json()).routes.map((r) => r.seq), rows.map((r) => r.seq));
        for (const amount of [350, 250, 150, 50]) {
          await update(amount);
          await held();
        }
        assert.equal(feed.next, null, "the hidden trace kept polling");
        await page.mouse.click(point.x, point.y);
        await page.locator("#view-groups .rt-gedit").waitFor();
        assert.deepEqual(errors, []);
        await context.close();
      });
    }
  });
}
