#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# 与 Wails v3.1.0 原生对象文件的 macOS 部署目标保持一致。
exec env CGO_ENABLED=1 go run -ldflags '-extldflags=-mmacosx-version-min=15.0' .
