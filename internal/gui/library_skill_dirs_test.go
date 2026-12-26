package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/testenv"
)

func TestLibrarySkillDirRoutes(t *testing.T) {
	h := sandboxHome(t)
	bin := filepath.Join(h, "bin")
	t.Setenv("PATH", bin)
	testenv.Program(t, filepath.Join(bin, "dsh"), "#!/bin/sh\n")
	if err := os.WriteFile(filepath.Join(bin, "dsh.exe"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(h, ".dsh-next")
	if err := os.MkdirAll(filepath.Join(home, "profiles", "desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(h, "other", "skills")
	mux := http.NewServeMux()
	libraryRoutes(mux, pickFolder{dir: want})
	post := func(action string, body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/library/skills/"+action, bytes.NewReader(b)))
		return w
	}
	check := func(w *httptest.ResponseRecorder, dir, own string) {
		t.Helper()
		var v struct{ Agents []library.AgentView }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("saving a folder: %d %s", w.Code, w.Body)
		}
		i := slices.IndexFunc(v.Agents, func(a library.AgentView) bool { return a.ID == "dsh" })
		if i == -1 || v.Agents[i].Skills != dir || v.Agents[i].DefaultSkills != filepath.Join(home, "skills") || v.Agents[i].SkillDir != own {
			t.Fatalf("the page got the wrong paths: %+v", v.Agents)
		}
	}
	var picked struct{ Dir string }
	w := post("choose", map[string]any{})
	if err := json.Unmarshal(w.Body.Bytes(), &picked); err != nil || picked.Dir != want {
		t.Fatalf("picker returned %s", w.Body)
	}
	check(post("dir", map[string]any{"agent": "dsh", "dir": picked.Dir}), want, want)
	for _, body := range []map[string]any{{"agent": "dsh"}, {"agent": "dsh", "dir": "relative"}, {"agent": "dsh", "dir": want, "reset": true}} {
		if w := post("dir", body); w.Code < 400 {
			t.Errorf("accepted invalid change %+v", body)
		}
	}
	check(post("create", map[string]any{"name": "pdf", "description": "Read PDFs", "agents": []string{"dsh"}}), want, want)
	if _, err := os.Stat(filepath.Join(want, "pdf/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	check(post("dir", map[string]any{"agent": "dsh", "reset": true}), filepath.Join(home, "skills"), "")
	if _, err := os.Stat(filepath.Join(home, "skills/pdf/SKILL.md")); err != nil {
		t.Fatal(err)
	}
}
