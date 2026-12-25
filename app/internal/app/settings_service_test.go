package app

import (
	"testing"

	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

func TestSettingsReadingStateAndMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	st, err := store.Open()
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := st.Update(func(cfg *store.Config) {
		cfg.Workspaces = append(cfg.Workspaces, workspace.Workspace{ID: "ws", Name: "notes", LocalPath: dir})
	}); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	core := NewCore(st, nil)
	svc := NewSettingsService(core, "1.2.0")

	info := svc.Get().Data.(Info)
	if info.UIMigrated {
		t.Fatal("fresh config should not be marked migrated")
	}
	if info.Settings.PreviewTheme != "github" || info.Settings.CodeTheme != "github" {
		t.Fatalf("unexpected theme defaults: %+v", info.Settings)
	}

	showAssets := true
	if res := svc.MigrateUIState(UIMigration{
		PreviewTheme:  "vue",
		CodeTheme:     "atom",
		ShowAssetsDir: &showAssets,
		LastDoc:       map[string]string{"ws": "notes/a.md"},
		TreeExpanded:  map[string][]string{"ws": {"docs", "docs/sub"}},
	}); res.Code != 0 {
		t.Fatalf("migrate failed: %+v", res)
	}
	info = svc.Get().Data.(Info)
	if !info.UIMigrated {
		t.Fatal("migration should mark the config")
	}
	if info.Settings.PreviewTheme != "vue" || info.Settings.CodeTheme != "atom" || !info.Settings.ShowAssetsDir {
		t.Fatalf("migration did not copy preferences: %+v", info.Settings)
	}
	if info.LastDoc["ws"] != "notes/a.md" || len(info.TreeExpanded["ws"]) != 2 {
		t.Fatalf("migration did not copy reading state: %+v %+v", info.LastDoc, info.TreeExpanded)
	}

	// A second client (another browser) must not overwrite the shared state.
	if res := svc.MigrateUIState(UIMigration{PreviewTheme: "other"}); res.Code != 0 {
		t.Fatalf("second migrate failed: %+v", res)
	}
	info = svc.Get().Data.(Info)
	if info.Settings.PreviewTheme != "vue" {
		t.Fatalf("second migration overwrote preference: %q", info.Settings.PreviewTheme)
	}

	if res := svc.SetLastDoc("ws", "notes/b.md"); res.Code != 0 {
		t.Fatalf("SetLastDoc: %+v", res)
	}
	if res := svc.SetTreeExpanded("ws", []string{"x", "y", "x", ""}); res.Code != 0 {
		t.Fatalf("SetTreeExpanded: %+v", res)
	}
	info = svc.Get().Data.(Info)
	if info.LastDoc["ws"] != "notes/b.md" {
		t.Fatalf("lastDoc not updated: %+v", info.LastDoc)
	}
	if got := info.TreeExpanded["ws"]; len(got) != 2 || got[0] != "x" || got[1] != "y" {
		t.Fatalf("treeExpanded not cleaned: %+v", got)
	}

	if res := svc.SetLastDoc("ws", ""); res.Code != 0 {
		t.Fatalf("clear lastDoc: %+v", res)
	}
	if res := svc.SetTreeExpanded("ws", nil); res.Code != 0 {
		t.Fatalf("clear treeExpanded: %+v", res)
	}
	info = svc.Get().Data.(Info)
	if _, ok := info.LastDoc["ws"]; ok {
		t.Fatalf("lastDoc should be cleared: %+v", info.LastDoc)
	}
	if _, ok := info.TreeExpanded["ws"]; ok {
		t.Fatalf("treeExpanded should be cleared: %+v", info.TreeExpanded)
	}
}
