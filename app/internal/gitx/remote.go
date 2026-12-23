package gitx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/workspace"
)

// ErrNoChanges marks a push / commit attempt without any pending change.
var ErrNoChanges = errs.New(errs.CodeUnknown, "没有需要提交的变更")

type mergeState struct {
	Branch     string `json:"branch"`
	LocalHash  string `json:"localHash"`
	RemoteHash string `json:"remoteHash"`
}

func mergePath(root string) string {
	return filepath.Join(root, workspace.MdgnDir, "merge.json")
}

func loadMergeState(root string) (mergeState, bool) {
	raw, err := os.ReadFile(mergePath(root))
	if err != nil {
		return mergeState{}, false
	}
	var st mergeState
	if json.Unmarshal(raw, &st) != nil || st.RemoteHash == "" {
		return mergeState{}, false
	}
	return st, true
}

func saveMergeState(root string, st mergeState) {
	_ = os.MkdirAll(filepath.Join(root, workspace.MdgnDir), 0o755)
	raw, _ := json.MarshalIndent(st, "", "  ")
	_ = os.WriteFile(mergePath(root), raw, 0o644)
}

func clearMergeState(root string) { _ = os.Remove(mergePath(root)) }

// Fetch updates origin/* refs without touching the working tree (FR-6.3).
func (r *Repo) Fetch(token, provider, login string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.HasRemote() {
		return errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步")
	}
	auth := r.authFor(provider, login, token)
	err := r.repo.Fetch(&git.FetchOptions{
		RemoteName: "origin",
		Auth:       auth,
		Force:      true,
		Tags:       git.AllTags,
		RefSpecs:   []config.RefSpec{"+refs/heads/*:refs/remotes/origin/*"},
	})
	if err != nil && err != git.NoErrAlreadyUpToDate && err != transport.ErrEmptyRemoteRepository {
		return mapGitError(err, "拉取失败")
	}
	return nil
}

// Behind returns how many commits the remote branch is ahead of the local one.
func (r *Repo) Behind(branch string) int {
	_, behind := r.aheadBehind(branch)
	return behind
}

// Pull fast-forwards or merges the remote branch. It returns the list of updated
// paths and the paths that ended up in conflict (FR-8.1). autoResolve controls
// conflict handling: "" keeps the legacy manual flow, "local" keeps the local
// version of every disputed file, "remote" takes the remote version.
func (r *Repo) Pull(branch string, token, provider, login, autoResolve string) ([]string, []string, error) {
	if err := r.Fetch(token, provider, login); err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if branch == "" {
		branch = r.Branch()
	}
	if branch == "" {
		return nil, nil, errs.New(errs.CodeUnknown, "当前分支无效")
	}
	remoteRef, err := r.repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		// Empty remote repository: nothing to pull.
		return nil, nil, nil
	}
	head, err := r.repo.Head()
	if err != nil {
		// Fresh workspace: the repository exists but has no commit yet (the
		// reader opened an empty folder, or only wrote notes that were never
		// committed). There is no local history to merge with, so the remote
		// branch becomes the local branch directly.
		return r.adoptRemote(branch, remoteRef, false)
	}
	if head.Hash() == remoteRef.Hash() {
		// The pointers agree, but the folder can still be empty: a remote
		// binding that only moved the branch left git "up to date" while the
		// notes never reached the disk. Fill such a folder once.
		updated, merr := r.materialiseIfEmpty(branch, remoteRef.Hash())
		if merr != nil {
			return nil, nil, merr
		}
		// Both pointers already agree, so the index should describe the same
		// tree. An older build moved the branch without rewriting it, which
		// left every pulled file looking like an uncommitted change (a red dot
		// on the whole library); rebuilding it here repairs those workspaces.
		if err := r.resetIndex(remoteRef.Hash()); err != nil {
			return nil, nil, err
		}
		return updated, nil, nil
	}

	ahead, behind := r.aheadBehind(branch)
	if behind == 0 {
		// Nothing to fetch, but the index can still be out of step with HEAD
		// (see above). Reset it so a pull always settles the status.
		if err := r.resetIndex(head.Hash()); err != nil {
			return nil, nil, err
		}
		return nil, nil, nil
	}

	updated, conflicts, err := r.mergeTrees(head.Hash(), remoteRef.Hash(), autoResolve)
	if err != nil {
		return nil, nil, err
	}

	if ahead == 0 && len(conflicts) == 0 {
		// Fast-forward: move the branch pointer, keep the working tree edits.
		if err := r.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(branch), remoteRef.Hash())); err != nil {
			return nil, nil, errs.Wrap(errs.CodeUnknown, "快进失败", err)
		}
		// Moving the branch above wrote the new files but left the index on the
		// previous head, so every one of them was reported as a new local
		// change: the tree showed a red dot on notes that were already in the
		// remote, and the next push tried to commit them. Rewriting the index
		// from the new head (mixed reset: the working tree, and therefore any
		// local edit, stays untouched) is what makes a fast-forward clean.
		if err := r.resetIndex(remoteRef.Hash()); err != nil {
			return nil, nil, err
		}
		return updated, conflicts, nil
	}

	if len(conflicts) > 0 {
		saveMergeState(r.root, mergeState{Branch: branch, LocalHash: head.Hash().String(), RemoteHash: remoteRef.Hash().String()})
		return updated, conflicts, errs.New(errs.CodeConflict, "远端与本地存在冲突，请逐个处理")
	}

	if err := r.finishMerge(branch, head.Hash(), remoteRef.Hash()); err != nil {
		return updated, conflicts, err
	}
	return updated, conflicts, nil
}

// adoptRemote turns the remote branch into the local branch when the local
// repository has no commit at all — the reader opened an empty folder (or wrote
// notes that were never committed) and then bound a remote.
//
// Tracked files are written into the working tree, the branch pointer and the
// index are moved to the remote head. Local files that the remote does not have
// are left where they are: they stay untracked and go out with the next push,
// instead of being deleted by a hard reset. force=true overwrites local copies
// (the "use the cloud version" path); force=false keeps both sides as
// .conflict.* copies so a note written before binding is never lost.
func (r *Repo) adoptRemote(branch string, remoteRef *plumbing.Reference, force bool) ([]string, []string, error) {
	target := remoteRef.Hash()
	updated := []string{}
	conflicts := []string{}

	for p, blob := range r.filesOf(target) {
		if skipPath(p) {
			continue
		}
		abs, err := workspace.Resolve(r.root, p)
		if err != nil {
			continue
		}
		content, err := r.blobString(blob)
		if err != nil {
			continue
		}
		existing, readErr := os.ReadFile(abs)
		if readErr == nil && string(existing) == content {
			continue
		}
		if readErr == nil && !force {
			if err := writeConflictCopies(abs, string(existing), content); err != nil {
				return updated, conflicts, errs.Wrap(errs.CodeUnknown, "写入冲突副本失败", err)
			}
			appendConflict(r.root, Conflict{
				Path:       p,
				LocalPath:  p + ".conflict.local.md",
				RemotePath: p + ".conflict.remote.md",
				At:         time.Now().Unix(),
			})
			conflicts = append(conflicts, p)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			continue
		}
		if err := writeNoteFile(abs, []byte(content)); err != nil {
			return updated, conflicts, errs.Wrap(errs.CodeUnknown, "写入远端文件失败", err)
		}
		updated = append(updated, p)
	}

	if err := r.repo.Storer.SetReference(
		plumbing.NewHashReference(plumbing.NewBranchReferenceName(branch), target)); err != nil {
		return updated, conflicts, errs.Wrap(errs.CodeUnknown, "更新分支失败", err)
	}
	// HEAD has to resolve before the index can be rewritten: a repository that
	// still points at the default "master" branch would answer every reset with
	// "reference not found".
	if err := r.pointHeadAt(branch); err != nil {
		return updated, conflicts, errs.Wrap(errs.CodeUnknown, "切换分支失败", err)
	}
	w, err := r.repo.Worktree()
	if err != nil {
		return updated, conflicts, errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	// MixedReset rewrites the index from the remote tree and leaves the working
	// tree alone: the files copied above stay put, and local-only notes remain
	// untracked instead of being wiped by a hard reset.
	if err := w.Reset(&git.ResetOptions{Commit: target, Mode: git.MixedReset}); err != nil {
		return updated, conflicts, errs.Wrap(errs.CodeUnknown, "同步本地索引失败", err)
	}
	return updated, conflicts, nil
}

// RemoteDifferingFiles lists the tracked files of target that already exist on
// disk with different content. Those are the only files where adopting the
// remote would throw away something the user wrote, so the binding flow asks
// before it overwrites anything.
func (r *Repo) RemoteDifferingFiles(target plumbing.Hash) []string {
	out := []string{}
	for p, blob := range r.filesOf(target) {
		if skipPath(p) {
			continue
		}
		abs, err := workspace.Resolve(r.root, p)
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		content, err := r.blobString(blob)
		if err != nil {
			continue
		}
		if string(raw) != content {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// OverwriteWithRemote takes the cloud version: every tracked file of the remote
// branch is rewritten, files the remote does not have stay untouched — even when
// they were committed locally. The user asked to keep the cloud copy, not to
// empty the folder.
func (r *Repo) OverwriteWithRemote(branch, token, provider, login string) ([]string, error) {
	if err := r.Fetch(token, provider, login); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if branch == "" {
		branch = r.Branch()
	}
	remoteRef, err := r.repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		return nil, errs.New(errs.CodeUnknown, "远端分支不存在，无法拉取")
	}
	updated, _, aerr := r.adoptRemote(branch, remoteRef, true)
	if aerr != nil {
		return nil, aerr
	}
	saveConflicts(r.root, nil)
	clearMergeState(r.root)
	return updated, nil
}

// CommitAll commits every pending change in one go. Before the first merge it
// makes the notes written ahead of the binding part of the local history
// instead of letting them clash with the remote copies.
func (r *Repo) CommitAll(message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	status, err := w.Status()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	if status.IsClean() {
		return ErrNoChanges
	}
	if err := w.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		return errs.Wrap(errs.CodeUnknown, "暂存文件失败", err)
	}
	sig := r.signature()
	if _, err := w.Commit(message, &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		if err == git.ErrEmptyCommit {
			return ErrNoChanges
		}
		return errs.Wrap(errs.CodeUnknown, "创建提交失败", err)
	}
	ClearOps(r.root)
	return nil
}

// materialiseIfEmpty writes the tracked files of target back to disk when the
// folder holds none of them. Nothing is written when at least one tracked file
// exists: a note the user deleted by hand must not come back with every pull.
func (r *Repo) materialiseIfEmpty(branch string, target plumbing.Hash) ([]string, error) {
	files := r.filesOf(target)
	if len(files) == 0 {
		return nil, nil
	}
	for p := range files {
		if skipPath(p) {
			continue
		}
		abs, err := workspace.Resolve(r.root, p)
		if err != nil {
			continue
		}
		if _, err := os.Stat(abs); err == nil {
			return nil, nil
		}
	}
	updated := []string{}
	for p, blob := range files {
		if skipPath(p) {
			continue
		}
		abs, err := workspace.Resolve(r.root, p)
		if err != nil {
			continue
		}
		content, err := r.blobString(blob)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			continue
		}
		if err := writeNoteFile(abs, []byte(content)); err != nil {
			return updated, errs.Wrap(errs.CodeUnknown, "写入远端文件失败", err)
		}
		updated = append(updated, p)
	}
	if err := r.pointHeadAt(branch); err != nil {
		return updated, errs.Wrap(errs.CodeUnknown, "切换分支失败", err)
	}
	w, err := r.repo.Worktree()
	if err != nil {
		return updated, errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	// Sync the index so the files just written count as tracked and clean.
	if err := w.Reset(&git.ResetOptions{Commit: target, Mode: git.MixedReset}); err != nil {
		return updated, errs.Wrap(errs.CodeUnknown, "同步本地索引失败", err)
	}
	return updated, nil
}

// mergeTrees applies remote-only changes to the working tree. autoResolve
// decides what happens to files changed on both sides: "" materialises manual
// conflict copies, "local" keeps the local content, "remote" takes the remote
// content as-is.
func (r *Repo) mergeTrees(localHash, remoteHash plumbing.Hash, autoResolve string) ([]string, []string, error) {
	base := r.mergeBase(localHash, remoteHash)
	baseFiles := r.filesOf(base)
	localFiles := r.filesOf(localHash)
	remoteFiles := r.filesOf(remoteHash)

	updated := []string{}
	conflicts := []string{}

	for p, remoteBlob := range remoteFiles {
		if skipPath(p) {
			continue
		}
		baseBlob, hasBase := baseFiles[p]
		localBlob, hasLocal := localFiles[p]
		if hasLocal && localBlob == remoteBlob {
			continue
		}
		changedRemotely := !hasBase || baseBlob != remoteBlob
		if !changedRemotely {
			continue
		}
		sameLocally := (hasBase && hasLocal && localBlob == baseBlob) || (!hasBase && !hasLocal)
		abs, err := workspace.Resolve(r.root, p)
		if err != nil {
			continue
		}
		if sameLocally {
			content, err := r.blobString(remoteBlob)
			if err != nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				continue
			}
			if err := writeNoteFile(abs, []byte(content)); err != nil {
				return updated, conflicts, errs.Wrap(errs.CodeUnknown, "写入远端文件失败", err)
			}
			updated = append(updated, p)
			continue
		}
		// Both sides changed the file: honour the auto strategy or fall back
		// to manual conflict copies.
		if autoResolve == "local" {
			// Keep the working-tree content (the user's committed version);
			// the remote version stays reachable in git history.
			continue
		}
		if autoResolve == "remote" {
			content, err := r.blobString(remoteBlob)
			if err == nil {
				if err := writeNoteFile(abs, []byte(content)); err == nil {
					updated = append(updated, p)
					continue
				}
			}
		}
		localContent, _ := r.blobString(localBlob)
		if hasLocal {
			if raw, err := os.ReadFile(abs); err == nil {
				localContent = string(raw)
			}
		}
		remoteContent, _ := r.blobString(remoteBlob)
		if err := writeConflictCopies(abs, localContent, remoteContent); err != nil {
			return updated, conflicts, err
		}
		appendConflict(r.root, Conflict{
			Path:       p,
			LocalPath:  p + ".conflict.local.md",
			RemotePath: p + ".conflict.remote.md",
			At:         time.Now().Unix(),
		})
		conflicts = append(conflicts, p)
	}

	// Files deleted on the remote side.
	for p := range baseFiles {
		if _, stillThere := remoteFiles[p]; stillThere {
			continue
		}
		if _, hasLocal := localFiles[p]; !hasLocal {
			continue
		}
		localBlob := localFiles[p]
		if localBlob != baseFiles[p] {
			// Modified locally, deleted remotely: same strategy rules apply.
			if autoResolve == "local" {
				continue
			}
			if autoResolve == "remote" {
				if abs, err := workspace.Resolve(r.root, p); err == nil {
					if os.Remove(abs) == nil {
						updated = append(updated, p)
						continue
					}
				}
			}
			abs, err := workspace.Resolve(r.root, p)
			if err != nil {
				continue
			}
			appendConflict(r.root, Conflict{
				Path:       p,
				LocalPath:  p + ".conflict.local.md",
				RemotePath: p + ".conflict.remote.md",
				At:         time.Now().Unix(),
			})
			localContent, _ := r.blobString(localBlob)
			_ = writeConflictCopies(abs, localContent, "")
			conflicts = append(conflicts, p)
			continue
		}
		abs, err := workspace.Resolve(r.root, p)
		if err == nil {
			_ = os.Remove(abs)
			updated = append(updated, p)
		}
	}
	return updated, conflicts, nil
}

// ResetToRemote moves the branch to the remote head and rewrites the working
// tree accordingly ("use the cloud version"): tracked modifications are
// discarded, untracked local-only files are kept for safety. It returns the
// paths that differ between the previous head and the remote head.
func (r *Repo) ResetToRemote(branch, token, provider, login string) ([]string, error) {
	if err := r.Fetch(token, provider, login); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if branch == "" {
		branch = r.Branch()
	}
	remoteRef, err := r.repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		return nil, errs.New(errs.CodeUnknown, "远端分支不存在，无法覆盖本地")
	}
	head, err := r.repo.Head()
	if err != nil {
		// No local commit: there is nothing to overwrite, so adopting the
		// remote head is exactly what "use the cloud version" means.
		changed, _, aerr := r.adoptRemote(branch, remoteRef, true)
		if aerr != nil {
			return nil, aerr
		}
		saveConflicts(r.root, nil)
		clearMergeState(r.root)
		return changed, nil
	}
	target := remoteRef.Hash()
	changed := []string{}
	if head.Hash() != target {
		localFiles := r.filesOf(head.Hash())
		remoteFiles := r.filesOf(target)
		for p, remoteBlob := range remoteFiles {
			localBlob, ok := localFiles[p]
			if (!ok || localBlob != remoteBlob) && !skipPath(p) {
				changed = append(changed, p)
			}
		}
		for p := range localFiles {
			if _, ok := remoteFiles[p]; !ok && !skipPath(p) {
				changed = append(changed, p)
			}
		}
	}
	w, err := r.repo.Worktree()
	if err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	if err := r.pointHeadAt(branch); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "切换分支失败", err)
	}
	if err := w.Reset(&git.ResetOptions{Mode: git.HardReset, Commit: target}); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "覆盖本地失败", err)
	}
	// Make sure the branch pointer sits on the remote head regardless of how
	// Reset handled it.
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(branch), target)); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "更新分支失败", err)
	}
	// Any half-finished merge is obsolete now.
	saveConflicts(r.root, nil)
	clearMergeState(r.root)
	return changed, nil
}

func appendConflict(root string, c Conflict) {
	list := LoadConflicts(root)
	for _, existing := range list {
		if existing.Path == c.Path {
			return
		}
	}
	list = append(list, c)
	saveConflicts(root, list)
}

func writeConflictCopies(abs, local, remote string) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return errs.Wrap(errs.CodeUnknown, "写入冲突副本失败", err)
	}
	if err := writeNoteFile(abs+".conflict.local.md", []byte(local)); err != nil {
		return errs.Wrap(errs.CodeUnknown, "写入冲突副本失败", err)
	}
	if err := writeNoteFile(abs+".conflict.remote.md", []byte(remote)); err != nil {
		return errs.Wrap(errs.CodeUnknown, "写入冲突副本失败", err)
	}
	return nil
}

func (r *Repo) filesOf(h plumbing.Hash) map[string]plumbing.Hash {
	out := map[string]plumbing.Hash{}
	if h == plumbing.ZeroHash {
		return out
	}
	c, err := r.repo.CommitObject(h)
	if err != nil {
		return out
	}
	t, err := c.Tree()
	if err != nil {
		return out
	}
	_ = t.Files().ForEach(func(f *object.File) error {
		out[f.Name] = f.Hash
		return nil
	})
	return out
}

func (r *Repo) blobString(h plumbing.Hash) (string, error) {
	if h == plumbing.ZeroHash {
		return "", nil
	}
	blob, err := r.repo.BlobObject(h)
	if err != nil {
		return "", err
	}
	reader, err := blob.Reader()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// mergeBase finds the newest common ancestor of two commits.
func (r *Repo) mergeBase(a, b plumbing.Hash) plumbing.Hash {
	localSet := reachable(r.repo, a, 5000)
	queue := []plumbing.Hash{b}
	visited := map[plumbing.Hash]bool{}
	for len(queue) > 0 && len(visited) < 5000 {
		h := queue[0]
		queue = queue[1:]
		if visited[h] {
			continue
		}
		visited[h] = true
		if localSet[h] {
			return h
		}
		c, err := r.repo.CommitObject(h)
		if err != nil {
			continue
		}
		queue = append(queue, c.ParentHashes...)
	}
	return plumbing.ZeroHash
}

// finishMerge commits the resolved working tree as a merge of local and remote.
func (r *Repo) finishMerge(branch string, localHash, remoteHash plumbing.Hash) error {
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	if err := w.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		return errs.Wrap(errs.CodeUnknown, "暂存合并结果失败", err)
	}
	sig := r.signature()
	commitHash, err := w.Commit("合并远端变更", &git.CommitOptions{Author: sig, Committer: sig})
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "创建合并提交失败", err)
	}
	committed, err := r.repo.CommitObject(commitHash)
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取合并提交失败", err)
	}
	mergeCommit := &object.Commit{
		Author:       *sig,
		Committer:    *sig,
		Message:      "合并远端变更",
		TreeHash:     committed.TreeHash,
		ParentHashes: []plumbing.Hash{localHash, remoteHash},
	}
	obj := r.repo.Storer.NewEncodedObject()
	if err := mergeCommit.Encode(obj); err != nil {
		return errs.Wrap(errs.CodeUnknown, "创建合并提交失败", err)
	}
	newHash, err := r.repo.Storer.SetEncodedObject(obj)
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "创建合并提交失败", err)
	}
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(branch), newHash)); err != nil {
		return errs.Wrap(errs.CodeUnknown, "更新分支失败", err)
	}
	return nil
}

// ResolveConflict applies the chosen side and finalises the merge once every
// conflict has been handled (FR-8.3).
func (r *Repo) ResolveConflict(rel, strategy, branch string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := LoadConflicts(r.root)
	idx := -1
	for i, c := range list {
		if c.Path == rel {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errs.New(errs.CodeNotFound, "该文件没有待处理冲突")
	}
	conflict := list[idx]
	target, err := workspace.Resolve(r.root, rel)
	if err != nil {
		return err
	}
	sourceRel := conflict.LocalPath
	if strategy == "remote" {
		sourceRel = conflict.RemotePath
	}
	sourceAbs, err := workspace.Resolve(r.root, sourceRel)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(sourceAbs)
	if err != nil {
		return errs.Wrap(errs.CodeNotFound, "冲突副本已丢失", err)
	}
	if len(raw) == 0 {
		_ = os.Remove(target)
	} else {
		if err := writeNoteFile(target, raw); err != nil {
			return errs.Wrap(errs.CodeUnknown, "写入冲突结果失败", err)
		}
	}
	// Drop both copies: the recorded paths first, then the legacy
	// "<name>.conflict.*.md" form in case the note was renamed meanwhile.
	for _, copyRel := range []string{conflict.LocalPath, conflict.RemotePath} {
		if copyRel == "" {
			continue
		}
		if abs, rerr := workspace.Resolve(r.root, copyRel); rerr == nil {
			_ = os.Remove(abs)
		}
	}
	base := strings.TrimSuffix(target, ".md")
	for _, suffix := range []string{".conflict.local.md", ".conflict.remote.md"} {
		_ = os.Remove(target + suffix)
		_ = os.Remove(base + suffix)
	}

	list = append(list[:idx], list[idx+1:]...)
	saveConflicts(r.root, list)

	if len(list) == 0 {
		if st, ok := loadMergeState(r.root); ok {
			localHash := plumbing.NewHash(st.LocalHash)
			remoteHash := plumbing.NewHash(st.RemoteHash)
			if err := r.finishMerge(branchOrDefault(st.Branch, branch), localHash, remoteHash); err != nil {
				return err
			}
			clearMergeState(r.root)
		}
	}
	return nil
}

func branchOrDefault(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Commit records every pending change in a single commit and returns its hash.
func (r *Repo) Commit(index *workspace.Index) (plumbing.Hash, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	changes, err := r.changesLocked(index)
	if err != nil {
		return plumbing.ZeroHash, "", err
	}
	if len(changes) == 0 {
		return plumbing.ZeroHash, "", ErrNoChanges
	}
	msg := r.Message(changes, index)
	w, err := r.repo.Worktree()
	if err != nil {
		return plumbing.ZeroHash, "", errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	if err := w.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		return plumbing.ZeroHash, "", errs.Wrap(errs.CodeUnknown, "暂存文件失败", err)
	}
	sig := r.signature()
	h, err := w.Commit(msg, &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: false})
	if err != nil {
		return plumbing.ZeroHash, "", errs.Wrap(errs.CodeUnknown, "创建提交失败", err)
	}
	ClearOps(r.root)
	return h, msg, nil
}

// HeadHash returns the current HEAD commit hash (zero when empty).
func (r *Repo) HeadHash() plumbing.Hash {
	head, err := r.repo.Head()
	if err != nil {
		return plumbing.ZeroHash
	}
	return head.Hash()
}

// Rollback moves HEAD back to hash keeping the working tree (soft rollback).
func (r *Repo) Rollback(hash plumbing.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	return w.Reset(&git.ResetOptions{Commit: hash, Mode: git.MixedReset})
}

// Push uploads the current branch to origin.
func (r *Repo) Push(branch, token, provider, login string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.HasRemote() {
		return errs.New(errs.CodeNoRemote, "绑定远端仓库后可同步")
	}
	if branch == "" {
		branch = r.Branch()
	}
	if r.HeadHash() == plumbing.ZeroHash {
		return errs.New(errs.CodeUnknown, "仓库还没有提交")
	}
	auth := r.authFor(provider, login, token)
	err := r.repo.Push(&git.PushOptions{
		RemoteName: "origin",
		Auth:       auth,
		RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("refs/heads/%s:refs/heads/%s", branch, branch))},
	})
	if err != nil && err != git.NoErrAlreadyUpToDate {
		return mapGitError(err, "推送失败")
	}
	// Record the push in the remote tracking ref. Without it the status keeps
	// counting our own commits as "ahead" until the next fetch, which reads as
	// "the push did not work" even though the remote already has them.
	if head := r.HeadHash(); !head.IsZero() {
		_ = r.repo.Storer.SetReference(
			plumbing.NewHashReference(plumbing.NewRemoteReferenceName("origin", branch), head))
	}
	return nil
}

// RemoveRemote deletes the origin remote, keeping local history.
func (r *Repo) RemoveRemote() {
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.repo.DeleteRemote("origin")
}

// RemoteBranch returns the hash of origin/<branch> when it exists.
func (r *Repo) RemoteBranch(branch string) (plumbing.Hash, bool) {
	ref, err := r.repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		return plumbing.ZeroHash, false
	}
	return ref.Hash(), true
}

// SetBranchRef points a local branch at the given commit without touching the
// working tree (used for the first pull of a local folder).
func (r *Repo) SetBranchRef(branch string, h plumbing.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(branch), h)); err != nil {
		return errs.Wrap(errs.CodeUnknown, "更新分支失败", err)
	}
	if err := r.pointHeadAt(branch); err != nil {
		return errs.Wrap(errs.CodeUnknown, "更新分支失败", err)
	}
	return nil
}

// EnsureBranch checks out branch, creating it from HEAD when missing.
func (r *Repo) EnsureBranch(branch string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, err := r.repo.Worktree()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "读取工作区失败", err)
	}
	err = w.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName(branch)})
	if err == nil {
		return nil
	}
	if err := w.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName(branch), Create: true}); err != nil {
		if _, has := r.RemoteBranchUnlocked(branch); has {
			_ = w.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName(branch), Create: true})
		}
		return errs.Wrap(errs.CodeUnknown, "切换分支失败（可能有未提交的改动）", err)
	}
	return nil
}

// RemoteBranchUnlocked is the lock free variant used internally.
func (r *Repo) RemoteBranchUnlocked(branch string) (plumbing.Hash, bool) {
	return r.RemoteBranch(branch)
}

// Clone clones a remote repository into dest (FR-1.4 / FR-3.4).
func Clone(url, dest, branch, token, provider, login string) error {
	auth := &Repo{}
	if branch == "" {
		branch = "main"
	}
	if repoDir(dest) != "" {
		// Metadata lives outside the notes folder, so the clone cannot be done
		// by PlainClone (it writes .git into dest). Initialise the repository,
		// attach the remote and pull: exactly what binding a remote does, which
		// also writes every note into the folder.
		repo, err := initRepository(dest, branch)
		if err != nil {
			return mapGitError(err, "克隆仓库失败")
		}
		r := &Repo{root: dest, repo: repo}
		if err := r.SetRemote(url); err != nil {
			return err
		}
		r.SetLogin(login)
		if _, _, err := r.Pull(branch, token, provider, login, "local"); err != nil {
			return mapGitError(err, "克隆仓库失败")
		}
		return workspace.EnsureGitignore(dest)
	}
	opt := &git.CloneOptions{
		URL:          url,
		SingleBranch: true,
		Auth:         auth.authFor(provider, login, token),
		Tags:         git.NoTags,
		// Full history on every platform. Mobile used to clone with depth 1 to
		// save transfer, but a shallow clone has no merge base, so the first
		// merge after a phone-side edit degraded into "unrelated histories"
		// (spurious merge commits and conflict copies). Note repositories are
		// small enough that shipping the history costs very little.
		ReferenceName: plumbing.NewBranchReferenceName(branch),
	}
	_, err := git.PlainClone(dest, false, opt)
	if err != nil {
		return mapGitError(err, "克隆仓库失败")
	}
	return workspace.EnsureGitignore(dest)
}

// mapGitError converts go-git errors into business errors with Chinese copy.
func mapGitError(err error, prefix string) error {
	if err == nil {
		return nil
	}
	if err == git.NoErrAlreadyUpToDate {
		return nil
	}
	msg := strings.ToLower(err.Error())
	switch {
	case isLocalPermission(err, msg):
		// A permission error raised by the filesystem is not a repository
		// permission problem, and saying "无权访问该仓库" here sends the reader
		// to GitHub's settings instead of the phone's. The dedicated code lets
		// the UI offer the one repair that works: empty the folder, pull again.
		return errs.Wrap(errs.CodeFolderBlocked,
			"笔记目录里有无法写入的文件（多由旧版本或其他应用创建），可以清空该目录后重新从云端拉取", err)
	case strings.Contains(msg, "authentication") || strings.Contains(msg, "401") || strings.Contains(msg, "authorization"):
		return errs.Wrap(errs.CodeTokenInvalid, "认证失败，请重新登录后再试", err)
	case strings.Contains(msg, "403") || strings.Contains(msg, "permission"):
		return errs.Wrap(errs.CodeNoPermission, "权限不足，无法访问该仓库", err)
	case strings.Contains(msg, "404") || strings.Contains(msg, "not found") || strings.Contains(msg, "repository not found"):
		return errs.Wrap(errs.CodeRepoNotFound, "仓库不存在或无访问权限", err)
	case strings.Contains(msg, "dial") || strings.Contains(msg, "timeout") || strings.Contains(msg, "connection") || strings.Contains(msg, "no such host"):
		return errs.Wrap(errs.CodeNetwork, "无法连接服务器，请检查网络后重试", err)
	case strings.Contains(msg, "non-fast-forward") || strings.Contains(msg, "rejected"):
		return errs.Wrap(errs.CodeConflict, "远端有新的提交，请先拉取", err)
	}
	return errs.Wrap(errs.CodeUnknown, prefix, err)
}

// isLocalPermission reports whether err came from the notes folder rather than
// from the server. The two are told apart by the wording of the OS error, which
// go-git passes through unchanged ("permission denied", "operation not
// permitted"), while an HTTP answer carries a status code.
func isLocalPermission(err error, msg string) bool {
	if errors.Is(err, fs.ErrPermission) || os.IsPermission(err) {
		return true
	}
	if strings.Contains(msg, "401") || strings.Contains(msg, "403") {
		return false
	}
	return strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "access is denied")
}

// AbortConflicts removes every conflict copy and record, used when a push is
// rolled back because the pull produced conflicts.
func AbortConflicts(root string) {
	for _, c := range LoadConflicts(root) {
		_ = os.Remove(filepath.Join(root, filepath.FromSlash(c.LocalPath)))
		_ = os.Remove(filepath.Join(root, filepath.FromSlash(c.RemotePath)))
	}
	_ = os.Remove(conflictPath(root))
	clearMergeState(root)
}
