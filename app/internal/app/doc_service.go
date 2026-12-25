package app

import (
	"encoding/base64"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"md-git-notes/internal/doc"
	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/workspace"
)

// DocPayload is the editor payload of one note (spec 5.1).
type DocPayload struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Mtime    int64  `json:"mtime"`
	GitState string `json:"gitState"`
}

// PathTitle is used by create / rename style responses.
type PathTitle struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// PathOnly is used by move style responses.
type PathOnly struct {
	Path string `json:"path"`
}

// SaveInfo reports the new mtime after a save.
type SaveInfo struct {
	Mtime int64 `json:"mtime"`
}

// SearchHit is one search result row.
type SearchHit struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	// Line is the 1-based line of the first body match; 0 when only the
	// title matched, so the reader opens the note at the top.
	Line int `json:"line"`
}

// TreeService exposes the file tree (spec 9.2).
type TreeService struct{ core *Core }

// NewTreeService wires the service to the shared core.
func NewTreeService(c *Core) *TreeService { return &TreeService{core: c} }

// Get returns the workspace tree with git state badges.
func (s *TreeService) Get(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	tree, err := workspace.BuildTree(ctx.ws.LocalPath, ctx.ws.Name, s.core.gitStates(ctx))
	if err != nil {
		return Fail(err)
	}
	return OK(tree)
}

// Reorder saves the reader's drag order for one directory. dir "" is the
// workspace root and paths are the directory's children in their new order.
// The order lives in the root config file so every device sees it after sync.
func (s *TreeService) Reorder(wsID, dir string, paths []string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	if err := workspace.SetTreeOrder(ctx.ws.LocalPath, dir, paths); err != nil {
		return Fail(err)
	}
	return OK(true)
}

// DocService implements document CRUD (spec 9.2 / FR-5).
type DocService struct{ core *Core }

// NewDocService wires the service to the shared core.
func NewDocService(c *Core) *DocService { return &DocService{core: c} }

// Read returns the body and metadata of a note.
func (s *DocService) Read(wsID, relPath string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	abs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	fm, body, err := doc.ReadMeta(abs)
	if err != nil {
		return Fail(err)
	}
	info, _ := os.Stat(abs)
	mtime := time.Now().UnixMilli()
	state := "clean"
	if info != nil {
		mtime = info.ModTime().UnixMilli()
	}
	for _, c := range gitx.LoadConflicts(ctx.ws.LocalPath) {
		if c.Path == relPath {
			state = "conflict"
		}
	}
	title := doc.TitleFromPath(relPath, fm.Title)
	ctx.index.Set(relPath, title, mtime)
	return OK(DocPayload{Path: relPath, Title: title, Content: body, Mtime: mtime, GitState: state})
}

// Create makes a new note with the timestamped file name (FR-5.1 - FR-5.3).
func (s *DocService) Create(wsID, dir, title, content string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	clean, err := doc.ValidateTitle(title)
	if err != nil {
		return Fail(err)
	}
	dirAbs, err := workspace.Resolve(ctx.ws.LocalPath, dir)
	if err != nil {
		return Fail(err)
	}
	info, err := os.Stat(dirAbs)
	if err != nil || !info.IsDir() {
		return Fail(errs.New(errs.CodeNotFound, "目标目录不存在"))
	}
	now := time.Now()
	name := doc.UniqueName(dirAbs, clean, doc.Stamp(now))
	abs := filepath.Join(dirAbs, name)
	if err := doc.WriteAtomic(abs, doc.NewDocContent(clean, content)); err != nil {
		return Fail(err)
	}
	rel := joinRel(dir, name)
	info, _ = os.Stat(abs)
	mtime := now.UnixMilli()
	if info != nil {
		mtime = info.ModTime().UnixMilli()
	}
	ctx.index.Set(rel, clean, mtime)
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionNew, Path: rel, Title: clean})
	s.core.notifyChanged(rel)
	return OK(PathTitle{Path: rel, Title: clean})
}

// Save writes the body back as plain Markdown. Content that did not change
// skips the write entirely, so autosaving can never produce a phantom Git
// diff. No `doc:changed` event is emitted: the editor that triggered the save
// already holds the fresh content, and reloading it would only race with
// in-flight typing.
func (s *DocService) Save(wsID, relPath, content string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	abs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	fm, curBody, err := doc.ReadMeta(abs)
	if err != nil {
		return Fail(err)
	}
	now := time.Now()
	title := doc.TitleFromPath(relPath, fm.Title)
	body := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	// Skip the rewrite entirely when nothing changed: rewriting would bump the
	// `updated:` timestamp and make Git report a phantom modification (e.g. a
	// stale autosave firing right after "覆盖本地文件").
	current := strings.ReplaceAll(curBody, "\r\n", "\n")
	if !strings.HasSuffix(current, "\n") {
		current += "\n"
	}
	if current == body {
		info, _ := os.Stat(abs)
		mtime := now.UnixMilli()
		if info != nil {
			mtime = info.ModTime().UnixMilli()
		}
		ctx.index.Set(relPath, title, mtime)
		return OK(SaveInfo{Mtime: mtime})
	}
	// Notes are plain Markdown: write the body as-is. This never rewrites
	// metadata, so an unchanged note can never produce a phantom Git diff.
	if err := doc.WriteAtomic(abs, body); err != nil {
		return Fail(err)
	}
	info, _ := os.Stat(abs)
	mtime := now.UnixMilli()
	if info != nil {
		mtime = info.ModTime().UnixMilli()
	}
	ctx.index.Set(relPath, title, mtime)
	return OK(SaveInfo{Mtime: mtime})
}

// Delete removes a note and records its title for the commit message (FR-5.7).
func (s *DocService) Delete(wsID, relPath string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	abs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	title := gitx.TitleOf(ctx.ws.LocalPath, relPath, ctx.index)
	if _, err := os.Stat(abs); err != nil {
		return Fail(errs.New(errs.CodeNotFound, "文章不存在"))
	}
	if err := os.Remove(abs); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "删除失败", err))
	}
	ctx.index.Remove(relPath)
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionDelete, Path: relPath, Title: title})
	s.core.notifyChanged(relPath)
	return OK(true)
}

// Move relocates a note into another directory (FR-5.8).
func (s *DocService) Move(wsID, fromPath, toDir string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	srcAbs, err := workspace.Resolve(ctx.ws.LocalPath, fromPath)
	if err != nil {
		return Fail(err)
	}
	dirAbs, err := workspace.Resolve(ctx.ws.LocalPath, toDir)
	if err != nil {
		return Fail(err)
	}
	info, err := os.Stat(dirAbs)
	if err != nil || !info.IsDir() {
		return Fail(errs.New(errs.CodeNotFound, "目标目录不存在"))
	}
	name := filepath.Base(srcAbs)
	target := filepath.Join(dirAbs, name)
	if filepath.Clean(target) == filepath.Clean(srcAbs) {
		return OK(PathOnly{Path: fromPath})
	}
	if _, err := os.Stat(target); err == nil {
		return Fail(errs.New(errs.CodeNameConflict, "目标目录已存在同名文章"))
	}
	if err := os.Rename(srcAbs, target); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "移动失败", err))
	}
	newRel := joinRel(toDir, name)
	title := gitx.TitleOf(ctx.ws.LocalPath, fromPath, ctx.index)
	ctx.index.Rename(fromPath, newRel, title, time.Now().UnixMilli())
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionMove, Path: newRel, OldPath: fromPath, Title: title, OldTitle: title})
	s.core.notifyChanged(newRel)
	return OK(PathOnly{Path: newRel})
}

// Rename swaps the title segment and keeps the creation timestamp (FR-5.6).
func (s *DocService) Rename(wsID, relPath, newTitle string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	clean, err := doc.ValidateTitle(newTitle)
	if err != nil {
		return Fail(err)
	}
	srcAbs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	oldTitle := gitx.TitleOf(ctx.ws.LocalPath, relPath, ctx.index)
	newName, err := doc.RenameFileName(relPath, clean)
	if err != nil {
		return Fail(err)
	}
	dirRel := path.Dir(relPath)
	if dirRel == "." {
		dirRel = ""
	}
	target := filepath.Join(filepath.Dir(srcAbs), newName)
	if _, err := os.Stat(target); err == nil {
		return Fail(errs.New(errs.CodeNameConflict, "该标题已存在同名文章"))
	}
	if err := os.Rename(srcAbs, target); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "重命名失败", err))
	}
	// Notes are plain Markdown: the file name is the single source of the
	// title, no metadata rewrite needed on rename.
	newRel := joinRel(dirRel, newName)
	ctx.index.Rename(relPath, newRel, clean, time.Now().UnixMilli())
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionRename, Path: newRel, OldPath: relPath, Title: clean, OldTitle: oldTitle})
	s.core.notifyChanged(newRel)
	return OK(PathOnly{Path: newRel})
}

// Search matches file names and bodies, returning at most limit hits.
func (s *DocService) Search(wsID, keyword string, limit int) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw == "" {
		return OK([]SearchHit{})
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	hits := make([]SearchHit, 0, limit)
	root := ctx.ws.LocalPath
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || len(hits) >= limit {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "assets") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(path.Ext(name), ".md") || workspace.IsConflictCopy(name) {
			return nil
		}
		rel, rerr := workspace.Rel(root, p)
		if rerr != nil {
			return nil
		}
		fm, body, rerr := doc.ReadMeta(p)
		if rerr != nil {
			return nil
		}
		title := doc.TitleFromPath(rel, fm.Title)
		lowerTitle := strings.ToLower(title)
		lowerBody := strings.ToLower(body)
		snippet := ""
		line := 0
		if idx := strings.Index(lowerTitle, kw); idx >= 0 {
			snippet = "标题匹配：" + title
		} else if idx := strings.Index(lowerBody, kw); idx >= 0 {
			// The hit jumps straight to the matching line in the editor.
			line = 1 + strings.Count(lowerBody[:idx], "\n")
			// Offsets come from a byte search, so snap both ends onto rune
			// boundaries: a slice that cuts a Chinese character leaves a
			// replacement glyph at the start of the snippet.
			start := idx - 30
			if start < 0 {
				start = 0
			}
			for start < len(body) && !utf8.RuneStart(body[start]) {
				start++
			}
			end := idx + len(kw) + 40
			if end > len(body) {
				end = len(body)
			}
			for end > start && end < len(body) && !utf8.RuneStart(body[end]) {
				end--
			}
			if end > len(body) {
				end = len(body)
			}
			snippet = strings.ReplaceAll(body[start:end], "\n", " ")
		}
		if snippet != "" {
			hits = append(hits, SearchHit{Path: rel, Title: title, Snippet: snippet, Line: line})
		}
		return nil
	})
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Path < hits[j].Path })
	return OK(hits)
}

// DirService implements directory operations (FR-4.3).
type DirService struct{ core *Core }

// NewDirService wires the service to the shared core.
func NewDirService(c *Core) *DirService { return &DirService{core: c} }

// Create makes a folder and writes a .gitkeep placeholder (FR-6.6).
func (s *DirService) Create(wsID, parent, name string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	clean := strings.TrimSpace(name)
	if clean == "" || strings.ContainsAny(clean, `/\:*?"<>|`) || strings.HasPrefix(clean, ".") {
		return Fail(errs.New(errs.CodeTitleInvalid, "目录名不合法"))
	}
	parentAbs, err := workspace.Resolve(ctx.ws.LocalPath, parent)
	if err != nil {
		return Fail(err)
	}
	target := filepath.Join(parentAbs, clean)
	if _, err := os.Stat(target); err == nil {
		return Fail(errs.New(errs.CodeNameConflict, "同名目录已存在"))
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "创建目录失败", err))
	}
	_ = os.WriteFile(filepath.Join(target, ".gitkeep"), []byte{}, 0o644)
	rel := joinRel(parent, clean)
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionDirNew, Path: rel})
	return OK(PathOnly{Path: rel})
}

// Rename renames a folder and records it as a directory change.
func (s *DirService) Rename(wsID, relPath, newName string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	clean := strings.TrimSpace(newName)
	if clean == "" || strings.ContainsAny(clean, `/\:*?"<>|`) || strings.HasPrefix(clean, ".") {
		return Fail(errs.New(errs.CodeTitleInvalid, "目录名不合法"))
	}
	srcAbs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	info, err := os.Stat(srcAbs)
	if err != nil || !info.IsDir() {
		return Fail(errs.New(errs.CodeNotFound, "目录不存在"))
	}
	target := filepath.Join(filepath.Dir(srcAbs), clean)
	if _, err := os.Stat(target); err == nil {
		return Fail(errs.New(errs.CodeNameConflict, "同名目录已存在"))
	}
	if err := os.Rename(srcAbs, target); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "重命名失败", err))
	}
	parent := path.Dir(relPath)
	if parent == "." {
		parent = ""
	}
	newRel := joinRel(parent, clean)
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionDirDelete, Path: relPath})
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionDirNew, Path: newRel})
	return OK(PathOnly{Path: newRel})
}

// Delete removes a folder recursively (confirmation is handled by the UI).
func (s *DirService) Delete(wsID, relPath string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	if strings.TrimSpace(relPath) == "" {
		return Fail(errs.New(errs.CodePathInvalid, "不能删除工作区根目录"))
	}
	abs, err := workspace.Resolve(ctx.ws.LocalPath, relPath)
	if err != nil {
		return Fail(err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return Fail(errs.New(errs.CodeNotFound, "目录不存在"))
	}
	if err := os.RemoveAll(abs); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "删除目录失败", err))
	}
	gitx.RecordOp(ctx.ws.LocalPath, gitx.Op{Kind: gitx.ActionDirDelete, Path: relPath})
	return OK(true)
}

// AssetService stores uploaded images (FR-7 / FR-9.1).
type AssetService struct{ core *Core }

// NewAssetService wires the service to the shared core.
func NewAssetService(c *Core) *AssetService { return &AssetService{core: c} }

// Save decodes a base64 image and returns its workspace relative path. The
// picture mirrors the note folder and starts with the note title, so an image
// is always traceable back to the article that references it (FR-7 / FR-9.1):
// "资料/土拍-2611261023.md" -> "assets/资料/土拍-a1b2c3.png".
func (s *AssetService) Save(wsID, docPath, fileName, base64Data string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	ext := strings.ToLower(path.Ext(fileName))
	allowed := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true}
	if !allowed[ext] {
		return Fail(errs.New(errs.CodeTitleInvalid, "仅支持 png / jpg / gif / webp / svg 图片"))
	}
	if idx := strings.Index(base64Data, ","); idx >= 0 && strings.Contains(base64Data[:idx], "base64") {
		base64Data = base64Data[idx+1:]
	}
	raw, derr := base64.StdEncoding.DecodeString(base64Data)
	if derr != nil {
		return Fail(errs.New(errs.CodeUnknown, "图片数据解析失败"))
	}
	if len(raw) > 10*1024*1024 {
		return Fail(errs.New(errs.CodeTitleInvalid, "单张图片不能超过 10MB"))
	}
	dir := path.Dir(docPath)
	if dir == "." || dir == "/" || dir == ".." {
		dir = ""
	}
	base := assetNoteID(docPath)
	for attempt := 0; attempt < 24; attempt++ {
		rel := path.Join("assets", dir, base+"-"+randomHex(3)+ext)
		abs, rerr := workspace.Resolve(ctx.ws.LocalPath, rel)
		if rerr != nil {
			return Fail(rerr)
		}
		if _, serr := os.Stat(abs); serr == nil {
			continue // extremely unlikely with 6 random hex chars; retry anyway
		}
		if merr := os.MkdirAll(filepath.Dir(abs), 0o755); merr != nil {
			return Fail(errs.Wrap(errs.CodeUnknown, "创建图片目录失败", merr))
		}
		if werr := os.WriteFile(abs, raw, 0o644); werr != nil {
			return Fail(errs.Wrap(errs.CodeUnknown, "保存图片失败", werr))
		}
		return OK(PathOnly{Path: rel})
	}
	return Fail(errs.New(errs.CodeUnknown, "保存图片失败"))
}

// assetNoteID returns the identifier embedded in every picture name of a note.
// Notes created by the app carry a millisecond stamp that survives a rename, so
// the picture keeps pointing at its article even after the title changes.
// Notes imported from outside have no stamp and fall back to the sanitized file
// name, which is still better than a shared "image" prefix.
func assetNoteID(docPath string) string {
	name := "image"
	if docPath != "" {
		file := path.Base(docPath)
		if _, stamp, _, ok := doc.ParseName(file); ok {
			return stamp
		}
		name = strings.TrimSuffix(file, path.Ext(file))
	}
	name = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 0x20 {
			return -1
		}
		if unicode.IsSpace(r) {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, ".-_ ")
	name = strings.TrimSpace(name)
	if name == "" {
		name = "image"
	}
	if runes := []rune(name); len(runes) > 40 {
		name = string(runes[:40])
	}
	return name
}

func joinRel(dir, name string) string {
	dir = strings.Trim(strings.ReplaceAll(dir, "\\", "/"), "/")
	if dir == "" || dir == "." {
		return name
	}
	return dir + "/" + name
}
