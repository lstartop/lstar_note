//go:build android

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"md-git-notes/internal/gitx"
)

// init installs the metadata location before the first repository is opened.
//
// The notes folder is shared storage: it is indexed by the media provider, and
// a `.git` written by an earlier install (a reinstall gives the app a new uid)
// can end up unreadable and undeletable. Keeping objects, refs, HEAD and the
// index in app-private storage means the notes folder is only ever used as a
// working tree, so the app starts writing notes even when that leftover `.git`
// is still there — it is simply never touched again.
func init() { gitx.SetRepoDirResolver(androidRepoDir) }

// androidRepoDir returns the app-private metadata folder of one notes folder.
// The name is a hash so paths with spaces or Chinese characters never have to
// appear on disk, and each workspace keeps its own history.
func androidRepoDir(notesRoot string) string {
	base := application.Android.StoragePath()
	if base == "" {
		base = externalFilesDir()
	}
	sum := sha256.Sum256([]byte(filepath.Clean(notesRoot)))
	return filepath.Join(base, "gitdata", hex.EncodeToString(sum[:8]))
}
