# GPS 定位协议模拟器

基于 Go 和 Wails v3 的桌面工具，用于联调 JT808-2013 定位协议。支持 TCP 注册与鉴权、心跳、定时位置上报、状态与告警位、十六进制附加信息，以及终端式收发日志。

## Windows 使用

从 [GitHub Releases](https://github.com/minjieguo/gps-protocol-simulator/releases) 下载 `protocol-simulator-windows-amd64.zip`，解压到有写权限的目录后运行 `protocol-simulator.exe`。界面需要 Microsoft Edge WebView2 Runtime。

首次启动会在程序同目录生成 `config.yaml`。填写服务器 IP、端口和设备号，按需修改注册、位置和附加信息，再点击「启动」。已保存的位置、状态、告警和附加项将在后续位置上报中生效。配置可能包含明文鉴权码，请勿提交到公开仓库。

## 本地开发

需要 `go.mod` 指定的 Go 版本。macOS 另需 Xcode Command Line Tools，当前启动脚本的最低运行目标为 macOS 15.0：

```sh
./scripts/dev-mac.sh
```

本地构建 Windows x64：

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
./scripts/build-windows.sh
```

产物位于 `bin/windows-amd64/`。本地构建默认使用 `dev` 版本，不检查更新。

## 发布与自动更新

`.github/workflows/release.yml` 在主分支和拉取请求上检查 Windows 构建。把要发布的提交推送到 `origin/main` 后，运行：

```sh
./scripts/tag-release.sh v0.1.0
git push origin v0.1.0
```

工作流会注入版本号，发布 Windows x64 ZIP 和 `SHA256SUMS`。ZIP 只包含程序，不包含用户配置。

正式发布的 Windows x64 应用会在启动后通过 Wails Updater 后台检查本仓库的正式 Release。发现新版时，用户可选择「更新并重启」，程序会自动下载、校验、关闭 JT808 会话并重启。当前使用 SHA-256 校验，不提供独立的发布签名。没有更新功能的旧版需先手动换成支持自动更新的版本。

## 许可证

见 [LICENSE](LICENSE)。
