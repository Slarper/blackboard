//go:build windows

package main

// openBrowser 在 Windows 上优先使用题目要求的 rundll32 文件协议处理器。
func openBrowser(url string) error {
	return startCommand("rundll32", "url.dll,FileProtocolHandler", url)
}
