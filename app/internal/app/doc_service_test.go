package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// Pictures are named after the note's millisecond stamp (its id) so renaming
// the title never breaks the link between an image and its article.
func TestAssetNoteID(t *testing.T) {
	cases := map[string]string{
		"":                         "image",
		"土拍-2611261023.md":         "2611261023", // legacy 10 digit stamp
		"土拍-1732600000123.md":      "1732600000123",
		"资料/土拍-1732600000123-2.md": "1732600000123",
		"a/b/旅行 日记.md":             "旅行-日记",
		"notes/plain.md":           "plain",
		"导出/报告:2026?.md":           "报告-2026",
	}
	for input, want := range cases {
		if got := assetNoteID(input); got != want {
			t.Errorf("assetNoteID(%q) = %q, want %q", input, got, want)
		}
	}
}

// Snippets are cut by byte offsets from a case-insensitive search, so both
// ends must be snapped to rune boundaries. A slice that splits a Chinese
// character shows a replacement glyph at the start of the preview.
func TestSearchSnippetKeepsRuneBoundaries(t *testing.T) {
	core, st := pullTestCore(t)
	dir := t.TempDir()
	if err := st.Update(func(cfg *store.Config) {
		cfg.Workspaces = append(cfg.Workspaces, workspace.Workspace{
			ID:        "ws-search",
			Name:      "notes",
			Mode:      "local",
			LocalPath: dir,
		})
	}); err != nil {
		t.Fatalf("save workspace: %v", err)
	}
	body := "# 标题\n\n" + strings.Repeat("中文正文", 6) + "ab月亮出现在这里" + strings.Repeat("尾巴", 20) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "note-1732600000123.md"), []byte(body), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}

	res := NewDocService(core).Search("ws-search", "月亮", 10)
	if res.Code != errs.CodeOK {
		t.Fatalf("search failed: %d %s", res.Code, res.Message)
	}
	hits, _ := res.Data.([]SearchHit)
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(hits))
	}
	if got := hits[0].Snippet; !utf8.ValidString(got) {
		t.Fatalf("snippet is not valid UTF-8: %q", got)
	}
	if !strings.Contains(hits[0].Snippet, "月亮") {
		t.Fatalf("snippet %q does not contain the keyword", hits[0].Snippet)
	}
	// "# 标题\n\n" puts the body on line 3; the hit opens the note there.
	if hits[0].Line != 3 {
		t.Fatalf("line = %d, want 3", hits[0].Line)
	}
}

// A title-only match has no body line to jump to; the reader should land at
// the top of the note instead of on an arbitrary line.
func TestSearchTitleHitHasNoLine(t *testing.T) {
	core, st := pullTestCore(t)
	dir := t.TempDir()
	if err := st.Update(func(cfg *store.Config) {
		cfg.Workspaces = append(cfg.Workspaces, workspace.Workspace{
			ID:        "ws-title",
			Name:      "notes",
			Mode:      "local",
			LocalPath: dir,
		})
	}); err != nil {
		t.Fatalf("save workspace: %v", err)
	}
	// The file name is the title, so this note matches on its title only.
	if err := os.WriteFile(filepath.Join(dir, "月亮笔记-1732600000123.md"), []byte("# 另一件事\n\n正文。\n"), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}
	res := NewDocService(core).Search("ws-title", "月亮", 10)
	if res.Code != errs.CodeOK {
		t.Fatalf("search failed: %d %s", res.Code, res.Message)
	}
	hits, _ := res.Data.([]SearchHit)
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(hits))
	}
	if hits[0].Line != 0 {
		t.Fatalf("line = %d, want 0 for a title-only match", hits[0].Line)
	}
}
