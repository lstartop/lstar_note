package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"md-git-notes/internal/auth"
	"md-git-notes/internal/doc"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// RemoteService binds and unbinds remotes (FR-3).
type RemoteService struct{ core *Core }

// NewRemoteService wires the service to the shared core.
func NewRemoteService(c *Core) *RemoteService { return &RemoteService{core: c} }

// BindOutcome reports how a binding went. NeedsChoice is true when the remote
// holds files that also exist locally with different content: nothing is
// overwritten until the user picks a side, so the dialog can ask first.
type BindOutcome struct {
	Binding     *workspace.GitBinding `json:"binding"`
	NeedsChoice bool                  `json:"needsChoice"`
	Differing   []string              `json:"differing"`
}

// Bind attaches a remote to the current local folder and pulls once (FR-3.3).
//
// mode picks what happens when the folder already holds notes that the remote
// also has with different content:
//   - ""        stop and report them (NeedsChoice), writing nothing;
//   - "remote"  take the cloud copy, local versions are overwritten;
//   - "commit"  commit the local notes first, then merge the remote in.
func (s *RemoteService) Bind(wsID, rawURL, provider, login, branch, mode string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	host, owner, repoName, normalized, perr := auth.ParseRemoteURL(rawURL)
	if perr != nil {
		return Fail(perr)
	}
	if provider == "" {
		provider = auth.DetectProvider(host)
	}
	if login == "" {
		login = s.core.loginFor(provider)
	}
	if binding := ctx.ws.Git; binding != nil && binding.Branch != "" && branch == "" {
		branch = binding.Branch
	}
	if branch == "" {
		branch = s.core.Store().Snapshot().Settings.DefaultBranch
	}
	if err := ctx.repo.SetRemote(normalized); err != nil {
		return Fail(err)
	}
	gitx.ClearOps(ctx.ws.LocalPath)
	token, _ := s.core.token(provider, login)
	if token != "" {
		ctx.repo.SetLogin(login)
	}

	now := time.Now().Unix()
	binding := &workspace.GitBinding{
		Provider:   provider,
		Host:       host,
		Owner:      owner,
		Repo:       repoName,
		Branch:     branch,
		RemoteURL:  auth.MaskRemoteURL(normalized),
		LastPullAt: now,
	}

	s.core.progress("fetching", 30)
	if ferr := ctx.repo.Fetch(token, provider, login); ferr != nil {
		s.core.progress("fetching", 100)
		return Fail(ferr)
	}

	// The binding itself is stored even when the first pull has to wait for the
	// user: the remote is attached either way, only the files are on hold.
	_ = s.core.Store().Update(func(cfg *store.Config) {
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == wsID {
				cfg.Workspaces[i].Git = binding
				cfg.Workspaces[i].Mode = "remote"
			}
		}
		cfg.LastBranch[wsID] = branch
	})
	ctx.ws.Git = binding
	ctx.ws.Mode = "remote"

	s.core.progress("merging", 60)
	differing := []string{}
	if remoteHash, hasRemote := ctx.repo.RemoteBranch(branch); hasRemote {
		differing = ctx.repo.RemoteDifferingFiles(remoteHash)
	}
	if len(differing) > 0 && mode == "" {
		s.core.progress("merging", 100)
		return OK(BindOutcome{Binding: binding, NeedsChoice: true, Differing: differing})
	}

	if mode == "remote" {
		// Take the cloud copy: tracked files are rewritten, notes the remote
		// does not have stay in the folder.
		if _, oerr := ctx.repo.OverwriteWithRemote(branch, token, provider, login); oerr != nil {
			return Fail(oerr)
		}
	} else {
		if mode == "commit" {
			if cerr := ctx.repo.CommitAll("同步前的本地笔记"); cerr != nil && cerr != gitx.ErrNoChanges {
				return Fail(cerr)
			}
		}
		// Pull covers both shapes of a workspace: one without any commit adopts
		// the remote branch (writing every note into the folder), one with
		// history merges the remote in.
		if _, conflicts, pullErr := ctx.repo.Pull(branch, token, provider, login, "local"); pullErr != nil && len(conflicts) == 0 {
			s.core.progress("fetching", 100)
			return Fail(pullErr)
		}
	}
	s.core.progress("merging", 100)
	return OK(BindOutcome{Binding: binding, Differing: differing})
}

// Unbind detaches the remote while keeping the local files (FR-1.7 spirit).
func (s *RemoteService) Unbind(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	ctx.repo.RemoveRemote()
	err = s.core.Store().Update(func(cfg *store.Config) {
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == wsID {
				cfg.Workspaces[i].Git = nil
				cfg.Workspaces[i].Mode = "local"
			}
		}
		delete(cfg.LastBranch, wsID)
	})
	if err != nil {
		return Fail(err)
	}
	ctx.ws.Git = nil
	ctx.ws.Mode = "local"
	return OK(true)
}

// SettingsService persists user preferences (FR-9.4).
type SettingsService struct {
	core    *Core
	version string
}

// NewSettingsService wires the service to the shared core.
func NewSettingsService(c *Core, version string) *SettingsService {
	return &SettingsService{core: c, version: version}
}

// Info bundles settings with environment information and reading state.
type Info struct {
	Settings           store.Settings      `json:"settings"`
	SecureStorage      bool                `json:"secureStorage"`
	Version            string              `json:"version"`
	ConfigDir          string              `json:"configDir"`
	Platform           string              `json:"platform"`
	CurrentWorkspaceID string              `json:"currentWorkspaceId"`
	LastDoc            map[string]string   `json:"lastDoc"`
	TreeExpanded       map[string][]string `json:"treeExpanded"`
	UIMigrated         bool                `json:"uiMigrated"`
}

// UIMigration carries the legacy browser localStorage values moved into
// config.json on the first launch after the upgrade.
type UIMigration struct {
	PreviewTheme       string              `json:"previewTheme,omitempty"`
	CodeTheme          string              `json:"codeTheme,omitempty"`
	ShowAssetsDir      *bool               `json:"showAssetsDir,omitempty"`
	LastDoc            map[string]string   `json:"lastDoc,omitempty"`
	TreeExpanded       map[string][]string `json:"treeExpanded,omitempty"`
	CurrentWorkspaceID string              `json:"currentWorkspaceId,omitempty"`
}

// Get returns the current settings.
func (s *SettingsService) Get() *Result {
	cfg := s.core.Store().Snapshot()
	currentID, lastDoc, treeExpanded, migrated := s.core.Store().SessionState()
	return OK(Info{
		Settings:           cfg.Settings,
		SecureStorage:      cfg.SecureStorage,
		Version:            s.version,
		ConfigDir:          store.Dir(),
		Platform:           "windows",
		CurrentWorkspaceID: currentID,
		LastDoc:            lastDoc,
		TreeExpanded:       treeExpanded,
		UIMigrated:         migrated,
	})
}

// Save persists the settings, clamping values to the documented ranges.
func (s *SettingsService) Save(next store.Settings) *Result {
	if next.AutoSaveMs < 500 {
		next.AutoSaveMs = 500
	}
	if next.AutoSaveMs > 3000 {
		next.AutoSaveMs = 3000
	}
	if next.FontSize < 12 {
		next.FontSize = 12
	}
	if next.FontSize > 20 {
		next.FontSize = 20
	}
	if next.Theme != "light" && next.Theme != "dark" {
		next.Theme = "system"
	}
	if next.DefaultBranch == "" {
		next.DefaultBranch = "main"
	}
	if next.PreviewTheme == "" {
		next.PreviewTheme = s.core.Store().Snapshot().Settings.PreviewTheme
	}
	if next.CodeTheme == "" {
		next.CodeTheme = s.core.Store().Snapshot().Settings.CodeTheme
	}
	if next.PreviewTheme == "" {
		next.PreviewTheme = "github"
	}
	if next.CodeTheme == "" {
		next.CodeTheme = "github"
	}
	if err := s.core.Store().Update(func(cfg *store.Config) { cfg.Settings = next }); err != nil {
		return Fail(err)
	}
	// The native title bar is not bound to the CSS theme, so it has to be told
	// about the new theme explicitly or it keeps the colour it started with.
	ApplyWindowTheme(next.Theme)
	return OK(true)
}

// SetLastDoc remembers the note a workspace had open. An empty path clears
// the record (used when the note is renamed away or the workspace removed).
func (s *SettingsService) SetLastDoc(wsID, path string) *Result {
	wsID = strings.TrimSpace(wsID)
	if wsID == "" {
		return OK(true)
	}
	path = strings.TrimSpace(path)
	if path != "" {
		if _, ok := s.core.Store().FindWorkspace(wsID); !ok {
			return OK(true)
		}
	}
	err := s.core.Store().Update(func(cfg *store.Config) {
		if cfg.LastDoc == nil {
			cfg.LastDoc = map[string]string{}
		}
		if path == "" {
			delete(cfg.LastDoc, wsID)
			return
		}
		cfg.LastDoc[wsID] = path
	})
	if err != nil {
		return Fail(err)
	}
	return OK(true)
}

// SetTreeExpanded remembers which folders are open in a workspace's tree.
// An empty list clears the record so the tree falls back to its default.
func (s *SettingsService) SetTreeExpanded(wsID string, paths []string) *Result {
	wsID = strings.TrimSpace(wsID)
	if wsID == "" {
		return OK(true)
	}
	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		cleaned = append(cleaned, p)
	}
	if len(cleaned) > 0 {
		if _, ok := s.core.Store().FindWorkspace(wsID); !ok {
			return OK(true)
		}
	}
	err := s.core.Store().Update(func(cfg *store.Config) {
		if cfg.TreeExpanded == nil {
			cfg.TreeExpanded = map[string][]string{}
		}
		if len(cleaned) == 0 {
			delete(cfg.TreeExpanded, wsID)
			return
		}
		cfg.TreeExpanded[wsID] = cleaned
	})
	if err != nil {
		return Fail(err)
	}
	return OK(true)
}

// MigrateUIState copies legacy localStorage values into config.json once.
// Later clients (another browser, or the desktop build) see UIMigrated and
// keep the shared state instead of overwriting it with their own storage.
func (s *SettingsService) MigrateUIState(next UIMigration) *Result {
	if s.core.Store().Snapshot().UIMigrated {
		return OK(false)
	}
	err := s.core.Store().Update(func(cfg *store.Config) {
		if cfg.UIMigrated {
			return
		}
		if next.PreviewTheme != "" {
			cfg.Settings.PreviewTheme = next.PreviewTheme
		}
		if next.CodeTheme != "" {
			cfg.Settings.CodeTheme = next.CodeTheme
		}
		if next.ShowAssetsDir != nil {
			cfg.Settings.ShowAssetsDir = *next.ShowAssetsDir
		}
		if cfg.LastDoc == nil {
			cfg.LastDoc = map[string]string{}
		}
		for id, path := range next.LastDoc {
			if id == "" || path == "" {
				continue
			}
			if _, exists := cfg.LastDoc[id]; !exists {
				cfg.LastDoc[id] = path
			}
		}
		if cfg.TreeExpanded == nil {
			cfg.TreeExpanded = map[string][]string{}
		}
		for id, list := range next.TreeExpanded {
			if id == "" {
				continue
			}
			if _, exists := cfg.TreeExpanded[id]; exists {
				continue
			}
			out := make([]string, 0, len(list))
			seen := make(map[string]bool, len(list))
			for _, p := range list {
				if p == "" || seen[p] {
					continue
				}
				seen[p] = true
				out = append(out, p)
			}
			if len(out) > 0 {
				cfg.TreeExpanded[id] = out
			}
		}
		if next.CurrentWorkspaceID != "" {
			for _, ws := range cfg.Workspaces {
				if ws.ID == next.CurrentWorkspaceID {
					cfg.CurrentWorkspaceID = next.CurrentWorkspaceID
					break
				}
			}
		}
		cfg.UIMigrated = true
	})
	if err != nil {
		return Fail(err)
	}
	return OK(true)
}

// ClearCache rebuilds the local index from disk (FR-9.4).
func (s *SettingsService) ClearCache() *Result {
	cfg := s.core.Store().Snapshot()
	ws, ok := s.core.Store().FindWorkspace(cfg.CurrentWorkspaceID)
	if !ok {
		return OK(true)
	}
	_ = os.Remove(filepath.Join(ws.LocalPath, workspace.MdgnDir, "index.json"))
	ctx, err := s.core.ctx(ws.ID)
	if err != nil {
		return Fail(err)
	}
	_ = filepath.WalkDir(ws.LocalPath, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != ws.LocalPath && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !doc.IsMarkdown(p) {
			return nil
		}
		rel, rerr := workspace.Rel(ws.LocalPath, p)
		if rerr != nil {
			return nil
		}
		fm, _, rerr := doc.ReadMeta(p)
		if rerr != nil {
			return nil
		}
		info, _ := d.Info()
		mtime := time.Now().UnixMilli()
		if info != nil {
			mtime = info.ModTime().UnixMilli()
		}
		ctx.index.Set(rel, doc.TitleFromPath(rel, fm.Title), mtime)
		return nil
	})
	return OK(true)
}
