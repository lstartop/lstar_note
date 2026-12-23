package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// pullTestCore builds a Core whose configuration lives in a throwaway AppData
// folder, so a test never reads or writes the reader's real config.
func pullTestCore(t *testing.T) (*Core, *store.Store) {
	t.Helper()
	t.Setenv("AppData", t.TempDir())
	st, err := store.Open()
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return NewCore(st, nil), st
}

func addTestWorkspace(t *testing.T, st *store.Store, id, dir, remote string) {
	t.Helper()
	if err := st.Update(func(cfg *store.Config) {
		cfg.Workspaces = append(cfg.Workspaces, workspace.Workspace{
			ID:        id,
			Name:      "笔记",
			Mode:      "remote",
			LocalPath: dir,
			Git: &workspace.GitBinding{
				Branch:    "main",
				RemoteURL: remote,
			},
		})
	}); err != nil {
		t.Fatalf("save workspace: %v", err)
	}
}

// newPullWorkspace is what every pull test starts from: an empty local folder
// bound to remote and registered as a workspace.
func newPullWorkspace(t *testing.T, st *store.Store, id, remote string) (string, *gitx.Repo) {
	t.Helper()
	dir := t.TempDir()
	local, err := gitx.Open(dir, "main", true)
	if err != nil {
		t.Fatalf("open local: %v", err)
	}
	if err := local.SetRemote(remote); err != nil {
		t.Fatalf("set remote: %v", err)
	}
	addTestWorkspace(t, st, id, dir, remote)
	return dir, local
}

// seedRemoteWithNote creates a bare remote holding one committed note.
func seedRemoteWithNote(t *testing.T) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	if _, err := git.PlainInit(remote, true); err != nil {
		t.Fatalf("init bare remote: %v", err)
	}

	seed := t.TempDir()
	repo, err := git.PlainInit(seed, false)
	if err != nil {
		t.Fatalf("init seed: %v", err)
	}
	if err := repo.Storer.SetReference(
		plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatalf("point seed head: %v", err)
	}
	note := filepath.Join(seed, "第一篇-2612021600.md")
	if err := os.WriteFile(note, []byte("# 第一篇\n"), 0o644); err != nil {
		t.Fatalf("write seed note: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("seed worktree: %v", err)
	}
	if _, err := wt.Add("第一篇-2612021600.md"); err != nil {
		t.Fatalf("seed add: %v", err)
	}
	sig := &object.Signature{Name: "tester", Email: "tester@example.com", When: time.Now()}
	if _, err := wt.Commit("初始笔记", &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		t.Fatalf("seed commit: %v", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{remote}}); err != nil {
		t.Fatalf("seed remote: %v", err)
	}
	if err := repo.Push(&git.PushOptions{RemoteName: "origin"}); err != nil {
		t.Fatalf("seed push: %v", err)
	}
	return remote
}

// remoteHead reads a branch of a repository straight from disk, so the check
// never depends on a cached value inside the repo the app has already used.
func remoteHead(t *testing.T, dir, branch string) plumbing.Hash {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("open repo %s: %v", dir, err)
	}
	ref, err := repo.Reference(plumbing.NewBranchReferenceName(branch), true)
	if err != nil {
		t.Fatalf("read %s in %s: %v", branch, dir, err)
	}
	return ref.Hash()
}

// "提交并拉取" has to end with the commit on the server. Committing locally and
// merging was all it used to do, which left the note on the phone while the
// reader believed it had been synced.
func TestPullWithPreCommitPushesTheLocalEdit(t *testing.T) {
	core, st := pullTestCore(t)
	remote := seedRemoteWithNote(t)

	dir, local := newPullWorkspace(t, st, "ws1", remote)
	if _, _, err := local.Pull("main", "", "", "", "local"); err != nil {
		t.Fatalf("first pull: %v", err)
	}

	note := filepath.Join(dir, "第一篇-2612021600.md")
	if err := os.WriteFile(note, []byte("# 第一篇\n本地改了\n"), 0o644); err != nil {
		t.Fatalf("edit note: %v", err)
	}

	svc := NewGitService(core)
	res := svc.Pull("ws1", true, "local")
	if res.Code != 0 {
		t.Fatalf("pull failed: %s", res.Message)
	}
	out, ok := res.Data.(PullResult)
	if !ok {
		t.Fatalf("unexpected payload %T", res.Data)
	}
	if out.PushError != "" {
		t.Fatalf("push error reported: %s", out.PushError)
	}
	if !out.Pushed {
		t.Fatal("the local commit was not pushed")
	}

	localRepo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("reopen local: %v", err)
	}
	head, err := localRepo.Head()
	if err != nil {
		t.Fatalf("local head: %v", err)
	}
	if got := remoteHead(t, remote, "main"); got != head.Hash() {
		t.Fatalf("remote head %s, local head %s", got, head.Hash())
	}
}

// A brand-new empty remote has no origin/<branch> to compare with: the first
// commit still has to go up when the reader taps 提交并拉取.
func TestPullWithPreCommitPushesIntoEmptyRemote(t *testing.T) {
	core, st := pullTestCore(t)

	remote := filepath.Join(t.TempDir(), "empty.git")
	if _, err := git.PlainInit(remote, true); err != nil {
		t.Fatalf("init bare remote: %v", err)
	}

	dir, _ := newPullWorkspace(t, st, "ws1", remote)
	if err := os.WriteFile(filepath.Join(dir, "第一篇-2612021601.md"), []byte("# 第一篇\n"), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}

	svc := NewGitService(core)
	res := svc.Pull("ws1", true, "local")
	if res.Code != 0 {
		t.Fatalf("pull failed: %s", res.Message)
	}
	out, ok := res.Data.(PullResult)
	if !ok || !out.Pushed {
		t.Fatalf("first commit was not pushed: %+v", res.Data)
	}
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("reopen local: %v", err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatalf("local head: %v", err)
	}
	if got := remoteHead(t, remote, "main"); got != head.Hash() {
		t.Fatalf("remote head %s, local head %s", got, head.Hash())
	}
}

// A plain pull (no local changes) must never publish anything on its own.
func TestPullWithoutEditingDoesNotPush(t *testing.T) {
	core, st := pullTestCore(t)
	remote := seedRemoteWithNote(t)

	newPullWorkspace(t, st, "ws1", remote)

	svc := NewGitService(core)
	res := svc.Pull("ws1", false, "local")
	if res.Code != 0 {
		t.Fatalf("pull failed: %s", res.Message)
	}
	out, ok := res.Data.(PullResult)
	if !ok {
		t.Fatalf("unexpected payload %T", res.Data)
	}
	if out.Pushed || out.PushError != "" {
		t.Fatalf("a plain pull pushed something: %+v", out)
	}
	if len(out.Updated) != 1 || out.Updated[0] != "第一篇-2612021600.md" {
		t.Fatalf("updated = %v", out.Updated)
	}
}
