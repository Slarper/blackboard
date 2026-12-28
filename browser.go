package main

import "os/exec"

// startCommand 启动外部程序后立即返回，并在后台回收子进程。
// 打开浏览器不依赖它的退出码，避免卡住服务启动。
func startCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
