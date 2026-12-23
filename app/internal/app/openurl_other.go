//go:build !windows && !android

package app

import (
	"errors"
	"os/exec"
	"runtime"
)

// platformOpenURL hands the link to the desktop's default browser.
func platformOpenURL(url string) error {
	bin := "xdg-open"
	if runtime.GOOS == "darwin" {
		bin = "open"
	}
	cmd := exec.Command(bin, url)
	if err := cmd.Start(); err != nil {
		return errors.New("无法调用系统浏览器")
	}
	// The launcher exits on its own; reap it so it does not linger as a zombie.
	go func() { _ = cmd.Wait() }()
	return nil
}
