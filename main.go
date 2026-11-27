package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"protocol-simulator/config"
	"protocol-simulator/jt808"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed frontend
var assets embed.FS

const (
	configFilename = "config.yaml"
	appTitle       = "GPS 定位协议模拟器"
)

// App 提供桌面界面使用的配置接口。
type App struct {
	configPath   string
	updateMu     sync.Mutex
	updatesReady bool
	mu           sync.Mutex
	cfg          config.Config
	desktop      *application.App
	cancel       context.CancelFunc
}

// GetConfig 返回当前配置。
func (a *App) GetConfig() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SaveConfig 保存界面提交的设置。
func (a *App) SaveConfig(cfg config.Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg.Window = a.cfg.Window
	if err := config.Save(a.configPath, cfg); err != nil {
		return err
	}
	a.cfg = cfg
	return nil
}

// Start 启动一个 JT808 TCP 会话。
func (a *App) Start() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		return fmt.Errorf("会话已启动或正在停止")
	}
	ctx, cancel := context.WithCancel(a.desktop.Context())
	a.cancel = cancel
	cfg := a.cfg
	go func() {
		defer cancel()
		writeLog := func(text string) { a.desktop.Event.Emit("jt808:log", text) }
		if err := jt808.Run(ctx, cfg, a.GetConfig, writeLog); err != nil && ctx.Err() == nil {
			writeLog(err.Error())
		}
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		a.desktop.Event.Emit("jt808:stopped")
	}()
	return nil
}

// Stop 取消正在进行的连接或会话。
func (a *App) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

func main() {
	configPath := configFilename
	if runtime.GOOS == "windows" {
		executable, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		configPath = filepath.Join(filepath.Dir(executable), configFilename)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatal(err)
	}

	frontend, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	service := &App{cfg: cfg, configPath: configPath}
	desktop := application.New(application.Options{
		Name:       appTitle,
		Assets:     application.AssetOptions{Handler: application.BundledAssetFileServer(frontend)},
		Services:   []application.Service{application.NewService(service)},
		OnShutdown: service.Stop,
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	service.desktop = desktop
	if err := service.initUpdater(); err != nil {
		log.Printf("初始化自动更新失败：%v", err)
	}
	desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: appTitle, Width: cfg.Window.Width, Height: cfg.Window.Height, URL: "/",
	})
	if err := desktop.Run(); err != nil {
		log.Fatalf("启动窗口失败：%v", err)
	}
}
