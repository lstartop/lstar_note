//go:build !windows

package main

// webView2Available is always true outside Windows.
func webView2Available() bool { return true }

// showWebView2Hint is a no-op on non Windows platforms.
func showWebView2Hint() {}
