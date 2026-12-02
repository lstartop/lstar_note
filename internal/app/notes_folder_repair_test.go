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

// A healthy folder reports its notes and asks for nothing.
func TestInspectNotesFolderReportsHealthyLibrary(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(filepath.Join(root, "资料"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"第一篇-2612021000.md", "资料/第二篇-2612021001.md"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(p)), []byte("# 笔记\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report := inspectNotesFolder(root)
	if !report.Exists || report.NeedsReset {
		t.Fatalf("folder should be usable: %+v", report)
	}
	if report.NeedsReset {
		t.Fatalf("healthy folder asked for a reset: %+v", report)
	}
	if report.Notes != 2 || report.Entries != 2 {
		t.Fatalf("notes = %d, entries = %d, want 2/2", report.Notes, report.Entries)
	}
}

// A note the app may not rewrite is exactly the file that makes every pull
// fail, so it must be reported before the app opens the folder.
func TestInspectNotesFolderFlagsUnwritableNote(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "旧笔记-2612021000.md")
	if err := os.WriteFile(note, []byte("# 旧\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(note, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(note, 0o644) })

	report := inspectNotesFolder(root)
	if !report.NeedsReset || report.Blocked != 1 {
		t.Fatalf("report = %+v, want one blocked note", report)
	}
	if len(report.BlockedNames) != 1 || report.BlockedNames[0] != "旧笔记-2612021000.md" {
		t.Fatalf("blocked names = %v", report.BlockedNames)
	}
}

// An empty folder is the normal first launch: it exists, and nothing is asked.
func TestInspectNotesFolderAcceptsEmptyFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	report := inspectNotesFolder(root)
	if !report.Exists || report.NeedsReset || report.Entries != 0 {
		t.Fatalf("empty folder report = %+v", report)
	}
}

// A missing folder is not a problem: it is created on the way in.
func TestInspectNotesFolderDoesNotCreateMissingFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	report := inspectNotesFolder(root)
	if report.Exists || report.NeedsReset {
		t.Fatalf("missing folder report = %+v", report)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("inspection must not create the folder")
	}
}

// "Clear" keeps every byte: the whole tree is renamed aside.
func TestMoveFolderAsideKeepsTheOldTree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(filepath.Join(root, "资料"), 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "资料", "第一篇-2612021000.md")
	if err := os.WriteFile(note, []byte("# 旧\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := moveFolderAside(root); err != nil {
		t.Fatalf("move aside: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("new folder = %v (err %v), want empty", entries, err)
	}
	parent, _ := os.ReadDir(filepath.Dir(root))
	var aside string
	for _, entry := range parent {
		if strings.HasPrefix(entry.Name(), "lstarnote-old-") {
			aside = entry.Name()
		}
	}
	if aside == "" {
		t.Fatal("old tree was not kept")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), aside, "资料", "第一篇-2612021000.md")); err != nil {
		t.Fatalf("kept copy missing: %v", err)
	}
}
