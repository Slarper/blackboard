package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"
)

const (
	// 端口被其他程序占用时，最多顺延 20 个端口（即从起始端口起共尝试 21 个）。
	maxPortShift = 20

	probeTimeout = 600 * time.Millisecond
)

// probeClient 直接访问本机地址，不走环境变量里的 HTTP 代理。
var probeClient = &http.Client{
	Timeout: probeTimeout,
	Transport: &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// acquireListener 在 127.0.0.1 上获取监听器。
//
//   - startPort == 0：交给系统分配空闲端口；
//   - 端口被占用时探测 /api/health：确认是 Blackboard 就返回 existingPort，
//     调用方只需打开浏览器并退出（单实例）；
//   - 否则顺延端口，最多顺延 maxPortShift 个。
func acquireListener(startPort int) (listener net.Listener, port, existingPort int, err error) {
	if startPort == 0 {
		ln, listenErr := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", "0"))
		if listenErr != nil {
			return nil, 0, 0, listenErr
		}
		return ln, listenerPort(ln), 0, nil
	}

	var lastErr error
	lastCandidate := startPort
	for shift := 0; shift <= maxPortShift; shift++ {
		candidate := startPort + shift
		if candidate > 65535 {
			break
		}
		lastCandidate = candidate
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(candidate))
		ln, listenErr := net.Listen("tcp4", addr)
		if listenErr == nil {
			return ln, listenerPort(ln), 0, nil
		}
		lastErr = listenErr

		// 端口已占用：先确认是不是另一个 Blackboard 实例。
		if probeBlackboard(candidate) {
			return nil, 0, candidate, nil
		}
		if shift < maxPortShift {
			log.Printf("端口 %d 已被其他程序占用，尝试下一个端口", candidate)
		}
	}

	if lastErr == nil {
		lastErr = errors.New("没有可用的监听端口")
	}
	return nil, 0, 0, fmt.Errorf("端口 %d 至 %d 均不可用：%w", startPort, lastCandidate, lastErr)
}

// listenerPort 从实际监听的地址取端口（startPort=0 时由系统分配）。
func listenerPort(ln net.Listener) int {
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		return tcp.Port
	}
	return 0
}

// probeBlackboard 通过 /api/health 判断指定端口是否是 Blackboard 实例。
// 连接类错误会短暂重试，以容忍另一个实例刚刚启动、服务端尚未就绪的瞬间；
// 请求超时则直接视为“不是 Blackboard”，避免被不响应 HTTP 的服务拖慢端口探测。
func probeBlackboard(port int) bool {
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/api/health"
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := probeClient.Get(url)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return false
			}
			if attempt == 2 {
				return false
			}
			time.Sleep(120 * time.Millisecond)
			continue
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false
		}
		var health healthResponse
		if json.Unmarshal(body, &health) != nil {
			return false
		}
		return health.App == appName
	}
	return false
}
