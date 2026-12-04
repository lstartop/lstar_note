package app

import (
	"os"
	"path/filepath"
	"testing"
)

// writeLibrary lays out a small notes folder so each test can describe only the
// files it cares about.
func writeLibrary(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func mustNotExist(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		t.Fatalf("%s should have been removed (stat err = %v)", rel, err)
	}
}

func mustExist(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("%s should have been kept: %v", rel, err)
	}
}

// Pictures a note links to survive; the ones nothing mentions go away, together
// with the folders they leave empty.
func TestCleanUnusedAssetsKeepsReferencedPictures(t *testing.T) {
	root := t.TempDir()
	writeLibrary(t, root, map[string]string{
		// Relative link from a sub folder, the way the editor inserts it.
		"笔记/第一篇.md": "![图](../assets/笔记/第一篇-a1b2.png)\n",
		// Link written with a Windows separator, and the file's real name uses
		// an upper case extension: both must still count as a reference.
		"笔记/第二篇.md":                  "封面 ..\\assets\\win-a1b2.PNG\n",
		"assets/笔记/第一篇-a1b2.png":     "keep: linked with a relative path",
		"assets/win-a1b2.PNG":        "keep: linked with backslashes",
		"assets/笔记/orphan-9f9f.png":  "delete: no note mentions it",
		"assets/old/deep/unused.png": "delete: folder becomes empty",
		"assets/notes.txt":           "not a picture, never touched",
	})

	out, err := cleanUnusedAssets(root)
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	if out.Removed != 2 {
		t.Fatalf("removed = %d, want 2", out.Removed)
	}
	if out.Bytes <= 0 {
		t.Fatalf("bytes = %d, want the freed size", out.Bytes)
	}
	mustExist(t, root, "assets/笔记/第一篇-a1b2.png")
	mustExist(t, root, "assets/win-a1b2.PNG")
	mustNotExist(t, root, "assets/笔记/orphan-9f9f.png")
	mustNotExist(t, root, "assets/old/deep/unused.png")
	mustExist(t, root, "assets/notes.txt")
	// The folder the deletion emptied is gone; the one still holding a picture
	// stays, because removing it would take the picture with it.
	mustNotExist(t, root, "assets/old")
	mustExist(t, root, "assets/笔记")
}

// A note in the workspace root links to assets/ directly; the cleanup must not
// mistake "assets/..." for something else.
func TestCleanUnusedAssetsRootNoteReference(t *testing.T) {
	root := t.TempDir()
	writeLibrary(t, root, map[string]string{
		"首页.md":                  "![](assets/cover.png)\n",
		"assets/cover.png":       "keep",
		"assets/unused.webp":     "delete",
		"assets/also/unused.jpg": "delete",
	})

	out, err := cleanUnusedAssets(root)
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	if out.Removed != 2 {
		t.Fatalf("removed = %d, want 2", out.Removed)
	}
	mustExist(t, root, "assets/cover.png")
	mustNotExist(t, root, "assets/unused.webp")
	mustNotExist(t, root, "assets/also")
}

// A library with nothing to clean reports zero, and a missing assets/ folder is
// not an error: most workspaces start without pictures.
func TestCleanUnusedAssetsWithoutPictures(t *testing.T) {
	root := t.TempDir()
	writeLibrary(t, root, map[string]string{"笔记.md": "没有图片\n"})

	out, err := cleanUnusedAssets(root)
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	if out.Removed != 0 || out.Bytes != 0 {
		t.Fatalf("removed = %d, bytes = %d, want 0/0", out.Removed, out.Bytes)
	}
}

// The service resolves the workspace through the core, so the frontend can call
// it with nothing but the workspace id.
func TestAssetServiceCleanUnused(t *testing.T) {
	core, st := pullTestCore(t)
	root := t.TempDir()
	writeLibrary(t, root, map[string]string{
		"笔记.md":           "![](assets/keep.png)\n",
		"assets/keep.png": "keep",
		"assets/junk.png": "delete",
	})
	addTestWorkspace(t, st, "ws-clean", root, "")

	res := NewAssetService(core).CleanUnused("ws-clean")
	if res.Code != 0 {
		t.Fatalf("clean failed: %s", res.Message)
	}
	out, ok := res.Data.(AssetCleanup)
	if !ok {
		t.Fatalf("unexpected payload %T", res.Data)
	}
	if out.Removed != 1 {
		t.Fatalf("removed = %d, want 1", out.Removed)
	}
	mustNotExist(t, root, "assets/junk.png")
	mustExist(t, root, "assets/keep.png")
}
