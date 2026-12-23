//go:build !android

package store

import "os"

// baseDir returns the OS config directory on desktop platforms.
func baseDir() string {
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return d
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home + string(os.PathSeparator) + ".config"
	}
	return "."
}
