package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWSLProbeMarksCodexDesktopRuntime(t *testing.T) {
	if !strings.Contains(wslProbeScript(), "bundled:codex-desktop") {
		t.Fatal("WSL probe does not identify Codex Desktop's bundled runtime")
	}
	d := parseProbe("CodexDesktop", "home:/root\ndir:.codex\nbundled:codex-desktop\n")
	if d == nil || !d.Has["bundled:codex-desktop"] {
		t.Fatalf("bundled runtime marker missing: %+v", d)
	}
	k := wslKindOf("codex")
	if k.found(*d) {
		t.Fatal("Codex Desktop's private WSL home was detected as a user Codex")
	}
	d.Has["bin:codex"] = true
	if !k.found(*d) {
		t.Fatal("a real WSL Codex binary was hidden beside the desktop runtime")
	}
}

func TestConnectCodexTwinsSkipsAndCleansCodexDesktopRuntime(t *testing.T) {
	winHome, _ := codexHome(t, "", "")
	root := t.TempDir()
	cfgPath := filepath.Join(root, "home", "me", ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	undo := FakeWSL(map[string]string{
		"CodexDesktop": "home:/home/me\ndir:.codex\nbundled:codex-desktop\n",
	}, map[string]string{"CodexDesktop": root})
	defer undo()
	if err := codex(winHome).Fields[0].Set("fake/m1"); err != nil {
		t.Fatal(err)
	}
	d := distro{Name: "CodexDesktop", Home: "/home/me", Root: root, Running: true,
		Has:     map[string]bool{"dir:.codex": true, "bundled:codex-desktop": true},
		Gateway: "172.20.0.1", Mirrored: true}
	twin := wslCodex(d)
	if _, err := twin.ConnectHow(); err != nil {
		t.Fatal(err)
	}
	mark := "codex@wsl:CodexDesktop" + codexTwinAutoKey
	stash(map[string]string{mark: "1"})
	// The Windows Codex is connected by the helper's fixture. This round
	// removes the old automatic wiring during the probe cleanup pass.
	ConnectCodexTwins()
	if strings.Contains(readFile(cfgPath), `model_provider = "magpie"`) {
		t.Fatalf("desktop runtime stayed wired:\n%s", readFile(cfgPath))
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cfgPath), "magpie-models.json")); !os.IsNotExist(err) {
		t.Fatalf("desktop catalog was not removed: %v", err)
	}
	if strings.Contains(readFile(cfgPath), "[model_providers.magpie]") {
		t.Fatalf("desktop runtime provider table stayed:\n%s", readFile(cfgPath))
	}
}

func TestConnectCodexTwinsDoesNotCreateCodexDesktopConfig(t *testing.T) {
	winHome, _ := codexHome(t, "", "")
	root := t.TempDir()
	codexDir := filepath.Join(root, "home", "me", ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	undo := FakeWSL(map[string]string{
		"CodexDesktop": "home:/home/me\ndir:.codex\nbundled:codex-desktop\n",
	}, map[string]string{"CodexDesktop": root})
	defer undo()
	if err := codex(winHome).Fields[0].Set("fake/m1"); err != nil {
		t.Fatal(err)
	}
	ConnectCodexTwins()
	if _, err := os.Stat(filepath.Join(codexDir, "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("Codex Desktop's private config was created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexDir, "magpie-models.json")); !os.IsNotExist(err) {
		t.Fatalf("Codex Desktop's private catalog was created: %v", err)
	}
}
