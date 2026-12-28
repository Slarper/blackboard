//go:build darwin

package main

// openBrowser 在 macOS 上调用 open。
func openBrowser(url string) error {
	return startCommand("open", url)
}
