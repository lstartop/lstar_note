package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"md-git-notes/internal/workspace"
)

// imageMime maps the picture formats the editor accepts (spec 11.4).
var imageMime = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".bmp":  "image/bmp",
}

// AssetHTTP serves workspace images to the webview. Markdown previews reference
// pictures with workspace-relative paths, and the webview cannot read the disk
// on its own, so the asset server needs this bridge. It is mounted at
// /ws-asset/ and answers /ws-asset/<workspaceID>/<relative path>.
type AssetHTTP struct {
	core *Core
}

// NewAssetHTTP builds the handler registered as a routed service.
func NewAssetHTTP(core *Core) *AssetHTTP { return &AssetHTTP{core: core} }

func (h *AssetHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/")
	sep := strings.Index(rest, "/")
	if sep <= 0 || sep == len(rest)-1 {
		http.NotFound(w, r)
		return
	}
	wsID, rel := rest[:sep], rest[sep+1:]

	ws, ok := h.core.Store().FindWorkspace(wsID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	abs, err := workspace.Resolve(ws.LocalPath, rel)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	mime, ok := imageMime[strings.ToLower(filepath.Ext(abs))]
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, filepath.Base(abs), info.ModTime(), f)
}
