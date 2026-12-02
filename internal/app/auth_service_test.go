package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/gitx"
	"md-git-notes/internal/store"
	"md-git-notes/internal/workspace"
)

// isolateConfig points the config directory at a throwaway folder so the test
// never reads or writes the real user profile.
func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)         // windows: os.UserConfigDir
	t.Setenv("XDG_CONFIG_HOME", dir) // linux
	t.Setenv("HOME", dir)            // macOS / fallback
}

// A workspace bound through the account must fall back to local mode when that
// account signs out: leaving the binding behind made every later sync fail with
// "认证失败" while the button stayed on screen.
func TestLogoutDetachesBoundWorkspaces(t *testing.T) {
	isolateConfig(t)
	st, err := store.Open()
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	bound := t.TempDir()
	repo, err := gitx.Open(bound, "main", true)
	if err != nil {
		t.Fatalf("init bound repo: %v", err)
	}
	if err := repo.SetRemote("https://github.com/me/notes.git"); err != nil {
		t.Fatalf("set remote: %v", err)
	}

	otherBound := t.TempDir()
	other, err := gitx.Open(otherBound, "main", true)
	if err != nil {
		t.Fatalf("init other repo: %v", err)
	}
	if err := other.SetRemote("https://gitee.com/me/notes.git"); err != nil {
		t.Fatalf("set other remote: %v", err)
	}

	if err := st.Update(func(cfg *store.Config) {
		cfg.Accounts = []store.Account{{Provider: "github", Login: "me"}}
		cfg.Workspaces = []workspace.Workspace{
			{
				ID: "ws-github", Name: "notes", Mode: "remote", LocalPath: bound,
				Git: &workspace.GitBinding{Provider: "github", Host: "github.com", Owner: "me", Repo: "notes", Branch: "main"},
			},
			{
				ID: "ws-gitee", Name: "notes-gitee", Mode: "remote", LocalPath: otherBound,
				Git: &workspace.GitBinding{Provider: "gitee", Host: "gitee.com", Owner: "me", Repo: "notes", Branch: "main"},
			},
		}
		cfg.LastBranch = map[string]string{"ws-github": "main", "ws-gitee": "main"}
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	core := NewCore(st, func(string, any) {})
	res := NewAuthService(core).Logout("github", "me")
	if res.Code != errs.CodeOK {
		t.Fatalf("logout failed: %+v", res)
	}

	cfg := st.Snapshot()
	if len(cfg.Accounts) != 0 {
		t.Fatalf("accounts left behind: %+v", cfg.Accounts)
	}
	githubWS := cfg.Workspaces[0]
	if githubWS.Git != nil {
		t.Fatalf("github workspace still bound: %+v", githubWS.Git)
	}
	if githubWS.Mode != "local" {
		t.Fatalf("github workspace mode = %q, want local", githubWS.Mode)
	}
	if _, ok := cfg.LastBranch["ws-github"]; ok {
		t.Fatal("branch memory should be dropped with the binding")
	}

	// The other account's binding is untouched.
	giteeWS := cfg.Workspaces[1]
	if giteeWS.Git == nil || giteeWS.Mode != "remote" {
		t.Fatalf("gitee workspace must keep its binding, got %+v", giteeWS)
	}
	if cfg.LastBranch["ws-gitee"] != "main" {
		t.Fatal("gitee branch memory should survive a github logout")
	}

	// origin is gone from the repository config, so status stops reporting a
	// remote and the sync buttons disappear.
	raw, err := os.ReadFile(filepath.Join(bound, ".git", "config"))
	if err != nil {
		t.Fatalf("read git config: %v", err)
	}
	if strings.Contains(string(raw), "notes.git") {
		t.Fatalf("origin still in .git/config:\n%s", raw)
	}
	// Local notes never leave the folder.
	if _, err := os.Stat(bound); err != nil {
		t.Fatalf("workspace folder disappeared: %v", err)
	}
}
