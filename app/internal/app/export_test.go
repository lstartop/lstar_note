package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Export must carry every note and referenced image, while leaving the app's
// own bookkeeping (git metadata, the index, .nomedia) out of the archive.
func TestExportPacksNotesAndImagesOnly(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	// A throwaway staging folder: never write into the real Downloads folder.
	staging := t.TempDir()
	exportDir = func() string { return staging }
	defer func() { exportDir = exportStagingDir }()

	files := map[string]string{
		"第一篇.md":                     "# 第一篇\n",
		"目录/子笔记.md":                  "hello\n",
		"assets/cover.png":           "not-really-a-png",
		".nomedia":                   "",
		".git/HEAD":                  "ref: refs/heads/main\n",
		".mdgn/index.json":           "{}",
		"目录/.DS_Store-ish-hidden.md": "hidden\n",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	addTestWorkspace(t, st, "ws-export", root, "")

	res := NewWorkspaceService(core).Export("ws-export")
	if res.Code != 0 {
		t.Fatalf("export failed: %s", res.Message)
	}
	out, ok := res.Data.(ExportFile)
	if !ok {
		t.Fatalf("unexpected payload %T", res.Data)
	}
	if out.Files != 3 {
		t.Fatalf("files = %d, want 3 (two notes and one image)", out.Files)
	}

	reader, err := zip.OpenReader(out.Path)
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer reader.Close()

	got := map[string]bool{}
	for _, f := range reader.File {
		got[f.Name] = true
	}
	for _, want := range []string{"第一篇.md", "目录/子笔记.md", "assets/cover.png"} {
		if !got[want] {
			t.Errorf("archive is missing %q (has %v)", want, got)
		}
	}
	for _, unwanted := range []string{".nomedia", ".git/HEAD", ".mdgn/index.json"} {
		if got[unwanted] {
			t.Errorf("archive should not contain %q", unwanted)
		}
	}
}

// An empty library is reported as zero files so the UI can say so instead of
// handing the reader an empty archive.
func TestExportOfEmptyLibraryCountsNothing(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	exportDir = func() string { return t.TempDir() }
	defer func() { exportDir = exportStagingDir }()
	addTestWorkspace(t, st, "ws-empty", root, "")

	res := NewWorkspaceService(core).Export("ws-empty")
	if res.Code != 0 {
		t.Fatalf("export failed: %s", res.Message)
	}
	if out, _ := res.Data.(ExportFile); out.Files != 0 {
		t.Fatalf("files = %d, want 0", out.Files)
	}
}

// Desktop: the archive ends up exactly where the "save as" dialog points, and
// the staging copy is moved rather than left behind.
func TestExportWritesToChosenPath(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	staging := t.TempDir()
	exportDir = func() string { return staging }
	defer func() { exportDir = exportStagingDir }()
	writeLibrary(t, root, map[string]string{"笔记.md": "# 笔记\n"})
	addTestWorkspace(t, st, "ws-save", root, "")

	dest := filepath.Join(t.TempDir(), "我的备份.zip")
	core.SetSaveFilePicker(func(title, defaultName, startDir string) (string, error) {
		if !strings.HasSuffix(defaultName, ".zip") {
			t.Errorf("suggested name %q should end in .zip", defaultName)
		}
		if startDir == "" {
			t.Error("dialog should open somewhere instead of nowhere")
		}
		return dest, nil
	})

	res := NewWorkspaceService(core).Export("ws-save")
	if res.Code != 0 {
		t.Fatalf("export failed: %s", res.Message)
	}
	out, _ := res.Data.(ExportFile)
	if out.Cancelled {
		t.Fatal("cancelled = true, want a written archive")
	}
	if out.Path != dest {
		t.Fatalf("path = %q, want %q", out.Path, dest)
	}
	if out.Files != 1 {
		t.Fatalf("files = %d, want 1", out.Files)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("archive is not at the chosen path: %v", err)
	}
	if left, _ := os.ReadDir(staging); len(left) != 0 {
		t.Fatalf("staging still holds %d files after the move", len(left))
	}
}

// A path typed without an extension still produces a zip the reader can open.
func TestExportAppendsZipExtension(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	exportDir = func() string { return t.TempDir() }
	defer func() { exportDir = exportStagingDir }()
	writeLibrary(t, root, map[string]string{"笔记.md": "# 笔记\n"})
	addTestWorkspace(t, st, "ws-noext", root, "")

	dir := t.TempDir()
	core.SetSaveFilePicker(func(title, defaultName, startDir string) (string, error) {
		return filepath.Join(dir, "备份"), nil
	})

	res := NewWorkspaceService(core).Export("ws-noext")
	if res.Code != 0 {
		t.Fatalf("export failed: %s", res.Message)
	}
	if out, _ := res.Data.(ExportFile); out.Path != filepath.Join(dir, "备份.zip") {
		t.Fatalf("path = %q, want the .zip suffix added", out.Path)
	}
}

// Closing the dialog is a choice: nothing is written and the call still
// succeeds, so the UI has no error to show.
func TestExportCancelledWritesNothing(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	staging := t.TempDir()
	exportDir = func() string { return staging }
	defer func() { exportDir = exportStagingDir }()
	writeLibrary(t, root, map[string]string{"笔记.md": "# 笔记\n"})
	addTestWorkspace(t, st, "ws-cancel", root, "")
	core.SetSaveFilePicker(func(title, defaultName, startDir string) (string, error) { return "", nil })

	res := NewWorkspaceService(core).Export("ws-cancel")
	if res.Code != 0 {
		t.Fatalf("cancel should not fail: %s", res.Message)
	}
	if out, _ := res.Data.(ExportFile); !out.Cancelled {
		t.Fatal("cancelled = false, want true")
	}
	if left, _ := os.ReadDir(staging); len(left) != 0 {
		t.Fatalf("staged archive was left behind: %d files", len(left))
	}
}
