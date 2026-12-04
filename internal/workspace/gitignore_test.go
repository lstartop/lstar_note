package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The notes folder carries two app-owned entries the reader never wants
// committed: the local index and the media-scanner marker. Both must be ignored,
// and running the check twice must not duplicate lines.
func TestEnsureGitignoreCoversNomedia(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("dist/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := EnsureGitignore(root); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "dist/") {
		t.Fatalf("existing rules were lost:\n%s", content)
	}
	for _, entry := range []string{".mdgn/", ".nomedia"} {
		if strings.Count(content, entry) != 1 {
			t.Fatalf("%q should appear exactly once:\n%s", entry, content)
		}
	}
}

// A file that already lists the entries in another spelling (no trailing slash)
// is left alone instead of growing a second copy.
func TestEnsureGitignoreAcceptsExistingSpelling(t *testing.T) {
	root := t.TempDir()
	existing := ".mdgn\n.nomedia\n"
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureGitignore(root); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(raw) != existing {
		t.Fatalf("file was rewritten:\n%s", raw)
	}
}
