package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder left behind by an older install answers EACCES for everything
// inside; when it holds nothing but leftovers (here a stale .git) it can be
// moved aside and replaced instead of the reader deleting it by hand.
func TestRecoverNotesFolderReplacesLeftoverFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(filepath.Join(root, ".git", "objects"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := recoverNotesFolder(root); err != nil {
		t.Fatalf("recover: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("recovered folder unreadable: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("recovered folder still holds %d entries", len(entries))
	}
	// Nothing is deleted: the old folder (with its .git) is kept next door.
	parent, _ := os.ReadDir(filepath.Dir(root))
	var aside string
	for _, entry := range parent {
		if strings.HasPrefix(entry.Name(), "lstarnote-old-") {
			aside = entry.Name()
		}
	}
	if aside == "" {
		t.Fatal("the replaced folder was not kept next to the notes folder")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), aside, ".git", "HEAD")); err != nil {
		t.Fatalf("moved folder lost its content: %v", err)
	}
}

// A folder that still holds notes is never moved or deleted behind the
// reader's back.
func TestRecoverNotesFolderKeepsNotes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "第一篇-2612011430.md")
	if err := os.WriteFile(note, []byte("# 第一篇\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := recoverNotesFolder(root); err == nil {
		t.Fatal("recovery should refuse a folder that holds notes")
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("note disappeared: %v", err)
	}
}

// A plain file sitting on the folder name is not a library and is moved aside.
func TestRecoverNotesFolderReplacesStrayFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.WriteFile(root, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := recoverNotesFolder(root); err != nil {
		t.Fatalf("recover: %v", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("folder was not recreated: %v", err)
	}
	if err := prepareNotesFolder(root); err != nil {
		t.Fatalf("fresh folder is not writable: %v", err)
	}
}
