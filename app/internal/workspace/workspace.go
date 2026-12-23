// Package workspace manages workspace records, relative path validation, the
// local .mdgn index and the file tree.
package workspace

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"md-git-notes/internal/doc"
	"md-git-notes/internal/errs"
)

// Workspace mirrors the data model of spec 5.1.
type Workspace struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Mode       string      `json:"mode"` // "local" | "remote"
	LocalPath  string      `json:"localPath"`
	Git        *GitBinding `json:"git"`
	CreatedAt  int64       `json:"createdAt"`
	LastOpenAt int64       `json:"lastOpenAt"`
}

// GitBinding describes the optional remote bound to a workspace.
type GitBinding struct {
	Provider   string `json:"provider"`
	Host       string `json:"host"`
	Owner      string `json:"owner"`
	Repo       string `json:"repo"`
	Branch     string `json:"branch"`
	RemoteURL  string `json:"remoteUrl"`
	LastPullAt int64  `json:"lastPullAt"`
	LastPushAt int64  `json:"lastPushAt"`
}

// TreeNode mirrors the file tree model of spec 5.1.
type TreeNode struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Type     string     `json:"type"`
	Size     int64      `json:"size"`
	Mtime    int64      `json:"mtime"`
	GitState string     `json:"gitState"`
	Children []TreeNode `json:"children,omitempty"`
}

// ignored directory names (FR-4.2).
var ignoredDirs = map[string]bool{
	".git":         true,
	".mdgn":        true,
	"node_modules": true,
	".obsidian":    true,
	".idea":        true,
	".vscode":      true,
	"dist":         true,
}

var imageExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".svg": true, ".bmp": true, ".avif": true,
}

// IsImage reports whether an extension (with the dot) is a picture the app can
// store. The extension is matched case-insensitively.
func IsImage(ext string) bool { return imageExt[strings.ToLower(ext)] }

// MdgnDir is the metadata directory inside a workspace.
const MdgnDir = ".mdgn"

// Resolve converts a workspace relative path into an absolute path and rejects
// any traversal outside the workspace root (spec 7 / 1001).
func Resolve(root, rel string) (string, error) {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		return root, nil
	}
	clean := path.Clean(rel)
	if clean == "." {
		return root, nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(clean) {
		return "", errs.New(errs.CodePathInvalid, "路径越界或非法")
	}
	abs := filepath.Join(root, filepath.FromSlash(clean))
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", errs.Wrap(errs.CodePathInvalid, "路径非法", err)
	}
	absClean, err := filepath.Abs(abs)
	if err != nil {
		return "", errs.Wrap(errs.CodePathInvalid, "路径非法", err)
	}
	relCheck, err := filepath.Rel(absRoot, absClean)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", errs.New(errs.CodePathInvalid, "路径越界或非法")
	}
	return absClean, nil
}

// Rel normalises an absolute path into a workspace relative slash path.
func Rel(root, abs string) (string, error) {
	r, err := filepath.Rel(root, abs)
	if err != nil {
		return "", errs.Wrap(errs.CodePathInvalid, "路径非法", err)
	}
	r = filepath.ToSlash(r)
	if r == "." {
		return "", nil
	}
	if strings.HasPrefix(r, "../") {
		return "", errs.New(errs.CodePathInvalid, "路径越界或非法")
	}
	return r, nil
}

// IndexEntry is one record of .mdgn/index.json (spec 5.3).
type IndexEntry struct {
	Title string `json:"title"`
	Mtime int64  `json:"mtime"`
}

type indexFile struct {
	Version int                   `json:"version"`
	Docs    map[string]IndexEntry `json:"docs"`
}

// Index is the in-memory representation of .mdgn/index.json.
type Index struct {
	mu   sync.Mutex
	root string
	data indexFile
}

// OpenIndex loads (or lazily creates) the index of a workspace.
func OpenIndex(root string) *Index {
	idx := &Index{root: root, data: indexFile{Version: 1, Docs: map[string]IndexEntry{}}}
	raw, err := os.ReadFile(filepath.Join(root, MdgnDir, "index.json"))
	if err == nil {
		var parsed indexFile
		if json.Unmarshal(raw, &parsed) == nil && parsed.Docs != nil {
			idx.data = parsed
			if idx.data.Version == 0 {
				idx.data.Version = 1
			}
		}
	}
	return idx
}

// Get returns the indexed entry of a path.
func (i *Index) Get(relPath string) (IndexEntry, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	e, ok := i.data.Docs[toSlash(relPath)]
	return e, ok
}

// Set stores or updates an entry.
func (i *Index) Set(relPath, title string, mtime int64) {
	i.mu.Lock()
	i.data.Docs[toSlash(relPath)] = IndexEntry{Title: title, Mtime: mtime}
	i.mu.Unlock()
	i.flush()
}

// Remove drops an entry.
func (i *Index) Remove(relPath string) {
	i.mu.Lock()
	delete(i.data.Docs, toSlash(relPath))
	i.mu.Unlock()
	i.flush()
}

// Rename moves an entry to a new path.
func (i *Index) Rename(oldPath, newPath, title string, mtime int64) {
	i.mu.Lock()
	delete(i.data.Docs, toSlash(oldPath))
	i.data.Docs[toSlash(newPath)] = IndexEntry{Title: title, Mtime: mtime}
	i.mu.Unlock()
	i.flush()
}

func (i *Index) flush() {
	i.mu.Lock()
	payload, err := json.MarshalIndent(i.data, "", "  ")
	i.mu.Unlock()
	if err != nil {
		return
	}
	dir := filepath.Join(i.root, MdgnDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "index.json"), payload, 0o644)
	_ = ensureGitignore(i.root)
}

func toSlash(p string) string {
	return strings.ReplaceAll(strings.TrimPrefix(p, "./"), "\\", "/")
}

// ignoredEntries are app-owned files that live in the notes folder but must
// never be committed: .mdgn/ is the local index, .nomedia stops the phone's
// media scanner from putting referenced images into the gallery.
var ignoredEntries = []string{".mdgn/", ".nomedia"}

// ensureGitignore makes sure those entries are ignored (spec 10.3).
func ensureGitignore(root string) error {
	p := filepath.Join(root, ".gitignore")
	content := ""
	if raw, err := os.ReadFile(p); err == nil {
		content = string(raw)
	}
	present := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		present[strings.TrimSuffix(strings.TrimSpace(line), "/")] = true
	}
	added := ""
	for _, entry := range ignoredEntries {
		if present[strings.TrimSuffix(entry, "/")] {
			continue
		}
		added += entry + "\n"
	}
	if added == "" {
		return nil
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return os.WriteFile(p, []byte(content+added), 0o644)
}

// EnsureGitignore is the exported variant used when initialising a workspace.
func EnsureGitignore(root string) error { return ensureGitignore(root) }

// BuildTree scans the workspace and returns the root TreeNode. gitStates maps
// workspace relative paths to clean|modified|untracked|conflict|deleted.
func BuildTree(root, rootName string, gitStates map[string]string) (TreeNode, error) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return TreeNode{}, errs.New(errs.CodeNotFound, "工作区目录不存在")
	}
	node := TreeNode{Name: rootName, Path: "", Type: "dir", Mtime: info.ModTime().Unix()}
	order := LoadConfig(root).TreeOrder
	children, err := scanDir(root, "", gitStates, order, 0)
	if err != nil {
		return TreeNode{}, err
	}
	node.Children = children
	return node, nil
}

func scanDir(root, relDir string, gitStates map[string]string, order map[string][]string, depth int) ([]TreeNode, error) {
	if depth > 32 {
		return nil, nil
	}
	absDir := filepath.Join(root, filepath.FromSlash(relDir))
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, nil
	}
	out := make([]TreeNode, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		rel := name
		if relDir != "" {
			rel = relDir + "/" + name
		}
		if e.IsDir() {
			if ignoredDirs[name] {
				continue
			}
			info, _ := e.Info()
			child := TreeNode{Name: name, Path: rel, Type: "dir"}
			if info != nil {
				child.Mtime = info.ModTime().Unix()
			}
			kids, _ := scanDir(root, rel, gitStates, order, depth+1)
			child.Children = kids
			child.GitState = dirState(child)
			out = append(out, child)
			continue
		}
		ext := strings.ToLower(path.Ext(name))
		inAssets := relDir == "assets" || strings.HasPrefix(relDir, "assets/")
		if inAssets {
			if !imageExt[ext] {
				continue
			}
		} else if ext != ".md" || IsConflictCopy(name) {
			continue
		}
		info, _ := e.Info()
		n := TreeNode{Name: displayName(name, rel), Path: rel, Type: "file"}
		if info != nil {
			n.Size = info.Size()
			n.Mtime = info.ModTime().Unix()
		}
		n.GitState = gitStates[rel]
		if n.GitState == "" {
			n.GitState = "clean"
		}
		out = append(out, n)
	}
	sortNodes(out)
	if order != nil {
		applyTreeOrder(out, order[relDir])
	}
	return out, nil
}

// displayName strips the timestamp suffix for markdown notes (spec 5.2).
// isConflictCopy reports whether the file is one of the two copies produced by
// a merge conflict (FR-8.2). They are surfaced through the conflict dialog and
// must never be listed as regular notes.
func IsConflictCopy(fileName string) bool {
	lower := strings.ToLower(fileName)
	return strings.HasSuffix(lower, ".conflict.local.md") ||
		strings.HasSuffix(lower, ".conflict.remote.md")
}

func displayName(fileName, rel string) string {
	if !strings.EqualFold(path.Ext(fileName), ".md") {
		return fileName
	}
	if t, _, _, ok := doc.ParseName(fileName); ok {
		return t
	}
	return strings.TrimSuffix(fileName, ".md")
}

func dirState(n TreeNode) string {
	state := "clean"
	for _, c := range n.Children {
		switch c.GitState {
		case "conflict":
			return "conflict"
		case "modified":
			state = "modified"
		case "untracked":
			if state == "clean" {
				state = "untracked"
			}
		}
	}
	return state
}

// sortNodes orders directories first and then by natural / pinyin order.
func sortNodes(nodes []TreeNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if (a.Type == "dir") != (b.Type == "dir") {
			return a.Type == "dir"
		}
		return NaturalLess(a.Name, b.Name)
	})
}
