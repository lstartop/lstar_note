package gitx

import (
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage/filesystem"

	"md-git-notes/internal/errs"
)

// Where a repository keeps its metadata.
//
// On desktop it lives in <root>/.git, exactly like git itself. On Android that
// place is shared storage, and shared storage is not ours: the folder is
// visible to every file manager, the media provider indexes it, and a `.git`
// written by an earlier install (a reinstall gives the app a new uid) can end
// up readable-only-for-someone-else. Such a folder cannot be opened, renamed or
// deleted by the app any more — every attempt answers EACCES or EPERM — so the
// notes folder stays broken no matter what the cleanup code does.
//
// Android therefore keeps objects, refs, HEAD, config and index in app-private
// storage and uses the notes folder purely as a working tree. Nothing in the
// notes folder has to be repaired or cleared for the app to start writing,
// which removes the whole failure mode instead of retrying around it.
var (
	repoDirMu   sync.RWMutex
	repoDirFunc func(root string) string
)

// SetRepoDirResolver installs the function deciding where the metadata of a
// worktree lives. It is called with the absolute notes folder and returns an
// empty string for "keep it in <root>/.git".
func SetRepoDirResolver(f func(root string) string) {
	repoDirMu.Lock()
	repoDirFunc = f
	repoDirMu.Unlock()
}

// repoDir returns the external metadata folder for root, or "" when the
// repository keeps its metadata inside the worktree.
func repoDir(root string) string {
	repoDirMu.RLock()
	f := repoDirFunc
	repoDirMu.RUnlock()
	if f == nil {
		return ""
	}
	return f(root)
}

// gitDirPath is the folder holding the metadata of the repository at root,
// wherever the platform puts it.
func gitDirPath(root string) string {
	if dir := repoDir(root); dir != "" {
		return dir
	}
	return filepath.Join(root, ".git")
}

// openRepository opens the repository of a worktree.
func openRepository(root string) (*git.Repository, error) {
	dir := repoDir(root)
	if dir == "" {
		return git.PlainOpen(root)
	}
	adoptInPlaceGitDir(root, dir)
	if _, err := os.Stat(dir); err != nil {
		if os.IsPermission(err) {
			return nil, err
		}
		return nil, git.ErrRepositoryNotExists
	}
	return git.Open(splitStorage(dir), osfs.New(root))
}

// initRepository creates an empty repository whose metadata lives in the
// folder returned by repoDir (or in <root>/.git on desktop).
func initRepository(root, branch string) (*git.Repository, error) {
	dir := repoDir(root)
	if dir == "" {
		return git.PlainInit(root, false)
	}
	if branch == "" {
		branch = "main"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st := splitStorage(dir)
	// Initialising bare and flipping core.bare afterwards is deliberate:
	// go-git's Init writes a ".git" pointer file into the worktree when the
	// metadata lives elsewhere, and shared storage may already hold a ".git"
	// the app is no longer allowed to touch. A bare init writes nothing there.
	r, err := git.InitWithOptions(st, nil, git.InitOptions{
		DefaultBranch: plumbing.NewBranchReferenceName(branch),
	})
	if err != nil {
		return nil, err
	}
	cfg, err := r.Config()
	if err != nil {
		return nil, err
	}
	cfg.Core.IsBare = false
	if err := st.SetConfig(cfg); err != nil {
		return nil, err
	}
	return git.Open(st, osfs.New(root))
}

// splitStorage builds the storer for an external metadata folder.
func splitStorage(dir string) *filesystem.Storage {
	return filesystem.NewStorage(osfs.New(dir), cache.NewObjectLRUDefault())
}

// adoptInPlaceGitDir carries an existing <root>/.git over to the external
// metadata folder the first time that folder is used, so notes committed by an
// earlier build keep their history.
//
// The old folder is left exactly as it is, even after a successful copy: it is
// the only copy the reader could still salvage with a desktop git, and on
// Android it often cannot be deleted anyway.
func adoptInPlaceGitDir(root, dir string) {
	if _, err := os.Stat(dir); err == nil {
		return
	}
	src := filepath.Join(root, ".git")
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return
	}
	// Only a repository that opens is worth carrying over; a stump holds no
	// history and is simply ignored.
	if _, err := git.PlainOpen(root); err != nil {
		return
	}
	if err := copyTree(src, dir); err != nil {
		removeTree(dir)
		return
	}
	if _, err := git.Open(splitStorage(dir), osfs.New(root)); err != nil {
		removeTree(dir)
	}
}

// copyTree copies dir into dst, creating dst. Only the pieces go-git writes are
// read, and a single unreadable file aborts the copy: a half-copied repository
// is worse than none.
func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyTree(from, to); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ResetRepo drops the repository metadata of a worktree — history included — so
// the folder can be initialised from scratch. The notes themselves are not
// touched, and neither is anything outside the metadata folder.
func ResetRepo(root string) error {
	dir := gitDirPath(root)
	removeTree(dir)
	if _, err := os.Stat(dir); err == nil {
		return errs.New(errs.CodePathInvalid, "无法清空仓库元数据")
	}
	return nil
}
