//go:build !android

package app

import (
	"os"
	"path/filepath"

	"md-git-notes/internal/errs"
)

// defaultNotesRoot returns the default notes directory on desktop systems.
func defaultNotesRoot() string {
	home, _ := os.UserHomeDir()
	return home + "/MD-Git-Notes"
}

// defaultNotesRootPath is defaultNotesRoot without any filesystem work, for the
// launch check that must not create or repair anything.
func defaultNotesRootPath() string { return defaultNotesRoot() }

// ensureDefaultNotesRoot leaves folder creation to the caller on desktop: the
// path is only a suggestion for the clone dialog and for opening a workspace,
// both of which create what they need.
func ensureDefaultNotesRoot() (string, error) {
	return defaultNotesRoot(), nil
}

// legacyNotesRoots is Android-only: desktop folders are picked by the reader
// and none of them is ever considered stale.
func legacyNotesRoots() []string { return nil }

// platformDirSupported reports whether a native folder picker exists.
func platformDirSupported() bool { return true }

// nativeSaveSupported reports whether the platform has a native "save as"
// dialog. Android has no filesystem path to give back, so the archive is handed
// to the Java ACTION_CREATE_DOCUMENT flow instead.
func nativeSaveSupported() bool { return true }

// exportStagingDir is a throwaway folder for the archive being packed. It only
// lives there for the seconds between packing and moving to the path the reader
// picked, so it must never be the reader's Downloads folder.
func exportStagingDir() string {
	return filepath.Join(os.TempDir(), "lstarnote-export")
}

// revealAndroid is unused on desktop platforms (RevealInExplorer branches on
// platformDirSupported first).
func revealAndroid(root string, isDir bool, target string) *Result {
	return Fail(errs.New(errs.CodeUnknown, "当前平台不支持"))
}
