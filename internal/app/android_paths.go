//go:build android

package app

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
)

// androidAppID is the applicationId in build/android/app/build.gradle. It is
// only used to build the well-known path for the app-scoped directories when
// MainActivity has not written its marker file yet.
const androidAppID = "com.wails.app"

// androidStorageRoot is the user-visible shared storage root.
const androidStorageRoot = "/storage/emulated/0"

// androidMediaRoot holds the app-specific media directories. Unlike Documents
// this is owned by the app: Android creates "<pkg>" under Android/media for us
// and never asks for "all files access", so writes simply work. It is also the
// one app directory a file manager can still browse on Android 11+ (Android/data
// is hidden there), which is why the notes live here.
const androidMediaRoot = androidStorageRoot + "/Android/media"

// androidDocumentsRoot is the shared Documents folder. This build never writes
// there (it would need "all files access"), so the path is only used to
// recognise workspace records left by older versions.
const androidDocumentsRoot = androidStorageRoot + "/Documents"

// defaultNotesDirName is the single, fixed notes folder on Android. Choosing a
// folder is not offered: SAF grants cannot be used with plain file APIs (and
// therefore not with git), so one predictable location is both simpler and
// more reliable.
const defaultNotesDirName = "lstarnote"

// legacyNotesDirName was the folder name before the location was fixed.
const legacyNotesDirName = "Lstar Note"

// externalMarkerFile is written by MainActivity.onCreate with the path that
// getExternalFilesDir() actually resolved to (the package and the user id are
// not something Go can guess reliably).
const externalMarkerFile = "external-dir.txt"

// mediaMarkerFile is the same for getExternalMediaDirs()[0].
const mediaMarkerFile = "external-media-dir.txt"

// externalFilesDir returns the app's external files directory, falling back to
// the well-known path when the marker is missing (first launch, blocked
// external storage). It stores git metadata, not notes.
func externalFilesDir() string {
	if base := application.Android.StoragePath(); base != "" {
		if raw, err := os.ReadFile(filepath.Join(base, externalMarkerFile)); err == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				return p
			}
		}
	}
	return filepath.Join(androidStorageRoot, "Android", "data", androidAppID, "files")
}

// externalMediaDir returns <shared>/Android/media/<pkg>: writable without any
// permission, and visible to system file managers and USB mounts.
func externalMediaDir() string {
	if base := application.Android.StoragePath(); base != "" {
		if raw, err := os.ReadFile(filepath.Join(base, mediaMarkerFile)); err == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				return p
			}
		}
	}
	return filepath.Join(androidMediaRoot, androidAppID)
}

// sharedNotesRoot is the fixed notes folder: always writable, always visible.
func sharedNotesRoot() string {
	return filepath.Join(externalMediaDir(), defaultNotesDirName)
}

// defaultNotesRootPath is the fixed folder without creating or repairing it, so
// the launch check can look at a leftover folder before anything touches it.
func defaultNotesRootPath() string { return sharedNotesRoot() }

// legacyNotesRoots lists the folders an older build used on Android. The new
// build never writes there (Documents needs "all files access"), so workspace
// records pointing at them are dropped instead of being opened into a folder
// that answers EACCES on the first save.
func legacyNotesRoots() []string {
	return []string{
		filepath.Join(androidDocumentsRoot, defaultNotesDirName),
		filepath.Join(androidDocumentsRoot, legacyNotesDirName),
	}
}

// ensureDefaultNotesRoot returns the one fixed notes folder.
//
// The location is a promise: notes always live in
// Android/media/com.wails.app/lstarnote, where the app can write without any
// permission and a file manager can still find them. Creation is the only work
// needed on a healthy install; a folder left by another install (or a corrupted
// one) is moved aside and rebuilt, so a stale entry can never block writing.
func ensureDefaultNotesRoot() (string, error) {
	root := sharedNotesRoot()
	err := prepareNotesFolder(root)
	if err != nil {
		if rerr := recoverNotesFolder(root); rerr == nil {
			err = prepareNotesFolder(root)
		}
	}
	if err != nil {
		return "", notesRootError(err)
	}
	if err := ensureRepoUsable(root); err != nil {
		return "", err
	}
	return root, nil
}

// notesRootError explains a folder the app cannot write. Both the folder and
// its parent belong to the app, so this is no longer a permission question: the
// entry is either corrupted or held by a file of the same name.
func notesRootError(err error) error {
	if errors.Is(err, fs.ErrPermission) || os.IsPermission(err) || errors.Is(err, errFolderHoldsNotes) {
		return errs.New(errs.CodePathInvalid,
			"无法写入笔记目录（Android/media/com.wails.app/lstarnote）：该目录已被占用或损坏，"+
				"请重启应用重试；如果仍然失败，用文件管理器删除该目录后再打开")
	}
	return errs.Wrap(errs.CodeUnknown, "无法准备笔记目录 Android/media/com.wails.app/lstarnote", err)
}

// ensureRepoUsable opens the folder's own repository before the reader taps
// 开始写笔记, so a damaged one is repaired now instead of failing the first
// write. On Android the metadata lives in app-private storage (see
// internal/app/gitdir_android.go), so a `.git` left in the notes folder by an
// older install is irrelevant here: it is never read, renamed or deleted.
func ensureRepoUsable(root string) error {
	if _, err := gitx.Open(root, "main", true); err != nil {
		return err
	}
	gitx.ClearGitBackups(root)
	return nil
}

// platformDirSupported reports whether the platform lets the reader pick an
// arbitrary folder. Android offers none: a SAF grant gives content:// access
// that the note store and go-git cannot use, so the location is fixed.
func platformDirSupported() bool { return false }

// exportStagingDir is where an export archive is written before the system save
// dialog copies it out. It lives in the app's private files directory: only this
// process needs to read it, and it is cleaned up with the app.
func exportStagingDir() string {
	base := application.Android.StoragePath()
	if base == "" {
		base = externalFilesDir()
	}
	return filepath.Join(base, "export")
}

// nativeSaveSupported reports whether the platform has a native "save as"
// dialog that yields a filesystem path. Android's SAF dialog answers with a
// content:// uri, which is handled by the Java bridge instead.
func nativeSaveSupported() bool { return false }

// isAppPrivatePath reports whether p lives somewhere the system file manager
// refuses to browse. Since Android 11 both Android/data and Android/obb are
// off-limits to DocumentsUI, so handing those URIs over opens nothing;
// Android/media stays browsable, which is why the notes live there.
func isAppPrivatePath(p string) bool {
	clean := filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(clean, androidStorageRoot+"/") {
		return true
	}
	for _, hidden := range []string{"/Android/data/", "/Android/obb/"} {
		if strings.Contains(clean, hidden) {
			return true
		}
	}
	return false
}

// revealAndroid opens a directory on Android via the system file manager. Only
// paths under shared storage can be handed to DocumentsUI, so a workspace that
// fell back to app-private storage explains the situation instead of opening
// nothing.
func revealAndroid(root string, isDir bool, target string) *Result {
	_ = isDir
	_ = target
	clean := filepath.ToSlash(filepath.Clean(root))
	if isAppPrivatePath(clean) {
		return Fail(errors.New("笔记在应用私有目录，文件管理器无法打开"))
	}
	rel := strings.TrimPrefix(clean, androidStorageRoot+"/")
	// PathEscape percent-encodes both the separators and the spaces, which the
	// documents provider requires.
	uri := "content://com.android.externalstorage.documents/document/primary%3A" +
		url.PathEscape(rel)
	application.Android.OpenURL(uri)
	return OK(true)
}
