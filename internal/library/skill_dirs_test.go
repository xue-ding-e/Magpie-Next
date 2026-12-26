package library

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/sessions"
)

// A DSH fork can keep its skills somewhere other than the home the CLI
// uses for configuration and sessions. A fresh read must use that folder
// for both discovery and delivery, including when both DSH homes exist.
func TestSkillDirDSH(t *testing.T) {
	h := sandbox(t)
	next := filepath.Join(h, ".dsh-next")
	write(t, filepath.Join(next, "profiles/desktop/cordis.patch.yml"), "")
	custom := filepath.Join(h, "DSH 工作区", "skills")
	skill(t, filepath.Join(custom, "local"), "local", "Local skill")
	b, err := json.Marshal(map[string]any{"skillDirs": map[string]string{"dsh": custom}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, path(), string(b))
	tg := targetByID("dsh")
	if tg == nil || tg.Skills != custom || tg.Instructions != filepath.Join(next, "AGENTS.md") {
		t.Fatalf("DSH should read skills in %q and instructions in %q, got %+v", custom, next, tg)
	}
	src := filepath.Join(h, "src")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"dsh", "claude"}))
	for _, d := range []string{custom, filepath.Join(h, ".claude/skills")} {
		if _, err := os.Stat(filepath.Join(d, "pdf/SKILL.md")); err != nil {
			t.Error(err)
		}
	}
	for _, d := range []string{".dsh", ".dsh-next"} {
		gone(t, filepath.Join(h, d, "skills/pdf"))
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range v.FoundSkills {
		if f.Name == "local" && slices.Contains(f.Agents, "dsh") {
			return
		}
	}
	t.Fatalf("missing skill from mapped folder: %+v", v.FoundSkills)
}

func TestSkillDirChangeKeepsEdits(t *testing.T) {
	h := sandbox(t)
	auto := filepath.Join(h, ".dsh/skills")
	custom := filepath.Join(h, "fork with spaces", "skills")
	skill(t, filepath.Join(auto, "mine"), "mine", "Leave this here")
	ok(t)(SetSkillHow("dsh", HowCopy))
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"dsh"}))
	notes := filepath.Join(auto, "pdf/notes.md")
	write(t, notes, "edited in the agent")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(notes, later, later); err != nil {
		t.Fatal(err)
	}
	ok(t)(SetSkillDir("dsh", "  ~/fork with spaces/skills  "))
	gone(t, filepath.Join(auto, "pdf"))
	if got := read(t, filepath.Join(auto, "mine/SKILL.md")); got == "" {
		t.Fatal("the user's own folder was removed")
	}
	for _, p := range []string{skillDir("pdf"), filepath.Join(custom, "pdf")} {
		if got := read(t, filepath.Join(p, "notes.md")); got != "edited in the agent" {
			t.Fatalf("edit lost in %s: %q", p, got)
		}
	}
	v, err := Glance(nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(v.Agents, func(a AgentView) bool { return a.ID == "dsh" })
	if i < 0 || v.Agents[i].Skills != custom || v.Agents[i].DefaultSkills != auto || v.Agents[i].SkillDir != custom || v.Agents[i].How != HowCopy {
		t.Fatalf("wrong folder or copy setting in the page: %+v", v.Agents)
	}
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if data, err := json.Marshal(b); err != nil || bytes.Contains(data, []byte("fork with spaces")) {
		t.Fatalf("a local path went into the sync bundle: %s (%v)", data, err)
	}
	ok(t)(Put(b))
	ok(t)(Sync())
	if !ours(filepath.Join(custom, "pdf"), "pdf") {
		t.Fatal("sync lost the mapped copy")
	}
	// A reset detects the current home again, even if DSH Next appeared
	// after the override was saved.
	next := filepath.Join(h, ".dsh-next")
	write(t, filepath.Join(next, "profiles/desktop/cordis.patch.yml"), "")
	ok(t)(SetSkillDir("dsh", ""))
	gone(t, filepath.Join(custom, "pdf"))
	if got := read(t, filepath.Join(next, "skills/pdf/notes.md")); got != "edited in the agent" {
		t.Fatalf("reset did not restore automatic delivery: %q", got)
	}
	if bytes.Contains([]byte(read(t, path())), []byte("skillDirs")) {
		t.Fatal("reset left a pinned folder")
	}
}

func TestSkillDirRejectsUnsafePaths(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, "custom")
	ok(t)(SetSkillDir("claude", dir))
	blocked := filepath.Join(h, "file")
	write(t, blocked, "not a folder")
	skill(t, filepath.Join(h, "one"), "one", "A single skill")
	proj := filepath.Join(h, "project")
	write(t, filepath.Join(proj, "README"), "")
	ok(t)(AddProject(proj))
	for _, bad := range []string{" ", "relative", "~", h, blocked, filepath.Join(blocked, "sub"),
		filepath.Join(h, "one"), filepath.Join(h, "other/SKILL.md"), filepath.Join(proj, ".agents/skills"), filepath.Join(dir, "nested"),
		skillsDir(), filepath.Join(Dir(), "new"), provider.CCSwitchSkillsDir()} {
		if _, err := SetSkillDir("claude", bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	alias := filepath.Join(h, "alias")
	if err := dirLink(Dir(), alias); err == nil {
		if _, err := SetSkillDir("claude", filepath.Join(alias, "not-created")); err == nil {
			t.Error("a link into the library was accepted")
		}
	}
	for _, id := range []string{"", "../dsh", "not-installed", "claude-desktop", "dsh@wsl:Ubuntu"} {
		if _, err := SetSkillDir(id, dir); err == nil {
			t.Errorf("accepted unsupported target %q", id)
		}
	}
	if a := targetByID("claude"); a == nil || a.Skills != dir {
		t.Fatalf("a failed change moved the target: %+v", a)
	}
	// A file replacing the chosen folder never sends a write back to
	// the old place. The user can still reset it.
	write(t, dir, "now a file")
	res, err := CreateSkill("sample", "Try it", []string{"claude"})
	if err != nil || !slices.ContainsFunc(res.Problems, func(p Problem) bool { return p.Agent == "claude" && p.What == "skills" }) {
		t.Fatalf("unavailable mapped folder not reported: %+v %v", res, err)
	}
	auto := filepath.Join(h, ".claude/skills/sample")
	gone(t, auto)
	ok(t)(SetSkillDir("claude", ""))
	if !ours(auto, "sample") || read(t, dir) != "now a file" {
		t.Fatal("reset did not recover from a file at the chosen path")
	}
}

func TestSkillDirRouterAndSharers(t *testing.T) {
	h := sandbox(t)
	old := filepath.Join(h, ".dsh/skills")
	custom := filepath.Join(h, "custom/skills")
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"dsh"}))
	ok(t)(SetSkillRouter(true))
	ok(t)(SetSkillDir("dsh", custom))
	for _, name := range []string{"pdf", RouterSkill} {
		gone(t, filepath.Join(old, name))
		if !routerOurs(filepath.Join(custom, name)) {
			t.Fatalf("missing routed entry %q in the new folder", name)
		}
	}
	ok(t)(SetSkillDir("claude", custom))
	if a := targetByID("claude"); a == nil || !slices.Contains(a.SameSkills, "dsh") {
		t.Fatal("an explicitly shared folder was not treated as one")
	}
	if !stubOf(filepath.Join(custom, "pdf")) {
		t.Fatal("readers of the usual Claude folder suppressed a stub in the custom one")
	}
	ok(t)(SetSkillRouter(false))
	ok(t)(SetSkillDir("dsh", ""))
	if !ours(filepath.Join(custom, "pdf"), "pdf") || !ours(filepath.Join(old, "pdf"), "pdf") {
		t.Fatal("moving one reader took a skill from another")
	}
}

func TestSkillDirOwnConflict(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, "fork/skills")
	skill(t, filepath.Join(dir, "pdf"), "pdf", "My own PDF skill")
	mine := filepath.Join(dir, "pdf/SKILL.md")
	before := read(t, mine)
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"dsh"}))
	res, err := SetSkillDir("dsh", dir)
	if err != nil || !slices.ContainsFunc(res.Problems, func(p Problem) bool { return p.Own && p.Agent == "dsh" }) {
		t.Fatalf("name conflict not reported: %+v %v", res, err)
	}
	if read(t, mine) != before || !ours(filepath.Join(h, ".dsh/skills/pdf"), "pdf") {
		t.Fatal("conflict changed the user's skill or removed the last working entry")
	}
}

// The fork may read only the chosen folder. The upstream client's
// shared-folder shortcut must not suppress a delivery the user asked for.
func TestSkillDirExplicitWithShared(t *testing.T) {
	h := sandbox(t)
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"dsh"}))
	ok(t)(SetSkillsWhere(SkillsInShared))
	custom := filepath.Join(h, "fork", "skills")
	ok(t)(SetSkillDir("dsh", custom))
	p := filepath.Join(custom, "pdf")
	shared := filepath.Join(sharedSkillsDir(), "pdf")
	if !ours(p, "pdf") || !ours(shared, "pdf") {
		t.Fatal("a skill present in the shared folder didn't reach the fork")
	}
	ok(t)(SkillAgents("pdf", nil))
	gone(t, p)
	if !ours(shared, "pdf") {
		t.Fatal("unticking one agent took away the shared skill")
	}
	// OpenCode's additional reader follows the usual Claude folder.
	ok(t)(SetSkillDir("claude", filepath.Join(h, "private", "skills")))
	if a := targetByID("opencode"); a == nil || slices.Contains(a.SkillsAlso, "claude") {
		t.Fatalf("OpenCode reported skills in Claude's private folder: %+v", a)
	}
	ok(t)(SetSkillDir("claude", ""))
	if a := targetByID("opencode"); a == nil || !slices.Contains(a.SkillsAlso, "claude") {
		t.Fatalf("OpenCode lost its default additional folder: %+v", a)
	}
}

// The data directory picked in DSH NEXT can change while a mapping is
// in effect. Only resetting the mapping follows the move for skills.
func TestSkillDirFollowsDesktopOnReset(t *testing.T) {
	h := sandbox(t)
	custom := filepath.Join(h, "private", "skills")
	write(t, filepath.Join(h, ".dsh/skills"), "another tool owns this file")
	ok(t)(SetSkillDir("dsh", custom))
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"dsh"}))
	next := filepath.Join(h, "moved DSH")
	write(t, filepath.Join(next, "profiles/desktop/cordis.patch.yml"), "")
	loc, err := json.Marshal(map[string]string{"home": next})
	if err != nil {
		t.Fatal(err)
	}
	app := sessions.PIDesktopAppData(runtime.GOOS, h)
	write(t, filepath.Join(app, "DSH NEXT/home/desktop-next-location.json"), string(loc))
	ok(t)(Sync())
	if tg := targetByID("dsh"); tg == nil || tg.Skills != custom || tg.Instructions != filepath.Join(next, "AGENTS.md") {
		t.Fatalf("desktop move displaced the skills choice or didn't move instructions: %+v", tg)
	}
	if !ours(filepath.Join(custom, "pdf"), "pdf") || read(t, filepath.Join(h, ".dsh/skills")) != "another tool owns this file" {
		t.Fatal("the chosen folder was ignored or the occupied path was touched")
	}
	ok(t)(SetSkillDir("dsh", ""))
	if !ours(filepath.Join(next, "skills/pdf"), "pdf") {
		t.Fatal("reset missed the desktop app's new home")
	}
	gone(t, filepath.Join(custom, "pdf"))
}

func TestSkillDirKeepsOneClient(t *testing.T) {
	h := sandbox(t)
	traeHere(t, h)
	plugAgents(t, h, traeLocalSrc)
	write(t, filepath.Join(h, ".config/magpie-trae/connection.json"), "{}")
	custom := filepath.Join(h, "local/skills")
	ok(t)(SetSkillDir("trae-cn", custom))
	tg := targetByID("trae-cn")
	if tg == nil || tg.Skills != custom || !slices.Contains(tg.Covers, "trae-local") || targetByID("trae-local") != nil {
		t.Fatalf("a skills choice split a client and its plugin: %+v", tg)
	}
}

// A profile's ID is the whole key. Replacing one path by another of
// the same length must also reach callers that only ask for Targets.
func TestSkillDirOneProfile(t *testing.T) {
	h := sandbox(t)
	root := appdir.HermesHomeIn(h)
	holdCLI(t, h, "hermes")
	write(t, filepath.Join(root, "config.yaml"), hermesConfig)
	cfg := filepath.Join(root, "profiles/coder/config.yaml")
	write(t, cfg, "model:\n  default: kimi-k3\n  provider: moonshot\n")
	ok(t)(CreateSkill("pdf", "Read PDFs", []string{"hermes#coder"}))
	prev := filepath.Join(root, "profiles/coder/skills")
	for _, folder := range []string{"first", "other"} {
		dir := filepath.Join(h, folder)
		ok(t)(SetSkillDir("hermes#coder", dir))
		tg, main := targetByID("hermes#coder"), targetByID("hermes")
		if tg == nil || tg.Skills != dir || tg.MCP == nil || tg.MCP.Path != cfg || main == nil || main.Skills != filepath.Join(root, "skills") {
			t.Fatalf("profile targets after setting %s: %+v, %+v", dir, tg, main)
		}
		if !ours(filepath.Join(dir, "pdf"), "pdf") {
			t.Fatal("missing mapped skill")
		}
		gone(t, filepath.Join(prev, "pdf"))
		gone(t, filepath.Join(main.Skills, "pdf"))
		prev = dir
	}
}
