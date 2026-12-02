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
// only used to build the well-known path for the app-scoped external directory
// when MainActivity has not written its marker file yet.
const androidAppID = "com.wails.app"

// androidStorageRoot is the user-visible shared storage root.
const androidStorageRoot = "/storage/emulated/0"

// androidDocumentsRoot is the shared Documents folder. Anything written here is
// reachable by system file managers, USB mounts and desktop sync tools, but
// Android 11+ only allows it once the user grants "all files access"
// (MANAGE_EXTERNAL_STORAGE). Writes fail with EACCES until then, which is why
// the folder is probed before a workspace is created.
const androidDocumentsRoot = androidStorageRoot + "/Documents"

// defaultNotesDirName is the single, fixed notes folder on Android. Choosing a
// folder is not offered: SAF grants cannot be used with plain file APIs (and
// therefore not with git), so one predictable location is both simpler and
// more reliable.
const defaultNotesDirName = "lstarnote"

// legacyNotesDirName was the folder name before the location was fixed. It is
// renamed in place the first time the new folder is used, so existing notes
// keep working without the reader moving anything.
const legacyNotesDirName = "Lstar Note"

// externalMarkerFile is written by MainActivity.onCreate with the path that
// getExternalFilesDir() actually resolved to (the package and the user id are
// not something Go can guess reliably).
const externalMarkerFile = "external-dir.txt"

// externalFilesDir returns the app's external files directory, falling back to
// the well-known path when the marker is missing (first launch, blocked
// external storage).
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

// sharedNotesRoot is the fixed notes folder: user-visible and copiable.
func sharedNotesRoot() string {
	return filepath.Join(androidDocumentsRoot, defaultNotesDirName)
}

// privateNotesDirs lists the app-scoped folders an earlier build fell back to
// when shared storage was not writable. Only the one-time migration below reads
// from them; nothing is ever written there any more.
func privateNotesDirs() []string {
	out := []string{filepath.Join(externalFilesDir(), "Notes")}
	if p := application.Android.StoragePath(); p != "" {
		out = append(out, filepath.Join(p, "Notes"))
	}
	return out
}

// migrateLegacyNotesRoot renames the old "Lstar Note" folder to the fixed name
// so readers who already have notes do not end up with two separate libraries.
// It returns the old path, the new path and whether a rename actually happened;
// the caller uses that to repoint recorded workspaces. A failure is harmless:
// the new folder is simply created empty.
func migrateLegacyNotesRoot() (string, string, bool) {
	dst := sharedNotesRoot()
	if _, err := os.Stat(dst); err == nil {
		return "", "", false
	}
	old := filepath.Join(androidDocumentsRoot, legacyNotesDirName)
	info, err := os.Stat(old)
	if err != nil || !info.IsDir() {
		return "", "", false
	}
	if err := os.Rename(old, dst); err != nil {
		return "", "", false
	}
	return old, dst, true
}

// migrateRelocatedNotesRoot moves notes that an earlier build wrote into an
// app-private folder back under Documents, so a library that appeared to have
// moved shows up again at the documented path. Existing files are never
// overwritten and a `.git` is never copied — the destination keeps its own
// repository and the restored notes simply arrive as untracked files.
func migrateRelocatedNotesRoot() (string, string, bool) {
	src := ""
	for _, dir := range privateNotesDirs() {
		if info, err := os.Stat(dir); err == nil && info.IsDir() && hasEntries(dir) {
			src = dir
			break
		}
	}
	if src == "" {
		return "", "", false
	}
	dst := sharedNotesRoot()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", "", false
	}
	// Without "all files access" the destination is not writable; leaving the
	// notes where they are beats a half-finished move.
	probe := filepath.Join(dst, ".mdgn-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return "", "", false
	}
	_ = os.Remove(probe)

	moved := false
	entries, _ := os.ReadDir(src)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		target := filepath.Join(dst, name)
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := os.Rename(filepath.Join(src, name), target); err != nil {
			continue
		}
		moved = true
	}
	if !moved {
		return "", "", false
	}
	return src, dst, true
}

// hasEntries reports whether dir holds anything besides dot entries.
func hasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			return true
		}
	}
	return false
}

// ensureDefaultNotesRoot returns the one fixed notes folder.
//
// The location is a promise: notes always live in Documents/lstarnote, where
// every file manager and USB mount can see them. Earlier builds fell back to an
// app-private folder whenever shared storage was not writable, which made the
// library look like it had moved. That fallback is gone — a missing "all files
// access" grant now surfaces as one actionable error instead of a different
// path.
func ensureDefaultNotesRoot() (string, error) {
	_, _, _ = migrateLegacyNotesRoot()
	_, _, _ = migrateRelocatedNotesRoot()

	root := sharedNotesRoot()
	err := prepareNotesFolder(root)
	if err != nil {
		// The folder exists but is not ours to write into (a reinstall gives
		// the app a new uid, and the old entry then answers EACCES/EPERM for
		// everything inside). Move the whole entry aside and start a fresh one,
		// which is exactly the fix the reader was applying by hand.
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

// prepareNotesFolder creates the folder if needed and proves it is writable, so
// a folder that exists but cannot be written into is caught before any note is
// touched.

// notesRootError explains the two ways writing can be refused, in the order
// they actually happen. "All files access" is missing on a fresh install, while
// a folder left behind by an earlier install belongs to a uid the system no
// longer grants us — that one cannot be fixed by a permission switch, and
// telling the reader to look for one sends them in circles.
func notesRootError(err error) error {
	if errors.Is(err, fs.ErrPermission) || os.IsPermission(err) || errors.Is(err, errFolderHoldsNotes) {
		return errs.New(errs.CodePathInvalid,
			"无法写入 Documents/lstarnote：若未开启「所有文件访问」权限，请在系统设置里为 Lstar Note 开启；"+
				"若已开启，说明该目录由旧版本创建、系统已收回写入权，请用文件管理器删除 Documents/lstarnote 后重试")
	}
	return errs.Wrap(errs.CodeUnknown, "无法准备笔记目录 Documents/lstarnote", err)
}

// ensureRepoUsable opens the folder's own repository before the reader taps
// 开始写笔记, so a damaged one is repaired now instead of failing the first
// write. On Android the metadata lives in app-private storage (see
// internal/app/gitdir_android.go), so a `.git` left in the notes folder by an
// older install is irrelevant here: it is never read, renamed or deleted, which
// is the only thing that works once the system has taken away access to it.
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

// isAppPrivatePath reports whether p lives somewhere the system file manager
// refuses to browse. Since Android 11 both Android/data and Android/obb are
// off-limits to DocumentsUI, so handing those URIs over opens nothing.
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
		return Fail(errors.New("笔记在应用私有目录，文件管理器无法打开；开启「所有文件访问」后可存到 Documents/lstarnote"))
	}
	rel := strings.TrimPrefix(clean, androidStorageRoot+"/")
	// PathEscape percent-encodes both the separators and the spaces, which the
	// documents provider requires.
	uri := "content://com.android.externalstorage.documents/document/primary%3A" +
		url.PathEscape(rel)
	application.Android.OpenURL(uri)
	return OK(true)
}
