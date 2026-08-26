package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails 使用 Go 的 embed 包把前端产物嵌入二进制。
// frontend/dist 下的所有文件都会被嵌入并交给前端使用。

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 安装进度通过 "install:progress" 事件推送 InstallProgress。
	application.RegisterEvent[InstallProgress]("install:progress")
}

func main() {
	app := application.New(application.Options{
		Name:        "KESI Launcher",
		Description: "KESI 系统启动器：检查系统安装状态，直达系统页面或引导安装",
		Services: []application.Service{
			application.NewService(&LauncherService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "KESI Launcher",
		Width:     1000,
		Height:    680,
		MinWidth:  860,
		MinHeight: 600,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
