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

// Settings holds user preferences (FR-9.4). These are shared by the desktop
// and browser builds because both read the same config.json.
type Settings struct {
	Theme           string `json:"theme"` // system | light | dark
	FontSize        int    `json:"fontSize"`
	FontFamily      string `json:"fontFamily"`
	AutoSaveMs      int    `json:"autoSaveMs"`
	DefaultBranch   string `json:"defaultBranch"`
	PreviewTheme    string `json:"previewTheme"`
	CodeTheme       string `json:"codeTheme"`
	ShowAssetsDir   bool   `json:"showAssetsDir"`
	ShowLineNumbers bool   `json:"showLineNumbers"`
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
	// LastDoc and TreeExpanded are per-workspace reading state. They used to
	// live in the browser's localStorage, which is per-origin (the port is
	// part of the origin) and separate between desktop and browser; keeping
	// them here makes both modes share one state and survive a port change.
	LastDoc      map[string]string   `json:"lastDoc,omitempty"`
	TreeExpanded map[string][]string `json:"treeExpanded,omitempty"`
	// UIMigrated marks the one-time move of legacy localStorage values into
	// this file, so a second client never overwrites them with its own
	// empty storage.
	UIMigrated bool `json:"uiMigrated,omitempty"`
}

// DefaultSettings returns the defaults of spec section 11.
func DefaultSettings() Settings {
	return Settings{
		Theme:         "system",
		FontSize:      15,
		FontFamily:    `JetBrains Mono, Consolas, monospace`,
		AutoSaveMs:    1500,
		DefaultBranch: "main",
		PreviewTheme:  "github",
		CodeTheme:     "github",
	}
}

// Store guards access to config.json.
type Store struct {
	mu     sync.RWMutex
	saveMu sync.Mutex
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
			if cfg.Settings.PreviewTheme == "" {
				cfg.Settings.PreviewTheme = "github"
			}
			if cfg.Settings.CodeTheme == "" {
				cfg.Settings.CodeTheme = "github"
			}
			if cfg.LastDoc == nil {
				cfg.LastDoc = map[string]string{}
			}
			if cfg.TreeExpanded == nil {
				cfg.TreeExpanded = map[string][]string{}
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

// SessionState returns copies of the reading state so callers can serialise
// it without holding the store lock.
func (s *Store) SessionState() (currentID string, lastDoc map[string]string, treeExpanded map[string][]string, migrated bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	currentID = s.cfg.CurrentWorkspaceID
	migrated = s.cfg.UIMigrated
	lastDoc = make(map[string]string, len(s.cfg.LastDoc))
	for k, v := range s.cfg.LastDoc {
		lastDoc[k] = v
	}
	treeExpanded = make(map[string][]string, len(s.cfg.TreeExpanded))
	for k, list := range s.cfg.TreeExpanded {
		cp := make([]string, len(list))
		copy(cp, list)
		treeExpanded[k] = cp
	}
	return currentID, lastDoc, treeExpanded, migrated
}

// Update mutates the config under lock then persists it.
func (s *Store) Update(fn func(cfg *Config)) error {
	s.mu.Lock()
	fn(&s.cfg)
	s.mu.Unlock()
	return s.save()
}

func (s *Store) save() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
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
