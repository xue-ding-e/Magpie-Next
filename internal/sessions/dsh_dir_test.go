package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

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
	if got := DshDirIn(home, getenv(nil)); got != upstream {
		t.Fatalf("default = %q, want %q", got, upstream)
	}

	// DSH Next has run here (both folders exist after its migration copy):
	// the folder it actually uses wins over the upstream one.
	for _, d := range []string{filepath.Join(next, "profiles", "desktop"), filepath.Join(upstream, "profiles", "web")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := DshDirIn(home, getenv(nil)); got != next {
		t.Fatalf("~/.dsh-next present = %q, want %q", got, next)
	}

	// An explicit DSH_NEXT_HOME, DSH Next's own custom data directory, is
	// followed over the default folder.
	custom := filepath.Join(home, "custom-next")
	if got := DshDirIn(home, getenv(map[string]string{"DSH_NEXT_HOME": custom})); got != custom {
		t.Fatalf("DSH_NEXT_HOME = %q, want %q", got, custom)
	}
	// Blank values are unset.
	if got := DshDirIn(home, getenv(map[string]string{"DSH_HOME": "  ", "DSH_NEXT_HOME": "\t"})); got != next {
		t.Fatalf("blank variables = %q, want %q", got, next)
	}

	// DSH_HOME, set by DSH Next for its children or by a user launching
	// magpie from a terminal, stays the highest priority.
	explicit := filepath.Join(home, "explicit-dsh")
	if got := DshDirIn(home, getenv(map[string]string{"DSH_HOME": explicit, "DSH_NEXT_HOME": custom})); got != explicit {
		t.Fatalf("explicit DSH_HOME = %q, want %q", got, explicit)
	}

	// A file named ~/.dsh-next is not DSH Next's data folder.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, ".dsh-next"), []byte("not a folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DshDirIn(other, getenv(nil)); got != filepath.Join(other, ".dsh") {
		t.Fatalf("~/.dsh-next as a file = %q, want upstream default", got)
	}
}
