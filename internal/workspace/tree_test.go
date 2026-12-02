package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// collect returns every file path in the tree, depth first.
func collect(n TreeNode) []string {
	out := make([]string, 0, 8)
	for _, c := range n.Children {
		if c.Type == "file" {
			out = append(out, c.Path)
			continue
		}
		out = append(out, collect(c)...)
	}
	return out
}

func TestBuildTreeSkipsConflictCopies(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"周报-2611261023.md":                     "# 周报",
		"周报-2611261023.md.conflict.local.md":   "# 本地",
		"周报-2611261023.md.conflict.remote.md":  "# 远端",
		"docs/会议-2611261024.md":                "# 会议",
		"docs/会议-2611261024.conflict.local.md": "# 本地",
		"assets/pixel.png":                     "png",
	}
	for rel, body := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tree, err := BuildTree(root, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := collect(tree)
	want := map[string]bool{
		"周报-2611261023.md":      true,
		"docs/会议-2611261024.md": true,
		"assets/pixel.png":      true,
	}
	if len(got) != len(want) {
		t.Fatalf("tree files = %v, want %d entries", got, len(want))
	}
	for _, p := range got {
		if !want[p] {
			t.Fatalf("unexpected tree entry %q (conflict copies must stay hidden)", p)
		}
	}
}

func TestIsConflictCopy(t *testing.T) {
	cases := map[string]bool{
		"a-2611261023.md.conflict.local.md":  true,
		"a-2611261023.md.conflict.remote.md": true,
		"a-2611261023.conflict.local.md":     true,
		"a-2611261023.md":                    false,
		"conflict.md":                        false,
	}
	for name, want := range cases {
		if got := IsConflictCopy(name); got != want {
			t.Fatalf("IsConflictCopy(%q) = %v, want %v", name, got, want)
		}
	}
}
