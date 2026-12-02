package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/workspace"
)

// FolderInspection is what the app checks before it opens a notes folder.
//
// A notes folder can end up unusable: an entry that cannot be overwritten stops
// every pull on it, and a half-written directory stops the tree walk. Retrying
// only reproduces the same error on every sync. The one repair that works is to
// start the folder over — renaming the old tree aside first, so nothing is ever
// destroyed — and this report is how the UI knows that it is time to offer
// exactly that, at launch, instead of letting the reader hit the error later.
type FolderInspection struct {
	Path string `json:"path"`
	// Exists reports whether the folder is on disk and is a directory.
	Exists bool `json:"exists"`
	// Notes counts visible markdown files, so the dialog can say how much is
	// there before it offers to clear it.
	Notes int `json:"notes"`
	// Entries counts every visible top-level entry (notes and folders).
	Entries int `json:"entries"`
	// Blocked counts entries the app cannot write into; BlockedNames keeps a
	// few of them for the message.
	Blocked      int      `json:"blocked"`
	BlockedNames []string `json:"blockedNames"`
	// NeedsReset is true when writing can never work without clearing.
	NeedsReset bool   `json:"needsReset"`
	Reason     string `json:"reason"`
}

// inspectLimit caps the walk so a pathological folder (thousands of assets)
// cannot turn the launch check into a long scan.
const inspectLimit = 4000

// inspectNotesFolder reports whether root can be used as it is.
func inspectNotesFolder(root string) FolderInspection {
	out := FolderInspection{Path: root, BlockedNames: []string{}}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return out
		}
		out.NeedsReset = true
		out.Reason = "笔记目录无法访问，系统拒绝了读取"
		return out
	}
	out.Exists = true
	if !info.IsDir() {
		out.NeedsReset = true
		out.Reason = "笔记目录的位置被一个文件占用"
		return out
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		out.NeedsReset = true
		out.Reason = "笔记目录无法读取，系统拒绝了访问"
		return out
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			out.Entries++
		}
	}
	if err := probeWrite(root); err != nil {
		out.NeedsReset = true
		out.Reason = "笔记目录不可写（目录被占用或已损坏）"
		// The walk below cannot tell us anything more when the folder itself
		// refuses a new file, so it is skipped.
		return out
	}
	visited := 0
	walkNotesFolder(root, "", &out, &visited, 0)
	if out.Blocked > 0 {
		out.NeedsReset = true
		out.Reason = "文件夹里有 " + strconv.Itoa(out.Blocked) + " 个文件或目录无法写入"
	}
	return out
}

// walkNotesFolder counts notes and probes files below dir. A directory that
// cannot be listed is counted as blocked: its notes would abort every git walk,
// which is exactly the failure the report exists to catch.
func walkNotesFolder(dir, rel string, out *FolderInspection, visited *int, depth int) {
	if depth > 8 || *visited >= inspectLimit {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if rel != "" {
			noteBlocked(out, rel)
		}
		return
	}
	for _, entry := range entries {
		if *visited >= inspectLimit || out.Blocked >= 3 {
			// Three unreadable entries already prove the folder is a leftover;
			// stopping here keeps the launch check fast.
			return
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		abs := filepath.Join(dir, name)
		*visited++
		if entry.IsDir() {
			if err := probeWrite(abs); err != nil {
				noteBlocked(out, childRel)
				continue
			}
			walkNotesFolder(abs, childRel, out, visited, depth+1)
			continue
		}
		if err := probeFile(abs); err != nil {
			noteBlocked(out, childRel)
			continue
		}
		if strings.HasSuffix(strings.ToLower(name), ".md") {
			out.Notes++
		}
	}
}

func noteBlocked(out *FolderInspection, rel string) {
	out.Blocked++
	if len(out.BlockedNames) < 5 {
		out.BlockedNames = append(out.BlockedNames, rel)
	}
}

// probeWrite proves that a new file can be created in dir and cleans it up.
func probeWrite(dir string) error {
	name := filepath.Join(dir, ".mdgn-write-test")
	if err := os.WriteFile(name, []byte("ok"), 0o644); err != nil {
		return err
	}
	_ = os.Remove(name)
	return nil
}

// probeFile asks the system whether an existing file may be rewritten, without
// changing a byte of it: opening for append is the cheapest permission test,
// and it is the exact operation a pull needs (a read-only file answers EACCES
// here).
func probeFile(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

// InspectFolder reports whether a notes folder can be used, before the app
// opens it. path is the workspace folder, or "" for the platform's default
// notes folder.
func (s *WorkspaceService) InspectFolder(path string) *Result {
	root, _, err := s.allowedNotesFolder(path)
	if err != nil {
		return Fail(err)
	}
	return OK(inspectNotesFolder(root))
}

// ResetFolder moves a notes folder aside and creates an empty one in its
// place, so the reader can start over or pull everything back from the remote.
//
// It is the "清空文件夹" offered at launch. The old tree is never deleted: it
// keeps every byte under "<name>-old-<time>" next to the new folder, visible in
// any file manager, because a folder that cannot be written into is often still
// perfectly readable.
func (s *WorkspaceService) ResetFolder(path string) *Result {
	root, ws, err := s.allowedNotesFolder(path)
	if err != nil {
		return Fail(err)
	}
	if ws != nil {
		s.core.dropCtx(ws.ID)
	}
	if err := s.resetRepoAt(root); err != nil {
		return Fail(err)
	}
	if ws != nil {
		if _, err := s.core.ctx(ws.ID); err != nil {
			return Fail(err)
		}
		if fresh, ok := s.core.Store().FindWorkspace(ws.ID); ok {
			return OK(*fresh)
		}
	}
	return OK(map[string]string{"path": root})
}

// allowedNotesFolder resolves path and refuses to operate on anything that is
// not a notes folder: the platform default, or a registered workspace.
func (s *WorkspaceService) allowedNotesFolder(path string) (string, *workspace.Workspace, error) {
	raw := strings.TrimSpace(path)
	if raw == "" {
		raw = defaultNotesRootPath()
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", nil, errs.Wrap(errs.CodePathInvalid, "路径非法", err)
	}
	clean := filepath.Clean(abs)
	for _, ws := range s.core.Store().Snapshot().Workspaces {
		if filepath.Clean(ws.LocalPath) == clean {
			hit := ws
			return clean, &hit, nil
		}
	}
	if def, derr := filepath.Abs(defaultNotesRootPath()); derr == nil && filepath.Clean(def) == clean {
		return clean, nil, nil
	}
	return "", nil, errs.New(errs.CodePathInvalid, "只能检查笔记目录")
}

// moveFolderAside renames root to a free "<root>-old-<time>" name and creates
// an empty folder in its place. The rename needs write access only on the
// parent, and it is the only operation that keeps every byte: a folder that
// answers EACCES for its content can still be moved out of the way.
func moveFolderAside(root string) error {
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(root, 0o755)
		}
		return err
	}
	// Deleting the entries instead would destroy the very notes the dialog
	// promised to keep, so a refused rename is reported rather than worked
	// around.
	if err := os.Rename(root, asidePath(root)); err != nil {
		return errs.Wrap(errs.CodeFolderBlocked, "无法清空笔记目录", err)
	}
	return os.MkdirAll(root, 0o755)
}
