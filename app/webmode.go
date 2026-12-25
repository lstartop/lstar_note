package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"md-git-notes/internal/app"
	"md-git-notes/internal/store"
	"md-git-notes/internal/webapi"
)

const (
	// webDefaultPort is deliberately uncommon so other dev servers on the usual
	// 3000 / 5173 / 8080 ports do not clash with it. Occupied ports roll over.
	webDefaultPort = 17890
	webPortTries   = 20
)

// runWeb starts the browser mode: no window, a tray icon and a local HTTP
// server serving the same embedded frontend. Double-clicking opens the default
// browser; the process stays in the notification area until "退出".
func runWeb(noOpen bool) {
	st, err := store.Open()
	if err != nil {
		log.Fatalf("open config: %v", err)
	}
	token, err := loadOrCreateWebToken()
	if err != nil {
		log.Fatalf("web token: %v", err)
	}

	hub := webapi.NewHub()
	core := app.NewCore(st, func(name string, data any) {
		hub.Publish(name, data)
	})
	svcs := newServices(core)

	dist, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatalf("web assets: %v", err)
	}
	server, err := webapi.New(webapi.Options{
		Assets:       dist,
		Token:        token,
		Hub:          hub,
		AssetHandler: svcs.assetHTTP,
	})
	if err != nil {
		log.Fatalf("web server: %v", err)
	}
	server.RegisterService("workspace", svcs.workspace)
	server.RegisterService("system", svcs.system)
	server.RegisterService("tree", svcs.tree)
	server.RegisterService("doc", svcs.doc)
	server.RegisterService("dir", svcs.dir)
	server.RegisterService("asset", svcs.asset)
	server.RegisterService("auth", svcs.auth)
	server.RegisterService("remote", svcs.remote)
	server.RegisterService("git", svcs.git)
	server.RegisterService("settings", svcs.settings)
	server.RegisterService("window", svcs.window)

	ln, port, err := listenLocal()
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	httpSrv := &http.Server{Handler: server.Handler()}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web server stopped: %v", err)
		}
	}()

	browserURL := fmt.Sprintf("http://127.0.0.1:%d/?token=%s", port, token)
	openBrowser := func() {
		if res := svcs.system.OpenURL(browserURL); res.Code != 0 {
			log.Printf("open browser: %s", res.Message)
		}
	}

	var secondMu sync.Mutex
	var onSecond func()
	appRef := application.New(application.Options{
		Name:        "Lstar Note",
		Description: "本地优先的 Markdown 笔记应用，可选绑定 GitHub / Gitee 同步",
		Services:    svcs.wailsServices(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.mdgit.notes",
			// A second launch (web exe or desktop exe) surfaces the running
			// instance instead of starting a second server.
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				secondMu.Lock()
				fn := onSecond
				secondMu.Unlock()
				if fn != nil {
					fn()
				}
			},
		},
	})
	secondMu.Lock()
	onSecond = openBrowser
	secondMu.Unlock()

	core.SetFolderPicker(func(title, startDir string) (string, error) {
		return appRef.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
			CanChooseDirectories: true,
			CanChooseFiles:       false,
			CanCreateDirectories: true,
			Title:                title,
			Directory:            startDir,
			ButtonText:           "选择",
		}).PromptForSingleSelection()
	})
	core.SetSaveFilePicker(func(title, defaultName, startDir string) (string, error) {
		return appRef.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
			Title:                title,
			Filename:             defaultName,
			Directory:            startDir,
			ButtonText:           "保存",
			CanCreateDirectories: true,
			Filters: []application.FileFilter{
				{DisplayName: "Zip 压缩包 (*.zip)", Pattern: "*.zip"},
			},
		}).PromptForSingleSelection()
	})

	tray := appRef.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("Lstar Note")
	menu := application.NewMenu()
	menu.Add("打开").OnClick(func(*application.Context) { openBrowser() })
	menu.Add("退出").OnClick(func(*application.Context) { quitWeb(appRef, hub) })
	tray.SetMenu(menu)
	tray.OnClick(openBrowser)

	if !noOpen {
		go func() {
			time.Sleep(150 * time.Millisecond)
			openBrowser()
		}()
	}

	if err := appRef.Run(); err != nil {
		log.Printf("app run: %v", err)
	}
	_ = httpSrv.Close()
}

// quitWeb flushes the page's pending autosave before shutting the server down,
// mirroring the desktop window-close hook. The hard os.Exit fallback keeps a
// zombie from holding the single-instance lock.
func quitWeb(appRef *application.App, hub *webapi.Hub) {
	hub.Publish("app:before-quit", true)
	go func() {
		time.Sleep(400 * time.Millisecond)
		appRef.Quit()
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}()
}

func listenLocal() (net.Listener, int, error) {
	var lastErr error
	for port := webDefaultPort; port < webDefaultPort+webPortTries; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, port, nil
		}
		lastErr = err
	}
	return nil, 0, fmt.Errorf("端口 %d-%d 都被占用: %w", webDefaultPort, webDefaultPort+webPortTries-1, lastErr)
}

// loadOrCreateWebToken keeps the access token stable across restarts so an
// already-open browser tab keeps working after the service is restarted.
func loadOrCreateWebToken() (string, error) {
	p := filepath.Join(store.Dir(), "web-token")
	if raw, err := os.ReadFile(p); err == nil {
		if t := strings.TrimSpace(string(raw)); len(t) >= 32 {
			return t, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := os.WriteFile(p, []byte(token), 0o600); err != nil {
		return "", err
	}
	return token, nil
}
