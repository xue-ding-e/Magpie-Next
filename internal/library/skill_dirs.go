package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// The CLI and discovery paths can ask for Targets without holding a
// loaded Library. Read just the folder choices, once per file revision.
// A missing library has no overrides. An unreadable one must not redirect
// a write to the default folder.
func savedSkillDirs() (map[string]string, error) {
	savedMu.RLock()
	defer savedMu.RUnlock()
	dirs, err := filememo.ReadNow("library skill folders", path(), func(b []byte) (map[string]string, error) {
		var l struct {
			SkillDirs map[string]string `json:"skillDirs"`
		}
		if b = edit.TrimBOM(b); len(b) == 0 {
			return nil, nil
		}
		err := json.Unmarshal(b, &l)
		return l.SkillDirs, err
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return dirs, err
}

// A distro needs its own links, and indexed stores and LiveAgent have
// files beside their skills that belong to the app.
func (t *Target) localSkillFolder() bool {
	return t.Agent.WSL == "" && !t.indexed() && t.Agent.ID != "liveagent"
}

// Match a plugin to its client before applying the choice. If a file
// occupies the detected folder, open already kept its name for us.
func (t *Target) useSkillDir(dirs map[string]string) {
	if t.Skills != "" && t.localSkillFolder() {
		t.defaultSkills = t.Skills
	}
	if t.defaultSkills == "" {
		return
	}
	if dir := dirs[t.Agent.ID]; dir != "" {
		t.Skills, t.skillDirErr = skillFolder(dir)
		if t.redirectedSkills() {
			t.SkillsAlso = nil
		}
	}
}

func (t *Target) redirectedSkills() bool {
	return t.defaultSkills != "" && t.Skills != t.defaultSkills && !samePlace(t.Skills, t.defaultSkills)
}

// skillFolder accepts the folder containing the skills, including one
// still to be made. Check the existing parents too, following links, so
// the library can never be asked to install its skills into itself.
func skillFolder(dir string) (string, error) {
	d := expand(strings.TrimSpace(dir))
	if !filepath.IsAbs(d) || strings.ContainsAny(d, "\x00\r\n") {
		return "", fmt.Errorf("choose an absolute skills folder or a path under ~/")
	}
	d = filepath.Clean(d)
	for p := d; ; p = filepath.Dir(p) {
		fi, err := os.Stat(p)
		if err == nil {
			if !fi.IsDir() {
				return "", fmt.Errorf("%s is not a folder", p)
			}
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(p) == p {
			return "", err
		}
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			return "", fmt.Errorf("cannot follow %s", p)
		}
	}
	r := realBelow(d)
	if filepath.Dir(r) == r || samePlace(r, realDir(home())) {
		return "", fmt.Errorf("choose a dedicated skills folder under %s", d)
	}
	for _, reserved := range []string{settings.Dir(), provider.CCSwitchSkillsDir()} {
		base := realBelow(reserved)
		if within(r, base) || within(base, r) {
			return "", fmt.Errorf("the skills folder overlaps %s", reserved)
		}
	}
	if _, err := os.Stat(filepath.Join(d, "SKILL.md")); err == nil || strings.EqualFold(filepath.Base(d), "SKILL.md") {
		return "", fmt.Errorf("%s is one skill, choose the folder containing it", d)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return d, nil
}

// SetSkillDir chooses one local agent's user-wide skills folder. An
// empty dir restores detection, including any change in the agent's home.
func SetSkillDir(id, dir string) (*Result, error) {
	if err := checkAgent(id); err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		all, _ := l.targetsAsleep(false)
		i := slices.IndexFunc(all, func(t *Target) bool { return t.Agent.ID == id })
		if i < 0 || all[i].defaultSkills == "" {
			return fmt.Errorf("%s has no configurable local skills folder", id)
		}
		old := all[i]
		next := old.defaultSkills
		if dir != "" {
			d, err := skillFolder(dir)
			if err != nil {
				return err
			}
			next = d
			if err := l.checkSkillFolder(next, all); err != nil {
				return err
			}
			if l.SkillDirs == nil {
				l.SkillDirs = map[string]string{}
			}
			l.SkillDirs[id] = next
		} else {
			delete(l.SkillDirs, id)
		}
		if old.Skills != "" && !onePlace(old.Skills, next) {
			// Applied.Skills belongs to the old folder. The normal sync
			// takes its edits first and records what it put in the new one.
			a := l.applied(id)
			l.movingSkills = &skillMove{old: old, names: a.Skills, router: a.Router}
			a.Skills, a.Router, a.RouterUnnamed = nil, false, 0
		}
		return nil
	})
}

// A folder shared by ordinary agents is handled by the existing twins
// rules. Nesting one inside another would make it look like a skill.
func (l *Library) checkSkillFolder(dir string, all []*Target) error {
	r := realBelow(dir)
	for _, t := range all {
		if t.Agent.WSL != "" {
			continue
		}
		folders := []string{t.Skills}
		if t.redirectedSkills() {
			folders = append(folders, t.defaultSkills)
		}
		for _, folder := range folders {
			if folder == "" {
				continue
			}
			base := realBelow(folder)
			if samePlace(r, base) && t.defaultSkills != "" {
				continue
			}
			if within(r, base) || within(base, r) {
				return fmt.Errorf("the skills folder overlaps %s's folder %s", t.Agent.Name, folder)
			}
		}
	}
	for _, p := range l.Projects {
		for _, tree := range append([]*Project{p}, p.Trees...) {
			for _, rel := range projectSkillsDirs {
				if samePlace(r, realBelow(filepath.Join(tree.Dir, rel))) {
					return fmt.Errorf("%s is a project skills folder", dir)
				}
			}
		}
	}
	return nil
}

type skillMove struct {
	old    *Target
	names  []string
	router bool
}

// Leave a shared folder to its other readers and sweepShared. In a
// private one, retire only the recorded entries still ours after a
// successful delivery. A user's own folders stay exactly where they are.
func (m *skillMove) finish(all []*Target, res *Result) {
	id, dir := m.old.Agent.ID, m.old.Skills
	r := realBelow(dir)
	if samePlace(r, realBelow(sharedSkillsDir())) {
		return
	}
	delivered := false
	for _, t := range all {
		if t.Skills == "" {
			continue
		}
		if samePlace(r, realBelow(t.Skills)) {
			return
		}
		if t.Agent.ID == id {
			delivered = true
		}
	}
	if !delivered || slices.ContainsFunc(res.Problems, func(p Problem) bool {
		return p.Agent == id && (p.What == "skills" || strings.HasPrefix(p.What, "skill:"))
	}) {
		return
	}
	for _, name := range m.names {
		if !nameRe.MatchString(name) {
			continue
		}
		p := filepath.Join(dir, name)
		if !ours(p, name) || !linked(p) && !sameAsLibrary(p, realDir(skillDir(name))) {
			continue
		}
		if err := unlink(p); err != nil {
			res.fail(id, "skill:"+name, err)
		} else {
			res.changed(id)
		}
	}
	if m.router {
		dropStubs(m.old, nil, res)
		dropOldEntries(m.old, "", res)
		if err := os.RemoveAll(routerDir(dir)); err != nil {
			res.fail(id, "skills", err)
		}
	}
}
