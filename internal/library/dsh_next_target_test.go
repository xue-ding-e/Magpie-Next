package library

import (
	"os"
	"path/filepath"
	"testing"
)

// Ticking dsh in the Library gives a skill to DSH Next's home when DSH Next
// has made ~/.dsh-next, even though the upstream ~/.dsh is there too.
func TestDshNextSkillTarget(t *testing.T) {
	h := sandbox(t)
	t.Setenv("DSH_HOME", "")
	t.Setenv("DSH_NEXT_HOME", "")
	next, upstream := filepath.Join(h, ".dsh-next"), filepath.Join(h, ".dsh")
	for _, d := range []string{filepath.Join(next, "profiles", "desktop"), filepath.Join(upstream, "profiles", "web")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tg := targetByID("dsh")
	if tg == nil {
		t.Fatal("dsh is not a library target")
	}
	if tg.Skills != filepath.Join(next, "skills") || tg.Instructions != filepath.Join(next, "AGENTS.md") {
		t.Fatalf("dsh target: skills %q, instructions %q; want DSH Next's %q", tg.Skills, tg.Instructions, next)
	}

	src := filepath.Join(h, "src", "skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"dsh"}))
	if _, err := os.Stat(filepath.Join(next, "skills", "pdf", "SKILL.md")); err != nil {
		t.Errorf("skill not visible to DSH Next: %v", err)
	}
	if _, err := os.Stat(filepath.Join(upstream, "skills", "pdf")); !os.IsNotExist(err) {
		t.Errorf("skill also written to the upstream ~/.dsh: %v", err)
	}
}
