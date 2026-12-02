package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// errFolderHoldsNotes is returned when a folder that cannot be used still holds
// notes: those notes are the library, so the folder is never moved or deleted
// behind the reader's back.
var errFolderHoldsNotes = errors.New("文件夹里还有笔记")

// prepareNotesFolder creates the folder if needed and proves it is writable, so
// a folder that exists but cannot be written into is caught before any note is
// touched.
func prepareNotesFolder(root string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	probe := filepath.Join(root, ".mdgn-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return err
	}
	// A probe that cannot be removed still proved the folder is writable; it
	// must not send the caller into "recover the folder" and move notes aside.
	_ = os.Remove(probe)
	return nil
}

// recoverNotesFolder clears an unusable and empty notes folder out of the way so
// a fresh one can take its place, and only reports an error when there is
// something worth keeping (or when even the rename is refused).
//
// The case it exists for: a reinstall gives the app a new uid, and a folder
// created by the previous install then belongs to somebody else. Everything
// inside answers EACCES/EPERM, so neither `.git` nor a probe file can be written
// there — but the folder itself can still be renamed, because its parent
// (Documents) is writable. Moving the whole entry aside is the one operation
// that works, and it is what the reader was doing by hand.
//
// Nothing is ever deleted: the old folder keeps its name plus an "-old-<time>"
// suffix, visible in any file manager, and a folder holding any note is left
// untouched with an error instead.
func recoverNotesFolder(root string) error {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(root, 0o755)
		}
		return err
	}
	if !info.IsDir() {
		// A plain file (or something stranger) took the folder name; it is not
		// a library, so it can simply be moved aside.
		if err := os.Rename(root, asidePath(root)); err != nil {
			return err
		}
		return os.MkdirAll(root, 0o755)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		// Cannot even list it: nothing can be learned about its content, so it
		// is left alone and the caller reports the original failure.
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			return errFolderHoldsNotes
		}
	}
	if err := os.Rename(root, asidePath(root)); err == nil {
		return os.MkdirAll(root, 0o755)
	}
	// The entry could not be renamed: an empty-of-notes folder may still be
	// removable in place, which is enough to start over.
	if err := os.Remove(root); err != nil {
		return err
	}
	return os.MkdirAll(root, 0o755)
}

// asidePath returns an unused name next to root for the folder being replaced,
// so two repairs never collide on the same timestamp.
func asidePath(root string) string {
	base := root + "-old-" + time.Now().Format("20060102-150405")
	for i := 0; i < 20; i++ {
		candidate := base
		if i > 0 {
			candidate = base + "-" + strconv.Itoa(i)
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return filepath.Join(filepath.Dir(root), ".old-"+strconv.FormatInt(time.Now().UnixNano(), 10))
}
