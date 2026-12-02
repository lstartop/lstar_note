//go:build android

package app

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// platformSafeArea reads the Android system-bar insets (physical pixels) from
// the Wails Java bridge. Empty response means the bridge was not ready yet.
func platformSafeArea() (Insets, error) {
	raw := application.Android.SafeAreaJSON()
	v, err := parseSafeArea(raw)
	if err != nil {
		return v, fmt.Errorf("解析 SafeArea: %w", err)
	}
	return v, nil
}

// platformOpenURL dispatches an ACTION_VIEW intent on Android.
func platformOpenURL(url string) error {
	if url == "" {
		return fmt.Errorf("URL 为空")
	}
	application.Android.OpenURL(url)
	return nil
}
