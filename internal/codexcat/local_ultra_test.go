package codexcat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

func TestLocalCatalogOverridesOnlyUltra(t *testing.T) {
	const levels = `[{"effort":"low"},{"effort":"xhigh"},{"effort":"max"},{"effort":"ultra"}]`
	v1Home(t, `{"models":[{"slug":"gpt-6.2-sol","multi_agent_reasoning_effort":"xhigh","supported_reasoning_levels":`+levels+`}]}`)
	if err := os.MkdirAll(filepath.Dir(settings.Path()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Path(), []byte(`{"modelCodexUltraEfforts":{"codex/gpt-6.2-sol":"max"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	ms := []catalog.Model{{ID: "codex/gpt-6.2-sol", Efforts: []string{"low", "xhigh", "max", "ultra"}}}
	var list struct{ Models []map[string]json.RawMessage }
	if err := json.Unmarshal(CatalogAt(ms, "low"), &list); err != nil || len(list.Models) != 1 {
		t.Fatalf("catalog: %v, %d entries", err, len(list.Models))
	}
	entry := list.Models[0]
	if got := string(entry["multi_agent_reasoning_effort"]); got != `"max"` {
		t.Fatalf("Ultra mapped to %s, want max", got)
	}
	var offered []level
	if err := json.Unmarshal(entry["supported_reasoning_levels"], &offered); err != nil || len(offered) != 4 || offered[1].Effort != "xhigh" {
		t.Fatalf("explicit xhigh lost: %s", entry["supported_reasoning_levels"])
	}
}

func TestLocalUltraRefreshAndReset(t *testing.T) {
	v1Home(t, `{"models":[]}`)
	entry := func(slug string) map[string]any {
		return map[string]any{"slug": slug, "supported_reasoning_levels": []level{{Effort: "xhigh"}, {Effort: "max"}, {Effort: "ultra"}}, "multi_agent_version": "v1", "default_reasoning_level": "xhigh"}
	}
	sol, astra, relay := entry("gpt-6.2-sol"), entry("gpt-6.2-astra"), entry("other/gpt-6.2-sol")
	sol["multi_agent_reasoning_effort"] = "xhigh"
	entries := []any{sol, astra, relay}
	before, _ := json.Marshal(entries)
	s := settings.Load()
	s.ModelCodexUltraEfforts = map[string]string{"codex/gpt-6.2-sol": "max", "codex/gpt-6.2-astra": "max"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	LocalUltra(entries)
	LocalUltra(entries)
	if sol["multi_agent_reasoning_effort"] != "max" || astra["multi_agent_reasoning_effort"] != "max" || relay["multi_agent_reasoning_effort"] != nil {
		t.Fatalf("refreshed: %+v", entries)
	}
	s.ModelCodexUltraEfforts = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	LocalUltra(entries)
	after, _ := json.Marshal(entries)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("reset: %s, want %s", after, before)
	}
}
