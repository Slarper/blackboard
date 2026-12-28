#!/usr/bin/env bash
# 构建 Linux 单文件可执行程序（WSL / Linux 自测用）。
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p release
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o release/blackboard-linux .
ls -lh release/blackboard-linux
