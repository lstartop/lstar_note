//go:build windows

package app

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Last caption state, so repeated syncs (window focus) are free.
var (
	themeMu       sync.Mutex
	lastThemeHWND uintptr
	lastThemeDark bool
	lastThemeSet  bool
)

// SystemPrefersDark reports whether Windows is currently using its dark app
// theme (the value WebView2 maps to prefers-color-scheme).
func SystemPrefersDark() bool {
	return w32.IsCurrentlyDarkMode()
}

// ApplyWindowTheme repaints the native title bar to match the app theme.
//
// Wails only reads WindowsWindow.Theme/CustomTheme while the window is being
// created, so switching the theme in Settings used to leave the caption bar
// stuck on the previous colour (usually the startup light one) until the app
// was restarted. Re-applying the same DWM attributes at runtime keeps the
// frame in sync with the CSS theme.
func ApplyWindowTheme(theme string) {
	app := application.Get()
	if app == nil || app.Window == nil {
		return
	}
	win := app.Window.Current()
	if win == nil {
		return
	}
	hwnd := win.NativeWindow()
	if hwnd == nil {
		return
	}
	applyThemeToHandle(uintptr(hwnd), theme)
}

func applyThemeToHandle(hwnd uintptr, theme string) {
	if hwnd == 0 || !w32.SupportsThemes() {
		return
	}

	dark := theme == "dark"
	if theme != "dark" && theme != "light" {
		// "system": follow the Windows app theme, the same value WebView2
		// reports through prefers-color-scheme.
		dark = w32.IsCurrentlyDarkMode()
	}

	// Re-applying the same colours on every focus event would make the frame
	// flicker, so remember what is already painted.
	themeMu.Lock()
	skip := lastThemeSet && lastThemeHWND == hwnd && lastThemeDark == dark
	lastThemeHWND, lastThemeDark, lastThemeSet = hwnd, dark, true
	themeMu.Unlock()
	if skip {
		return
	}

	// The immersive dark-mode attribute drives the frame on Windows 10, where
	// custom caption colours are not supported.
	w32.SetTheme(hwnd, dark)

	if w32.SupportsCustomThemes() {
		c := lightThemeColours()
		if dark {
			c = darkThemeColours()
		}
		w32.SetTitleBarColour(hwnd, c.caption)
		w32.SetTitleTextColour(hwnd, c.text)
		w32.SetBorderColour(hwnd, c.border)
	}

	// Recalculate the non-client area so the new colours are painted
	// immediately, even while the window is maximised.
	w32.SetWindowPos(w32.HWND(hwnd), 0, 0, 0, 0, 0,
		w32.SWP_FRAMECHANGED|w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE|w32.SWP_NOOWNERZORDER)
	w32.InvalidateRect(w32.HWND(hwnd), nil, true)
}
