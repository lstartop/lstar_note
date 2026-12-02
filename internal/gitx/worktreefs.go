package gitx

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/osfs"
)

// Where the working tree is read from.
//
// go-git walks the whole worktree whenever it needs a status: every file is
// opened, every directory is listed, and the first error aborts the walk. That
// is fine for a directory git owns, but a notes folder is a folder the reader
// has been using for years: it can hold a `.git` from a repository this build
// does not use, a `.git-broken-*` copy left by an earlier repair, or a note
// that was made read-only (copied from a backup, restored from another
// machine). Any of those answers EACCES, and one unreadable entry used to turn
// into "permission denied" for the entire library even though every note was
// perfectly readable.
//
// The fix is not to clean them up but to keep them out of the way of the walk:
// git never needs another repository's metadata, and an unlistable folder
// cannot be synced anyway. Skipping them here removes the failure mode for
// every caller at once.
func worktree(root string) billy.Filesystem {
	return &hiddenEntries{Filesystem: osfs.New(root)}
}

// hiddenEntries hides git's own leftovers from directory listings.
type hiddenEntries struct {
	billy.Filesystem
}

// ReadDir lists a directory without the entries git must never look inside.
func (h *hiddenEntries) ReadDir(path string) ([]os.FileInfo, error) {
	entries, err := h.Filesystem.ReadDir(path)
	if err != nil {
		return nil, err
	}
	kept := entries[:0]
	for _, e := range entries {
		if isGitLeftover(e.Name()) {
			continue
		}
		// A folder the system will not let us list would abort the walk a few
		// lines later, taking the whole status with it. Leaving it out keeps the
		// notes that are readable workable — a folder nobody can read cannot be
		// synced anyway.
		if e.IsDir() && !h.listable(h.Filesystem.Join(path, e.Name())) {
			continue
		}
		kept = append(kept, e)
	}
	return kept, nil
}

// listable reports whether a directory can be listed. A folder that vanished
// between the listing and this call is kept: the walk treats it as missing on
// its own.
func (h *hiddenEntries) listable(path string) bool {
	if _, err := h.Filesystem.ReadDir(path); err != nil {
		return os.IsNotExist(err)
	}
	return true
}

// OpenFile opens a file, replacing one the system will not let us write.
//
// go-git writes every tracked file through OpenFile(O_WRONLY|O_CREATE|O_TRUNC);
// a read-only note answers EACCES there, so a pull would stop at the first old
// file even though the folder itself is writable. Deleting the entry first is
// allowed (that right comes from the folder) and the fresh copy is written into
// the freed name.
func (h *hiddenEntries) OpenFile(path string, flag int, perm os.FileMode) (billy.File, error) {
	f, err := h.Filesystem.OpenFile(path, flag, perm)
	if err == nil || !isPermissionError(err) || !writesTo(flag) {
		return f, err
	}
	if rerr := h.Filesystem.Remove(path); rerr != nil {
		return nil, err
	}
	return h.Filesystem.OpenFile(path, flag, perm)
}

// Create is the same for the truncating form go-git uses when it writes a new
// file rather than checking one out.
func (h *hiddenEntries) Create(path string) (billy.File, error) {
	f, err := h.Filesystem.Create(path)
	if err == nil || !isPermissionError(err) {
		return f, err
	}
	if rerr := h.Filesystem.Remove(path); rerr != nil {
		return nil, err
	}
	return h.Filesystem.Create(path)
}

// Rename falls back to removing the destination when the platform refuses to
// replace it. Only a permission error takes that path, and only when the
// destination exists, so a rename that failed for any other reason is reported
// untouched.
func (h *hiddenEntries) Rename(from, to string) error {
	err := h.Filesystem.Rename(from, to)
	if err == nil || !isPermissionError(err) {
		return err
	}
	if _, serr := h.Filesystem.Stat(to); serr != nil {
		return err
	}
	if rerr := h.Filesystem.Remove(to); rerr != nil {
		return err
	}
	return h.Filesystem.Rename(from, to)
}

// writesTo reports whether an open flag intends to change the file.
func writesTo(flag int) bool {
	return flag&(os.O_WRONLY|os.O_RDWR|os.O_APPEND|os.O_CREATE|os.O_TRUNC) != 0
}

// isGitLeftover reports whether a name belongs to a repository we are not
// using: `.git` itself (which go-git skips anyway), the `.git-broken-<time>`
// copies produced by a failed repair, and any other `.git`-separated entry.
//
// Users never name a note like this, and the `.gitignore` / `.gitattributes`
// files are `.git`-prefixed but not `.git-`, so they keep working.
func isGitLeftover(name string) bool {
	if name == ".git" {
		return true
	}
	return strings.HasPrefix(name, ".git-") || strings.HasPrefix(name, ".git.")
}

// writeNoteFile writes a note into the working tree, replacing a file the
// system will not let us rewrite.
//
// A read-only note can be read but never overwritten — os.WriteFile answers
// EACCES, which used to turn every pull into "写入远端文件失败". Removing the
// entry and creating a new one still works, because the right to delete comes
// from the folder rather than the file. That is the difference between a pull
// that fails and a pull that replaces the old copy.
func writeNoteFile(abs string, content []byte) error {
	err := os.WriteFile(abs, content, 0o644)
	if err == nil || !isPermissionError(err) {
		return err
	}
	if rerr := os.Remove(abs); rerr != nil {
		// Keep the original cause: it is the write that the reader cares about.
		return err
	}
	return os.WriteFile(abs, content, 0o644)
}

// isPermissionError reports whether err is the filesystem refusing access, as
// opposed to a network or repository answer.
func isPermissionError(err error) bool {
	return errors.Is(err, fs.ErrPermission) || os.IsPermission(err)
}
