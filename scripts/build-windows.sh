#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
wails=$(command -v wails3 || true)
if [ -z "$wails" ]; then
  gobin=$(go env GOBIN)
  wails=${gobin:-$(go env GOPATH)/bin}/wails3
fi
if [ ! -x "$wails" ]; then
  printf '%s\n' '找不到 wails3，无法生成 Windows 图标资源。' >&2
  exit 1
fi

resource=wails_icon_windows_amd64.syso
if [ -e "$resource" ]; then
  printf '%s\n' "资源文件已存在：$resource" >&2
  exit 1
fi
trap 'rm -f "$resource"' EXIT
"$wails" generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/app.manifest -out "$resource"

output=bin/windows-amd64
mkdir -p "$output"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -ldflags "-H=windowsgui -X main.appVersion=${APP_VERSION:-dev}" \
  -o "$output/protocol-simulator.exe" .
