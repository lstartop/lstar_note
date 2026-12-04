// Package app implements the Wails service layer exposed to the frontend.
package app

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// Result is the uniform IPC envelope (spec section 9).
type Result struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// OK wraps a successful payload.
func OK(data any) *Result { return &Result{Code: errs.CodeOK, Message: "ok", Data: data} }

// Fail converts an error into a failure envelope.
func Fail(err error) *Result {
	be := errs.From(err)
	msg := be.Message
	// Keep the underlying cause on every code, not just unknown ones: an
	// actionable sentence like "写入笔记目录被系统拒绝" still says nothing about
	// which file was refused, and that name is the only way to fix it.
	if be.Err != nil && be.Err.Error() != be.Message {
		msg = be.Message + "：" + be.Err.Error()
	}
	if be.Code == errs.CodeUnknown {
		msg = "操作失败：" + msg
	}
	return &Result{Code: be.Code, Message: msg, Data: nil}
}

// Emitter sends events to the frontend.
type Emitter func(name string, data any)

// wsCtx is the runtime state of one workspace.
type wsCtx struct {
	ws    workspace.Workspace
	index *workspace.Index
	repo  *gitx.Repo
}

// Core holds shared state for every service.
type Core struct {
	store *store.Store
	mu    sync.Mutex
	ctxs  map[string]*wsCtx
	emit  Emitter
	// dialog is set by main once the application exists.
	dialog FolderPicker
	// saveFile is the native "save as" dialog, also injected from main.
	saveFile SaveFilePicker
}

// FolderPicker opens the native directory chooser.
type FolderPicker func(title, startDir string) (string, error)

// SaveFilePicker opens the native "save as" dialog and returns the chosen path
// ("" when the reader closed it).
type SaveFilePicker func(title, defaultName, startDir string) (string, error)

// NewCore builds the shared core and opens the most recent workspace.
func NewCore(st *store.Store, emit Emitter) *Core {
	c := &Core{store: st, ctxs: map[string]*wsCtx{}, emit: emit}
	cfg := st.Snapshot()
	if cfg.CurrentWorkspaceID != "" {
		if _, err := c.ctx(cfg.CurrentWorkspaceID); err == nil {
			_ = c.touch(cfg.CurrentWorkspaceID)
		}
	}
	return c
}

// SetFolderPicker injects the native dialog implementation.
func (c *Core) SetFolderPicker(p FolderPicker) {
	c.mu.Lock()
	c.dialog = p
	c.mu.Unlock()
}

// SetSaveFilePicker injects the native "save as" implementation.
func (c *Core) SetSaveFilePicker(p SaveFilePicker) {
	c.mu.Lock()
	c.saveFile = p
	c.mu.Unlock()
}

// Store exposes the configuration store.
func (c *Core) Store() *store.Store { return c.store }

// notifyChanged tells the frontend that a document changed on disk.
func (c *Core) notifyChanged(rel string) {
	if c.emit != nil {
		c.emit("doc:changed", map[string]string{"path": rel})
	}
}

func (c *Core) progress(phase string, percent int) {
	if c.emit != nil {
		c.emit("git:progress", map[string]any{"phase": phase, "percent": percent})
	}
}

func (c *Core) ctx(id string) (*wsCtx, error) {
	c.mu.Lock()
	if ctx, ok := c.ctxs[id]; ok {
		c.mu.Unlock()
		return ctx, nil
	}
	c.mu.Unlock()

	ws, ok := c.store.FindWorkspace(id)
	if !ok {
		return nil, errs.New(errs.CodeNotFound, "工作区不存在")
	}
	if _, err := os.Stat(ws.LocalPath); err != nil {
		return nil, errs.New(errs.CodeNotFound, "工作区目录已被移动或删除")
	}
	branch := c.store.Snapshot().Settings.DefaultBranch
	if ws.Git != nil && ws.Git.Branch != "" {
		branch = ws.Git.Branch
	}
	repo, err := gitx.Open(ws.LocalPath, branch, true)
	if err != nil {
		return nil, err
	}
	if ws.Git != nil {
		repo.SetLogin(c.loginFor(ws.Git.Provider))
	}
	ctx := &wsCtx{ws: *ws, index: workspace.OpenIndex(ws.LocalPath), repo: repo}
	c.mu.Lock()
	c.ctxs[id] = ctx
	c.mu.Unlock()
	return ctx, nil
}

func (c *Core) loginFor(provider string) string {
	for _, acc := range c.store.Snapshot().Accounts {
		if acc.Provider == provider {
			return acc.Login
		}
	}
	return ""
}

// token resolves the PAT of an account.
func (c *Core) token(provider, login string) (string, error) {
	if login == "" {
		login = c.loginFor(provider)
	}
	if login == "" {
		return "", errs.New(errs.CodeNotLoggedIn, "未登录或无 token")
	}
	return c.store.Secrets().Get(provider + ":" + login)
}

func (c *Core) touch(id string) error {
	now := time.Now().Unix()
	return c.store.Update(func(cfg *store.Config) {
		cfg.CurrentWorkspaceID = id
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == id {
				cfg.Workspaces[i].LastOpenAt = now
			}
		}
	})
}

func (c *Core) dropCtx(id string) {
	c.mu.Lock()
	delete(c.ctxs, id)
	c.mu.Unlock()
}

// randomHex returns n random bytes hex encoded.
func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "000000"
	}
	return hex.EncodeToString(buf)
}

// gitStates builds the path → state map used by the file tree.
func (c *Core) gitStates(ctx *wsCtx) map[string]string {
	out := map[string]string{}
	changes, err := ctx.repo.Changes(ctx.index)
	if err == nil {
		for _, ch := range changes {
			switch ch.Action {
			case gitx.ActionNew:
				out[ch.Path] = "untracked"
			case gitx.ActionDelete:
				out[ch.Path] = "deleted"
			case gitx.ActionRename, gitx.ActionMove:
				out[ch.Path] = "modified"
			default:
				out[ch.Path] = "modified"
			}
		}
	}
	for _, cf := range gitx.LoadConflicts(ctx.ws.LocalPath) {
		out[cf.Path] = "conflict"
	}
	return out
}

// registerWorkspace stores a new workspace record and opens it.
func (c *Core) registerWorkspace(ws workspace.Workspace) error {
	cfg := c.store.Snapshot()
	existing := ""
	for _, item := range cfg.Workspaces {
		if filepath.Clean(item.LocalPath) == filepath.Clean(ws.LocalPath) {
			existing = item.ID
		}
	}
	if existing != "" {
		if err := c.touch(existing); err != nil {
			return err
		}
		c.dropCtx(existing)
		_, err := c.ctx(existing)
		return err
	}
	if err := c.store.Update(func(cfg *store.Config) {
		cfg.Workspaces = append(cfg.Workspaces, ws)
		cfg.CurrentWorkspaceID = ws.ID
	}); err != nil {
		return err
	}
	c.dropCtx(ws.ID)
	_, err := c.ctx(ws.ID)
	return err
}

// newWorkspaceID returns a uuid v4.
func newWorkspaceID() string { return uuid.NewString() }
