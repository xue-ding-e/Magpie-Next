// Run with Node's test runner and Playwright on the module path; see README.md.
// Jerell.OvO on Discord: requests coming in made a routing group
// impossible to edit. Groups now have their own view. Finish an outstanding
// trace read after the reader has scrolled and typed, then update the
// group's quota while its draft is held. Track every layout and scroll.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { scrollStill, settled } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const now = new Date();
const iso = (ms) => new Date(ms).toISOString();
const acct = (n) => ({ id: `acct-${n}`, provider: `prov${n}`, name: `Provider ${n}`, who: `user${n}@example.com`, kind: "account", model: `model-${n}`, known: true, used: 10 * n, plan: "Pro" });
const agentsOf = ["codex", "claude", "opencode", "kimi"];

// a request: from an agent, weighing some accounts, answered by the last
// of them after the others failed (more tries, a longer story)
function req(id, agent, ids, fails) {
  const t0 = now.getTime() - (200 - id) * 1000;
  const order = ids.map(acct);
  const tries = order.slice(0, fails + 1).map((w, i) => ({
    id: w.id, model: w.model, start: iso(t0 + i * 100), done: true, ms: 800,
    ...(i < fails ? { status: 429, fail: "rate", again: true, error: "rate limited, try again later" } : { status: 200 }),
  }));
  return { id, seq: id, time: iso(t0), agent, model: order[0].model, provider: order[0].provider, order, tries, done: true, status: 200, ms: 900 + fails * 800, tokens: 1500 };
}
const first = [req(100, "codex", [1], 0), req(101, "codex", [1, 2], 0)];
const later = [
  req(102, "claude", [3, 4, 5], 2),
  req(103, "opencode", [6, 1, 2, 3], 3),
  req(104, "kimi", [7, 8], 1),
  req(105, "codex", [1, 2, 3, 4, 5, 6], 4),
  req(106, "claude", [2], 0),
  req(107, "opencode", [8, 7, 6, 5, 4], 3),
];

const models = [1, 2, 3].map((n) => ({ id: `prov${n}/model-${n}`, name: `model-${n}`, providerName: `Provider ${n}`, icon: "generic" }));
const groups = {
  models,
  found: true, deciders: [],
  groups: [
    ...Array.from({ length: 14 }, (_, i) => ({
      id: "early-" + i, name: "Earlier group " + i, members: [models[1].id], routing: "order", ready: true,
    })),
    { id: "opus-anywhere", name: "Opus anywhere", members: [models[0].id, models[1].id], routing: "", ready: true },
    { id: "cheap", name: "Cheap", members: [models[2].id], routing: "order", ready: true },
  ],
  pools: [1, 2, 3].map((n) => ({ provider: `prov${n}`, name: `Provider ${n}`, kind: "account", who: ["a", "b"], routing: "", affinity: "" })),
};

for (const g of groups.groups) {
  g.memberInfo = g.members.map((id) => ({ id, ready: true, provider: id.split("/")[0], name: id.split("/")[0] }));
}

function serve(feed) {
  const state = { agents: agentsOf.map((id) => ({ id, name: id[0].toUpperCase() + id.slice(1), path: `/test/${id}`, fields: [] })), profiles: [], settings: { lang: "en", theme: "light" } };
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: 'window.bootPrefs = {lang:"en",theme:"light",web:true};' });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/gateway/trace") {
      const trace = (routes) => json({ mine: true, now: new Date().toISOString(), seq: routes.length ? routes[routes.length - 1].seq : Number(url.searchParams.get("after")), totals: { requests: 0, rerouted: 0, errors: 0 }, routes });
      if (!url.searchParams.get("wait")) return trace(first);
      // the long poll: answered when the test feeds a request
      const r = await new Promise((res) => { feed.next = res; });
      return trace(r);
    }
    if (url.pathname === "/api/gateway/history") return json({ cut: false, days: [], routes: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json(groups);
    if (url.pathname === "/api/providers") return json({ providers: [], excluded: [], gateway: { running: true, window: true, url: "http://127.0.0.1:3999" } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const view = "#view-groups";

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: requests coming in leave the routing groups where they are`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const context = await browser.newContext({ viewport: { width: 1100, height: 760 } });
    const page = await context.newPage();
    page.setDefaultTimeout(5000);
    page.setDefaultNavigationTimeout(60000);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const feed = { next: null };
    await page.route("**/*", serve(feed));
    t.after(async () => {
      if (process.env.ARTIFACT_DIR) {
        await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
        await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-steady.png`) });
      }
      feed.next?.([req(999, "codex", [1], 0)]);
      await browser.close();
    });
    await page.goto("http://magpie.test/?view=routing");
    await page.locator(".rt-req").nth(first.length - 1).waitFor();
    const into = page.locator("#rtToGroups");
    if (await into.isVisible()) await into.click();
    else await page.locator('#nav button[data-view="groups"]').click();
    const row = page.locator('#view-groups .rt-group[data-id="opus-anywhere"]');
    await row.waitFor();
    await page.waitForFunction(() => Array.isArray(quotas));

    // Wheel past the earlier groups and edit the one near the end.
    const dy = await page.locator(view).evaluate((v) => {
      const g = document.querySelector('#view-groups .rt-group[data-id="opus-anywhere"]');
      return Math.round(g.getBoundingClientRect().top - v.getBoundingClientRect().top - v.clientHeight / 2);
    });
    await page.mouse.move(550, 400);
    await page.mouse.wheel(0, dy);
    await scrollStill(page.locator(view));
    const scrolled = await page.locator(view).evaluate((v) => v.scrollTop);
    assert(scrolled > 200, `the view must be scrolled down to the groups (${scrolled})`);
    await row.getByRole("button", { name: "Edit", exact: true }).click();
    const name = page.locator(".rt-gedit input").first();
    await name.focus();
    await name.press("End");
    await page.keyboard.type(" and more");
    const typed = await name.inputValue();
    assert.equal(typed, "Opus anywhere and more");
    // The group below follows the editor's opening animation. Begin
    // measuring live updates only after that animation and scroll finish.
    await settled(page);
    await scrollStill(page.locator(view));

    // Check both the list position and the three landmarks.
    const where = () => page.evaluate((sel) => {
      const v = document.querySelector(sel), vt = v.getBoundingClientRect().top;
      const top = (e) => e.getBoundingClientRect().top - vt;
      const gsec = document.querySelector(".rt-gsec");
      return {
        scrollTop: v.scrollTop,
        inPage: gsec.getBoundingClientRect().top - vt + v.scrollTop,
        onScreen: { head: top(gsec), editor: top(document.querySelector(".rt-gedit")), group: top([...document.querySelectorAll(".rt-group")].pop()) },
      };
    }, view);
    const before = await where();

    // every layout and every scroll while they come, after the page has
    // had its say (these observers and listeners come after the page's):
    // what the reader could see, not only where it ends
    await page.evaluate((sel) => {
      // (to a pixel and a half: WebKit scrolls by whole pixels, the
      // parts above are laid out in fractions of one)
      const v = document.querySelector(sel), ed = () => document.querySelector(".rt-gedit").getBoundingClientRect().top;
      const want = ed();
      window.__moves = [];
      const look = (why) => { const at = ed(); if (Math.abs(at - want) > 1.5) window.__moves.push(`${why}: the editor at ${at}, not ${want}`); };
      window.__ro = new ResizeObserver(() => look("layout"));
      for (const e of [v, ...v.children, ...document.querySelector("#rtGroups").children]) window.__ro.observe(e);
      v.addEventListener("scroll", () => look("scroll"));
    }, view);
    const response = page.waitForResponse((r) => r.url().includes("gateway/trace?") && r.url().includes("wait=1"));
    assert(feed.next, "the long poll was in flight");
    feed.next(later);
    feed.next = null;
    const received = await (await response).json();
    assert.deepEqual(received.routes.map((r) => r.seq), later.map((r) => r.seq), "all pending requests arrived");
    for (const amount of [350, 100]) {
      const cards = ["a", "b"].map((user) => ({
        provider: "prov1", name: "Provider 1", kind: "subscription", user, readAt: iso(Date.now()),
        windows: [{ name: "Credits", amount, limit: 500, unit: "credits", used: amount / 5, resetsAt: iso(Date.now() + 864e5) }],
      }));
      await page.evaluate((cards) => { quotas = cards; }, cards);
      // The groups page checks for quota changes once a second.
      await page.waitForTimeout(1300);
    }
    const moves = await page.evaluate(() => { window.__ro.disconnect(); return window.__moves; });
    const after = await where();
    assert.equal(feed.next, null, "the hidden Routing page kept polling");
    assert.equal(after.scrollTop, before.scrollTop, "the view scrolled while the editor was active");
    for (const k of Object.keys(before.onScreen)) assert(Math.abs(after.onScreen[k] - before.onScreen[k]) <= 1.5, `the ${k} moved: ${JSON.stringify([before, after])}`);
    assert(Math.abs((after.scrollTop - before.scrollTop) - (after.inPage - before.inPage)) < 2, `scrollTop must follow the groups: ${JSON.stringify([before, after])}`);
    assert.deepEqual(moves, [], "the page moved while the requests came");
    // the field kept its focus and what was typed, and goes on taking it
    assert.equal(await name.evaluate((e) => e === document.activeElement), true, "the field lost its focus");
    assert.equal(await name.inputValue(), typed);
    await page.keyboard.type("!");
    assert.equal(await name.inputValue(), typed + "!");
    assert.deepEqual(errors, []);
  });
}
