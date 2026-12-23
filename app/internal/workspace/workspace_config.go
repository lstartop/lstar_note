package workspace

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"md-git-notes/internal/errs"
)

// ConfigFileName is the per-device display configuration of one notes
// workspace. It lives inside .mdgn/, the app-owned directory that is already
// ignored by Git, so reordering the tree never dirties the notes repository
// and never rides along with content commits. Device-local view preferences
// belong here; Git tokens stay in the encrypted per-device secret store.
const ConfigFileName = "tree-order.json"

// LegacyConfigFileName was the first location of the display config, kept at
// the notes repository root where Git would pick it up. Existing files are
// migrated into .mdgn/ and removed from the root on first read.
const LegacyConfigFileName = ".lstarnote.json"

// Config is the local display configuration of one notes workspace.
type Config struct {
	Version   int                 `json:"version"`
	TreeOrder map[string][]string `json:"treeOrder,omitempty"`
}

var configMu sync.Mutex

// ConfigPath returns the absolute path of a workspace's config file.
func ConfigPath(root string) string {
	return filepath.Join(root, MdgnDir, ConfigFileName)
}

func legacyConfigPath(root string) string {
	return filepath.Join(root, LegacyConfigFileName)
}

func emptyConfig() Config {
	return Config{Version: 1, TreeOrder: map[string][]string{}}
}

func parseConfig(raw []byte) (Config, bool) {
	var parsed Config
	if json.Unmarshal(raw, &parsed) != nil {
		return emptyConfig(), false
	}
	if parsed.Version == 0 {
		parsed.Version = 1
	}
	if parsed.TreeOrder == nil {
		parsed.TreeOrder = map[string][]string{}
	}
	return parsed, true
}

// LoadConfig reads the workspace config, falling back to an empty config when
// the file is missing or unreadable. A damaged config must never hide notes.
// A legacy root-level .lstarnote.json is read once, moved into .mdgn/ and
// deleted so the notes repository stops showing it as a change.
func LoadConfig(root string) Config {
	configMu.Lock()
	defer configMu.Unlock()
	return loadConfigLocked(root)
}

func loadConfigLocked(root string) Config {
	if raw, err := os.ReadFile(ConfigPath(root)); err == nil {
		cfg, ok := parseConfig(raw)
		if !ok {
			return emptyConfig()
		}
		return cfg
	}
	legacy, err := os.ReadFile(legacyConfigPath(root))
	if err != nil {
		return emptyConfig()
	}
	cfg, ok := parseConfig(legacy)
	if !ok {
		return emptyConfig()
	}
	if err := saveConfigLocked(root, cfg); err == nil {
		_ = os.Remove(legacyConfigPath(root))
	}
	return cfg
}

// SaveConfig writes the workspace config atomically.
func SaveConfig(root string, cfg Config) error {
	configMu.Lock()
	defer configMu.Unlock()
	return saveConfigLocked(root, cfg)
}

func saveConfigLocked(root string, cfg Config) error {
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if cfg.TreeOrder == nil {
		cfg.TreeOrder = map[string][]string{}
	}
	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存工作区配置失败", err)
	}
	payload = append(payload, '\n')
	p := ConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存工作区配置失败", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存工作区配置失败", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return errs.Wrap(errs.CodeUnknown, "保存工作区配置失败", err)
	}
	_ = ensureGitignore(root)
	return nil
}

// SetTreeOrder stores the manual display order of one directory. paths are
// workspace-relative node paths from the tree; only the entry names are saved
// so the file stays readable and survives being pulled on another platform.
func SetTreeOrder(root, dir string, paths []string) error {
	dirNorm, err := normalizeConfigDir(dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
		p = strings.TrimPrefix(p, "./")
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "/") {
			return errs.New(errs.CodePathInvalid, "目录路径非法")
		}
		clean := path.Clean(p)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return errs.New(errs.CodePathInvalid, "目录路径非法")
		}
		if parentDirOf(clean) != dirNorm {
			return errs.New(errs.CodePathInvalid, "只能调整同一目录下的文件顺序")
		}
		name := path.Base(clean)
		if !validEntryName(name) {
			return errs.New(errs.CodePathInvalid, "文件名非法")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}

	configMu.Lock()
	defer configMu.Unlock()
	cfg := loadConfigLocked(root)
	if cfg.TreeOrder == nil {
		cfg.TreeOrder = map[string][]string{}
	}
	if len(names) == 0 {
		delete(cfg.TreeOrder, dirNorm)
	} else {
		cfg.TreeOrder[dirNorm] = names
	}
	return saveConfigLocked(root, cfg)
}

// normalizeConfigDir validates a workspace-relative directory path. "" is the
// workspace root.
func normalizeConfigDir(dir string) (string, error) {
	raw := strings.TrimSpace(strings.ReplaceAll(dir, "\\", "/"))
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "/") {
		return "", errs.New(errs.CodePathInvalid, "目录路径非法")
	}
	raw = strings.TrimPrefix(raw, "./")
	clean := path.Clean(raw)
	if clean == "." {
		return "", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errs.New(errs.CodePathInvalid, "目录路径非法")
	}
	return clean, nil
}

func parentDirOf(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

func validEntryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, "/\\")
}

// applyTreeOrder puts the entries listed in order first (in that order); any
// newly appeared entry follows in the natural sorted order produced earlier.
func applyTreeOrder(nodes []TreeNode, order []string) {
	if len(order) == 0 || len(nodes) < 2 {
		return
	}
	rank := make(map[string]int, len(order))
	for i, name := range order {
		if _, exists := rank[name]; !exists {
			rank[name] = i
		}
	}
	if len(rank) == 0 {
		return
	}
	pos := make([]int, len(nodes))
	listed := make([]bool, len(nodes))
	for i, n := range nodes {
		// Directory nodes and markdown titles carry display names; the real
		// on-disk entry name is always the tail of the path.
		if r, ok := rank[path.Base(n.Path)]; ok {
			pos[i] = r
			listed[i] = true
		}
	}
	// Insertion sort is plenty for a directory listing and, unlike a comparator
	// based sort, keeps the original relative order of unlisted entries without
	// risking an inconsistent less relation.
	for i := 1; i < len(nodes); i++ {
		curNode := nodes[i]
		curListed := listed[i]
		curPos := pos[i]
		j := i - 1
		for j >= 0 {
			before := listed[j]
			move := false
			switch {
			case curListed && before:
				move = curPos < pos[j]
			case curListed && !before:
				// Listed entries always sit in front of unlisted ones.
				move = true
			default:
				move = false
			}
			if !move {
				break
			}
			nodes[j+1] = nodes[j]
			listed[j+1] = listed[j]
			pos[j+1] = pos[j]
			j--
		}
		nodes[j+1] = curNode
		listed[j+1] = curListed
		pos[j+1] = curPos
	}
}
