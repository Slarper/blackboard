//go:build !windows

package main

import (
	"fmt"
	"os"
)

// showErrorDialog 在非 Windows 系统上退化为 stderr 输出。
func showErrorDialog(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
