package sessions

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// #10954: DSH NEXT and DSH Desktop let users relocate their data directory
// outside ~/.dsh via desktop-next-location.json (or DSH_DESKTOP_NEXT_HOME) and
// data-directory/state.json. DshDirIn follows those records while keeping an
// explicit DSH_HOME highest priority.
func TestDshDirInCustomDataDirectory(t *testing.T) {
	home := t.TempDir()
	appData := t.TempDir()
	noEnv := func(string) string { return "" }

	// Default: ~/.dsh
	if got := DshDirIn(runtime.GOOS, home, appData, noEnv); got != filepath.Join(home, ".dsh") {
		t.Fatalf("default = %q", got)
	}

	// DSH_DESKTOP_NEXT_HOME fallback when no location file exists
	nextEnvDir := filepath.Join(home, "env-dsh")
	if got := DshDirIn(runtime.GOOS, home, appData, func(k string) string {
		if k == "DSH_DESKTOP_NEXT_HOME" {
			return nextEnvDir
		}
		return ""
	}); got != nextEnvDir {
		t.Fatalf("DSH_DESKTOP_NEXT_HOME = %q, want %q", got, nextEnvDir)
	}

	// DSH Desktop stable state.json (version 1)
	desktopDir := filepath.Join(home, "desktop-dsh")
	statePath := filepath.Join(appData, "DSH Desktop", "data-directory", "state.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"version":1,"activeHome":"`+filepath.ToSlash(desktopDir)+`","previousHome":null,"generation":2,"updatedAt":"2026-12-21T00:00:00.000Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(runtime.GOOS, home, appData, noEnv); got != desktopDir {
		t.Fatalf("DSH Desktop state.json = %q, want %q", got, desktopDir)
	}

	// DSH NEXT desktop-next-location.json wins over DSH_DESKTOP_NEXT_HOME and default
	nextLocPath := filepath.Join(appData, "DSH NEXT", "home", "desktop-next-location.json")
	if err := os.MkdirAll(filepath.Dir(nextLocPath), 0o700); err != nil {
		t.Fatal(err)
	}
	nextChosen := filepath.Join(home, "moved-next-dsh")
	if err := os.WriteFile(nextLocPath, []byte(`{"home":"`+filepath.ToSlash(nextChosen)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(runtime.GOOS, home, appData, func(k string) string {
		if k == "DSH_DESKTOP_NEXT_HOME" {
			return nextEnvDir
		}
		return ""
	}); got != nextChosen {
		t.Fatalf("DSH NEXT location = %q, want %q", got, nextChosen)
	}

	// Windows drive-letter path in desktop-next-location.json
	if err := os.WriteFile(nextLocPath, []byte(`{"home":"D:\\MyData\\.dsh"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn("windows", home, appData, noEnv); got != `D:\MyData\.dsh` {
		t.Fatalf("Windows DSH NEXT location = %q, want D:\\MyData\\.dsh", got)
	}

	// Explicit DSH_HOME still overrides everything
	explicit := filepath.Join(home, "explicit-dsh")
	if got := DshDirIn("windows", home, appData, func(k string) string {
		if k == "DSH_HOME" {
			return explicit
		}
		return ""
	}); got != explicit {
		t.Fatalf("explicit DSH_HOME = %q, want %q", got, explicit)
	}

	// Relative / invalid location falls through cleanly to DSH Desktop state.json
	if err := os.WriteFile(nextLocPath, []byte(`{"home":"relative/path"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(runtime.GOOS, home, appData, noEnv); got != desktopDir {
		t.Fatalf("invalid next location should fall through to desktop state.json: got %q, want %q", got, desktopDir)
	}
}

// DshDirIn follows an explicit DSH_HOME, then DSH Next's custom data folder
// in DSH_NEXT_HOME, then the ~/.dsh-next DSH Next makes on first run, and
// falls back to ~/.dsh for the upstream CLI and desktop app.
func TestDshDirInDshNext(t *testing.T) {
	getenv := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	home := t.TempDir()
	upstream := filepath.Join(home, ".dsh")
	next := filepath.Join(home, ".dsh-next")

	// No DSH Next data yet: the upstream default.
	if got := DshDirIn("windows", home, "", getenv(nil)); got != upstream {
		t.Fatalf("default = %q, want %q", got, upstream)
	}

	// DSH Next has run here (both folders exist after its migration copy):
	// the folder it actually uses wins over the upstream one.
	for _, d := range []string{filepath.Join(next, "profiles", "desktop"), filepath.Join(upstream, "profiles", "web")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := DshDirIn("windows", home, "", getenv(nil)); got != next {
		t.Fatalf("~/.dsh-next present = %q, want %q", got, next)
	}

	// An explicit DSH_NEXT_HOME, DSH Next's own custom data directory, is
	// followed over the default folder.
	custom := filepath.Join(home, "custom-next")
	if got := DshDirIn("windows", home, "", getenv(map[string]string{"DSH_NEXT_HOME": custom})); got != custom {
		t.Fatalf("DSH_NEXT_HOME = %q, want %q", got, custom)
	}
	// Blank values are unset.
	if got := DshDirIn("windows", home, "", getenv(map[string]string{"DSH_HOME": "  ", "DSH_NEXT_HOME": "\t"})); got != next {
		t.Fatalf("blank variables = %q, want %q", got, next)
	}

	// DSH_HOME, set by DSH Next for its children or by a user launching
	// magpie from a terminal, stays the highest priority.
	explicit := filepath.Join(home, "explicit-dsh")
	if got := DshDirIn("windows", home, "", getenv(map[string]string{"DSH_HOME": explicit, "DSH_NEXT_HOME": custom})); got != explicit {
		t.Fatalf("explicit DSH_HOME = %q, want %q", got, explicit)
	}

	// A file named ~/.dsh-next is not DSH Next's data folder.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, ".dsh-next"), []byte("not a folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn("windows", other, "", getenv(nil)); got != filepath.Join(other, ".dsh") {
		t.Fatalf("~/.dsh-next as a file = %q, want upstream default", got)
	}
}

// Wiring and session discovery can inspect different roots at the same
// time. Reuse paths only, even after the next directory goes away.
func TestDshDirFollowsLiveRoots(t *testing.T) {
	noEnv := func(string) string { return "" }
	home, appData := t.TempDir(), t.TempDir()
	next := filepath.Join(home, ".dsh-next")
	if err := os.Mkdir(next, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(runtime.GOOS, home, appData, noEnv); got != next {
		t.Fatalf("Next = %q, want %q", got, next)
	}
	if err := os.Remove(next); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(runtime.GOOS, home, appData, noEnv); got != filepath.Join(home, ".dsh") {
		t.Fatalf("kept a removed directory: %q", got)
	}

	var wg sync.WaitGroup
	for _, root := range []string{home, t.TempDir()} {
		for _, cfg := range []string{appData, t.TempDir()} {
			wg.Go(func() {
				for range 50 {
					paths := dshPathsFor(root, cfg)
					if paths.next != filepath.Join(root, ".dsh-next") ||
						paths.standard != filepath.Join(root, ".dsh") ||
						paths.nextLocation != filepath.Join(cfg, "DSH NEXT", "home", "desktop-next-location.json") ||
						paths.desktopState != filepath.Join(cfg, "DSH Desktop", "data-directory", "state.json") {
						t.Errorf("paths for %q, %q came from another root", root, cfg)
						return
					}
				}
			})
		}
	}
	wg.Wait()
}
