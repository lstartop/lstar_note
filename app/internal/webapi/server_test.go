package webapi

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"md-git-notes/internal/app"
)

const testToken = "0123456789abcdef0123456789abcdef"

type fakeService struct{}

func (fakeService) Ping(name string) *app.Result {
	return app.OK("pong:" + name)
}

func (fakeService) Add(a, b int) *app.Result {
	return app.OK(a + b)
}

func (fakeService) Echo(in struct {
	Value string `json:"value"`
}) *app.Result {
	return app.OK(in.Value)
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	assets := fstest.MapFS{
		"index.html":    {Data: []byte("<!DOCTYPE html><html><head><title>t</title></head><body></body></html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
		"favicon.ico":   {Data: []byte{0x00, 0x00, 0x01, 0x00}},
	}
	s, err := New(Options{Assets: assets, Token: testToken, Hub: NewHub()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	s.RegisterService("fake", fakeService{})
	return s
}

func TestTokenCookieFlow(t *testing.T) {
	s := newTestServer(t)
	h := s.Handler()

	// No cookie, no token: the page is refused.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without cookie, got %d", rec.Code)
	}

	// Tray link with the token sets the cookie and redirects to /.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/?token="+testToken, nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != CookieName || cookies[0].Value != testToken {
		t.Fatalf("unexpected cookies: %+v", cookies)
	}

	// With the cookie the page is served with the web flag injected.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with cookie, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "__LSTAR_WEB__=true") {
		t.Fatalf("index.html is missing the web flag: %s", rec.Body.String())
	}

	// Wrong token is rejected.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/?token=nope", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", rec.Code)
	}
}

func TestFaviconIsPublic(t *testing.T) {
	s := newTestServer(t)
	h := s.Handler()

	// The tab icon is fetched by the browser outside the page context, so it
	// must work without the auth cookie.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/favicon.ico?v=2", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for favicon without cookie, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/x-icon" {
		t.Fatalf("unexpected content type: %q", ct)
	}
	if rec.Body.Len() != 4 {
		t.Fatalf("unexpected favicon body: %x", rec.Body.Bytes())
	}

	// A foreign Host header is still refused.
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:17890/favicon.ico", nil)
	req.Host = "evil.example"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign host, got %d", rec.Code)
	}
}

func TestRPCEnvelopeAndArgs(t *testing.T) {
	s := newTestServer(t)
	h := s.Handler()

	call := func(path, body string) (int, app.Result) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:17890"+path, strings.NewReader(body))
		req.Header.Set("X-LSTAR-Token", testToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var res app.Result
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode response %q: %v", rec.Body.String(), err)
		}
		return rec.Code, res
	}

	if code, res := call("/api/fake.Ping", `["hi"]`); code != 200 || res.Code != 0 || res.Data != "pong:hi" {
		t.Fatalf("Ping: %d %+v", code, res)
	}
	if code, res := call("/api/fake.Add", `[2, 3]`); code != 200 || res.Code != 0 || res.Data != float64(5) {
		t.Fatalf("Add: %d %+v", code, res)
	}
	if code, res := call("/api/fake.Echo", `[{"value":"v"}]`); code != 200 || res.Code != 0 || res.Data != "v" {
		t.Fatalf("Echo: %d %+v", code, res)
	}
	if code, res := call("/api/fake.Add", `["bad"]`); code != 200 || res.Code == 0 {
		t.Fatalf("expected business error for bad arg, got %d %+v", code, res)
	}

	// API requires the token as well.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:17890/api/fake.Ping", strings.NewReader(`["x"]`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Non-loopback Host header is refused (DNS rebinding guard).
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:17890/api/fake.Ping", strings.NewReader(`["x"]`))
	req.Host = "evil.example"
	req.Header.Set("X-LSTAR-Token", testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign host, got %d", rec.Code)
	}
}

func TestHubStreamsEvents(t *testing.T) {
	hub := NewHub()
	ts := httptest.NewServer(http.HandlerFunc(hub.ServeHTTP))
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("unexpected content type: %q", ct)
	}

	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, ": connected") {
		t.Fatalf("expected connected comment, got %q %v", line, err)
	}

	hub.Publish("git:progress", map[string]any{"phase": "push", "percent": 50})

	deadline := time.Now().Add(2 * time.Second)
	for {
		line, err = reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				t.Fatalf("stream closed early")
			}
			t.Fatalf("read: %v", err)
		}
		if strings.HasPrefix(line, "data: ") {
			var msg struct {
				Name string `json:"name"`
				Data struct {
					Phase   string `json:"phase"`
					Percent int    `json:"percent"`
				} `json:"data"`
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(line), "data: ")), &msg); err != nil {
				t.Fatalf("decode event: %v", err)
			}
			if msg.Name != "git:progress" || msg.Data.Phase != "push" || msg.Data.Percent != 50 {
				t.Fatalf("unexpected event: %+v", msg)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for event")
		}
	}
}
