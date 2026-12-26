package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// DSH Next (github.com/xue-ding-e/DSH-Next) runs on ~/.dsh-next, or on
// $DSH_NEXT_HOME when the user customised it, while the upstream app and CLI
// keep ~/.dsh. The dsh row, its library target and the wiring rounds must
// follow DSH Next's home or ticking dsh in magpie puts skills where DSH Next
// never looks.
func TestDshNextDataDirectory(t *testing.T) {
	home := t.TempDir()
	for k, v := range map[string]string{
		"HOME":            home,
		"USERPROFILE":     home,
		"DSH_HOME":        "",
		"DSH_NEXT_HOME":   "",
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
	} {
		t.Setenv(k, v)
	}
	upstream := filepath.Join(home, ".dsh")
	next := filepath.Join(home, ".dsh-next")
	web := filepath.Join(upstream, "profiles", "web", "cordis.patch.yml")
	if err := os.MkdirAll(filepath.Dir(web), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(web, []byte("[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Before DSH Next has run there is only the upstream home.
	if a := dsh(home); a.Dir != upstream {
		t.Fatalf("dsh.Dir without DSH Next = %q, want %q", a.Dir, upstream)
	}

	// Once DSH Next has made its own home, the dsh row is that home.
	desktop := filepath.Join(next, "profiles", "desktop", "cordis.patch.yml")
	if err := os.MkdirAll(filepath.Dir(desktop), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte("[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := dsh(home)
	if a.Dir != next {
		t.Fatalf("dsh.Dir with ~/.dsh-next = %q, want %q", a.Dir, next)
	}
	if a.Path != desktop {
		t.Fatalf("dsh.Path = %q, want DSH Next's desktop profile %q", a.Path, desktop)
	}
	// The wiring round reads the same home.
	if got := dshHome(); got != next {
		t.Fatalf("dshHome() = %q, want %q", got, next)
	}

	// DSH_NEXT_HOME is DSH Next's custom data directory.
	custom := filepath.Join(home, "my-dsh-next")
	t.Setenv("DSH_NEXT_HOME", custom)
	if got := dsh(home).Dir; got != custom {
		t.Fatalf("dsh.Dir with DSH_NEXT_HOME = %q, want %q", got, custom)
	}
	if got := dshHome(); got != custom {
		t.Fatalf("dshHome() with DSH_NEXT_HOME = %q, want %q", got, custom)
	}

	// DSH_HOME still wins: DSH Next sets it for its children and a terminal
	// can point magpie at any dsh home.
	explicit := filepath.Join(home, "explicit-dsh")
	t.Setenv("DSH_HOME", explicit)
	if got := dsh(home).Dir; got != explicit {
		t.Fatalf("dsh.Dir with DSH_HOME = %q, want %q", got, explicit)
	}
	if got := dshHome(); got != explicit {
		t.Fatalf("dshHome() with DSH_HOME = %q, want %q", got, explicit)
	}
}
