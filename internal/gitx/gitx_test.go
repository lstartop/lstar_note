package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"md-git-notes/internal/workspace"
)

func writeNote(t *testing.T, root, name, title string) string {
	t.Helper()
	abs := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\ntitle: " + title + "\ncreated: 2026-11-26T10:23:00+08:00\nupdated: 2026-11-26T10:23:00+08:00\n---\n# " + title + "\n\n"
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestCommitMessageSingleAndMulti(t *testing.T) {
	root := t.TempDir()
	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(root)

	writeNote(t, root, "周报-2026W48-2611261023.md", "周报-2026W48")
	index.Set("周报-2026W48-2611261023.md", "周报-2026W48", time.Now().UnixMilli())

	changes, err := repo.Changes(index)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Action != ActionNew {
		t.Fatalf("unexpected changes: %+v", changes)
	}
	if msg := repo.Message(changes, index); msg != "新建《周报-2026W48》" {
		t.Fatalf("message = %q", msg)
	}

	writeNote(t, root, "会议纪要-2611261024.md", "会议纪要")
	index.Set("会议纪要-2611261024.md", "会议纪要", time.Now().UnixMilli())
	changes, _ = repo.Changes(index)
	msg := repo.Message(changes, index)
	want := "同步 2 项变更\n\n- 新建《会议纪要》\n- 新建《周报-2026W48》"
	if msg != want {
		t.Fatalf("message = %q, want %q", msg, want)
	}

	hash, msg, err := repo.Commit(index)
	if err != nil {
		t.Fatal(err)
	}
	if hash.IsZero() || msg == "" {
		t.Fatal("commit should produce a hash and message")
	}
	after, _ := repo.Changes(index)
	if len(after) != 0 {
		t.Fatalf("worktree should be clean, got %+v", after)
	}
}

func TestRenameAndDeleteMessages(t *testing.T) {
	root := t.TempDir()
	repo, err := Open(root, "main", true)
	if err != nil {
		t.Fatal(err)
	}
	index := workspace.OpenIndex(root)
	oldPath := writeNote(t, root, "旧标题-2611261023.md", "旧标题")
	index.Set(oldPath, "旧标题", time.Now().UnixMilli())
	if _, _, err := repo.Commit(index); err != nil {
		t.Fatal(err)
	}

	newPath := "新标题-2611261023.md"
	if err := os.Rename(filepath.Join(root, oldPath), filepath.Join(root, newPath)); err != nil {
		t.Fatal(err)
	}
	index.Rename(oldPath, newPath, "新标题", time.Now().UnixMilli())
	RecordOp(root, Op{Kind: ActionRename, Path: newPath, OldPath: oldPath, Title: "新标题", OldTitle: "旧标题"})

	changes, _ := repo.Changes(index)
	if msg := repo.Message(changes, index); msg != "重命名《旧标题》为《新标题》" {
		t.Fatalf("rename message = %q", msg)
	}
	if _, _, err := repo.Commit(index); err != nil {
		t.Fatal(err)
	}

	// Deleting reads the title from the index before it is removed.
	title := TitleOf(root, newPath, index)
	if err := os.Remove(filepath.Join(root, newPath)); err != nil {
		t.Fatal(err)
	}
	index.Remove(newPath)
	RecordOp(root, Op{Kind: ActionDelete, Path: newPath, Title: title})
	changes, _ = repo.Changes(index)
	if msg := repo.Message(changes, index); msg != "删除《新标题》" {
		t.Fatalf("delete message = %q", msg)
	}
}

func TestTreeScanSkipsNoise(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "docs/api/接口-2611261023.md", "接口")
	writeNote(t, root, "docs/guide-2611261024.md", "指南")
	_ = os.MkdirAll(filepath.Join(root, ".mdgn"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".mdgn", "index.json"), []byte("{}"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "node_modules"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "note.txt"), []byte("x"), 0o644)

	tree, err := workspace.BuildTree(root, "root", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Children) != 1 || tree.Children[0].Name != "docs" {
		t.Fatalf("unexpected tree: %+v", tree.Children)
	}
	if tree.Children[0].Children[0].Name != "api" {
		t.Fatalf("directories should sort first: %+v", tree.Children[0].Children)
	}
}

func TestNaturalOrder(t *testing.T) {
	items := []string{"笔记10", "笔记2", "笔记1", "阿", "波"}
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if !workspace.NaturalLess(items[i], items[j]) {
				continue
			}
		}
	}
	if !workspace.NaturalLess("笔记2", "笔记10") {
		t.Fatal("numeric segments must compare numerically")
	}
	if !workspace.NaturalLess("阿", "波") {
		t.Fatal("Chinese names should follow pinyin order")
	}
}

// A half-finished init leaves .git behind without HEAD. PlainOpen refuses it,
// and the folder has to come back as a working repository instead of failing.
func TestOpenRecoversFromGitDirWithoutHead(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	for _, sub := range []string{"objects/info", "objects/pack", "refs/heads"} {
		if err := os.MkdirAll(filepath.Join(gitDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Open(dir, "main", true); err != nil {
		t.Fatalf("open with headless .git: %v", err)
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		t.Fatalf("read HEAD: %v", err)
	}
	if !strings.Contains(string(head), "refs/heads/main") {
		t.Fatalf("HEAD = %q, want the main branch", string(head))
	}
}

// A folder that merely has no repository must still open normally.
func TestOpenInitialisesEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(dir, "main", true); err != nil {
		t.Fatalf("open empty folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "objects", "info")); err != nil {
		t.Fatalf("repository was not created: %v", err)
	}
}

// A damaged .git is cleared on the spot — renamed out of the way first (a
// single atomic directory-entry move works on Android shared storage where
// reading the files inside does not) and then deleted, so the reader never has
// to remove hidden folders by hand.
func TestStashBrokenGitDirClearsTheFolder(t *testing.T) {
	root := t.TempDir()
	dot := filepath.Join(root, ".git")
	if err := os.MkdirAll(filepath.Join(dot, "objects", "pack"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A read-only pack file is the shape RemoveAll gives up on.
	if err := os.WriteFile(filepath.Join(dot, "objects", "pack", "stale.pack"), []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dot, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := stashBrokenGitDir(root); err != nil {
		t.Fatalf("stash: %v", err)
	}
	if _, err := os.Stat(dot); !os.IsNotExist(err) {
		t.Fatalf(".git should be gone, stat err = %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".git-broken-") {
			t.Fatalf("cleanup left a backup behind: %s", entry.Name())
		}
	}

	// The folder is now free for a healthy repository.
	if _, err := Open(root, "main", true); err != nil {
		t.Fatalf("reuse cleared folder: %v", err)
	}
}

// Modern git may store the repository elsewhere and leave a one-line ".git"
// file behind; that file has to be cleared just like a directory.
func TestStashBrokenGitDirClearsGitFile(t *testing.T) {
	root := t.TempDir()
	dot := filepath.Join(root, ".git")
	if err := os.WriteFile(dot, []byte("gitdir: /nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stashBrokenGitDir(root); err != nil {
		t.Fatalf("stash: %v", err)
	}
	if _, err := os.Stat(dot); !os.IsNotExist(err) {
		t.Fatalf(".git file should be gone, stat err = %v", err)
	}
	if _, err := Open(root, "main", true); err != nil {
		t.Fatalf("reuse cleared folder: %v", err)
	}
}
