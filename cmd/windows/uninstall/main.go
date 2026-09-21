//go:build windows

package main

import (
	"kesi/launcher/internal/appicon"
	"kesi/launcher/internal/uninstall"
	"kesi/launcher/internal/uninstall/windows_supervisor"
	"kesi/launcher/pkg/i18n"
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
		Name: "KESI Uninstaller",
		// Description 在 New 时固定、事后不可改（语言随后端 SetLocale 才同步），
		// 这里取默认中文文案；窗口标题可重建，见 applyLocale。
		Description: i18n.T("native.uninstaller-description"),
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
	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            i18n.T("native.launcher-title"),
		Width:            520,
		Height:           720,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
		// 禁止用户拖拽改变窗口大小；尺寸仍由前端按内容自适应调整
		// （SetSize/Maximise 是程序调用，不受 DisableResize 影响）。
		DisableResize: true,
	})
	// 语言切换：卸载界面无手动切换入口，前端启动时按系统语言 SetLocale 一次，
	// 广播 "locale:changed" 后按当前语言刷新窗口标题（窗口此前按默认中文创建）。
	app.Event.On("locale:changed", func(*application.CustomEvent) {
		mainWindow.SetTitle(i18n.T("native.launcher-title"))
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
