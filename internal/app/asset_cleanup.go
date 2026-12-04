package app

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/workspace"
)

// AssetCleanup reports what "清除未引用图片" removed, so the reader is told how
// much disk came back instead of a silent nothing.
type AssetCleanup struct {
	Removed int   `json:"removed"`
	Bytes   int64 `json:"bytes"`
}

// CleanUnused deletes the pictures under assets/ that no note mentions.
//
// A picture counts as referenced when any note in the library contains its
// workspace-relative path (with either slash style, in any letter case). Notes
// keep their images by path — uploads are written as assets/<note dir>/<id>.png
// and inserted as a relative link — so a plain substring test over the note
// bodies is both sufficient and conservative: a path mentioned in prose keeps
// the file instead of deleting something the reader still uses.
func (s *AssetService) CleanUnused(wsID string) *Result {
	if s.core == nil {
		return Fail(errs.New(errs.CodeUnknown, "服务未初始化"))
	}
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	out, err := cleanUnusedAssets(ctx.ws.LocalPath)
	if err != nil {
		return Fail(err)
	}
	return OK(out)
}

// cleanUnusedAssets walks assets/ and removes every picture the notes never
// mention. Folders left empty by the deletion are dropped too, so the tree does
// not keep a trail of empty "assets/资料/..." directories.
func cleanUnusedAssets(root string) (AssetCleanup, error) {
	out := AssetCleanup{}
	text, err := noteText(root)
	if err != nil {
		return out, err
	}
	// Markdown links may use backslashes (a Windows path pasted in) and the
	// same picture may be linked with different letter case on a case
	// insensitive file system, so both sides are normalised before matching.
	refs := strings.ToLower(strings.ReplaceAll(text, "\\", "/"))

	assetsRoot := filepath.Join(root, "assets")
	walkErr := filepath.WalkDir(assetsRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !workspace.IsImage(path.Ext(d.Name())) {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.Contains(refs, strings.ToLower(rel)) {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil // unreadable: leave it to the reader, never guess
		}
		if removeErr := os.Remove(p); removeErr != nil {
			return nil // one locked picture must not abort the whole cleanup
		}
		out.Removed++
		out.Bytes += info.Size()
		return nil
	})
	if walkErr != nil {
		return out, errs.Wrap(errs.CodeUnknown, "扫描图片目录失败", walkErr)
	}
	pruneEmptyAssetDirs(assetsRoot)
	return out, nil
}

// noteText concatenates every note body in the library. A note that cannot be
// read aborts the cleanup: not knowing what it references is exactly the case
// where deleting would be a guess.
func noteText(root string) (string, error) {
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(path.Ext(d.Name()), ".md") {
			return nil
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return errs.Wrap(errs.CodeUnknown, "读取文章失败："+d.Name(), readErr)
		}
		b.Write(raw)
		b.WriteByte('\n')
		return nil
	})
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

// pruneEmptyAssetDirs removes the folders the cleanup emptied, deepest first.
// os.Remove refuses to delete a folder that still holds files, which is the
// safety check: empty is the only thing that goes.
func pruneEmptyAssetDirs(assetsRoot string) {
	var dirs []string
	_ = filepath.WalkDir(assetsRoot, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, dir := range dirs {
		_ = os.Remove(dir) // fails (harmlessly) unless it is empty
	}
}
