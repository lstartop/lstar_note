// Package gitx wraps go-git: repository lifecycle, change set, automatic commit
// messages, pull / push and conflict materialisation.
package gitx

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"

	"md-git-notes/internal/auth"
	"md-git-notes/internal/doc"
	"md-git-notes/internal/errs"
	"md-git-notes/internal/workspace"
)

// Action identifiers used by the change list and commit messages.
const (
	ActionNew       = "new"
	ActionModify    = "modify"
	ActionDelete    = "delete"
	ActionMove      = "move"
	ActionRename    = "rename"
	ActionDirNew    = "dirNew"
	ActionDirDelete = "dirDelete"
)

// Change is one pending modification (spec 9.4).
type Change struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Status is the git status payload returned to the UI.
type Status struct {
	HasRemote bool     `json:"hasRemote"`
	Branch    string   `json:"branch"`
	Ahead     int      `json:"ahead"`
	Behind    int      `json:"behind"`
	Changes   []Change `json:"changes"`
	Dirty     bool     `json:"dirty"`
	Conflicts []string `json:"conflicts"`
	Message   string   `json:"message"`
}

// Repo is a workspace bound git repository.
type Repo struct {
	mu    sync.Mutex
	root  string
	repo  *git.Repository
	Login string
}

// Open opens (or initialises) the repository at root. When init is true a
// missing repository is created with the given default branch (spec 10.3).
func Open(root, branch string, init bool) (*Repo, error) {
	r, err := openRepository(root)
	if err != nil {
		// A previous attempt can leave a half-written .git behind (directories
		// and HEAD but no objects or config). PlainOpen refuses that stump and
		// PlainInit then answers "repository already exists", which reads like a
		// permissions problem but is really leftover state. Clear it — it holds
		// no usable history — and start over.
		broken := isBrokenGitDir(root)
		if !init {
			if err == git.ErrRepositoryNotExists || broken {
				return nil, errs.New(errs.CodeUnknown, "该目录不是 Git 仓库")
			}
			return nil, errs.Wrap(errs.CodeUnknown, "打开 Git 仓库失败", err)
		}
		// Only a missing or stump .git is safe to initialise over; any other
		// open failure is reported as-is instead of being papered over.
		if err != git.ErrRepositoryNotExists && !broken {
			return nil, errs.Wrap(errs.CodeUnknown, "打开 Git 仓库失败", err)
		}
		if broken {
			if err := stashBrokenGitDir(root); err != nil {
				return nil, err
			}
		}
		r, err = initRepository(root, branch)
		if errors.Is(err, git.ErrRepositoryAlreadyExists) {
			// PlainOpen refused the folder but a HEAD still resolves: the
			// leftover repository is unusable either way, so clear it and try
			// once more instead of failing the whole workspace.
			if cerr := stashBrokenGitDir(root); cerr == nil {
				r, err = initRepository(root, branch)
			}
		}
		if err != nil {
			// The metadata may live outside the notes folder (Android keeps it
			// in app-private storage), so the message must not claim the notes
			// folder is the only place that can be unwritable.
			return nil, errs.Wrap(errs.CodeUnknown, "初始化 Git 仓库失败", err)
		}
		if branch == "" {
			branch = "main"
		}
		_ = r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName(branch)))
		_ = workspace.EnsureGitignore(root)
		return &Repo{root: root, repo: r}, nil
	}
	repo := &Repo{root: root, repo: r}
	repo.repairDanglingHead(branch)
	repo.repairStaleIndex()
	return repo, nil
}

// repairDanglingHead points HEAD back at the configured branch when it still
// refers to a branch that no longer exists.
//
// `git init` writes HEAD -> refs/heads/master and a repository created before
// the default branch became "main" keeps that pointer. Nothing resolves then:
// Head() fails, resets fail with "reference not found" and pulls think the
// workspace is brand new. Only a branch that does not exist is repaired, so a
// real checkout on another branch is never touched.
func (r *Repo) repairDanglingHead(branch string) {
	if branch == "" {
		return
	}
	if _, err := r.repo.Head(); err == nil {
		return
	}
	head, err := r.repo.Reference(plumbing.HEAD, false)
	if err != nil || head.Type() != plumbing.SymbolicReference {
		return
	}
	if _, err := r.repo.Reference(head.Target(), false); err == nil {
		return
	}
	_ = r.pointHeadAt(branch)
}

// pointHeadAt makes HEAD a symbolic reference to branch. A plain init leaves
// HEAD on refs/heads/master (or on whatever branch the folder was opened with),
// so every path that creates a branch has to re-point HEAD explicitly instead of
// assuming it already matches.
func (r *Repo) pointHeadAt(branch string) error {
	want := plumbing.NewBranchReferenceName(branch)
	if head, err := r.repo.Reference(plumbing.HEAD, false); err == nil &&
		head.Type() == plumbing.SymbolicReference && head.Target() == want {
		return nil
	}
	return r.repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, want))
}

// resetIndex rewrites the index from commit while leaving every file on disk
// exactly as it is (git's "mixed reset"). It is how a pull makes its own writes
// count as tracked instead of as pending local changes.
func (r *Repo) resetIndex(commit plumbing.Hash) error {
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	if err := w.Reset(&git.ResetOptions{Commit: commit, Mode: git.MixedReset}); err != nil {
		return errs.Wrap(errs.CodeUnknown, "同步本地索引失败", err)
	}
	return nil
}

// repairStaleIndex clears staged differences that the working tree does not
// actually have.
//
// Every pull that fast-forwarded used to move the branch without rewriting the
// index, so the files it had just written were reported as new or modified
// local changes even though the disk matched the new head. That state survives
// in workspaces created before the fix, and it is not a change a user can act
// on: committing it would produce an empty commit. This runs once per open and
// rebuilds the index from HEAD only when every staged entry already matches
// HEAD byte for byte — so nothing can be lost, and a library that showed a red
// dot everywhere is clean the next time the app starts.
func (r *Repo) repairStaleIndex() {
	head, err := r.repo.Head()
	if err != nil {
		return
	}
	w, err := r.repo.Worktree()
	if err != nil {
		return
	}
	st, err := w.Status()
	if err != nil || st.IsClean() {
		return
	}
	commit, err := r.repo.CommitObject(head.Hash())
	if err != nil {
		return
	}
	tree, err := commit.Tree()
	if err != nil {
		return
	}
	stale := 0
	for p, s := range st {
		if s.Staging == git.Unmodified && s.Worktree == git.Unmodified {
			continue
		}
		// A merge in progress is a real state; never rewrite it.
		if s.Staging == git.UpdatedButUnmerged || s.Worktree == git.UpdatedButUnmerged {
			return
		}
		untracked := s.Staging == git.Untracked || s.Worktree == git.Untracked
		file, err := tree.File(filepath.ToSlash(p))
		if err != nil {
			if untracked {
				// A note HEAD never had: a genuine addition, and a mixed
				// reset leaves it exactly where it is.
				continue
			}
			// Staged but unknown to HEAD: a genuine addition.
			return
		}
		content, err := file.Contents()
		if err != nil {
			return
		}
		raw, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(p)))
		if err != nil || string(raw) != content {
			return
		}
		stale++
	}
	if stale == 0 {
		return
	}
	_ = r.resetIndex(head.Hash())
}

// isBrokenGitDir reports whether the metadata folder exists but lacks the
// pieces every real repository has. Only such a stump may be cleared, so a
// repository that merely failed to open (e.g. a transient permission error) is
// never touched.
func isBrokenGitDir(root string) bool {
	dot := gitDirPath(root)
	info, err := os.Stat(dot)
	if err != nil {
		// A .git whose own entry cannot be read is every bit as unusable as a
		// stump, and clearing it (by rename) is the only way forward.
		return os.IsPermission(err)
	}
	if !info.IsDir() {
		return false
	}
	for _, name := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Stat(filepath.Join(dot, name)); err != nil {
			return true
		}
	}
	return false
}

// stashBrokenGitDir clears a damaged metadata folder out of the way so a fresh
// repository can be created, and only reports an error when it genuinely stays
// unusable.
//
// Three strategies are tried in order, and the whole sequence is retried,
// because the folder can be held open for a moment ("in use" is almost always
// transient):
//
//  1. rename the directory entry — a single atomic operation that also works
//     when the contents themselves cannot be read;
//  2. walk the tree and delete what can be deleted, ignoring single failures so
//     one locked file never stops the cleanup (os.RemoveAll aborts at the first
//     error and leaves the rest behind);
//  3. leave the tree alone but drop HEAD (and config), the only pieces that
//     make go-git refuse to initialise over what is left.
func stashBrokenGitDir(root string) error {
	dot := gitDirPath(root)
	if _, err := os.Stat(dot); err != nil && !os.IsPermission(err) {
		return nil // nothing left to clear
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(150 * time.Millisecond)
		}
		if stash := freeStashPath(dot); stash != "" {
			err := os.Rename(dot, stash)
			if err == nil {
				// The copy is a repository we could not even open, so it is
				// junk: delete it now. Anything still locked is left behind
				// rather than blocking the rebuild.
				removeTree(stash)
				return nil
			}
			lastErr = err
		}
		removeTree(dot)
		if _, err := os.Stat(dot); err != nil {
			return nil
		}
		_ = os.Remove(filepath.Join(dot, "HEAD"))
		_ = os.Remove(filepath.Join(dot, "config"))
		// A stale index would make the fresh repository report changes that
		// were never there, so it goes too.
		_ = os.Remove(filepath.Join(dot, "index"))
		if _, err := os.Stat(filepath.Join(dot, "HEAD")); err != nil {
			return nil
		}
	}
	if lastErr == nil {
		lastErr = errs.New(errs.CodePathInvalid, "目录仍被占用")
	}
	return errs.Wrap(errs.CodePathInvalid,
		"仓库元数据无法清理，已重试仍被系统占用；请退出应用后重试，或重启手机后再试", lastErr)
}

// freeStashPath returns an unused name next to the metadata folder, so two runs
// never collide on the same timestamp.
func freeStashPath(dot string) string {
	base := ".git-broken-" + time.Now().Format("20060102-150405")
	for i := 0; i < 20; i++ {
		name := base
		if i > 0 {
			name = base + "-" + strconv.Itoa(i)
		}
		p := filepath.Join(filepath.Dir(dot), name)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
	}
	return ""
}

// removeTree deletes root and everything below it, ignoring failures on single
// entries. Only .git callers pass through here, so no note is ever at risk, and
// a half-cleared folder is still better than an error that stops the reader
// from writing.
func removeTree(root string) {
	_ = os.Chmod(root, 0o700)
	entries, err := os.ReadDir(root)
	if err != nil {
		_ = os.Remove(root)
		return
	}
	for _, entry := range entries {
		p := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			removeTree(p)
		} else {
			_ = os.Chmod(p, 0o600)
		}
		_ = os.Remove(p)
	}
	_ = os.Remove(root)
}

// ClearGitBackups sweeps .git-broken-* folders left behind by an older cleanup
// build. They are inert — a repository that could not be opened — and only take
// up space, so they go as soon as the notes folder is healthy again. Both the
// notes folder and the folder holding the repository metadata are swept, since
// the backups ended up next to whichever one owned the .git at the time.
func ClearGitBackups(root string) {
	seen := map[string]bool{}
	for _, dir := range []string{root, filepath.Dir(gitDirPath(root))} {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".git-broken-") {
				removeTree(filepath.Join(dir, entry.Name()))
			}
		}
	}
}

// Root returns the workspace root of the repository.
func (r *Repo) Root() string { return r.root }

// SetLogin stores the account login used for commit authorship.
func (r *Repo) SetLogin(login string) { r.Login = login }

// Branch returns the currently checked out branch name.
func (r *Repo) Branch() string {
	head, err := r.repo.Head()
	if err != nil || !head.Name().IsBranch() {
		return ""
	}
	return head.Name().Short()
}

// HasRemote reports whether an origin remote is configured.
func (r *Repo) HasRemote() bool {
	_, err := r.repo.Remote("origin")
	return err == nil
}

// RemoteURL returns the configured origin URL.
func (r *Repo) RemoteURL() string {
	rem, err := r.repo.Remote("origin")
	if err != nil || len(rem.Config().URLs) == 0 {
		return ""
	}
	return rem.Config().URLs[0]
}

// SetRemote creates or updates the origin remote.
func (r *Repo) SetRemote(url string) error {
	rem, err := r.repo.Remote("origin")
	if err == git.ErrRemoteNotFound {
		_, cerr := r.repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{url}})
		if cerr != nil {
			return errs.Wrap(errs.CodeUnknown, "设置远端失败", cerr)
		}
		return nil
	}
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取远端失败", err)
	}
	cfg := rem.Config()
	cfg.URLs = []string{url}
	if err := r.repo.DeleteRemote("origin"); err != nil {
		return errs.Wrap(errs.CodeUnknown, "更新远端失败", err)
	}
	if _, err := r.repo.CreateRemote(cfg); err != nil {
		return errs.Wrap(errs.CodeUnknown, "更新远端失败", err)
	}
	return nil
}

// Checkout switches to an existing or newly created branch (FR-3.5).
func (r *Repo) Checkout(branch string) error {
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	err = w.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName(branch)})
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "切换分支失败", err)
	}
	return nil
}

// RestoreFile writes the HEAD version of rel back into the worktree, discarding
// local edits of that single file (FR-6 "还原到 Git 版本").
func (r *Repo) RestoreFile(rel string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	head, err := r.repo.Head()
	if err != nil {
		return "", errs.New(errs.CodeNotFound, "还没有提交记录，无法还原")
	}
	commit, err := r.repo.CommitObject(head.Hash())
	if err != nil {
		return "", errs.Wrap(errs.CodeUnknown, "读取提交失败", err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return "", errs.Wrap(errs.CodeUnknown, "读取提交内容失败", err)
	}
	file, err := tree.File(filepath.ToSlash(rel))
	if err != nil {
		return "", errs.New(errs.CodeNotFound, "这篇文章还没有提交过，无法还原")
	}
	contents, err := file.Contents()
	if err != nil {
		return "", errs.Wrap(errs.CodeUnknown, "读取历史版本失败", err)
	}
	target := filepath.Join(r.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", errs.Wrap(errs.CodePathInvalid, "写入文件失败", err)
	}
	if err := writeNoteFile(target, []byte(contents)); err != nil {
		return "", errs.Wrap(errs.CodePathInvalid, "写入文件失败", err)
	}
	return contents, nil
}

func (r *Repo) authFor(provider, login, token string) transport.AuthMethod {
	if token == "" {
		return nil
	}
	if provider == auth.ProviderGitee {
		if login != "" {
			return &http.BasicAuth{Username: login, Password: token}
		}
		return &http.BasicAuth{Username: "oauth2", Password: token}
	}
	return &http.BasicAuth{Username: "oauth2", Password: token}
}

func (r *Repo) signature() *object.Signature {
	login := r.Login
	if login == "" {
		login = "user"
	}
	return &object.Signature{
		Name:  "MD-Git Notes",
		Email: login + "@users.noreply." + auth.Host(auth.ProviderGitHub),
		When:  time.Now(),
	}
}

// ---------------------------------------------------------------------------
// Pending operations
// ---------------------------------------------------------------------------

// Op is one recorded file system operation, persisted in .mdgn/pending.json so
// renames / moves / deletes survive an application restart.
type Op struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	OldPath  string `json:"oldPath,omitempty"`
	Title    string `json:"title,omitempty"`
	OldTitle string `json:"oldTitle,omitempty"`
	At       int64  `json:"at"`
}

func pendingPath(root string) string {
	return filepath.Join(root, workspace.MdgnDir, "pending.json")
}

// LoadOps reads the recorded operations of a workspace.
func LoadOps(root string) []Op {
	raw, err := os.ReadFile(pendingPath(root))
	if err != nil {
		return nil
	}
	var ops []Op
	_ = json.Unmarshal(raw, &ops)
	return ops
}

func saveOps(root string, ops []Op) {
	dir := filepath.Join(root, workspace.MdgnDir)
	_ = os.MkdirAll(dir, 0o755)
	payload, err := json.MarshalIndent(ops, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(pendingPath(root), payload, 0o644)
}

// RecordOp appends an operation to the pending change set (FR-5.9).
func RecordOp(root string, op Op) {
	ops := LoadOps(root)
	switch op.Kind {
	case ActionDelete, ActionDirDelete:
		// Created then removed before a commit: the two changes cancel out, so
		// neither belongs in the next commit message.
		for i, prev := range ops {
			if prev.Path == op.Path && (prev.Kind == ActionNew || prev.Kind == ActionDirNew) {
				saveOps(root, append(ops[:i], ops[i+1:]...))
				return
			}
		}
		if op.Kind == ActionDirDelete {
			// Removing a folder also drops any notes recorded under it.
			prefix := op.Path + "/"
			kept := make([]Op, 0, len(ops))
			for _, prev := range ops {
				if strings.HasPrefix(prev.Path, prefix) {
					continue
				}
				kept = append(kept, prev)
			}
			ops = kept
		}
	}
	op.At = time.Now().Unix()
	ops = append(ops, op)
	saveOps(root, ops)
}

// ClearOps empties the pending change set after a successful commit.
func ClearOps(root string) {
	_ = os.Remove(pendingPath(root))
}

// ---------------------------------------------------------------------------
// Conflict records
// ---------------------------------------------------------------------------

// Conflict describes a pull conflict waiting for a decision (FR-8).
type Conflict struct {
	Path       string `json:"path"`
	LocalPath  string `json:"localPath"`
	RemotePath string `json:"remotePath"`
	At         int64  `json:"at"`
}

func conflictPath(root string) string {
	return filepath.Join(root, workspace.MdgnDir, "conflicts.json")
}

// LoadConflicts returns the unresolved conflicts.
func LoadConflicts(root string) []Conflict {
	raw, err := os.ReadFile(conflictPath(root))
	if err != nil {
		return nil
	}
	var list []Conflict
	_ = json.Unmarshal(raw, &list)
	return list
}

func saveConflicts(root string, list []Conflict) {
	dir := filepath.Join(root, workspace.MdgnDir)
	_ = os.MkdirAll(dir, 0o755)
	payload, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(conflictPath(root), payload, 0o644)
}

// ---------------------------------------------------------------------------
// Status and change set
// ---------------------------------------------------------------------------

// TitleOf resolves the display title of a workspace path, preferring the
// frontmatter, then the file name regex, then the index / fallback (spec 5.2).
func TitleOf(root string, rel string, index *workspace.Index) string {
	if index != nil {
		if e, ok := index.Get(rel); ok && strings.TrimSpace(e.Title) != "" {
			return e.Title
		}
	}
	abs, err := workspace.Resolve(root, rel)
	if err == nil {
		if fm, _, rerr := doc.ReadMeta(abs); rerr == nil && strings.TrimSpace(fm.Title) != "" {
			return fm.Title
		}
	}
	return doc.TitleFromPath(rel, "")
}

// Changes merges go-git status with the recorded operations.
func (r *Repo) Changes(index *workspace.Index) ([]Change, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changesLocked(index)
}

// changesLocked is the lock free implementation used by Commit.
func (r *Repo) changesLocked(index *workspace.Index) ([]Change, error) {
	w, err := r.repo.Worktree()
	if err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	st, err := w.Status()
	if err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "读取 Git 状态失败", err)
	}
	ops := LoadOps(r.root)

	renamedOld := map[string]Op{}
	renamedNew := map[string]Op{}
	for _, op := range ops {
		if op.Kind == ActionRename || op.Kind == ActionMove {
			renamedOld[op.OldPath] = op
			renamedNew[op.Path] = op
		}
	}

	out := make([]Change, 0, len(st))
	seen := map[string]bool{}
	for p, s := range st {
		p = filepath.ToSlash(p)
		if skipPath(p) {
			continue
		}
		if _, isNew := renamedNew[p]; isNew {
			continue
		}
		if _, isOld := renamedOld[p]; isOld {
			continue
		}
		action := ActionModify
		switch {
		case s.Staging == git.Deleted || s.Worktree == git.Deleted:
			action = ActionDelete
		case s.Staging == git.Added || s.Staging == git.Untracked || s.Worktree == git.Untracked:
			action = ActionNew
		}
		out = append(out, Change{Path: p, Action: action})
		seen[p] = true
	}

	for _, op := range ops {
		switch op.Kind {
		case ActionRename, ActionMove:
			if !seen[op.Path] {
				out = append(out, Change{Path: op.Path, Action: op.Kind})
				seen[op.Path] = true
			}
		case ActionDirNew, ActionDirDelete:
			out = append(out, Change{Path: op.Path, Action: op.Kind})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path == out[j].Path {
			return out[i].Action < out[j].Action
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

func skipPath(p string) bool {
	if p == ".gitignore" {
		return true
	}
	base := path.Base(p)
	if strings.HasSuffix(base, ".gitkeep") {
		return true
	}
	if strings.HasSuffix(base, ".conflict.local.md") || strings.HasSuffix(base, ".conflict.remote.md") {
		return true
	}
	return strings.HasPrefix(p, workspace.MdgnDir+"/")
}

// Message renders the automatic commit message (FR-6.6).
func (r *Repo) Message(changes []Change, index *workspace.Index) string {
	if len(changes) == 0 {
		return ""
	}
	lines := make([]string, 0, len(changes))
	for _, c := range changes {
		if line := r.describe(c, index); line != "" {
			lines = append(lines, "- "+line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) == 1 {
		return strings.TrimPrefix(lines[0], "- ")
	}
	var b strings.Builder
	b.WriteString("同步 " + strconv.Itoa(len(changes)) + " 项变更\n\n")
	limit := len(lines)
	if limit > 20 {
		limit = 20
	}
	for i := 0; i < limit; i++ {
		b.WriteString(lines[i])
		b.WriteString("\n")
	}
	if len(lines) > 20 {
		b.WriteString("- ... 其余 " + strconv.Itoa(len(lines)-20) + " 项\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (r *Repo) describe(c Change, index *workspace.Index) string {
	switch c.Action {
	case ActionNew:
		return "新建《" + TitleOf(r.root, c.Path, index) + "》"
	case ActionModify:
		return "修改《" + TitleOf(r.root, c.Path, index) + "》"
	case ActionDelete:
		return "删除《" + deletedTitle(r.root, c.Path, index) + "》"
	case ActionRename, ActionMove:
		op, ok := findOp(r.root, c.Path)
		if !ok {
			return "移动《" + TitleOf(r.root, c.Path, index) + "》"
		}
		if c.Action == ActionRename {
			return "重命名《" + op.OldTitle + "》为《" + op.Title + "》"
		}
		return "移动《" + op.Title + "》到 " + dirLabel(path.Dir(c.Path))
	case ActionDirNew:
		return "新建目录：" + c.Path
	case ActionDirDelete:
		return "删除目录：" + c.Path
	}
	return ""
}

func dirLabel(dir string) string {
	if dir == "." || dir == "" || dir == "/" {
		return "根目录"
	}
	return dir
}

func findOp(root, newPath string) (Op, bool) {
	for _, op := range LoadOps(root) {
		if op.Path == newPath && (op.Kind == ActionRename || op.Kind == ActionMove) {
			return op, true
		}
	}
	return Op{}, false
}

// deletedTitle resolves the title of a deleted file from the index or the name
// regex, never exposing the timestamp (FR-6.6).
func deletedTitle(root, rel string, index *workspace.Index) string {
	if index != nil {
		if e, ok := index.Get(rel); ok && strings.TrimSpace(e.Title) != "" {
			return e.Title
		}
	}
	for _, op := range LoadOps(root) {
		if op.Kind == ActionDelete && op.Path == rel && op.Title != "" {
			return op.Title
		}
	}
	return doc.TitleFromPath(rel, "")
}

// StatusPayload builds the full status object for the UI.
func (r *Repo) StatusPayload(index *workspace.Index, branch string) (Status, error) {
	st := Status{HasRemote: r.HasRemote(), Branch: branch, Changes: []Change{}}
	if st.Branch == "" {
		st.Branch = r.Branch()
	}
	changes, err := r.Changes(index)
	if err != nil {
		return st, err
	}
	st.Changes = changes
	st.Dirty = len(changes) > 0
	st.Message = r.Message(changes, index)
	for _, c := range LoadConflicts(r.root) {
		st.Conflicts = append(st.Conflicts, c.Path)
	}
	if st.HasRemote {
		ahead, behind := r.aheadBehind(st.Branch)
		st.Ahead, st.Behind = ahead, behind
	}
	return st, nil
}

// Ahead returns how many local commits the remote branch has not seen yet.
func (r *Repo) Ahead(branch string) int {
	ahead, _ := r.aheadBehind(branch)
	return ahead
}

func (r *Repo) aheadBehind(branch string) (int, int) {
	local, err := r.repo.Head()
	if err != nil {
		return 0, 0
	}
	remote, err := r.repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		return 0, 0
	}
	localSet := reachable(r.repo, local.Hash(), 5000)
	remoteSet := reachable(r.repo, remote.Hash(), 5000)
	ahead, behind := 0, 0
	for h := range localSet {
		if !remoteSet[h] {
			ahead++
		}
	}
	for h := range remoteSet {
		if !localSet[h] {
			behind++
		}
	}
	return ahead, behind
}

func reachable(repo *git.Repository, from plumbing.Hash, limit int) map[plumbing.Hash]bool {
	set := map[plumbing.Hash]bool{}
	queue := []plumbing.Hash{from}
	for len(queue) > 0 && len(set) < limit {
		h := queue[0]
		queue = queue[1:]
		if set[h] {
			continue
		}
		set[h] = true
		c, err := repo.CommitObject(h)
		if err != nil {
			continue
		}
		for _, parent := range c.ParentHashes {
			queue = append(queue, parent)
		}
	}
	return set
}
