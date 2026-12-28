//go:build !windows && !linux && !darwin

package main

import "fmt"

// openBrowser 在没有已知浏览器启动命令的系统上返回错误，由调用方提示手动访问。
func openBrowser(url string) error {
	return fmt.Errorf("当前系统不支持自动打开浏览器，请手动访问 %s", url)
}
