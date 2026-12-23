package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeNote(t *testing.T, root, rel string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("# "+rel), 0o644); err != nil {
		t.Fatal(err)
	}
}

func childNames(n TreeNode) []string {
	out := make([]string, 0, len(n.Children))
	for _, c := range n.Children {
		out = append(out, c.Name)
	}
	return out
}

func TestTreeOrderPersistsInRootConfigAndAppliesToTree(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "a.md")
	writeNote(t, root, "b.md")
	writeNote(t, root, "docs/z.md")
	writeNote(t, root, "docs/y.md")

	if err := SetTreeOrder(root, "", []string{"b.md", "a.md", "docs"}); err != nil {
		t.Fatal(err)
	}
	if err := SetTreeOrder(root, "docs", []string{"docs/z.md", "docs/y.md"}); err != nil {
		t.Fatal(err)
	}

	tree, err := BuildTree(root, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childNames(tree), ","); got != "b,a,docs" {
		t.Fatalf("root order = %s, want b,a,docs", got)
	}
	docs := tree.Children[2]
	if got := strings.Join(childNames(docs), ","); got != "z,y" {
		t.Fatalf("docs order = %s, want z,y", got)
	}
	// The config file is hidden from the tree.
	for _, c := range tree.Children {
		if c.Name == ConfigFileName || c.Name == LegacyConfigFileName {
			t.Fatalf("config file should not be listed in the tree")
		}
	}

	raw, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		t.Fatalf("config file was not written: %v", err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("config is not valid json: %v\n%s", err, raw)
	}
	if got := strings.Join(cfg.TreeOrder[""], ","); got != "b.md,a.md,docs" {
		t.Fatalf("saved root order = %s", got)
	}
	if got := strings.Join(cfg.TreeOrder["docs"], ","); got != "z.md,y.md" {
		t.Fatalf("saved docs order = %s", got)
	}

	// The config lives inside .mdgn/, the app-owned directory that Git already
	// ignores, so reordering must not leave anything for the next commit.
	if err := EnsureGitignore(root); err != nil {
		t.Fatal(err)
	}
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(gi), ".mdgn/") {
		t.Fatalf(".gitignore must ignore .mdgn/:\n%s", gi)
	}
	if !strings.HasPrefix(ConfigPath(root), filepath.Join(root, MdgnDir)+string(filepath.Separator)) {
		t.Fatalf("config path %s should live inside %s", ConfigPath(root), MdgnDir)
	}
}

func TestLegacyRootConfigMigratesIntoMdgn(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "a.md")
	writeNote(t, root, "b.md")
	legacy := `{"version":1,"treeOrder":{"":["b.md","a.md"]}}`
	if err := os.WriteFile(legacyConfigPath(root), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	tree, err := BuildTree(root, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childNames(tree), ","); got != "b,a" {
		t.Fatalf("legacy order = %s, want b,a", got)
	}
	if _, err := os.Stat(legacyConfigPath(root)); !os.IsNotExist(err) {
		t.Fatalf("legacy root config should be removed after migration")
	}
	raw, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		t.Fatalf("migrated config was not written: %v", err)
	}
	if !strings.Contains(string(raw), "b.md") {
		t.Fatalf("migrated config lost the order: %s", raw)
	}
}

func TestTreeOrderLeavesNewEntriesAtTheEndInNaturalOrder(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "a.md")
	writeNote(t, root, "b.md")
	writeNote(t, root, "docs/z.md")
	if err := SetTreeOrder(root, "", []string{"b.md", "a.md", "docs"}); err != nil {
		t.Fatal(err)
	}
	writeNote(t, root, "c.md")
	writeNote(t, root, "d.md")

	tree, err := BuildTree(root, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childNames(tree), ","); got != "b,a,docs,c,d" {
		t.Fatalf("root order = %s, want b,a,docs,c,d", got)
	}
}

func TestTreeOrderSurvivesCorruptConfig(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "a.md")
	writeNote(t, root, "b.md")
	if err := os.MkdirAll(filepath.Dir(ConfigPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigPath(root), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, err := BuildTree(root, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(childNames(tree), ","); got != "a,b" {
		t.Fatalf("corrupt config must fall back to natural order, got %s", got)
	}
}

func TestSetTreeOrderRejectsInvalidInput(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "a.md")
	writeNote(t, root, "docs/b.md")
	cases := []struct {
		dir   string
		paths []string
	}{
		{"../outside", []string{"a.md"}},
		{"", []string{"docs/b.md"}},
		{"docs", []string{"a.md"}},
		{"", []string{"../a.md"}},
		{"", []string{"/a.md"}},
	}
	for _, tc := range cases {
		if err := SetTreeOrder(root, tc.dir, tc.paths); err == nil {
			t.Fatalf("SetTreeOrder(%q, %v) should fail", tc.dir, tc.paths)
		}
	}
	if _, err := os.Stat(ConfigPath(root)); !os.IsNotExist(err) {
		t.Fatalf("invalid input must not create the config file")
	}
}
