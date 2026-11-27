package main

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// GitHub Actions 在发布构建时写入正式版本；本地调试不检查更新。
var appVersion = "dev"

func (a *App) initUpdater() error {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || appVersion == "dev" {
		return nil
	}
	provider, err := github.New(github.Config{
		Repository:    "minjieguo/gps-protocol-simulator",
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		return err
	}
	if err := a.desktop.Updater.Init(updater.Config{
		CurrentVersion: appVersion,
		Providers:      []updater.Provider{provider},
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}
	a.updatesReady = true
	return nil
}

// CheckUpdate 检查 GitHub 上是否有适用于当前程序的正式版本。
func (a *App) CheckUpdate() (*updater.Release, error) {
	if !a.updatesReady {
		return nil, nil
	}
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	ctx, cancel := context.WithTimeout(a.desktop.Context(), 20*time.Second)
	defer cancel()
	return a.desktop.Updater.Check(ctx)
}

// ApplyUpdate 下载并校验已发现的更新，然后启动更新助手并重启。
func (a *App) ApplyUpdate() error {
	if !a.updatesReady {
		return fmt.Errorf("当前构建不支持自动更新")
	}
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	ctx, cancel := context.WithTimeout(a.desktop.Context(), 5*time.Minute)
	defer cancel()
	if err := a.desktop.Updater.DownloadAndInstall(ctx); err != nil {
		return err
	}
	// Restart 触发正常关闭流程，OnShutdown 会停止 JT808 会话。
	return a.desktop.Updater.Restart(ctx)
}
