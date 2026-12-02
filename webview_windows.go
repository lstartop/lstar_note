//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const webview2Client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// webView2Available checks the EdgeUpdate registry keys for a WebView2 runtime.
func webView2Available() bool {
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + webview2Client},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + webview2Client},
		{registry.CURRENT_USER, `SOFTWARE\` + webview2Client},
	}
	for _, item := range keys {
		k, err := registry.OpenKey(item.root, item.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		version, _, verr := k.GetStringValue("pv")
		k.Close()
		if verr == nil && version != "" && version != "0.0.0.0" {
			return true
		}
	}
	return false
}

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	procMsgBox = user32.NewProc("MessageBoxW")
)

// showWebView2Hint shows a native dialog pointing at the official download page.
func showWebView2Hint() {
	text := "Lstar Note 需要 Microsoft Edge WebView2 运行时。\n\n请前往以下地址下载安装后重新打开应用：\nhttps://developer.microsoft.com/microsoft-edge/webview2/"
	title := "缺少 WebView2 运行时"
	textPtr, _ := syscall.UTF16PtrFromString(text)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	const mbIconWarning = 0x00000030
	procMsgBox.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), mbIconWarning)
}
