package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"md-git-notes/internal/workspace"
)

// plantLeftover writes an unusable repository the way an earlier install leaves
// it behind: only the files that make it look like one.
func plantLeftover(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "objects"), 0o755); err != nil {
		t.Fatalf("plant %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatalf("plant %s HEAD: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# not a note\n"), 0o644); err != nil {
		t.Fatalf("plant %s note: %v", name, err)
	}
}

// A repository left over by an earlier install must not be walked. On Android
// those entries answer EACCES, and because the status walk aborts at the first
// error, one dead leftover made pull, push and commit fail for the whole
// library even though every note was readable.
func TestLeftoversAreKeptOutOfTheWalk(t *testing.T) {
	useExternalMetadata(t)
	root := newNotesDir(t)

	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	index := workspace.OpenIndex(root)
	name := writeNote(t, root, "第一篇-2612021455.md", "第一篇")
	index.Set(name, "第一篇", time.Now().UnixMilli())
	commitAll(t, repo, index)

	plantLeftover(t, root, ".git")
	plantLeftover(t, root, ".git-broken-20250101-101010")

	reopened, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	changes, err := reopened.Changes(workspace.OpenIndex(root))
	if err != nil {
		t.Fatalf("changes: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("leftovers leaked into the change set: %v", changes)
	}
	if err := reopened.CommitAll("同步"); err != ErrNoChanges {
		t.Fatalf("commit of a clean tree = %v, want ErrNoChanges", err)
	}

	// The .gitignore written on init must still be honoured: it starts with
	// ".git" too, and hiding it would start committing .mdgn/.
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); err != nil {
		t.Fatalf(".gitignore missing: %v", err)
	}
	for p := range reopened.filesOf(reopened.HeadHash()) {
		if p == ".git" || strings.HasPrefix(p, ".git-") || strings.HasPrefix(p, ".mdgn/") {
			t.Fatalf("unexpected tracked path %q", p)
		}
	}
}

// Pull and push must survive the leftovers as well, since both begin with the
// same status walk.
func TestSyncSurvivesLeftovers(t *testing.T) {
	remote := seedRemote(t)
	useExternalMetadata(t)

	root := newNotesDir(t)
	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatalf("remote: %v", err)
	}
	index := workspace.OpenIndex(root)
	name := writeNote(t, root, "第二篇-2612021456.md", "第二篇")
	index.Set(name, "第二篇", time.Now().UnixMilli())
	commitAll(t, repo, index)
	if err := repo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("push: %v", err)
	}

	plantLeftover(t, root, ".git-broken-20250101-101011")
	if _, _, err := repo.Pull("main", "", "github", "", "local"); err != nil {
		t.Fatalf("pull with a leftover: %v", err)
	}
	if err := repo.CommitAll("再同步"); err != ErrNoChanges {
		t.Fatalf("commit after pull = %v, want ErrNoChanges", err)
	}
	if _, _, err := repo.Pull("main", "", "github", "", "local"); err != nil {
		t.Fatalf("second pull: %v", err)
	}
}

// A note written by an earlier install cannot be rewritten, only replaced.
// os.WriteFile answers EACCES there, which is why a pull used to stop at the
// first old copy; writeNoteFile deletes the entry and writes a new one.
func TestWriteNoteFileReplacesAReadOnlyCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "第一篇-2612021500.md")
	if err := os.WriteFile(path, []byte("旧内容"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if err := writeNoteFile(path, []byte("新内容")); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(got) != "新内容" {
		t.Fatalf("content = %q, want 新内容", got)
	}
}
