// Run with Node's test runner and Playwright on the module path; see README.md.
// usrname1833: the Skills tab says where the library's skills go, each
// agent's own folder (the default) or ~/.agents/skills too, and a switch
// posts it (in the Skill router part's Advanced). With them there, the
// agents that read that folder (Pi from 0.54, Codex) have every skill:
// their chips are locked on (the library part's list). No select, no
// scroll, no left border, nothing wider than the window, in every
// language and at a phone's width. No backend: the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
// what the bar is under: the tab's Advanced, in the Skill router part,
// folded while every setting in it is its default (jtbbtnt54249 on X)
const openMore = async (page) => {
  const more = page.locator("#view-library .lib-skillmore");
  if (!(await more.evaluate((d) => d.open))) await more.locator("> summary").click();
  await page.locator("#lib-skillhow").waitFor();
};

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/ada";

function server(lang, posts, folders) {
  const st = { shared: false };
  const agent = (id, name) => ({ id, name, icon: "", skills: `${HOME}/.${id}/skills`, defaultSkills: `${HOME}/.${id}/skills`, how: "link" });
  const readers = () => (st.shared ? ["codex", "pi"] : []);
  const lib = () => ({
    dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME, copySkills: false,
    sharedSkills: st.shared, sharedDir: `${HOME}/.agents/skills`,
    agents: folders ? [
      { ...agent("dsh", "DeepSeek Harness"), icon: "deepseek-color", skills: folders.dir || folders.auto, defaultSkills: folders.auto, skillDir: folders.dir },
      { ...agent("claude#test", "Claude Code · test"), icon: "claudecode-color", defaultSkills: HOME + "/.claude-test/skills" },
      { ...agent("claude-desktop", "Claude Desktop"), defaultSkills: undefined },
      { ...agent("pi", "Pi"), defaultSkills: "/other/skills", elsewhere: ["other"] },
    ] : [agent("claude", "Claude Code"), agent("codex", "Codex"), agent("pi", "Pi")],
    instructions: { agents: [] }, servers: [], foundServers: [], projects: [], foundSkills: [],
    skills: folders ? [] : [
      { name: "pdf", description: "Read PDFs", kind: "", agents: ["claude"], always: readers().length ? readers() : undefined },
      { name: "tdd", description: "Tests first", kind: "", agents: ["claude", "pi"], always: readers().length ? readers() : undefined },
    ],
  });
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    // WebKit also routes the object URLs the Library makes for agent icons.
    if (url.protocol === "blob:" || url.protocol === "data:") return route.continue();
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:${!folders?.desktop}};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib() });
    if (url.pathname === "/api/library/skills/choose") return route.fulfill({ json: { dir: folders.choice } });
    if (url.pathname === "/api/library/skills/dir") {
      const b = req.postDataJSON();
      posts.push(b);
      if (b.dir === "relative") return route.fulfill({ status: 400, json: { error: "Choose an absolute path" } });
      folders.dir = b.dir;
      return route.fulfill({ json: { ...lib(), result: { changed: ["dsh"], problems: [] } } });
    }
    if (url.pathname === "/api/library/skills/where") {
      const b = req.postDataJSON();
      posts.push(b);
      st.shared = b.how === "shared";
      return route.fulfill({ json: { ...lib(), result: { changed: ["codex", "pi"], problems: [] } } });
    }
    if (url.pathname === "/api/plugins") return route.fulfill({ json: { plugins: [] } });
    if (url.pathname === "/api/usage/quotas") return route.fulfill({ json: [] });
    if (url.pathname === "/api/groups") return route.fulfill({ json: { groups: [] } });
    if (url.pathname === "/api/providers") return route.fulfill({ json: { providers: [], gateway: { running: true } } });
    if (url.pathname.startsWith("/api/")) return route.fulfill({ json: {} });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

// where the bar's label is on screen: a switch leaves it where it was (a
// pixel's give, for a page scrolled to its foot whose note changed length)
const labelAt = (page) => page.locator("#lib-skillwhere .label").evaluate((e) => Math.round(e.getBoundingClientRect().top));
const press = async (page, loc) => {
  const b = await loc.boundingBox();
  await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
};
const leftBorders = (page, sel) => page.evaluate((sel) => [...document.querySelectorAll(sel)].flatMap((e) => [e, ...e.querySelectorAll("*")])
  .filter((e) => parseFloat(getComputedStyle(e).borderLeftWidth) > 0 && getComputedStyle(e).borderLeftColor !== getComputedStyle(e).borderTopColor)
  .map((e) => e.className), sel);
// what of the bar reaches past the window's right edge
const pastEdge = (page) => page.evaluate(() => [...document.querySelectorAll("#lib-skillwhere, #lib-skillwhere *")]
  .filter((e) => e.getBoundingClientRect().right > document.documentElement.clientWidth + 0.5).map((e) => e.className || e.tagName));

const SHARED = "~/.agents/skills";
const words = {
  en: {
    label: "Put skills in", agents: "Each agent's own folder",
    agentsNote: "Each agent gets the skills ticked for it, in its own folder.",
    sharedNote: "Every skill on here is linked into ~/.agents/skills too: each agent that reads that folder has every skill, whatever is ticked. The files stay in the library.",
    toShared: "Every skill is in ~/.agents/skills now", toAgents: "Skills go to the agents they're ticked for now",
  },
  zh: {
    label: "技能放在", agents: "各 Agent 自己的目录",
    agentsNote: "每个 Agent 只能使用勾选的技能，保存在它自己的目录中。",
    sharedNote: "启用的技能也会链接到 ~/.agents/skills，读取该目录的 Agent 可以使用全部技能，无论是否勾选。文件仍保存在资源库中。",
    toShared: "所有技能现在都在 ~/.agents/skills 里了", toAgents: "技能现在只给勾选的 Agent",
  },
  "zh-TW": {
    label: "技能放在", agents: "各 Agent 自己的目錄",
    agentsNote: "每個 Agent 只能使用勾選的技能，儲存在它自己的目錄中。",
    sharedNote: "啟用的技能也會連結到 ~/.agents/skills，讀取該目錄的 Agent 可以使用全部技能，無論是否勾選。檔案仍儲存在資源庫中。",
    toShared: "所有技能現在都在 ~/.agents/skills 裡了", toAgents: "技能現在只給勾選的 Agent",
  },
  ja: {
    label: "スキルの置き場所", agents: "各エージェントのフォルダ",
    agentsNote: "各エージェントには、チェックしたスキルだけがそのエージェントのフォルダに渡ります。",
    sharedNote: "このコンピュータで有効なスキルはすべて ~/.agents/skills にもリンクされます。このフォルダを読むエージェントは、チェックに関係なくすべてのスキルを使えます。ファイルはライブラリに残ります。",
    toShared: "すべてのスキルが ~/.agents/skills に入りました", toAgents: "スキルはチェックしたエージェントにだけ渡るようになりました",
  },
  de: {
    label: "Skills ablegen in", agents: "Ordner jedes Agenten",
    agentsNote: "Jeder Agent bekommt die für ihn angehakten Skills in seinem eigenen Ordner.",
    sharedNote: "Jeder hier aktive Skill wird auch nach ~/.agents/skills verlinkt: Jeder Agent, der diesen Ordner liest, hat jeden Skill, egal was angehakt ist. Die Dateien bleiben in der Bibliothek.",
    toShared: "Jeder Skill liegt jetzt in ~/.agents/skills", toAgents: "Skills gehen jetzt an die Agenten, für die sie angehakt sind",
  },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": where the library's skills go (usrname1833)", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    const open = async (lang, width, posts) => {
      const ctx = await browser.newContext({ viewport: { width, height: 760 } });
      await ctx.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "skills"); localStorage.setItem("magpie.skillPart", "library"); } catch {} });
      const page = await ctx.newPage();
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      page.on("pageerror", (e) => errors.push(`${lang} at ${width}px: ${e.message}`));
      page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
      await page.route("**/*", server(lang, posts));
      await page.goto("http://magpie.test/");
      await page.locator('button[data-view="library"]').click();
      await page.locator("#view-library .lib-body:not(.lib-skel) .lib-row").first().waitFor();
      return page;
    };
    // the list is the library part; the bar is in the router part's Advanced
    const part = async (page, k) => {
      await page.locator(`#view-library .lib-skillparts .opt[data-seg="${k}"]`).click();
      if (k === "library") await page.locator("#view-library .lib-skill").first().waitFor();
      else await openMore(page);
    };
    const locked = (page, skill) => page.locator("#view-library .lib-skill", { hasText: skill }).locator(".lib-ag.always")
      .evaluateAll((cs) => cs.map((c) => c.dataset.agent).sort());

    for (const lang of Object.keys(words)) {
      for (const width of [900, 400]) {
        await t.test(`${lang} at ${width}px`, async () => {
          const w = words[lang], posts = [];
          const page = await open(lang, width, posts);
          assert.deepEqual(await locked(page, "pdf"), []);
          await part(page, "router");
          const bar = page.locator("#lib-skillwhere");
          assert.equal((await bar.locator(".label").textContent()).trim(), w.label);
          const segs = bar.locator(".segs .opt");
          assert.deepEqual((await segs.allTextContents()).map((s) => s.trim()), [w.agents, SHARED]);
          assert.equal((await bar.locator(".segs .opt.on").textContent()).trim(), w.agents, "each agent's folder is the default");
          assert.equal((await bar.locator(".note").textContent()).trim(), w.agentsNote);
          assert.deepEqual(await pastEdge(page), [], "nothing past the window's edge");
          // at a phone's width the bar is below the fold: scrolled to as a
          // reader does, with the wheel, till its note is in view
          await page.mouse.move(width / 2, 500);
          for (let i = 0; i < 10; i++) {
            const b = await bar.locator(".note").boundingBox();
            if (b.y + b.height <= 740) break;
            await page.mouse.wheel(0, 200);
            await page.waitForTimeout(150);
          }
          const before = await labelAt(page);

          await press(page, segs.nth(1));
          await bar.locator(".segs .opt.on", { hasText: SHARED }).waitFor();
          assert.deepEqual(posts, [{ how: "shared" }]);
          assert.equal((await page.locator("#status").textContent()).trim(), w.toShared);
          const now = page.locator("#lib-skillwhere");
          assert.equal((await now.locator(".note").textContent()).trim(), w.sharedNote);
          assert(Math.abs(await labelAt(page) - before) <= 2, "the switch scrolls nothing");
          assert.deepEqual(await pastEdge(page), [], "nothing past the window's edge");
          // Codex and Pi read ~/.agents/skills: every skill, locked on
          await part(page, "library");
          assert.deepEqual(await locked(page, "pdf"), ["codex", "pi"]);
          assert.deepEqual(await locked(page, "tdd"), ["codex", "pi"]);
          await part(page, "router");

          await press(page, now.locator(".segs .opt").nth(0));
          await page.locator("#lib-skillwhere .segs .opt.on", { hasText: w.agents }).waitFor();
          assert.deepEqual(posts[1], { how: "agents" });
          assert.equal((await page.locator("#status").textContent()).trim(), w.toAgents);
          await part(page, "library");
          assert.deepEqual(await locked(page, "pdf"), []);
          await part(page, "router");

          assert.equal(await page.locator("select").count(), 0, "no native select");
          assert.deepEqual(await leftBorders(page, "#lib-skillwhere"), []);
          await page.context().close();
        });
      }
    }

    // A fork's skills aren't in the detected folder. The editor has to
    // be reachable even before magpie has found or installed any skills.
    for (const [lang, label] of Object.entries({ en: "Skill folders", zh: "技能目录", "zh-TW": "技能目錄", ja: "スキルフォルダ", de: "Skill-Ordner", ko: "Skill 폴더" })) {
      await t.test(lang + " custom skills folder", async () => {
        const desktop = lang === "zh" || lang === "de";
        const ctx = await browser.newContext({ viewport: { width: lang === "en" ? 900 : 400, height: 760 } });
        try {
          await ctx.addInitScript(() => { localStorage.setItem("magpie.libTab", "skills"); });
          const page = await ctx.newPage(), posts = [];
          page.setDefaultTimeout(6000);
          page.setDefaultNavigationTimeout(60000);
          page.on("pageerror", (e) => errors.push(lang + " custom skills folder: " + e.message));
          const auto = HOME + "/.dsh-next/skills", choice = "D:\\工作空间\\" + "long-folder-".repeat(7) + "\\skills";
          await page.route("**/*", server(lang, posts, { desktop, auto, choice }));
          await page.goto("http://magpie.test/");
          await page.locator('button[data-view="library"]').click();
          // The first visit opens Skill router. A returning reader may
          // be in the library part instead, including with no skills.
          if (lang === "en" || lang === "ja") await page.locator('.lib-skillparts .opt[data-seg="library"]').click();
          const folders = page.locator("#view-library .lib-skilldirs");
          await folders.waitFor();
          assert.equal((await folders.getAttribute("aria-label")) || await folders.innerText(), label);
          const list = page.locator("#modal .lib-dirlist"), ed = page.locator("#modal .lib-diredit");
          const edit = async (current) => {
            // The editor can disappear before the modal has handed the
            // page back. Press the button only when it can take the click.
            await page.waitForFunction(() => {
              const b = document.querySelector("#view-library .lib-skilldirs");
              if (!b || b.disabled || !document.querySelector("#modal").hidden) return false;
              const r = b.getBoundingClientRect();
              return b.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
            });
            await press(page, folders);
            await list.waitFor();
            assert.deepEqual(await list.locator(".lib-byagent-row").evaluateAll((rs) => rs.map((r) => r.dataset.agent)), ["dsh", "claude#test"]);
            const row = list.locator('[data-agent="dsh"]');
            assert.equal(await row.locator(".sub").getAttribute("title"), current);
            assert.equal(await row.locator(".lib-tag").count(), current === auto ? 0 : 1);
            assert(await list.evaluate((e) => e.scrollWidth <= e.clientWidth + 1));
            await row.locator("button").click();
            await ed.waitFor();
            assert.equal(await ed.locator(".lib-dirdefault").textContent(), auto);
            assert(await ed.evaluate((e) => e.scrollWidth <= e.clientWidth + 1));
          };
          await edit(auto);
          const input = ed.locator("input"), save = ed.locator(".bar .primary");
          assert(await save.isDisabled());
          assert.equal(await input.getAttribute("placeholder"), auto);
          await input.fill("relative");
          await save.click();
          await ed.locator(".editor-error", { hasText: "Choose an absolute path" }).waitFor();
          assert.equal(await input.inputValue(), "relative");
          const picker = ed.locator(".lib-pair button");
          assert.equal(await picker.count(), desktop ? 1 : 0);
          if (desktop) {
            await picker.click();
            await page.waitForFunction((d) => document.querySelector(".lib-diredit input")?.value === d, choice);
          } else await input.fill(choice);
          await save.click();
          await ed.waitFor({ state: "hidden" });
          await edit(choice);
          assert.equal(await input.inputValue(), choice);
          await ed.locator(".lib-dirreset").click();
          assert.equal(await input.inputValue(), "");
          assert.equal(posts.length, 2, "reset waits for Save");
          await save.click();
          await ed.waitFor({ state: "hidden" });
          await edit(auto);
          assert.deepEqual(posts, [{ agent: "dsh", dir: "relative" }, { agent: "dsh", dir: choice }, { agent: "dsh", reset: true }]);
        } finally { await ctx.close(); }
      });
    }
    assert.deepEqual(errors, []);
  });
}
