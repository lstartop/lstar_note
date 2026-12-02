package app

import (
	"encoding/json"
	"errors"

	"md-git-notes/internal/errs"
)

var errEmptyURL = errors.New("链接为空")

// SystemService exposes small platform queries the frontend needs for mobile
// layout: system-bar insets (Android edge-to-edge) and the like. On desktop
// every inset is zero.
type SystemService struct{}

func NewSystemService() *SystemService { return &SystemService{} }

// Insets describes the system-bar paddings in physical pixels.
type Insets struct {
	Top    int `json:"top"`
	Bottom int `json:"bottom"`
	Left   int `json:"left"`
	Right  int `json:"right"`
}

// SafeArea returns the system-bar insets (platform specific implementation).
func (s *SystemService) SafeArea() *Result {
	v, err := platformSafeArea()
	if err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "读取系统栏边距失败", err))
	}
	return OK(v)
}

// OpenURL opens a link (or a DocumentsUI content:// directory URI) through the
// platform's default handler. No browser is chosen here: the OS picks the
// default one.
func (s *SystemService) OpenURL(url string) *Result {
	target := normalizeExternalURL(url)
	if target == "" {
		return Fail(errs.Wrap(errs.CodeUnknown, "打开链接失败", errEmptyURL))
	}
	if err := platformOpenURL(target); err != nil {
		return Fail(errs.Wrap(errs.CodeUnknown, "打开链接失败", err))
	}
	return OK(true)
}

// parseSafeArea decodes the JSON emitted by the Android bridge.
func parseSafeArea(raw string) (Insets, error) {
	if raw == "" {
		return Insets{}, nil
	}
	var v Insets
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return Insets{}, err
	}
	return v, nil
}
