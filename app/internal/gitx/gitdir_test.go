package gitx

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"md-git-notes/internal/workspace"
)

// useExternalMetadata makes the package behave like the Android build for one
// test: repository metadata is kept outside the notes folder.
func useExternalMetadata(t *testing.T) string {
	t.Helper()
	base := filepath.Join(t.TempDir(), "gitdata")
	SetRepoDirResolver(func(root string) string {
		sum := sha256.Sum256([]byte(filepath.Clean(root)))
		return filepath.Join(base, hex.EncodeToString(sum[:8]))
	})
	t.Cleanup(func() { SetRepoDirResolver(nil) })
	return base
}

func newNotesDir(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "lstarnote")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// The Android notes folder is shared storage: it must end up holding the notes
// and nothing else, so a `.git` the system no longer lets us touch can never
// block a workspace again.
func TestOpenKeepsMetadataOutOfTheNotesFolder(t *testing.T) {
	useExternalMetadata(t)
	root := newNotesDir(t)

	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	repo.SetLogin("tester")
	writeNote(t, root, "第一篇-2611261023.md", "第一篇")
	index := workspace.OpenIndex(root)
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	first := commitAll(t, repo, index)

	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		t.Fatal("notes folder still holds a .git")
	}
	if _, err := os.Stat(repoDir(root)); err != nil {
		t.Fatalf("metadata folder missing: %v", err)
	}

	// Reopening must find the same history, clean tree and branch.
	again, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	head, err := again.repo.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if head.Hash().String() != first {
		t.Fatalf("HEAD = %s, want %s", head.Hash(), first)
	}
	if again.Branch() != "main" {
		t.Fatalf("branch = %q, want main", again.Branch())
	}
	changes, err := again.Changes(workspace.OpenIndex(root))
	if err != nil {
		t.Fatalf("changes: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("tree reported as dirty: %v", changes)
	}
}

// A repository written by an earlier build lives in <root>/.git. Its history
// has to survive the move to the external metadata folder.
func TestOpenAdoptsMetadataLeftInTheNotesFolder(t *testing.T) {
	root := newNotesDir(t)

	inPlace, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open in place: %v", err)
	}
	inPlace.SetLogin("tester")
	writeNote(t, root, "第一篇-2611261023.md", "第一篇")
	index := workspace.OpenIndex(root)
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	first := commitAll(t, inPlace, index)
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Fatalf("expected an in-place .git: %v", err)
	}

	useExternalMetadata(t)
	adopted, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open with external metadata: %v", err)
	}
	head, err := adopted.repo.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if head.Hash().String() != first {
		t.Fatalf("history lost: HEAD = %s, want %s", head.Hash(), first)
	}
	changes, err := adopted.Changes(workspace.OpenIndex(root))
	if err != nil {
		t.Fatalf("changes: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("adopted repository reports changes: %v", changes)
	}
}

// ResetRepo drops the history of a workspace wherever the metadata lives.
func TestResetRepoDropsHistory(t *testing.T) {
	useExternalMetadata(t)
	root := newNotesDir(t)

	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	repo.SetLogin("tester")
	writeNote(t, root, "第一篇-2611261023.md", "第一篇")
	index := workspace.OpenIndex(root)
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	commitAll(t, repo, index)

	if err := ResetRepo(root); err != nil {
		t.Fatalf("reset: %v", err)
	}
	fresh, err := Open(root, "main", true)
	if err != nil {
		t.Fatalf("open after reset: %v", err)
	}
	if _, err := fresh.repo.Head(); err == nil {
		t.Fatal("history survived the reset")
	}
	if _, err := os.Stat(filepath.Join(root, "第一篇-2611261023.md")); err != nil {
		t.Fatalf("reset must not touch notes: %v", err)
	}
}

// Cloning with external metadata must still write every note into the folder
// while keeping the repository itself out of it.
func TestCloneKeepsMetadataOutOfTheNotesFolder(t *testing.T) {
	remote := seedRemote(t)

	seed := filepath.Join(t.TempDir(), "seed")
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatalf("open seed: %v", err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatalf("set remote: %v", err)
	}
	writeNote(t, seed, "第一篇-2611261023.md", "第一篇")
	index := workspace.OpenIndex(seed)
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	first := commitAll(t, seedRepo, index)
	if err := seedRepo.Push("main", "", "", ""); err != nil {
		t.Fatalf("push: %v", err)
	}

	useExternalMetadata(t)
	dest := filepath.Join(t.TempDir(), "clone")
	if err := Clone(remote, dest, "main", "", "", ""); err != nil {
		t.Fatalf("clone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
		t.Fatal("clone wrote a .git into the notes folder")
	}
	if _, err := os.Stat(filepath.Join(dest, "第一篇-2611261023.md")); err != nil {
		t.Fatalf("cloned note missing: %v", err)
	}
	cloned, err := Open(dest, "main", true)
	if err != nil {
		t.Fatalf("open clone: %v", err)
	}
	head, err := cloned.repo.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if head.Hash().String() != first {
		t.Fatalf("HEAD = %s, want %s", head.Hash(), first)
	}
	if !cloned.HasRemote() {
		t.Fatal("clone lost its remote")
	}
	changes, err := cloned.Changes(workspace.OpenIndex(dest))
	if err != nil {
		t.Fatalf("changes: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("clone reports changes: %v", changes)
	}
}

// Push and pull must keep working when the repository lives outside the notes
// folder: this is the flow the app uses after binding a remote.
func TestSyncWithExternalMetadata(t *testing.T) {
	remote := seedRemote(t)
	useExternalMetadata(t)

	seed := newNotesDir(t)
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatalf("open seed: %v", err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatalf("set remote: %v", err)
	}
	index := workspace.OpenIndex(seed)
	first := writeNote(t, seed, "第一篇-2612011430.md", "第一篇")
	second := writeNote(t, seed, "第二篇-2612011430.md", "第二篇")
	index.Set(first, "第一篇", time.Now().UnixMilli())
	index.Set(second, "第二篇", time.Now().UnixMilli())
	pushed := commitAll(t, seedRepo, index)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("push: %v", err)
	}

	fresh := newNotesDir(t)
	repo, err := Open(fresh, "main", true)
	if err != nil {
		t.Fatalf("open fresh: %v", err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatalf("set remote: %v", err)
	}
	if _, _, err := repo.Pull("main", "", "github", "", "local"); err != nil {
		t.Fatalf("pull: %v", err)
	}
	for _, name := range []string{first, second} {
		if _, err := os.Stat(filepath.Join(fresh, name)); err != nil {
			t.Fatalf("%s did not land: %v", name, err)
		}
	}
	head, err := repo.repo.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if head.Hash().String() != pushed {
		t.Fatalf("HEAD = %s, want %s", head.Hash(), pushed)
	}
	if changes, err := repo.Changes(workspace.OpenIndex(fresh)); err != nil {
		t.Fatalf("changes: %v", err)
	} else if len(changes) != 0 {
		t.Fatalf("pulled workspace reports changes: %v", changes)
	}
	if _, err := os.Stat(filepath.Join(fresh, ".git")); err == nil {
		t.Fatal("pull wrote a .git into the notes folder")
	}
}
