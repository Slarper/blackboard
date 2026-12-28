#!/usr/bin/env bash
# 交叉编译 Windows 单文件 exe（内嵌 web/ 与 seed JSON）。
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p release
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o release/blackboard.exe .
ls -lh release/blackboard.exe
