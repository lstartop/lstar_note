package app

import (
	"md-git-notes/internal/auth"
	"md-git-notes/internal/errs"
	"md-git-notes/internal/store"
)

// AccountView is an account plus the storage security flag.
type AccountView struct {
	Provider    string          `json:"provider"`
	Login       string          `json:"login"`
	Avatar      string          `json:"avatar"`
	Host        string          `json:"host"`
	CreatedAt   int64           `json:"createdAt"`
	SecureStore bool            `json:"secureStore"`
	Accounts    []store.Account `json:"accounts"`
}

// AuthResult is returned by SaveToken.
type AuthResult struct {
	Login    string `json:"login"`
	Avatar   string `json:"avatar"`
	Provider string `json:"provider"`
	Host     string `json:"host"`
}

// RepoListResult wraps one page of repositories.
type RepoListResult struct {
	Repos []auth.Repo `json:"repos"`
	Page  int         `json:"page"`
}

// CreateRepoResult is returned when a repository is created remotely.
type CreateRepoResult struct {
	RemoteURL string `json:"remoteUrl"`
	Owner     string `json:"owner"`
	Repo      string `json:"repo"`
	Branch    string `json:"branch"`
}

// AuthService implements PAT login and repository discovery (FR-2).
type AuthService struct{ core *Core }

// NewAuthService wires the service to the shared core.
func NewAuthService(c *Core) *AuthService { return &AuthService{core: c} }

// SaveToken validates a PAT and stores it encrypted (FR-2.2 / FR-2.3).
//
// Exactly one account is kept at a time, regardless of provider: signing in
// replaces whatever was stored before and revokes the old token locally, so
// "which account is used for sync" can never be ambiguous.
func (s *AuthService) SaveToken(provider, token string) *Result {
	if provider == "" {
		provider = auth.ProviderGitHub
	}
	user, err := auth.FetchUser(provider, token)
	if err != nil {
		return Fail(err)
	}

	previous := s.core.Store().Snapshot().Accounts
	createdAt := nowUnix()
	for _, acc := range previous {
		if acc.Provider == provider && acc.Login == user.Login {
			createdAt = acc.CreatedAt
		}
	}

	if err := s.core.Store().Secrets().Set(provider+":"+user.Login, token); err != nil {
		return Fail(err)
	}
	err = s.core.Store().Update(func(cfg *store.Config) {
		cfg.Accounts = []store.Account{{
			Provider:  provider,
			Login:     user.Login,
			Avatar:    user.Avatar,
			Host:      user.Host,
			CreatedAt: createdAt,
		}}
	})
	if err != nil {
		return Fail(err)
	}
	for _, acc := range previous {
		if acc.Provider == provider && acc.Login == user.Login {
			continue
		}
		_ = s.core.Store().Secrets().Delete(acc.Provider + ":" + acc.Login)
	}
	return OK(AuthResult{Login: user.Login, Avatar: user.Avatar, Provider: provider, Host: user.Host})
}

// List returns every stored account.
func (s *AuthService) List() *Result {
	cfg := s.core.Store().Snapshot()
	// Older builds allowed several accounts side by side while sync silently
	// used the first one. Keep that account and drop the rest so the UI and the
	// actual behaviour always agree.
	if len(cfg.Accounts) > 1 {
		keep := cfg.Accounts[0]
		drop := append([]store.Account(nil), cfg.Accounts[1:]...)
		if err := s.core.Store().Update(func(c *store.Config) {
			c.Accounts = []store.Account{keep}
		}); err != nil {
			return Fail(err)
		}
		for _, acc := range drop {
			_ = s.core.Store().Secrets().Delete(acc.Provider + ":" + acc.Login)
		}
		cfg = s.core.Store().Snapshot()
	}
	view := AccountView{Accounts: cfg.Accounts, SecureStore: cfg.SecureStorage}
	if len(cfg.Accounts) > 0 {
		view.Provider = cfg.Accounts[0].Provider
		view.Login = cfg.Accounts[0].Login
		view.Avatar = cfg.Accounts[0].Avatar
		view.Host = cfg.Accounts[0].Host
	}
	return OK(view)
}

// Logout removes an account and its token (FR-2.4). Every workspace bound
// through that account falls back to local mode at the same time: keeping a
// binding whose credential is gone turned every later sync into a "认证失败"
// dead end. Notes stay on disk untouched — only the remote is detached.
func (s *AuthService) Logout(provider, login string) *Result {
	_ = s.core.Store().Secrets().Delete(provider + ":" + login)
	var detached []string
	err := s.core.Store().Update(func(cfg *store.Config) {
		out := cfg.Accounts[:0]
		for _, acc := range cfg.Accounts {
			if !(acc.Provider == provider && acc.Login == login) {
				out = append(out, acc)
			}
		}
		cfg.Accounts = out
		for i := range cfg.Workspaces {
			binding := cfg.Workspaces[i].Git
			if binding == nil {
				continue
			}
			if provider != "" && binding.Provider != provider {
				continue
			}
			id := cfg.Workspaces[i].ID
			cfg.Workspaces[i].Git = nil
			cfg.Workspaces[i].Mode = "local"
			delete(cfg.LastBranch, id)
			detached = append(detached, id)
		}
	})
	if err != nil {
		return Fail(err)
	}
	for _, id := range detached {
		// Delete origin from .git/config so the status payload stops reporting
		// a remote (the UI keys the sync buttons off it), then drop the cached
		// context so the next call rebuilds it from the config written above.
		if ctx, cerr := s.core.ctx(id); cerr == nil {
			ctx.repo.RemoveRemote()
		}
		s.core.dropCtx(id)
	}
	return OK(true)
}

// RepoList lists remote repositories of an account (FR-3.2).
func (s *AuthService) RepoList(provider, login string, page int) *Result {
	token, err := s.core.token(provider, login)
	if err != nil {
		return Fail(err)
	}
	repos, err := auth.ListRepos(provider, token, page)
	if err != nil {
		return Fail(err)
	}
	return OK(RepoListResult{Repos: repos, Page: page})
}

// CreateRepo creates a repository on the provider (FR-3.1).
func (s *AuthService) CreateRepo(provider, login, name string, private, autoInit bool) *Result {
	if !validRepoName(name) {
		return Fail(errs.New(errs.CodeTitleInvalid, "仓库名只能包含字母、数字、点、下划线和短横线"))
	}
	token, err := s.core.token(provider, login)
	if err != nil {
		return Fail(err)
	}
	repo, err := auth.CreateRepo(provider, token, name, private, autoInit)
	if err != nil {
		return Fail(err)
	}
	return OK(CreateRepoResult{RemoteURL: repo.CloneURL, Owner: repo.Owner, Repo: repo.Name, Branch: repo.DefaultBranch})
}

func validRepoName(name string) bool {
	if name == "" || len(name) > 100 {
		return false
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !ok {
			return false
		}
	}
	return true
}
