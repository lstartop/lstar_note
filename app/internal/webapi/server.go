// Package webapi exposes the Wails service layer over a local HTTP server so
// the same frontend can run in a normal browser (the "web mode" executable).
//
// It reuses the exact { code, message, data } envelope the Wails bindings
// return, serves the embedded frontend with a runtime flag injected, pushes
// events over Server-Sent Events and gates everything behind a per-install
// token so other pages or processes on the machine cannot call the API.
package webapi

import (
	"crypto/subtle"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"md-git-notes/internal/app"
	"md-git-notes/internal/errs"
)

// CookieName is the cookie that carries the local access token.
const CookieName = "lstarnote_web"

const tokenQuery = "token"

// Options configures the local web server.
type Options struct {
	// Assets is the built frontend (the contents of web/dist).
	Assets fs.FS
	// Token is the shared secret required on every request (cookie or header).
	Token string
	// Hub receives backend events and streams them to browsers.
	Hub *Hub
	// AssetHandler serves workspace images (mounted at /ws-asset/).
	AssetHandler http.Handler
}

// Server is the local HTTP front for the app services.
type Server struct {
	assets  fs.FS
	token   string
	hub     *Hub
	mux     *http.ServeMux
	index   []byte
	favicon []byte
}

// New builds the HTTP server from the given options.
func New(opts Options) (*Server, error) {
	index, err := fs.ReadFile(opts.Assets, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html: %w", err)
	}
	favicon, _ := fs.ReadFile(opts.Assets, "favicon.ico")
	s := &Server{
		assets:  opts.Assets,
		token:   opts.Token,
		hub:     opts.Hub,
		mux:     http.NewServeMux(),
		index:   injectWebFlag(index),
		favicon: favicon,
	}
	s.mux.Handle("GET /api/events", s.auth(http.HandlerFunc(s.hub.ServeHTTP)))
	if opts.AssetHandler != nil {
		s.mux.Handle("/ws-asset/", s.auth(http.StripPrefix("/ws-asset/", opts.AssetHandler)))
	}
	if len(s.favicon) > 0 {
		// Browsers fetch tab icons outside the page's request context and some
		// of them omit the SameSite cookie, so the icon must not require auth.
		// It is a public build artifact and leaks nothing.
		s.mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	}
	s.mux.HandleFunc("/", s.handleStatic)
	return s, nil
}

func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(s.favicon)
	}
}

// injectWebFlag marks the page as served by web mode. The desktop build goes
// through Wails' asset server and never sees this flag.
func injectWebFlag(index []byte) []byte {
	const flag = `<script>window.__LSTAR_WEB__=true</script>`
	html := string(index)
	if i := strings.Index(strings.ToLower(html), "</head>"); i >= 0 {
		return []byte(html[:i] + flag + html[i:])
	}
	return []byte(flag + html)
}

// Handler returns the root handler with host validation applied.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Reject DNS rebinding: only loopback host names are allowed.
		if !localHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func localHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (s *Server) authorized(r *http.Request) bool {
	if h := r.Header.Get("X-LSTAR-Token"); h != "" {
		return subtle.ConstantTimeCompare([]byte(h), []byte(s.token)) == 1
	}
	c, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.token)) == 1
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			writeResult(w, http.StatusUnauthorized, app.Fail(errs.New(errs.CodeNoPermission, "未授权，请从托盘图标重新打开浏览器")))
			return
		}
		next.ServeHTTP(w, r)
	})
}

const unauthorizedPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head><meta charset="utf-8"><title>Lstar Note</title><link rel="icon" type="image/x-icon" href="/favicon.ico?v=2"></head>
<body style="font-family: system-ui, sans-serif; padding: 40px; color: #333;">
<h2>需要从托盘重新打开</h2>
<p>这个页面的访问凭证已失效。请右键点击右下角的 Lstar Note 托盘图标，选择「打开」。</p>
</body>
</html>`

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// First visit from the tray link: ?token=... sets the cookie and drops the
	// token from the address bar.
	if r.URL.Path == "/" {
		if t := r.URL.Query().Get(tokenQuery); t != "" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) != 1 {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     CookieName,
				Value:    s.token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   365 * 24 * 60 * 60,
			})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
	}

	if !s.authorized(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(unauthorizedPage))
		}
		return
	}

	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(s.index)
		}
		return
	}

	http.FileServer(http.FS(s.assets)).ServeHTTP(w, r)
}
