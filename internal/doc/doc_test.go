package doc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseName(t *testing.T) {
	cases := []struct {
		name  string
		title string
		stamp string
		seq   string
		ok    bool
	}{
		{"周报-2026W48-2611261023.md", "周报-2026W48", "2611261023", "", true},
		{"会议纪要-2611261023.md", "会议纪要", "2611261023", "", true},
		{"周报-2611261023-2.md", "周报", "2611261023", "2", true},
		{"A-B-2611261023.md", "A-B", "2611261023", "", true},
		{"土拍-1732600000123.md", "土拍", "1732600000123", "", true},
		{"土拍-1732600000123-3.md", "土拍", "1732600000123", "3", true},
		{"README.md", "", "", "", false},
	}
	for _, c := range cases {
		title, stamp, seq, ok := ParseName(c.name)
		if ok != c.ok || title != c.title || stamp != c.stamp || seq != c.seq {
			t.Fatalf("ParseName(%q) = (%q,%q,%q,%v), want (%q,%q,%q,%v)",
				c.name, title, stamp, seq, ok, c.title, c.stamp, c.seq, c.ok)
		}
	}
}

func TestValidateTitle(t *testing.T) {
	if _, err := ValidateTitle("  正常标题  "); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, bad := range []string{"", "   ", "a/b", "a:b", `a*b`, "a?b", `a"b`, "a<b", "a|b", "结尾."} {
		if _, err := ValidateTitle(bad); err == nil {
			t.Fatalf("ValidateTitle(%q) should fail", bad)
		}
	}
	long := ""
	for i := 0; i < 81; i++ {
		long += "字"
	}
	if _, err := ValidateTitle(long); err == nil {
		t.Fatal("81 rune title should fail")
	}
}

func TestUniqueName(t *testing.T) {
	dir := t.TempDir()
	stamp := "2611261023"
	first := UniqueName(dir, "测试", stamp)
	if first != "测试-2611261023.md" {
		t.Fatalf("unexpected first name %q", first)
	}
	if err := os.WriteFile(filepath.Join(dir, first), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := UniqueName(dir, "测试", stamp)
	if second != "测试-2611261023-2.md" {
		t.Fatalf("unexpected second name %q", second)
	}
}

func TestFrontmatterRoundTrip(t *testing.T) {
	content := NewDocContent("周报-2026W48", "")
	// Notes are plain Markdown now: no frontmatter block is written.
	if strings.HasPrefix(content, "---") {
		t.Fatalf("content should not carry frontmatter: %q", content[:20])
	}
	_, body := ParseFrontmatter(content)
	if body != "# 周报-2026W48\n\n" {
		t.Fatalf("body = %q", body)
	}
	// Title comes from the file name (title-stamp convention).
	if got := TitleFromPath("x/周报-2611261023.md", ""); got != "周报" {
		t.Fatalf("TitleFromPath = %q", got)
	}
}

func TestRenameFileNameKeepsStamp(t *testing.T) {
	name, err := RenameFileName("docs/旧标题-2611261023-2.md", "新标题")
	if err != nil {
		t.Fatal(err)
	}
	if name != "新标题-2611261023-2.md" {
		t.Fatalf("unexpected name %q", name)
	}
}

func TestStripLegacyFrontmatter(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "docs")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	old := "---\ntitle: qwe\ncreated: 2026-11-27T09:11:14+08:00\nupdated: 2026-11-27T15:55:32+08:00\n---\n# 正文\n"
	plain := "# 纯正文\n"
	if err := os.WriteFile(filepath.Join(nested, "a-2611261023.md"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b-2611261023.md"), []byte(plain), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := StripLegacyFrontmatter(root); n != 1 {
		t.Fatalf("first run count = %d, want 1", n)
	}
	got, _ := os.ReadFile(filepath.Join(nested, "a-2611261023.md"))
	if string(got) != "# 正文\n" {
		t.Fatalf("stripped body = %q", got)
	}
	kept, _ := os.ReadFile(filepath.Join(root, "b-2611261023.md"))
	if string(kept) != plain {
		t.Fatalf("plain file changed: %q", kept)
	}
	// Second run must be a no-op (marker file).
	if n := StripLegacyFrontmatter(root); n != 0 {
		t.Fatalf("second run count = %d, want 0", n)
	}
}
