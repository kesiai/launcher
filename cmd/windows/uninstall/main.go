//go:build windows

package main

import (
	"kesi/launcher/internal/appicon"
	"kesi/launcher/internal/uninstall"
	"kesi/launcher/internal/uninstall/windows_supervisor"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 卸载进度通过 "uninstall:progress" 事件推送 UninstallProgress。
	application.RegisterEvent[uninstall.UninstallProgress]("uninstall:progress")
}

func main() {
	app := application.New(application.Options{
		Name:        "KESI Uninstaller",
		Description: "KESI 系统卸载程序",
		Icon:        appicon.Icon,
		Services: []application.Service{
			application.NewService(uninstall.NewLauncherService(windows_supervisor.NewWindowsService())),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(uninstall.Frontend),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// 窗口大小由前端按内容自适应调整（internal/uninstall/assets/src/fit-window.ts），初始尺寸仅占位。
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "企业级 IoT AI 综合管理平台",
		Width:            520,
		Height:           720,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
		// 禁止用户拖拽改变窗口大小；尺寸仍由前端按内容自适应调整
		// （SetSize/Maximise 是程序调用，不受 DisableResize 影响）。
		DisableResize: true,
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
