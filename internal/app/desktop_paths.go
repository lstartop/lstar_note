//go:build !android

package app

import "os"

import "md-git-notes/internal/errs"

// defaultNotesRoot returns the default notes directory on desktop systems.
func defaultNotesRoot() string {
	home, _ := os.UserHomeDir()
	return home + "/MD-Git-Notes"
}

// ensureDefaultNotesRoot leaves folder creation to the caller on desktop: the
// path is only a suggestion for the clone dialog and for opening a workspace,
// both of which create what they need.
func ensureDefaultNotesRoot() (string, error) {
	return defaultNotesRoot(), nil
}

// migrateLegacyNotesRoot is Android-only: desktop folders were never renamed.
func migrateLegacyNotesRoot() (string, string, bool) { return "", "", false }

// migrateRelocatedNotesRoot is Android-only: the desktop build never had an
// app-private fallback folder to move notes back from.
func migrateRelocatedNotesRoot() (string, string, bool) { return "", "", false }

// platformDirSupported reports whether a native folder picker exists.
func platformDirSupported() bool { return true }

// revealAndroid is unused on desktop platforms (RevealInExplorer branches on
// platformDirSupported first).
func revealAndroid(root string, isDir bool, target string) *Result {
	return Fail(errs.New(errs.CodeUnknown, "当前平台不支持"))
}
