package app

import (
	"archive/zip"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"md-git-notes/internal/errs"
)

// ExportFile describes an archive staged for the system save dialog.
type ExportFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Files counts what went into the archive so the UI can say how much was
	// exported (and so an empty library is obvious instead of a mystery zip).
	Files int `json:"files"`
	// Cancelled means the reader closed the "save as" dialog: nothing was
	// written and the UI has nothing to report.
	Cancelled bool `json:"cancelled"`
}

// Export packs the whole library (notes and referenced images) into one zip and
// hands it to the reader.
//
// A phone has no folder picker that yields a filesystem path, so the archive is
// written inside the app sandbox first; the frontend then hands that path to
// ACTION_CREATE_DOCUMENT, which lets the reader choose where it lands (Downloads,
// a cloud drive, an SD card) without the app holding any storage permission.
//
// On desktop the archive is packed into a throwaway folder and then moved to
// the path chosen in the native "save as" dialog — exports never land in a
// folder the reader did not pick.
func (s *WorkspaceService) Export(id string) *Result {
	if s.core == nil {
		return Fail(errs.New(errs.CodeUnknown, "服务未初始化"))
	}
	ws, ok := s.core.Store().FindWorkspace(id)
	if !ok {
		return Fail(errs.New(errs.CodeNotFound, "工作区不存在"))
	}
	out, err := stageLibraryExport(ws.LocalPath, ws.Name)
	if err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "打包笔记失败，请检查笔记目录是否可读", err))
	}
	if !nativeSaveSupported() || s.core.saveFile == nil {
		return OK(out)
	}
	return s.saveStagedExport(out)
}

// saveStagedExport asks where the archive should go and moves it there. A
// cancelled dialog removes the staged copy and reports nothing, so closing the
// dialog is not an error the reader has to dismiss.
func (s *WorkspaceService) saveStagedExport(staged ExportFile) *Result {
	dest, err := s.core.saveFile("导出笔记库", staged.Name, exportStartDir())
	if err != nil {
		_ = os.Remove(staged.Path)
		if cancelled(err) {
			return OK(ExportFile{Cancelled: true})
		}
		return Fail(errs.Wrap(errs.CodeUnknown, "打开保存对话框失败", err))
	}
	dest = strings.TrimSpace(dest)
	if dest == "" {
		_ = os.Remove(staged.Path)
		return OK(ExportFile{Cancelled: true})
	}
	// Some dialogs return the bare name when the reader clears the extension;
	// the archive is a zip either way.
	if path.Ext(dest) == "" {
		dest += ".zip"
	}
	if err := moveFile(staged.Path, dest); err != nil {
		_ = os.Remove(staged.Path)
		return Fail(errs.Wrap(errs.CodeUnknown, "写入导出文件失败", err))
	}
	return OK(ExportFile{Path: dest, Name: path.Base(dest), Files: staged.Files})
}

// exportDir is where archives are staged; a variable so tests never write into
// the reader's Downloads folder.
var exportDir = exportStagingDir

// stageLibraryExport writes <name>-<timestamp>.zip into the staging folder.
func stageLibraryExport(root, name string) (ExportFile, error) {
	dir := exportDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ExportFile{}, err
	}
	// One archive at a time: leftovers from earlier exports would otherwise
	// stay in the sandbox for good.
	clearStagedExports(dir)

	leaf := exportBaseName(name) + "-" + time.Now().Format("20060102-1504") + ".zip"
	dest := filepath.Join(dir, leaf)
	files, err := writeLibraryZip(root, dest)
	if err != nil {
		_ = os.Remove(dest)
		return ExportFile{}, err
	}
	return ExportFile{Path: dest, Name: leaf, Files: files}, nil
}

// writeLibraryZip walks the notes folder and deflates every visible file.
//
// Entries the app cannot read are skipped rather than failing the whole export:
// a single unreadable note should not cost the reader the other hundred.
func writeLibraryZip(root, dest string) (int, error) {
	out, err := os.Create(dest)
	if err != nil {
		return 0, err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	files := 0
	walkErr := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if skipInExport(rel) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil
		}
		hdr, hdrErr := zip.FileInfoHeader(info)
		if hdrErr != nil {
			return nil
		}
		hdr.Name = rel
		hdr.Method = zip.Deflate
		w, createErr := zw.CreateHeader(hdr)
		if createErr != nil {
			return createErr
		}
		src, openErr := os.Open(p)
		if openErr != nil {
			return nil
		}
		_, copyErr := io.Copy(w, src)
		src.Close()
		if copyErr != nil {
			return copyErr
		}
		files++
		return nil
	})
	if walkErr != nil {
		_ = zw.Close()
		return files, walkErr
	}
	return files, zw.Close()
}

// skipInExport drops the app's own bookkeeping. Dot-entries (.git, .mdgn,
// .nomedia) are metadata, never notes, so an export holds only the library.
func skipInExport(rel string) bool {
	base := path.Base(rel)
	return base != "." && strings.HasPrefix(base, ".")
}

// exportStartDir is where the "save as" dialog opens: Downloads when it exists
// (the usual destination for an export), the home folder otherwise.
func exportStartDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	downloads := filepath.Join(home, "Downloads")
	if info, statErr := os.Stat(downloads); statErr == nil && info.IsDir() {
		return downloads
	}
	return home
}

// moveFile puts the staged archive at the chosen path. Renaming fails when the
// temp folder and the destination are on different volumes (a very common case
// on Windows: temp on C:, export to D:), so that falls back to a copy.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return os.Remove(src)
}

// clearStagedExports removes archives left by earlier exports.
func clearStagedExports(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".zip") {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

// exportBaseName makes a workspace name safe to suggest as a file name while
// keeping Chinese characters intact.
func exportBaseName(name string) string {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	clean = strings.Trim(clean, ". ")
	if clean == "" {
		return "lstarnote"
	}
	return clean
}
