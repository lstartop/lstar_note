package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"md-git-notes/internal/app"
	"md-git-notes/internal/store"
)

//go:embed all:web/dist
var assets embed.FS

//go:embed assets/tray.ico
var trayIcon []byte

// defaultWebMode is set to "true" through -ldflags for the browser-mode
// executable (lstarnote-web.exe). The desktop build leaves it empty.
var defaultWebMode = ""

// appVersion is shown in the settings page.
const appVersion = "2.0.0"

// services bundles every backend service so the desktop and web entry points
// share one construction path.
type services struct {
	workspace *app.WorkspaceService
	tree      *app.TreeService
	doc       *app.DocService
	dir       *app.DirService
	asset     *app.AssetService
	auth      *app.AuthService
	system    *app.SystemService
	remote    *app.RemoteService
	git       *app.GitService
	settings  *app.SettingsService
	window    *app.WindowService
	assetHTTP *app.AssetHTTP
}

func newServices(core *app.Core) *services {
	return &services{
		workspace: app.NewWorkspaceService(core),
		tree:      app.NewTreeService(core),
		doc:       app.NewDocService(core),
		dir:       app.NewDirService(core),
		asset:     app.NewAssetService(core),
		auth:      app.NewAuthService(core),
		system:    app.NewSystemService(),
		remote:    app.NewRemoteService(core),
		git:       app.NewGitService(core),
		settings:  app.NewSettingsService(core, appVersion),
		window:    app.NewWindowService(core),
		assetHTTP: app.NewAssetHTTP(core),
	}
}

func (s *services) wailsServices() []application.Service {
	return []application.Service{
		application.NewService(s.workspace),
		application.NewService(s.tree),
		application.NewService(s.doc),
		application.NewService(s.dir),
		application.NewService(s.asset),
		application.NewService(s.auth),
		application.NewService(s.system),
		application.NewService(s.remote),
		application.NewService(s.git),
		application.NewService(s.settings),
		application.NewService(s.window),
		// Serves workspace images to Markdown previews (spec 11.4).
		application.NewServiceWithOptions(s.assetHTTP, application.ServiceOptions{Route: "/ws-asset/"}),
	}
}

func main() {
	webMode := defaultWebMode == "true"
	noOpen := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--web", "-web":
			webMode = true
		case "--no-open":
			noOpen = true
		}
	}
	if webMode {
		runWeb(noOpen)
		return
	}
	runDesktop()
}

func runDesktop() {
	if !webView2Available() {
		showWebView2Hint()
		return
	}

	st, err := store.Open()
	if err != nil {
		log.Fatalf("open config: %v", err)
	}

	var appRef *application.App
	var mainWindow application.Window
	core := app.NewCore(st, func(name string, data any) {
		if appRef != nil {
			appRef.Event.Emit(name, data)
		}
	})
	svcs := newServices(core)

	application.RegisterEvent[map[string]any]("git:progress")
	application.RegisterEvent[map[string]any]("sync:done")
	application.RegisterEvent[map[string]string]("doc:changed")
	// Emitted by the Android side once the system save dialog has written the
	// export archive (or failed to).
	application.RegisterEvent[map[string]any]("note:exported")
	application.RegisterEvent[bool]("app:before-quit")

	appRef = application.New(application.Options{
		Name:        "Lstar Note",
		Description: "本地优先的 Markdown 笔记应用，可选绑定 GitHub / Gitee 同步",
		Services:    svcs.wailsServices(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.mdgit.notes",
			// A second launch should surface the running window instead of
			// silently exiting — that "nothing happens" state was confusing
			// when a previous process was still shutting down.
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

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

	// Exporting a library asks where to put the zip instead of dropping it into
	// a folder the reader never chose.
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

	// The native title bar follows the app theme (not the Windows system theme)
	// so it never flips between black and white across machines. Custom colours
	// match the CSS design tokens (app.scss) on Windows 11; older Windows still
	// gets the light/dark switch. "system" keeps Wails' native theme watcher,
	// which repaints the frame when Windows flips its app theme.
	savedTheme := st.Snapshot().Settings.Theme
	winTheme := application.SystemDefault
	switch savedTheme {
	case "light":
		winTheme = application.Light
	case "dark":
		winTheme = application.Dark
	}
	// The webview backdrop shows through before Vue paints, so it has to match
	// the theme too — otherwise a dark session flashes white on every resize.
	backdrop := application.NewRGB(0xFB, 0xFB, 0xFD)
	if savedTheme == "dark" || (savedTheme != "light" && app.SystemPrefersDark()) {
		backdrop = application.NewRGB(0x11, 0x12, 0x14)
	}

	mainWindow = appRef.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Lstar Note",
		Width:            1280,
		Height:           820,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: backdrop,
		URL:              "/",
		Windows: application.WindowsWindow{
			Theme:       winTheme,
			CustomTheme: app.TitleBarTheme(),
		},
	})
	win := mainWindow

	// Android has no window frame to repaint and no zombie-lock problem: the
	// close hooks below would run on every back press (cancel the finish, then
	// kill the process after 3s), which looks like a crash on the next launch.
	if runtime.GOOS != "android" {
		// Make sure the caption colours match the saved theme right away (Wails
		// resolves SystemDefault on its own, but re-applying is cheap and covers
		// the case where the system and app themes differ).
		app.ApplyWindowTheme(savedTheme)

		// Windows can flip its app theme while the app runs. When the user
		// follows the system, re-sync the caption on focus; the cached state
		// makes this a no-op whenever nothing changed.
		win.RegisterHook(events.Common.WindowFocus, func(*application.WindowEvent) {
			if st.Snapshot().Settings.Theme == "system" {
				app.ApplyWindowTheme("system")
			}
		})

		// Give the frontend a moment to flush the pending autosave before
		// closing, then quit for real. A hard os.Exit fallback guarantees the
		// process never survives as a zombie holding the single-instance lock (a
		// zombie made the next launch look like "double-click does nothing").
		closing := false
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			if closing {
				return
			}
			closing = true
			e.Cancel()
			appRef.Event.Emit("app:before-quit", true)
			go func() {
				time.Sleep(400 * time.Millisecond)
				appRef.Quit()
				time.Sleep(3 * time.Second)
				os.Exit(0)
			}()
		})
	}

	if err := appRef.Run(); err != nil {
		log.Fatal(err)
	}
}
