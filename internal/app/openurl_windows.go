//go:build windows

package app

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// platformOpenURL hands the link to the default browser through ShellExecute.
// Doing the shell call in Go (rather than the JS runtime bridge) keeps note
// links working no matter what state the webview runtime channel is in.
func platformOpenURL(url string) error {
	if err := w32.ShellExecute(0, "open", url, "", "", w32.SW_SHOWNORMAL); err != nil {
		return errors.New("无法调用系统浏览器")
	}
	return nil
}
