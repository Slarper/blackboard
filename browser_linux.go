//go:build linux

package main

// openBrowser 在 Linux / WSL 上调用 xdg-open。
func openBrowser(url string) error {
	return startCommand("xdg-open", url)
}
