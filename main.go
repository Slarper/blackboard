package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// main 只在启动失败时弹窗（Windows）或打印错误（其他系统），随后退出。
func main() {
	if message := run(); message != "" {
		showErrorDialog("Blackboard 启动失败", message)
		os.Exit(1)
	}
}

func run() string {
	flagSet := flag.NewFlagSet("blackboard", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)

	dataFlag := flagSet.String("data", "", "数据文件路径（默认：用户配置目录/blackboard/blackboard.json）")
	portFlag := flagSet.Int("port", defaultPort, "HTTP 端口（默认 8790；0 表示由系统分配）")
	noBrowserFlag := flagSet.Bool("no-browser", false, "启动后不自动打开浏览器")
	versionFlag := flagSet.Bool("version", false, "显示版本后退出")
	flagSet.Usage = func() {
		fmt.Fprintf(flagSet.Output(), "Blackboard 事项板 %s\n\n用法：%s [选项]\n\n选项：\n",
			appVersion, filepath.Base(os.Args[0]))
		flagSet.PrintDefaults()
	}

	if err := flagSet.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ""
		}
		return fmt.Sprintf("参数错误：%v", err)
	}
	if *versionFlag {
		fmt.Printf("%s %s\n", appName, appVersion)
		return ""
	}
	if flagSet.NArg() > 0 {
		message := fmt.Sprintf("不支持的参数：%s", strings.Join(flagSet.Args(), " "))
		fmt.Fprintln(os.Stderr, message)
		return message
	}
	if *portFlag < 0 || *portFlag > 65535 {
		message := fmt.Sprintf("端口无效：%d（范围 0-65535）", *portFlag)
		fmt.Fprintln(os.Stderr, message)
		return message
	}

	dataPath, err := resolveDataPath(*dataFlag)
	if err != nil {
		return fmt.Sprintf("无法确定数据文件路径：%v", err)
	}

	closeLog, err := setupLogging(filepath.Dir(dataPath))
	if err != nil {
		return fmt.Sprintf("无法初始化日志文件：%v", err)
	}
	defer closeLog()

	log.Printf("Blackboard %s 启动中", appVersion)

	listener, port, existingPort, err := acquireListener(*portFlag)
	if err != nil {
		return startupError("无法启动 HTTP 服务：%v", err)
	}
	if existingPort > 0 {
		// 单实例：同端口已有 Blackboard，只打开浏览器并退出。
		url := fmt.Sprintf("http://127.0.0.1:%d/", existingPort)
		log.Printf("检测到已有 Blackboard 实例：%s", url)
		if !*noBrowserFlag {
			openBrowserOrWarn(url)
		}
		return ""
	}
	defer func() {
		_ = listener.Close()
	}()

	store, err := NewStore(dataPath, seedEmbed)
	if err != nil {
		return startupError("初始化数据失败（%s）：%v", dataPath, err)
	}

	server := NewServer(store, dataPath, port)
	httpServer := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- httpServer.Serve(listener)
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	log.Printf("已启动：%s（数据文件：%s）", url, dataPath)
	if !*noBrowserFlag {
		go openBrowserOrWarn(url)
	}

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signalCh)

	select {
	case sig := <-signalCh:
		log.Printf("收到退出信号（%v），开始优雅关闭", sig)
	case <-server.ShutdownRequested():
		log.Printf("收到 /api/shutdown 请求，开始优雅关闭")
	case serveErr := <-serveDone:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return startupError("HTTP 服务异常退出：%v", serveErr)
		}
		return ""
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭未在 5 秒内完成：%v，强制关闭", err)
		_ = httpServer.Close()
	}
	// 等待 Serve 真正返回，确保日志与文件句柄在进程退出前处理完。
	if serveErr := <-serveDone; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		log.Printf("HTTP 服务退出异常：%v", serveErr)
	}
	log.Printf("Blackboard 已退出")
	return ""
}

// resolveDataPath 返回数据文件的绝对路径。默认 os.UserConfigDir()/blackboard/blackboard.json。
func resolveDataPath(flagValue string) (string, error) {
	var dataPath string
	if strings.TrimSpace(flagValue) != "" {
		abs, err := filepath.Abs(flagValue)
		if err != nil {
			return "", err
		}
		dataPath = abs
	} else {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dataPath = filepath.Join(configDir, "blackboard", "blackboard.json")
	}
	// 防止误传目录：--data 必须是文件路径。
	if info, err := os.Stat(dataPath); err == nil && info.IsDir() {
		return "", fmt.Errorf("数据路径是目录，需要文件路径：%s", dataPath)
	}
	return filepath.Clean(dataPath), nil
}

// setupLogging 在数据目录下打开 app.log，并同时输出到 stderr（GUI 构建时只用文件）。
func setupLogging(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	var output io.Writer = logFile
	if runtime.GOOS != "windows" {
		output = io.MultiWriter(logFile, os.Stderr)
	}
	log.SetOutput(output)
	log.SetFlags(log.LstdFlags)
	return func() {
		_ = logFile.Close()
	}, nil
}

// startupError 记录错误并返回给 main 用于弹窗/打印。
func startupError(format string, args ...any) string {
	message := fmt.Sprintf(format, args...)
	log.Print(message)
	return message
}

// openBrowserOrWarn 打开默认浏览器；失败时记录日志并弹窗（Windows）/打印（其他系统）。
func openBrowserOrWarn(url string) {
	if err := openBrowser(url); err != nil {
		message := fmt.Sprintf("无法自动打开浏览器：%v\n请手动访问 %s", err, url)
		log.Print(message)
		showErrorDialog("Blackboard", message)
	}
}
