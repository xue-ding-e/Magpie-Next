package provider

import (
	"fmt"
	"slices"

	"github.com/yetone/magpie/internal/settings"
)

func setCodexUltraEffort(ref, level string) (bool, error) {
	p, model, err := splitRef(ref)
	if err != nil {
		return false, err
	}
	if p.ID != "codex" {
		return false, fmt.Errorf("choose a ChatGPT subscription model as codex/model")
	}
	if level != "" {
		levels := p.Efforts(model)
		if !slices.Contains(Levels, level) || !slices.Contains(levels, "ultra") || !slices.Contains(levels, level) {
			return false, fmt.Errorf("%s cannot map Ultra to %q (offered levels: %v)", ref, level, levels)
		}
	}
	key := p.ID + "/" + model
	changed := false
	err = settings.Edit(func(s *settings.Settings) error {
		changed = s.ModelCodexUltraEfforts[key] != level
		if level == "" {
			delete(s.ModelCodexUltraEfforts, key)
		} else {
			if s.ModelCodexUltraEfforts == nil {
				s.ModelCodexUltraEfforts = make(map[string]string)
			}
			s.ModelCodexUltraEfforts[key] = level
		}
		return nil
	})
	return changed && err == nil, err
}
