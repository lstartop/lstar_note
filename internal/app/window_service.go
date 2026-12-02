package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"md-git-notes/internal/errs"
)

// WindowService exposes the few native window controls the frontend cannot
// reach through the browser APIs. WebView2 silently ignores the Fullscreen API
// unless the host handles it, so "屏幕全屏" is implemented natively instead.
type WindowService struct {
	core *Core
}

func NewWindowService(core *Core) *WindowService {
	return &WindowService{core: core}
}

// SetFullscreen drives the native window fullscreen state and reports back the
// state that was actually applied (the window manager may refuse the request).
func (s *WindowService) SetFullscreen(on bool) *Result {
	app := application.Get()
	if app == nil || app.Window == nil {
		return OK(false)
	}
	win := app.Window.Current()
	if win == nil {
		return OK(false)
	}
	if win.IsFullscreen() != on {
		win.ToggleFullscreen()
	}
	// The window manager applies the state asynchronously on Windows, so give it
	// a moment before reporting the real result back to the UI.
	for i := 0; i < 20 && win.IsFullscreen() != on; i++ {
		time.Sleep(15 * time.Millisecond)
	}
	return OK(win.IsFullscreen())
}

// RevealInExplorer opens the Windows Explorer on a workspace file or folder.
// A file is highlighted with /select so the user sees exactly which note was
// meant; an empty path opens the workspace root itself.
func (s *WindowService) RevealInExplorer(wsID, path string) *Result {
	if s.core == nil {
		return Fail(errs.New(errs.CodeUnknown, "服务未初始化"))
	}
	ws, ok := s.core.Store().FindWorkspace(wsID)
	if !ok {
		return Fail(errs.New(errs.CodeNotFound, "工作区不存在"))
	}
	root := ws.LocalPath
	target := root
	if strings.TrimSpace(path) != "" {
		clean := filepath.Clean(filepath.FromSlash(path))
		if filepath.IsAbs(clean) {
			return Fail(errs.New(errs.CodePathInvalid, "路径不合法"))
		}
		target = filepath.Join(root, clean)
		// Guard against escaping the workspace through "..".
		if rel, err := filepath.Rel(root, target); err != nil || strings.HasPrefix(rel, "..") {
			return Fail(errs.New(errs.CodePathInvalid, "路径不合法"))
		}
	}
	info, err := os.Stat(target)
	if err != nil {
		return Fail(errs.New(errs.CodeNotFound, "文件或目录不存在"))
	}

	// Android: there is no Explorer; ask the system DocumentsUI to open the
	// nearest directory. Only the workspace root is reliably openable, so a
	// file request opens its workspace root (the note name is close at hand).
	if !platformDirSupported() {
		return revealAndroid(root, info.IsDir(), target)
	}

	// explorer reports a non-zero exit code even on success, so the error is
	// deliberately ignored after checking Start.
	if info.IsDir() {
		cmd := exec.Command("explorer", target)
		if err := cmd.Start(); err != nil {
			return Fail(err)
		}
		return OK(true)
	}
	cmd := exec.Command("explorer", "/select,"+target)
	if err := cmd.Start(); err != nil {
		return Fail(err)
	}
	return OK(true)
}
