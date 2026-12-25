package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"md-git-notes/internal/auth"
	"md-git-notes/internal/doc"
	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// WorkspaceService exposes workspace lifecycle operations (spec 9.1).
type WorkspaceService struct{ core *Core }

// NewWorkspaceService wires the service to the shared core.
func NewWorkspaceService(c *Core) *WorkspaceService { return &WorkspaceService{core: c} }

// List returns every known workspace ordered by last open time.
func (s *WorkspaceService) List() *Result {
	// Android used to keep notes in Documents, which this build cannot write
	// without "all files access". Such a record would open a folder that answers
	// EACCES on the first save, so it is dropped: the fixed folder is opened
	// fresh instead of pointing at a library that cannot be written.
	s.dropStaleWorkspaces(legacyNotesRoots())
	cfg := s.core.Store().Snapshot()
	list := make([]workspace.Workspace, 0, len(cfg.Workspaces))
	for _, ws := range cfg.Workspaces {
		if _, err := os.Stat(ws.LocalPath); err != nil {
			ws.Mode = "missing"
		} else {
			// One-time migration: drop the legacy frontmatter block from old
			// notes so the "hidden" title/created/updated header disappears.
			// Idempotent (marker file), cheap once done.
			doc.StripLegacyFrontmatter(ws.LocalPath)
		}
		list = append(list, ws)
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].LastOpenAt > list[i].LastOpenAt {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	return OK(list)
}

// dropStaleWorkspaces forgets records whose folder this build must not open
// (Android's old Documents location). The folder itself is never touched: the
// notes stay where they are, the app just stops trying to write into them.
func (s *WorkspaceService) dropStaleWorkspaces(stale []string) {
	if len(stale) == 0 {
		return
	}
	drop := make(map[string]bool, len(stale))
	for _, p := range stale {
		drop[filepath.Clean(p)] = true
	}
	cfg := s.core.Store().Snapshot()
	kept := make([]workspace.Workspace, 0, len(cfg.Workspaces))
	droppedIDs := map[string]bool{}
	for _, ws := range cfg.Workspaces {
		if drop[filepath.Clean(ws.LocalPath)] {
			droppedIDs[ws.ID] = true
			continue
		}
		kept = append(kept, ws)
	}
	if len(kept) == len(cfg.Workspaces) {
		return
	}
	_ = s.core.Store().Update(func(c *store.Config) {
		c.Workspaces = kept
		for id := range droppedIDs {
			s.core.dropCtx(id)
			if c.CurrentWorkspaceID == id {
				c.CurrentWorkspaceID = ""
			}
		}
	})
}

// CreateLocal opens an existing folder as a local workspace (FR-1.2).
func (s *WorkspaceService) CreateLocal(path string) *Result {
	if strings.TrimSpace(path) == "" {
		return Fail(errs.New(errs.CodePathInvalid, "请选择本地文件夹"))
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Fail(errs.Wrap(errs.CodePathInvalid, "路径非法", err))
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return Fail(errs.New(errs.CodeNotFound, "文件夹不存在"))
	}
	if err := probeWrite(abs); err != nil {
		return Fail(errs.New(errs.CodePathInvalid, "该目录不可写，请更换文件夹"))
	}

	cfg := s.core.Store().Snapshot()
	for _, ws := range cfg.Workspaces {
		if filepath.Clean(ws.LocalPath) == filepath.Clean(abs) {
			if err := s.core.touch(ws.ID); err != nil {
				return Fail(err)
			}
			_, err := s.core.ctx(ws.ID)
			if err != nil {
				return Fail(err)
			}
			return OK(ws)
		}
	}

	branch := cfg.Settings.DefaultBranch
	repo, err := gitx.Open(abs, branch, true)
	if err != nil {
		return Fail(err)
	}
	_ = workspace.EnsureGitignore(abs)

	now := time.Now().Unix()
	mode := "local"
	binding := (*workspace.GitBinding)(nil)
	if repo.HasRemote() {
		host, owner, name, url, perr := parseRemote(repo.RemoteURL())
		if perr == nil {
			mode = "remote"
			binding = &workspace.GitBinding{
				Provider:  auth.DetectProvider(host),
				Host:      host,
				Owner:     owner,
				Repo:      name,
				Branch:    branch,
				RemoteURL: url,
			}
		}
	}
	ws := workspace.Workspace{
		ID:         newWorkspaceID(),
		Name:       filepath.Base(abs),
		Mode:       mode,
		LocalPath:  abs,
		Git:        binding,
		CreatedAt:  now,
		LastOpenAt: now,
	}
	if err := s.core.registerWorkspace(ws); err != nil {
		return Fail(err)
	}
	return OK(ws)
}

// Clone clones a remote repository and registers it as a workspace (FR-1.4).
func (s *WorkspaceService) Clone(url, destDir, branch string) *Result {
	host, owner, repoName, normalized, err := parseRemote(url)
	if err != nil {
		return Fail(err)
	}
	cfg := s.core.Store().Snapshot()
	if strings.TrimSpace(destDir) == "" {
		home, _ := os.UserHomeDir()
		destDir = filepath.Join(home, "MD-Git-Notes")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return Fail(errs.Wrap(errs.CodePathInvalid, "无法创建目标目录", err))
	}
	target := filepath.Join(destDir, repoName)
	if entries, err := os.ReadDir(target); err == nil && len(entries) > 0 {
		return Fail(errs.New(errs.CodeNameConflict, "目标目录已存在且不为空"))
	}
	if branch == "" {
		branch = cfg.Settings.DefaultBranch
	}
	provider := auth.DetectProvider(host)
	login := s.core.loginFor(provider)
	token, _ := s.core.token(provider, login)

	s.core.progress("fetching", 10)
	if err := gitx.Clone(normalized, target, branch, token, provider, login); err != nil {
		return Fail(err)
	}
	s.core.progress("fetching", 100)

	now := time.Now().Unix()
	ws := workspace.Workspace{
		ID:         newWorkspaceID(),
		Name:       repoName,
		Mode:       "remote",
		LocalPath:  target,
		CreatedAt:  now,
		LastOpenAt: now,
		Git: &workspace.GitBinding{
			Provider:  provider,
			Host:      host,
			Owner:     owner,
			Repo:      repoName,
			Branch:    branch,
			RemoteURL: normalized,
		},
	}
	if err := s.core.registerWorkspace(ws); err != nil {
		return Fail(err)
	}
	return OK(ws)
}

// Remove drops a workspace record only, never the local files (FR-1.7).
func (s *WorkspaceService) Remove(id string) *Result {
	err := s.core.Store().Update(func(cfg *store.Config) {
		out := cfg.Workspaces[:0]
		for _, ws := range cfg.Workspaces {
			if ws.ID != id {
				out = append(out, ws)
			}
		}
		cfg.Workspaces = out
		delete(cfg.LastDoc, id)
		delete(cfg.TreeExpanded, id)
		if cfg.CurrentWorkspaceID == id {
			cfg.CurrentWorkspaceID = ""
			if len(out) > 0 {
				cfg.CurrentWorkspaceID = out[0].ID
			}
		}
	})
	if err != nil {
		return Fail(err)
	}
	s.core.dropCtx(id)
	return OK(true)
}

// resetRepoAt moves the folder's content aside and initialises a fresh
// repository in it. The notes are kept under "<name>-old-<time>" next to the
// folder, so "清空" never destroys anything; only the metadata is dropped.
func (s *WorkspaceService) resetRepoAt(root string) error {
	clean := filepath.Clean(root)
	if clean == "" || clean == string(filepath.Separator) || filepath.Dir(clean) == clean {
		return errs.New(errs.CodePathInvalid, "工作区路径异常，已取消操作")
	}
	if err := moveFolderAside(clean); err != nil {
		return err
	}
	if err := gitx.ResetRepo(clean); err != nil {
		return err
	}
	branch := s.core.Store().Snapshot().Settings.DefaultBranch
	if _, err := gitx.Open(clean, branch, true); err != nil {
		return err
	}
	return workspace.EnsureGitignore(clean)
}

// Reset starts a workspace over: the whole tree is moved aside (nothing is
// deleted) and an empty repository takes its place, so the reader gets a clean
// folder with no history. The remote binding is dropped in the same step
// because the commits it pointed at no longer exist locally.
func (s *WorkspaceService) Reset(id string) *Result {
	ws, ok := s.core.Store().FindWorkspace(id)
	if !ok {
		return Fail(errs.New(errs.CodeNotFound, "工作区不存在"))
	}
	clean := filepath.Clean(ws.LocalPath)
	if _, err := os.ReadDir(clean); err != nil {
		return Fail(errs.Wrap(errs.CodePathInvalid, "无法读取工作区目录", err))
	}
	// Drop the cached context first: it holds an open repository and a file
	// index pointing at the files that are about to disappear.
	s.core.dropCtx(id)
	if err := s.resetRepoAt(clean); err != nil {
		return Fail(err)
	}
	if err := s.core.Store().Update(func(cfg *store.Config) {
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == id {
				cfg.Workspaces[i].Mode = "local"
				cfg.Workspaces[i].Git = nil
				cfg.Workspaces[i].LastOpenAt = time.Now().Unix()
			}
		}
	}); err != nil {
		return Fail(err)
	}
	// Re-open so the cached context uses the fresh repository and index.
	if _, err := s.core.ctx(id); err != nil {
		return Fail(err)
	}
	if fresh, ok := s.core.Store().FindWorkspace(id); ok {
		return OK(*fresh)
	}
	return OK(nil)
}

// SetCurrent marks a workspace as the active one (FR-1.6).
func (s *WorkspaceService) SetCurrent(id string) *Result {
	ws, ok := s.core.Store().FindWorkspace(id)
	if !ok {
		return Fail(errs.New(errs.CodeNotFound, "工作区不存在"))
	}
	if err := s.core.touch(id); err != nil {
		return Fail(err)
	}
	if _, err := s.core.ctx(id); err != nil {
		return Fail(err)
	}
	return OK(ws)
}

// RepairFolder empties a workspace folder and rebuilds its repository, keeping
// the remote binding so the library can be pulled back in one step.
//
// This is the repair behind the "清空并重新拉取" prompt: a folder that answers
// EACCES, or holds an entry that stops every pull, is replaced by an empty one
// and the notes come back from the remote. The empty-tree logic is shared with
// ResetFolder, so both entry points behave identically.
func (s *WorkspaceService) RepairFolder(id string) *Result {
	ws, ok := s.core.Store().FindWorkspace(id)
	if !ok {
		return Fail(errs.New(errs.CodeNotFound, "工作区不存在"))
	}
	return s.ResetFolder(ws.LocalPath)
}

// PickFolder opens the native directory chooser. Android has no directory
// picker through SAF in Wails, so callers should fall back to defaultNotesRoot.
func (s *WorkspaceService) PickFolder() *Result {
	if !platformDirSupported() {
		return Fail(errs.New(errs.CodeUnknown, "安卓版不支持选择目录，请使用默认文件夹"))
	}
	if s.core.dialog == nil {
		return Fail(errs.New(errs.CodeUnknown, "当前环境不支持目录选择"))
	}
	home, _ := os.UserHomeDir()
	dir, err := s.core.dialog("选择本地文件夹", home)
	if err != nil {
		// Closing the native dialog arrives as an error, but it is a choice:
		// an empty answer lets the caller treat it as "nothing picked" instead
		// of showing "操作失败".
		if cancelled(err) {
			return OK("")
		}
		return Fail(err)
	}
	if strings.TrimSpace(dir) == "" {
		return OK("")
	}
	return OK(dir)
}

// cancelled reports whether a native dialog error means the reader closed the
// window. Wails surfaces its own cancellation as "cancelled by user" (and the
// platform dialogs spell it either way), which is not a failure to report.
func cancelled(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "cancel")
}

// DefaultRoot returns the default notes root directory, creating it on
// platforms without a folder picker (Android) so "use default folder" always
// has somewhere to write.
func (s *WorkspaceService) DefaultRoot() *Result {
	root, err := ensureDefaultNotesRoot()
	if err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "创建默认目录失败", err))
	}
	return OK(root)
}

func parseRemote(raw string) (host, owner, repo, normalized string, err error) {
	return auth.ParseRemoteURL(raw)
}
