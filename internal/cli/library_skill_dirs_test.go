package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibrarySkillDir(t *testing.T) {
	projectSandbox(t)
	call := func(args ...string) string {
		t.Helper()
		out, err := runOut(t, append([]string{"library", "skill"}, args...)...)
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		return out
	}
	h := os.Getenv("HOME")
	auto, custom := filepath.Join(h, ".claude/skills"), filepath.Join(h, "fork/skills")
	if out := call("dir"); !strings.Contains(out, auto) {
		t.Fatalf("automatic folder missing: %s", out)
	}
	call("dir", "claude", "~/fork/skills")
	call("agents", "pdf", "claude")
	if _, err := os.Stat(filepath.Join(custom, "pdf/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if out := call("dir", "claude"); !strings.Contains(out, custom) || !strings.Contains(out, auto) {
		t.Fatalf("custom or default path missing: %s", out)
	}
	if err := libraryCmd([]string{"library", "skill", "dir", "claude", "--typo"}); err == nil {
		t.Fatal("accepted a flag as a folder")
	}
	call("dir", "claude", "--default")
	if _, err := os.Stat(filepath.Join(auto, "pdf/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(custom, "pdf")); !os.IsNotExist(err) {
		t.Fatalf("left the previous entry: %v", err)
	}
}
