//go:build android

package store

import "github.com/wailsapp/wails/v3/pkg/application"

// baseDir returns a guaranteed-writable directory for app config on Android.
// os.UserConfigDir is unreliable there (no XDG env vars), and the process cwd
// is usually not writable, which broke saving tokens/config.
func baseDir() string {
	if p := application.Android.StoragePath(); p != "" {
		return p
	}
	// Fallback to the well-known app-internal files dir for the wails package.
	return "/data/data/com.wails.app/files"
}
