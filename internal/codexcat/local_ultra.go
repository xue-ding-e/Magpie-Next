package codexcat

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/settings"
)

const originalUltra = "magpie_original_ultra"

// LocalUltra applies personal choices only to catalogs written for local
// Codex clients. A managed file can be refreshed before the backend answers,
// so each override carries the original field (including its absence).
func LocalUltra(entries []any) {
	picks := settings.Shared().ModelCodexUltraEfforts
	for _, entry := range entries {
		switch m := entry.(type) {
		case map[string]any:
			if orig, ok := m[originalUltra].(map[string]any); ok {
				if v, exists := orig["effort"]; exists {
					m["multi_agent_reasoning_effort"] = v
				} else {
					delete(m, "multi_agent_reasoning_effort")
				}
				delete(m, originalUltra)
			}
			slug, _ := m["slug"].(string)
			key := slug
			if !strings.Contains(slug, "/") {
				key = "codex/" + slug
			}
			pick := picks[key]
			if !ChatGPTOwn(key) || pick == "" {
				continue
			}
			// Backend and assembled entries can use different Go slice types
			// for the same JSON array.
			raw, err := json.Marshal(m["supported_reasoning_levels"])
			var levels []level
			if err != nil || json.Unmarshal(raw, &levels) != nil || !ultraTakes(levels, pick) {
				continue
			}
			orig := map[string]any{}
			if v, exists := m["multi_agent_reasoning_effort"]; exists {
				orig["effort"] = v
			}
			m[originalUltra] = orig
			m["multi_agent_reasoning_effort"] = pick
		case *model:
			if m.OriginalUltra != nil {
				m.AgentsEffort, _ = (*m.OriginalUltra)["effort"].(string)
				m.OriginalUltra = nil
			}
			if pick := picks[m.Slug]; ChatGPTOwn(m.Slug) && pick != "" && ultraTakes(m.Efforts, pick) {
				orig := map[string]any{}
				if m.AgentsEffort != "" {
					orig["effort"] = m.AgentsEffort
				}
				m.OriginalUltra = &orig
				m.AgentsEffort = pick
			}
		}
	}
}

func ultraTakes(levels []level, pick string) bool {
	has := func(want string) bool {
		return slices.ContainsFunc(levels, func(l level) bool { return l.Effort == want })
	}
	return pick != "ultra" && has("ultra") && has(pick)
}
