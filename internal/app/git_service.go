package app

import (
	"os"
	"strconv"
	"strings"
	"time"

	"md-git-notes/internal/doc"
	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

func nowUnix() int64 { return time.Now().Unix() }

// GitStatusResult is the status bar payload (FR-6 status row).
type GitStatusResult struct {
	HasRemote bool                  `json:"hasRemote"`
	Branch    string                `json:"branch"`
	Ahead     int                   `json:"ahead"`
	Behind    int                   `json:"behind"`
	Changes   []gitx.Change         `json:"changes"`
	Dirty     bool                  `json:"dirty"`
	Conflicts []string              `json:"conflicts"`
	Message   string                `json:"message"`
	Binding   *workspace.GitBinding `json:"binding"`
	Offline   bool                  `json:"offline"`
}

// PullResult reports updated files and conflicts after a pull.
type PullResult struct {
	Updated   []string `json:"updated"`
	Conflicts []string `json:"conflicts"`
	// Pushed reports that the commits this pull created (the local one taken
	// before merging, and the merge commit itself) reached the remote.
	// PushError is the reason they did not, so the UI can say "拉取完成，但提交
	// 没上去" instead of silently leaving the work on the phone.
	Pushed    bool   `json:"pushed"`
	PushError string `json:"pushError"`
}

// PushResult reports the created commit.
type PushResult struct {
	CommitID string   `json:"commitId"`
	Message  string   `json:"message"`
	Files    []string `json:"files"`
}

// MessageResult carries a commit message preview.
type MessageResult struct {
	Message string `json:"message"`
}

// ConflictDetail exposes both sides of a conflict for the dialog (FR-8.2).
type ConflictDetail struct {
	Path   string `json:"path"`
	Title  string `json:"title"`
	Local  string `json:"local"`
	Remote string `json:"remote"`
}

// GitService implements synchronisation and commit generation (FR-6).
type GitService struct{ core *Core }

// NewGitService wires the service to the shared core.
func NewGitService(c *Core) *GitService { return &GitService{core: c} }

// Status returns branch, ahead / behind and the pending change set.
func (s *GitService) Status(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	branch := s.branchOf(ctx)
	st, err := ctx.repo.StatusPayload(ctx.index, branch)
	if err != nil {
		return Fail(err)
	}
	out := GitStatusResult{
		HasRemote: st.HasRemote,
		Branch:    st.Branch,
		Ahead:     st.Ahead,
		Behind:    st.Behind,
		Changes:   st.Changes,
		Dirty:     st.Dirty,
		Conflicts: st.Conflicts,
		Message:   st.Message,
		Binding:   ctx.ws.Git,
	}
	if out.Conflicts == nil {
		out.Conflicts = []string{}
	}
	if out.Changes == nil {
		out.Changes = []gitx.Change{}
	}
	return OK(out)
}

// Fetch refreshes origin refs and returns how far behind the branch is (FR-6.3).
func (s *GitService) Fetch(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	if ctx.ws.Git == nil {
		return Fail(errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步"))
	}
	token, _ := s.core.token(ctx.ws.Git.Provider, s.core.loginFor(ctx.ws.Git.Provider))
	s.core.progress("fetching", 30)
	if err := ctx.repo.Fetch(token, ctx.ws.Git.Provider, s.core.loginFor(ctx.ws.Git.Provider)); err != nil {
		return Fail(err)
	}
	s.core.progress("fetching", 100)
	behind := ctx.repo.Behind(s.branchOf(ctx))
	return OK(map[string]int{"behind": behind})
}

// Pull fetches and merges, optionally committing local changes first (FR-6.1).
// autoResolve: "" = manual conflicts (legacy), "local"/"remote" = auto merge.
func (s *GitService) Pull(wsID string, preCommit bool, autoResolve string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	if ctx.ws.Git == nil {
		return Fail(errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步"))
	}
	if autoResolve != "" && autoResolve != "local" && autoResolve != "remote" {
		return Fail(errs.New(errs.CodePathInvalid, "未知的合并方式"))
	}
	if preCommit {
		changes, _ := ctx.repo.Changes(ctx.index)
		if len(changes) > 0 {
			if _, _, cerr := ctx.repo.Commit(ctx.index); cerr != nil && cerr != gitx.ErrNoChanges {
				return Fail(cerr)
			}
		}
	}
	branch := s.branchOf(ctx)
	login := s.core.loginFor(ctx.ws.Git.Provider)
	token, _ := s.core.token(ctx.ws.Git.Provider, login)
	s.core.progress("merging", 20)
	updated, conflicts, perr := ctx.repo.Pull(branch, token, ctx.ws.Git.Provider, login, autoResolve)
	s.core.progress("merging", 100)
	if perr != nil && len(conflicts) == 0 {
		return Fail(perr)
	}
	if len(conflicts) > 0 {
		s.emitSync(false, "存在 "+strconv.Itoa(len(conflicts))+" 个冲突，请逐个处理")
	}
	if updated == nil {
		updated = []string{}
	}
	// Tell the editor that the files it may be showing were rewritten, so a
	// pull never leaves an old buffer in front of fresh content.
	for _, rel := range updated {
		s.core.notifyChanged(rel)
	}
	if conflicts == nil {
		conflicts = []string{}
	}
	out := PullResult{Updated: updated, Conflicts: conflicts}
	// "提交并拉取" means the commit really goes up. Committing locally and
	// stopping there left the note on the phone while the reader believed it
	// had been synced — and the next pull saw the same files as new local
	// changes all over again.
	if preCommit && len(conflicts) == 0 && !ctx.repo.HeadHash().IsZero() {
		// A brand-new repository has no origin/<branch> yet, so "ahead" cannot
		// be measured: the very first push is exactly what is missing there.
		_, hasRemoteRef := ctx.repo.RemoteBranch(branch)
		if !hasRemoteRef || ctx.repo.Ahead(branch) > 0 {
			if err := ctx.repo.Push(branch, token, ctx.ws.Git.Provider, login); err != nil {
				out.PushError = err.Error()
				s.emitSync(false, "拉取完成，但本地提交没有推送上去")
			} else {
				out.Pushed = true
				s.emitSync(true, "已提交并推送")
			}
		}
	}
	return OK(out)
}

// ResetToRemote discards uncommitted local modifications and rewrites the
// working tree to the remote head ("use the cloud version").
func (s *GitService) ResetToRemote(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	binding := ctx.ws.Git
	if binding == nil {
		return Fail(errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步"))
	}
	token, _ := s.core.token(binding.Provider, s.core.loginFor(binding.Provider))
	s.core.progress("merging", 40)
	changed, rerr := ctx.repo.ResetToRemote(s.branchOf(ctx), token, binding.Provider, s.core.loginFor(binding.Provider))
	s.core.progress("merging", 100)
	if rerr != nil {
		return Fail(rerr)
	}
	if changed == nil {
		changed = []string{}
	}
	for _, rel := range changed {
		s.core.notifyChanged(rel)
	}
	s.emitSync(true, "已覆盖为云端版本")
	return OK(PullResult{Updated: changed, Conflicts: []string{}})
}

// Push commits, pulls and pushes in one step (FR-6.2).
func (s *GitService) Push(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	binding := ctx.ws.Git
	if binding == nil {
		return Fail(errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步"))
	}
	if len(gitx.LoadConflicts(ctx.ws.LocalPath)) > 0 {
		return Fail(errs.New(errs.CodeConflict, "存在未解决的冲突"))
	}
	branch := s.branchOf(ctx)
	login := s.core.loginFor(binding.Provider)
	token, _ := s.core.token(binding.Provider, login)

	preHead := ctx.repo.HeadHash()
	committed := false
	message := ""
	files := []string{}

	changes, cerr := ctx.repo.Changes(ctx.index)
	if cerr != nil {
		return Fail(cerr)
	}
	if len(changes) > 0 {
		commitHash, msg, err := ctx.repo.Commit(ctx.index)
		if err != nil && err != gitx.ErrNoChanges {
			return Fail(err)
		}
		if err == nil {
			committed = true
			message = msg
			files = changePaths(changes)
			s.core.progress("pushing", 20)
			_ = commitHash
		}
	}

	// Pull before pushing so the remote never rejects a stale branch. Conflicts
	// are auto-resolved in favour of the local version, so a push never stalls
	// on a manual merge.
	if ctx.repo.Behind(branch) > 0 {
		s.core.progress("merging", 40)
		_, conflicts, perr := ctx.repo.Pull(branch, token, binding.Provider, login, "local")
		if len(conflicts) > 0 {
			if committed && !preHead.IsZero() {
				_ = ctx.repo.Rollback(preHead)
			}
			gitx.AbortConflicts(ctx.ws.LocalPath)
			return Fail(errs.New(errs.CodeConflict, "拉取时出现冲突，已回滚本次推送"))
		}
		if perr != nil {
			if committed && !preHead.IsZero() {
				_ = ctx.repo.Rollback(preHead)
			}
			return Fail(perr)
		}
	}

	s.core.progress("pushing", 70)
	if err := ctx.repo.Push(branch, token, binding.Provider, login); err != nil {
		return Fail(err)
	}
	s.core.progress("pushing", 100)

	_ = s.core.Store().Update(func(cfg *store.Config) {
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == wsID && cfg.Workspaces[i].Git != nil {
				cfg.Workspaces[i].Git.LastPushAt = nowUnix()
			}
		}
	})
	if c, ok := s.core.ctxs[wsID]; ok && c.ws.Git != nil {
		c.ws.Git.LastPushAt = nowUnix()
	}
	s.emitSync(true, "推送成功")
	head := ctx.repo.HeadHash().String()
	if message == "" {
		message = "已推送"
	}
	return OK(PushResult{CommitID: head, Message: message, Files: files})
}

// PreviewMessage renders the automatic commit message without committing.
func (s *GitService) PreviewMessage(wsID string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	changes, cerr := ctx.repo.Changes(ctx.index)
	if cerr != nil {
		return Fail(cerr)
	}
	return OK(MessageResult{Message: ctx.repo.Message(changes, ctx.index)})
}

// ResolveConflict applies the chosen side of a conflict (FR-8.3).
func (s *GitService) ResolveConflict(wsID, relPath, strategy string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	if strategy != "local" && strategy != "remote" {
		return Fail(errs.New(errs.CodePathInvalid, "未知的冲突处理方式"))
	}
	if err := ctx.repo.ResolveConflict(relPath, strategy, s.branchOf(ctx)); err != nil {
		return Fail(err)
	}
	return OK(map[string]bool{"ok": true})
}

// Restore discards local edits of one note and restores the committed version.
func (s *GitService) Restore(wsID, relPath string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	content, rerr := ctx.repo.RestoreFile(relPath)
	if rerr != nil {
		return Fail(rerr)
	}
	title := doc.TitleFromPath(relPath, "")
	if abs, aerr := workspace.Resolve(ctx.ws.LocalPath, relPath); aerr == nil {
		if fm, _, ferr := doc.ReadMeta(abs); ferr == nil {
			title = doc.TitleFromPath(relPath, fm.Title)
		}
		if info, serr := os.Stat(abs); serr == nil {
			ctx.index.Set(relPath, title, info.ModTime().UnixMilli())
		}
	}
	s.core.notifyChanged(relPath)
	return OK(map[string]any{"path": relPath, "content": content})
}

// ConflictDetail returns both versions of a conflicted note.
func (s *GitService) ConflictDetail(wsID, relPath string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	var hit *gitx.Conflict
	for _, c := range gitx.LoadConflicts(ctx.ws.LocalPath) {
		if c.Path == relPath {
			item := c
			hit = &item
		}
	}
	if hit == nil {
		return Fail(errs.New(errs.CodeNotFound, "该文件没有待处理冲突"))
	}
	read := func(rel string) string {
		abs, rerr := workspace.Resolve(ctx.ws.LocalPath, rel)
		if rerr != nil {
			return ""
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return ""
		}
		return string(raw)
	}
	title := doc.TitleFromPath(relPath, "")
	if abs, rerr := workspace.Resolve(ctx.ws.LocalPath, relPath); rerr == nil {
		if fm, _, ferr := doc.ReadMeta(abs); ferr == nil {
			title = doc.TitleFromPath(relPath, fm.Title)
		}
	}
	return OK(ConflictDetail{
		Path:   relPath,
		Title:  title,
		Local:  read(hit.LocalPath),
		Remote: read(hit.RemotePath),
	})
}

// BranchSet switches the tracked branch of a workspace (FR-3.5).
func (s *GitService) BranchSet(wsID, branch string) *Result {
	ctx, err := s.core.ctx(wsID)
	if err != nil {
		return Fail(err)
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return Fail(errs.New(errs.CodePathInvalid, "分支名不能为空"))
	}
	if err := ctx.repo.EnsureBranch(branch); err != nil {
		return Fail(err)
	}
	_ = s.core.Store().Update(func(cfg *store.Config) {
		cfg.LastBranch[wsID] = branch
		for i := range cfg.Workspaces {
			if cfg.Workspaces[i].ID == wsID && cfg.Workspaces[i].Git != nil {
				cfg.Workspaces[i].Git.Branch = branch
			}
		}
	})
	if ws, ok := s.core.Store().FindWorkspace(wsID); ok {
		ctx.ws = *ws
	}
	return OK(true)
}

func (s *GitService) branchOf(ctx *wsCtx) string {
	if ctx.ws.Git != nil && ctx.ws.Git.Branch != "" {
		if current := ctx.repo.Branch(); current != "" {
			return current
		}
		return ctx.ws.Git.Branch
	}
	if b := ctx.repo.Branch(); b != "" {
		return b
	}
	return "main"
}

func (s *GitService) emitSync(ok bool, message string) {
	if s.core.emit != nil {
		s.core.emit("sync:done", map[string]any{"ok": ok, "message": message})
	}
}

func changePaths(changes []gitx.Change) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, c.Path)
	}
	return out
}
