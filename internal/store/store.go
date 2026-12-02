// Package store persists application configuration and encrypted tokens.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"md-git-notes/internal/errs"
	"md-git-notes/internal/workspace"
)

// Account is a logged in PAT account (FR-2.4).
type Account struct {
	Provider  string `json:"provider"`
	Login     string `json:"login"`
	Avatar    string `json:"avatar"`
	Host      string `json:"host"`
	CreatedAt int64  `json:"createdAt"`
}

// Settings holds user preferences (FR-9.4).
type Settings struct {
	Theme         string `json:"theme"` // system | light | dark
	FontSize      int    `json:"fontSize"`
	FontFamily    string `json:"fontFamily"`
	AutoSaveMs    int    `json:"autoSaveMs"`
	DefaultBranch string `json:"defaultBranch"`
}

// Config is the on-disk application state.
type Config struct {
	Version            int                   `json:"version"`
	CurrentWorkspaceID string                `json:"currentWorkspaceId"`
	Workspaces         []workspace.Workspace `json:"workspaces"`
	Accounts           []Account             `json:"accounts"`
	Settings           Settings              `json:"settings"`
	SecureStorage      bool                  `json:"secureStorage"`
	LastBranch         map[string]string     `json:"lastBranch"`
}

// DefaultSettings returns the defaults of spec section 11.
func DefaultSettings() Settings {
	return Settings{
		Theme:         "system",
		FontSize:      15,
		FontFamily:    `JetBrains Mono, Consolas, monospace`,
		AutoSaveMs:    1500,
		DefaultBranch: "main",
	}
}

// Store guards access to config.json.
type Store struct {
	mu     sync.RWMutex
	path   string
	cfg    Config
	secret *SecretStore
}

// Dir returns the application config directory, creating it if needed.
// The base comes from baseDir (platform specific): desktop uses the OS config
// dir, Android uses the app-private files dir because the generic env-based
// lookup fails there.
func Dir() string {
	dir := filepath.Join(baseDir(), "md-git-notes")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// Open loads (or initialises) the configuration file.
func Open() (*Store, error) {
	p := filepath.Join(Dir(), "config.json")
	s := &Store{path: p, cfg: Config{Version: 1, Settings: DefaultSettings(), LastBranch: map[string]string{}}}
	raw, err := os.ReadFile(p)
	if err == nil {
		var cfg Config
		if json.Unmarshal(raw, &cfg) == nil {
			if cfg.Settings.AutoSaveMs == 0 {
				cfg.Settings = DefaultSettings()
			}
			if cfg.LastBranch == nil {
				cfg.LastBranch = map[string]string{}
			}
			s.cfg = cfg
		}
	}
	sec, secErr := OpenSecretStore(filepath.Join(Dir(), "secrets.json"))
	if secErr != nil {
		sec, _ = OpenSecretStore(filepath.Join(Dir(), "secrets.json"))
	}
	s.secret = sec
	s.cfg.SecureStorage = sec != nil && sec.Secure()
	s.save()
	return s, nil
}

// Snapshot returns a copy of the config.
func (s *Store) Snapshot() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update mutates the config under lock then persists it.
func (s *Store) Update(fn func(cfg *Config)) error {
	s.mu.Lock()
	fn(&s.cfg)
	s.mu.Unlock()
	return s.save()
}

func (s *Store) save() error {
	s.mu.RLock()
	payload, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存配置失败", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存配置失败", err)
	}
	return os.Rename(tmp, s.path)
}

// Secrets exposes the encrypted token store.
func (s *Store) Secrets() *SecretStore { return s.secret }

// FindWorkspace returns a workspace by id.
func (s *Store) FindWorkspace(id string) (*workspace.Workspace, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.cfg.Workspaces {
		if s.cfg.Workspaces[i].ID == id {
			ws := s.cfg.Workspaces[i]
			return &ws, true
		}
	}
	return nil, false
}

// FindAccount returns an account by provider + login.
func (s *Store) FindAccount(provider, login string) (*Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.cfg.Accounts {
		if s.cfg.Accounts[i].Provider == provider && s.cfg.Accounts[i].Login == login {
			acc := s.cfg.Accounts[i]
			return &acc, true
		}
	}
	return nil, false
}
