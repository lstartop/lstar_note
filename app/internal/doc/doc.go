// Package doc implements document naming, frontmatter handling and CRUD on the
// local markdown files of a workspace.
package doc

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"md-git-notes/internal/errs"
)

// reDocName extracts the plain title out of a generated file name. The whole
// pattern is greedy so that the last "-<digits>" segment is the timestamp.
// New notes embed a 13 digit millisecond stamp that doubles as the note id;
// notes written by older builds used 10 digits and must keep parsing.
// Example: "A-B-1732600000123-2.md" -> title "A-B", stamp "1732600000123", seq "2".
var reDocName = regexp.MustCompile(`^(.+)-(\d{10,13})(?:-(\d+))?\.md$`)

// forbidden title characters, per FR-5.1.
const forbiddenTitleChars = `/\:*?"<>|`

// ParseName splits a generated file name into plain title, timestamp and the
// duplicate sequence (empty when absent).
func ParseName(fileName string) (title, stamp, seq string, ok bool) {
	base := path.Base(fileName)
	m := reDocName.FindStringSubmatch(base)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// TitleFromPath returns the plain display title for a document path:
// frontmatter title > name regex > file name without .md. It never returns the
// 10 digit timestamp.
func TitleFromPath(relPath string, fmTitle string) string {
	if t := strings.TrimSpace(fmTitle); t != "" {
		return t
	}
	if t, _, _, ok := ParseName(relPath); ok {
		return t
	}
	return strings.TrimSuffix(path.Base(relPath), ".md")
}

// ValidateTitle trims and validates a user supplied title.
func ValidateTitle(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", errs.New(errs.CodeTitleInvalid, "标题不能为空")
	}
	if utf8.RuneCountInString(t) > 80 {
		return "", errs.New(errs.CodeTitleInvalid, "标题不能超过 80 个字符")
	}
	if strings.ContainsAny(t, forbiddenTitleChars) {
		return "", errs.New(errs.CodeTitleInvalid, `标题不能包含 / \ : * ? " < > |`)
	}
	for _, r := range t {
		if unicode.IsControl(r) {
			return "", errs.New(errs.CodeTitleInvalid, "标题包含非法字符")
		}
	}
	if strings.HasSuffix(t, ".") || strings.HasSuffix(t, " ") {
		return "", errs.New(errs.CodeTitleInvalid, "标题不能以点或空格结尾")
	}
	return t, nil
}

// Stamp renders the creation timestamp for file names (local time zone). The
// millisecond epoch doubles as the note id: it never changes when the title is
// renamed, so assets can be tied to it instead of to a mutable title.
func Stamp(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// BuildFileName builds "{title}-{stamp}.md". The caller is responsible for
// validating the title first.
func BuildFileName(title string, stamp string) string {
	return fmt.Sprintf("%s-%s.md", title, stamp)
}

// WithSeq inserts the duplicate sequence before the extension.
func WithSeq(name string, seq int) string {
	if seq <= 1 {
		return name
	}
	base := strings.TrimSuffix(name, ".md")
	return fmt.Sprintf("%s-%d.md", base, seq)
}

// UniqueName returns a file name that does not exist inside dir. Existing names
// get a "-2", "-3", ... suffix (FR-5.2).
func UniqueName(dir string, title, stamp string) string {
	base := BuildFileName(title, stamp)
	candidate := base
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = WithSeq(base, i)
	}
}

// Frontmatter holds the legacy metadata block of a note. New notes are plain
// Markdown; the struct survives only so old files can be read cleanly.
type Frontmatter struct {
	Title string
}

// ParseFrontmatter splits file content into frontmatter and body. Files without
// a valid block are treated as pure body content.
func ParseFrontmatter(content string) (Frontmatter, string) {
	fm := Frontmatter{}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return fm, normalized
	}
	rest := normalized[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return fm, normalized
	}
	block := rest[:idx]
	body := rest[idx+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")
	for _, line := range strings.Split(block, "\n") {
		key, val, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if strings.TrimSpace(key) == "title" {
			fm.Title = val
		}
	}
	return fm, body
}

// NewDocContent builds the initial file content for a freshly created note.
// Notes are plain Markdown: no frontmatter block, the file name carries the
// title and Git history carries the timestamps.
func NewDocContent(title, body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if strings.TrimSpace(body) == "" {
		body = "# " + title + "\n\n"
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body
}

// ReadMeta reads frontmatter and body of a markdown file.
func ReadMeta(absPath string) (Frontmatter, string, error) {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return Frontmatter{}, "", errs.New(errs.CodeNotFound, "文章不存在")
		}
		return Frontmatter{}, "", errs.Wrap(errs.CodeUnknown, "读取文章失败", err)
	}
	fm, body := ParseFrontmatter(string(raw))
	return fm, body, nil
}

// HasFrontmatter reports whether raw starts with a well-formed frontmatter
// block (legacy notes written by older versions of the app).
func HasFrontmatter(raw string) bool {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return false
	}
	return strings.Contains(normalized[len("---\n"):], "\n---")
}

// StripLegacyFrontmatter rewrites every markdown note under root to plain
// body content, dropping the legacy title/created/updated block. It is
// idempotent: a marker file in .mdgn short-circuits later calls, and notes
// without a frontmatter block are left untouched. Returns the number of
// rewritten files.
func StripLegacyFrontmatter(root string) int {
	marker := filepath.Join(root, ".mdgn", "fm-migrated")
	if _, err := os.Stat(marker); err == nil {
		return 0
	}
	_ = os.MkdirAll(filepath.Dir(marker), 0o755)
	count := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "assets") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(path.Ext(name), ".md") || isConflictCopy(name) {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil || !HasFrontmatter(string(raw)) {
			return nil
		}
		_, body := ParseFrontmatter(string(raw))
		if werr := WriteAtomic(p, body); werr == nil {
			count++
		}
		return nil
	})
	_ = os.WriteFile(marker, []byte(time.Now().Format(time.RFC3339)), 0o644)
	return count
}

// isConflictCopy mirrors workspace.IsConflictCopy (doc cannot import workspace).
func isConflictCopy(fileName string) bool {
	lower := strings.ToLower(fileName)
	return strings.HasSuffix(lower, ".conflict.local.md") ||
		strings.HasSuffix(lower, ".conflict.remote.md")
}

// WriteAtomic writes content to absPath through a temp file + rename so a crash
// never leaves a half written note behind.
func WriteAtomic(absPath string, content string) error {
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errs.Wrap(errs.CodeUnknown, "创建目录失败", err)
	}
	tmp, err := os.CreateTemp(dir, ".mdgn-tmp-*")
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "写入失败", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return errs.Wrap(errs.CodeUnknown, "写入失败", err)
	}
	if err := tmp.Close(); err != nil {
		return errs.Wrap(errs.CodeUnknown, "写入失败", err)
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		// Windows refuses to replace an existing file in some conditions.
		os.Remove(absPath)
		if err2 := os.Rename(tmpName, absPath); err2 != nil {
			return errs.Wrap(errs.CodeUnknown, "写入失败", err)
		}
	}
	return nil
}

// RenameFileName keeps the original timestamp and duplicate sequence while
// swapping the title segment (FR-5.6).
func RenameFileName(oldPath, newTitle string) (string, error) {
	_, stamp, seq, ok := ParseName(oldPath)
	if !ok {
		return "", errs.New(errs.CodePathInvalid, "文件名不符合规范，无法重命名")
	}
	name := BuildFileName(newTitle, stamp)
	if seq != "" {
		name = strings.TrimSuffix(name, ".md") + "-" + seq + ".md"
	}
	return name, nil
}

// IsMarkdown reports whether the path points to a markdown file.
func IsMarkdown(p string) bool {
	return strings.EqualFold(path.Ext(p), ".md")
}
