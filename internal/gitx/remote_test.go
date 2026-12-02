package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"md-git-notes/internal/workspace"
)

// seedRemote creates a bare repository used as the "remote" of these tests.
func seedRemote(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	repo, err := git.PlainInit(dir, true)
	if err != nil {
		t.Fatalf("init bare remote: %v", err)
	}
	// The bare repository starts with HEAD -> master; point it at main so
	// cloning picks up our branch.
	if err := repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func commitAll(t *testing.T, repo *Repo, index *workspace.Index) string {
	t.Helper()
	hash, msg, err := repo.Commit(index)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if hash.IsZero() || msg == "" {
		t.Fatal("commit returned empty result")
	}
	return hash.String()
}

func TestPushThenPullFastForward(t *testing.T) {
	remote := seedRemote(t)

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(local)
	writeNote(t, local, "第一篇-2611261023.md", "第一篇")
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	commitAll(t, repo, index)

	if err := repo.Push("main", "", "", ""); err != nil {
		t.Fatalf("push: %v", err)
	}

	// The remote must now contain the note.
	remoteRepo, err := git.PlainOpen(remote)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := remoteRepo.Reference(plumbing.NewBranchReferenceName("main"), true)
	if err != nil {
		t.Fatalf("remote branch missing: %v", err)
	}
	commit, err := remoteRepo.CommitObject(ref.Hash())
	if err != nil {
		t.Fatal(err)
	}
	if commit.Message != "新建《第一篇》" {
		t.Fatalf("commit message = %q", commit.Message)
	}
	if commit.Author.Email != "tester@users.noreply.github.com" {
		t.Fatalf("author email = %q", commit.Author.Email)
	}

	// A second clone adds a note and pushes it; the first workspace pulls it.
	otherDir := t.TempDir()
	other, err := git.PlainClone(otherDir, false, &git.CloneOptions{URL: remote, ReferenceName: plumbing.NewBranchReferenceName("main")})
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "远端新增-2611261030.md"), []byte("---\ntitle: 远端新增\ncreated: 2026-11-26T10:30:00+08:00\nupdated: 2026-11-26T10:30:00+08:00\n---\n# 远端新增\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, _ := other.Worktree()
	if _, err := w.Add("."); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Commit("远端新增", &git.CommitOptions{Author: signature(t)}); err != nil {
		t.Fatal(err)
	}
	if err := other.Push(&git.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatalf("other push: %v", err)
	}

	updated, conflicts, err := repo.Pull("main", "", "", "", "local")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if len(updated) != 1 || updated[0] != "远端新增-2611261030.md" {
		t.Fatalf("updated = %v", updated)
	}
	if _, err := os.Stat(filepath.Join(local, "远端新增-2611261030.md")); err != nil {
		t.Fatalf("pulled file missing: %v", err)
	}
	if behind := repo.Behind("main"); behind != 0 {
		t.Fatalf("behind = %d after pull", behind)
	}
	// A pull that brought the branch forward must leave the index in step with
	// the new head: otherwise every file it just wrote is reported as a local
	// modification, the tree shows a red dot on all of them and the next push
	// tries to commit changes that are already in the remote.
	changes, err := repo.Changes(workspace.OpenIndex(local))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("pulled files must be clean, got %+v", changes)
	}
}

func TestPullConflictAndResolve(t *testing.T) {
	remote := seedRemote(t)

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(local)
	note := "冲突-2611261023.md"
	writeNote(t, local, note, "冲突")
	index.Set(note, "冲突", time.Now().UnixMilli())
	commitAll(t, repo, index)
	if err := repo.Push("main", "", "", ""); err != nil {
		t.Fatal(err)
	}

	// Remote side edits the same note.
	otherDir := t.TempDir()
	other, err := git.PlainClone(otherDir, false, &git.CloneOptions{URL: remote, ReferenceName: plumbing.NewBranchReferenceName("main")})
	if err != nil {
		t.Fatal(err)
	}
	remoteContent := "---\ntitle: 冲突\ncreated: 2026-11-26T10:23:00+08:00\nupdated: 2026-11-26T11:00:00+08:00\n---\n# 冲突\n\n远端版本\n"
	if err := os.WriteFile(filepath.Join(otherDir, note), []byte(remoteContent), 0o644); err != nil {
		t.Fatal(err)
	}
	ow, _ := other.Worktree()
	_, _ = ow.Add(note)
	if _, err := ow.Commit("远端修改", &git.CommitOptions{Author: signature(t)}); err != nil {
		t.Fatal(err)
	}
	if err := other.Push(&git.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatal(err)
	}

	// Local side edits the same note differently and commits.
	localContent := "---\ntitle: 冲突\ncreated: 2026-11-26T10:23:00+08:00\nupdated: 2026-11-26T11:05:00+08:00\n---\n# 冲突\n\n本地版本\n"
	if err := os.WriteFile(filepath.Join(local, note), []byte(localContent), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, index)

	_, conflicts, perr := repo.Pull("main", "", "", "", "")
	if perr == nil {
		t.Fatal("expected a conflict error")
	}
	if len(conflicts) != 1 || conflicts[0] != note {
		t.Fatalf("conflicts = %v", conflicts)
	}
	if _, err := os.Stat(filepath.Join(local, note+".conflict.local.md")); err != nil {
		t.Fatal("local conflict copy missing")
	}
	if _, err := os.Stat(filepath.Join(local, note+".conflict.remote.md")); err != nil {
		t.Fatal("remote conflict copy missing")
	}
	// The original note must stay untouched until the user decides.
	raw, _ := os.ReadFile(filepath.Join(local, note))
	if string(raw) != localContent {
		t.Fatalf("local file was modified during conflict: %q", string(raw))
	}

	if err := repo.ResolveConflict(note, "remote", "main"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	raw, _ = os.ReadFile(filepath.Join(local, note))
	if string(raw) != remoteContent {
		t.Fatalf("resolved content = %q", string(raw))
	}
	if _, err := os.Stat(filepath.Join(local, note+".conflict.local.md")); !os.IsNotExist(err) {
		t.Fatal("conflict copies should be removed")
	}
	if len(LoadConflicts(local)) != 0 {
		t.Fatal("conflict records should be cleared")
	}
	if behind := repo.Behind("main"); behind != 0 {
		t.Fatalf("behind = %d after merge", behind)
	}
}


// A folder that was just opened as a workspace has a git repository but no
// commit yet. Pulling there used to fail with "当前仓库还没有提交"; the remote
// branch should simply become the local branch.
func TestPullIntoEmptyRepository(t *testing.T) {
	remote := seedRemote(t)

	// Seed the remote from a throwaway workspace.
	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	name := writeNote(t, seed, "远端笔记-2611261023.md", "远端笔记")
	seedIndex.Set(name, "远端笔记", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("seed push: %v", err)
	}

	// Fresh workspace: repository initialised, zero commits.
	fresh := t.TempDir()
	repo, err := Open(fresh, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}

	updated, conflicts, err := repo.Pull("main", "", "github", "", "local")
	if err != nil {
		t.Fatalf("pull into empty repository: %v", err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if len(updated) == 0 {
		t.Fatal("expected the remote note to be imported")
	}
	if _, err := os.Stat(filepath.Join(fresh, name)); err != nil {
		t.Fatalf("remote note missing from the working tree: %v", err)
	}
	if repo.HeadHash().IsZero() {
		t.Fatal("HEAD should point at the remote head")
	}
	// Imported files are part of the branch, not pending local changes.
	changes, err := repo.Changes(workspace.OpenIndex(fresh))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("imported files should be clean, got %+v", changes)
	}
	if behind := repo.Behind("main"); behind != 0 {
		t.Fatalf("behind = %d after adopting the remote", behind)
	}
}

// Notes written before binding a remote must survive the first pull: a
// different local copy becomes a conflict pair, a local-only file stays put.
func TestPullIntoEmptyRepositoryKeepsLocalNotes(t *testing.T) {
	remote := seedRemote(t)

	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	shared := writeNote(t, seed, "同名笔记-2611261023.md", "远端标题")
	seedIndex.Set(shared, "远端标题", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("seed push: %v", err)
	}

	fresh := t.TempDir()
	repo, err := Open(fresh, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	// A note with the same name but different content, plus a local-only one.
	localOnly := writeNote(t, fresh, "本地独有-2611261023.md", "本地独有")
	writeNote(t, fresh, shared, "本地标题")

	_, conflicts, err := repo.Pull("main", "", "github", "", "local")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(conflicts) != 1 || conflicts[0] != shared {
		t.Fatalf("conflicts = %v, want [%s]", conflicts, shared)
	}
	if _, err := os.Stat(filepath.Join(fresh, shared+".conflict.remote.md")); err != nil {
		t.Fatalf("remote conflict copy missing: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(fresh, shared))
	if !strings.Contains(string(raw), "本地标题") {
		t.Fatalf("local copy should be preserved, got %q", string(raw))
	}
	if _, err := os.Stat(filepath.Join(fresh, localOnly)); err != nil {
		t.Fatalf("local-only note was deleted: %v", err)
	}
}

func signature(t *testing.T) *object.Signature {
	t.Helper()
	return &object.Signature{Name: "Other", Email: "other@example.com", When: time.Now()}
}

// A workspace that still has HEAD -> refs/heads/master (what `git init` writes
// before the default branch became "main") fails every reset with
// "reference not found". Pulling there must adopt the remote instead of failing.
func TestPullRepairsHeadPointingAtMissingBranch(t *testing.T) {
	remote := seedRemote(t)

	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	name := writeNote(t, seed, "云端笔记-2612011430.md", "云端笔记")
	seedIndex.Set(name, "云端笔记", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("seed push: %v", err)
	}

	fresh := t.TempDir()
	repo, err := Open(fresh, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	if err := repo.Fetch("", "github", ""); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	hash, ok := repo.RemoteBranch("main")
	if !ok {
		t.Fatal("remote branch missing")
	}
	// The broken state left behind by an earlier binding: the branch exists
	// and points at the remote head, while HEAD still points at master.
	if err := repo.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("main"), hash)); err != nil {
		t.Fatal(err)
	}
	if err := repo.repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("master"))); err != nil {
		t.Fatal(err)
	}

	updated, conflicts, err := repo.Pull("main", "", "github", "", "local")
	if err != nil {
		t.Fatalf("pull with dangling HEAD: %v", err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if len(updated) == 0 {
		t.Fatal("expected the remote note to be written")
	}
	if _, err := os.Stat(filepath.Join(fresh, name)); err != nil {
		t.Fatalf("remote note missing from the working tree: %v", err)
	}
	if branch := repo.Branch(); branch != "main" {
		t.Fatalf("branch = %q, want main", branch)
	}
}

// Binding used to move the branch pointer without writing any file, which left
// a folder that git calls "up to date" and that is still empty. A pull must fill
// it once instead of doing nothing.
func TestPullFillsWorkspaceWhoseFilesNeverLanded(t *testing.T) {
	remote := seedRemote(t)

	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	first := writeNote(t, seed, "第一篇-2612011430.md", "第一篇")
	second := writeNote(t, seed, "第二篇-2612011430.md", "第二篇")
	seedIndex.Set(first, "第一篇", time.Now().UnixMilli())
	seedIndex.Set(second, "第二篇", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatalf("seed push: %v", err)
	}

	fresh := t.TempDir()
	repo, err := Open(fresh, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Pull("main", "", "github", "", "local"); err != nil {
		t.Fatalf("first pull: %v", err)
	}
	// Recreate the aftermath of the old binding: branch moved, folder empty.
	for _, p := range []string{first, second} {
		if err := os.Remove(filepath.Join(fresh, p)); err != nil {
			t.Fatal(err)
		}
	}

	updated, _, err := repo.Pull("main", "", "github", "", "local")
	if err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("updated = %v, want both notes", updated)
	}
	for _, p := range []string{first, second} {
		if _, err := os.Stat(filepath.Join(fresh, p)); err != nil {
			t.Fatalf("%s was not restored: %v", p, err)
		}
	}
	changes, err := repo.Changes(workspace.OpenIndex(fresh))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("restored files should be clean, got %+v", changes)
	}
}

// Binding has to know which local notes the remote would overwrite, and only
// those, so the dialog can ask about real differences.
func TestRemoteDifferingFilesListsChangedNotes(t *testing.T) {
	remote := seedRemote(t)

	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	same := writeNote(t, seed, "一样-2612011500.md", "一样")
	changed := writeNote(t, seed, "改动-2612011500.md", "远端标题")
	seedIndex.Set(same, "一样", time.Now().UnixMilli())
	seedIndex.Set(changed, "远端标题", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatal(err)
	}

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	// identical copy plus a local edit of the second note
	if err := os.WriteFile(filepath.Join(local, same), []byte(readFile(t, filepath.Join(seed, same))), 0o644); err != nil {
		t.Fatal(err)
	}
	writeNote(t, local, changed, "本地标题")
	writeNote(t, local, "本地独有-2612011500.md", "本地独有")

	if err := repo.Fetch("", "github", ""); err != nil {
		t.Fatal(err)
	}
	hash, ok := repo.RemoteBranch("main")
	if !ok {
		t.Fatal("remote branch missing")
	}
	got := repo.RemoteDifferingFiles(hash)
	if len(got) != 1 || got[0] != changed {
		t.Fatalf("differing = %v, want [%s]", got, changed)
	}
}

// "Take the cloud copy" rewrites the shared note and leaves the note that only
// exists locally alone, even after it was committed.
func TestOverwriteWithRemoteKeepsLocalOnlyNotes(t *testing.T) {
	remote := seedRemote(t)

	seed := t.TempDir()
	seedRepo, err := Open(seed, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	seedRepo.SetLogin("tester")
	if err := seedRepo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	seedIndex := workspace.OpenIndex(seed)
	shared := writeNote(t, seed, "共享-2612011500.md", "云端标题")
	seedIndex.Set(shared, "云端标题", time.Now().UnixMilli())
	commitAll(t, seedRepo, seedIndex)
	if err := seedRepo.Push("main", "", "github", ""); err != nil {
		t.Fatal(err)
	}
	remoteContent := readFile(t, filepath.Join(seed, shared))

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	writeNote(t, local, shared, "本地标题")
	localOnly := writeNote(t, local, "本地独有-2612011500.md", "本地独有")
	if err := repo.CommitAll("同步前的本地笔记"); err != nil {
		t.Fatalf("commit all: %v", err)
	}

	if _, err := repo.OverwriteWithRemote("main", "", "github", ""); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if got := readFile(t, filepath.Join(local, shared)); got != remoteContent {
		t.Fatalf("shared note = %q, want the cloud copy", got)
	}
	if _, err := os.Stat(filepath.Join(local, localOnly)); err != nil {
		t.Fatalf("local-only note was deleted: %v", err)
	}
	if len(LoadConflicts(local)) != 0 {
		t.Fatal("overwriting must not leave conflict copies behind")
	}
}

// "Commit then sync" needs the pending notes to become a commit first.
func TestCommitAllCommitsPendingNotes(t *testing.T) {
	root := t.TempDir()
	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	writeNote(t, root, "开工-2612011500.md", "开工")

	if err := repo.CommitAll("同步前的本地笔记"); err != nil {
		t.Fatalf("commit all: %v", err)
	}
	if repo.HeadHash().IsZero() {
		t.Fatal("CommitAll left the repository without a commit")
	}
	changes, err := repo.Changes(workspace.OpenIndex(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("changes after CommitAll = %+v", changes)
	}
	if err := repo.CommitAll("again"); err != ErrNoChanges {
		t.Fatalf("second CommitAll = %v, want ErrNoChanges", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
// TestCloneKeepsFullHistory locks the decision that mobile and desktop share a
// single sync behaviour: both clone the full history. A shallow (depth 1) clone
// carries no merge base, so the first merge after a phone-side edit degraded
// into "unrelated histories" — extra merge commits and conflict copies.
func TestCloneKeepsFullHistory(t *testing.T) {
	remote := seedRemote(t)

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(local)
	writeNote(t, local, "第一篇-2611261023.md", "第一篇")
	index.Set("第一篇-2611261023.md", "第一篇", time.Now().UnixMilli())
	first := commitAll(t, repo, index)
	writeNote(t, local, "第二篇-2611261024.md", "第二篇")
	index.Set("第二篇-2611261024.md", "第二篇", time.Now().UnixMilli())
	second := commitAll(t, repo, index)
	if err := repo.Push("main", "", "", ""); err != nil {
		t.Fatalf("push: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "clone")
	if err := Clone(remote, dest, "main", "", "", ""); err != nil {
		t.Fatalf("clone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, ".git", "shallow")); err == nil {
		t.Fatal("clone is shallow; both platforms must keep the full history")
	}
	cloned, err := git.PlainOpen(dest)
	if err != nil {
		t.Fatal(err)
	}
	head, err := cloned.Head()
	if err != nil {
		t.Fatal(err)
	}
	if head.Hash().String() != second {
		t.Fatalf("HEAD = %s, want %s", head.Hash(), second)
	}
	commit, err := cloned.CommitObject(head.Hash())
	if err != nil {
		t.Fatal(err)
	}
	if commit.NumParents() != 1 {
		t.Fatalf("HEAD commit has %d parents, want 1", commit.NumParents())
	}
	parent, err := commit.Parent(0)
	if err != nil {
		t.Fatalf("parent commit unavailable: %v", err)
	}
	if parent.Hash.String() != first {
		t.Fatalf("parent = %s, want %s", parent.Hash, first)
	}
}

// A fast-forward that carries a local uncommitted edit must not discard it:
// the index is rebuilt from the new head, but the working tree is left alone.
func TestFastForwardKeepsUncommittedLocalEdit(t *testing.T) {
	remote := seedRemote(t)

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(local)
	note := writeNote(t, local, "共享-2612020900.md", "共享")
	index.Set(note, "共享", time.Now().UnixMilli())
	commitAll(t, repo, index)
	if err := repo.Push("main", "", "", ""); err != nil {
		t.Fatal(err)
	}

	// Remote adds a note, local edits the existing one without committing.
	otherDir := t.TempDir()
	other, err := git.PlainClone(otherDir, false, &git.CloneOptions{URL: remote, ReferenceName: plumbing.NewBranchReferenceName("main")})
	if err != nil {
		t.Fatal(err)
	}
	added := "远端新增-2612020900.md"
	if err := os.WriteFile(filepath.Join(otherDir, added), []byte("# 远端新增\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ow, _ := other.Worktree()
	if _, err := ow.Add(added); err != nil {
		t.Fatal(err)
	}
	if _, err := ow.Commit("远端新增", &git.CommitOptions{Author: signature(t)}); err != nil {
		t.Fatal(err)
	}
	if err := other.Push(&git.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatal(err)
	}
	writeNote(t, local, note, "本地还没提交的改动")

	updated, conflicts, err := repo.Pull("main", "", "", "", "local")
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(conflicts) != 0 || len(updated) != 1 {
		t.Fatalf("updated = %v, conflicts = %v", updated, conflicts)
	}
	if got := readFile(t, filepath.Join(local, note)); !strings.Contains(got, "本地还没提交的改动") {
		t.Fatalf("local edit was lost: %q", got)
	}
	changes, err := repo.Changes(workspace.OpenIndex(local))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Path != note || changes[0].Action != ActionModify {
		t.Fatalf("only the local edit should remain, got %+v", changes)
	}
}

// Workspaces that pulled with the old build keep a branch that was moved
// without rewriting the index: every pulled file looks like a new local change
// even though the disk matches the head. Reopening must clean that up.
func TestOpenRepairsIndexLeftBehindByOldFastForward(t *testing.T) {
	remote := seedRemote(t)

	local := t.TempDir()
	repo, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	repo.SetLogin("tester")
	if err := repo.SetRemote(remote); err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(local)
	writeNote(t, local, "第一篇-2612020900.md", "第一篇")
	commitAll(t, repo, index)
	if err := repo.Push("main", "", "", ""); err != nil {
		t.Fatal(err)
	}

	otherDir := t.TempDir()
	other, err := git.PlainClone(otherDir, false, &git.CloneOptions{URL: remote, ReferenceName: plumbing.NewBranchReferenceName("main")})
	if err != nil {
		t.Fatal(err)
	}
	added := "远端新增-2612020900.md"
	content := "# 远端新增\n"
	if err := os.WriteFile(filepath.Join(otherDir, added), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	ow, _ := other.Worktree()
	if _, err := ow.Add(added); err != nil {
		t.Fatal(err)
	}
	if _, err := ow.Commit("远端新增", &git.CommitOptions{Author: signature(t)}); err != nil {
		t.Fatal(err)
	}
	if err := other.Push(&git.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatal(err)
	}

	if err := repo.Fetch("", "", ""); err != nil {
		t.Fatal(err)
	}
	hash, ok := repo.RemoteBranch("main")
	if !ok {
		t.Fatal("remote branch missing")
	}
	// Exactly what the old fast-forward left behind: the file is on disk, the
	// branch points at the remote head, the index still holds the old tree.
	if err := os.WriteFile(filepath.Join(local, added), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := repo.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("main"), hash)); err != nil {
		t.Fatal(err)
	}
	before, err := repo.Changes(workspace.OpenIndex(local))
	if err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 {
		t.Fatal("the stale index should report a phantom change before the repair")
	}

	reopened, err := Open(local, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	after, err := reopened.Changes(workspace.OpenIndex(local))
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 0 {
		t.Fatalf("reopening should clear the phantom changes, got %+v", after)
	}
}
