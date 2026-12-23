//go:build !windows

package app

// ApplyWindowTheme is a no-op on platforms without a native Windows caption.
func ApplyWindowTheme(string) {}

// SystemPrefersDark is only meaningful on Windows; other shells drive their
// own chrome.
func SystemPrefersDark() bool { return false }
