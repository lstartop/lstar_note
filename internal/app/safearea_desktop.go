//go:build !android

package app

// platformSafeArea reports zero insets on desktop platforms.
func platformSafeArea() (Insets, error) {
	return Insets{}, nil
}
