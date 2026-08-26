package main

import (
	"embed"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// Wails 使用 Go 的 embed 包把前端产物嵌入二进制。
// frontend/dist 下的所有文件都会被嵌入并交给前端使用。

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 安装进度通过 "install:progress" 事件推送 InstallProgress。
	application.RegisterEvent[InstallProgress]("install:progress")
	// 托盘菜单事件（无数据）：
	//   launcher:home  → 返回启动器界面
	//   system:reload  → 刷新系统页面
	application.RegisterEvent[application.Void]("launcher:home")
	application.RegisterEvent[application.Void]("system:reload")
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

	setupSystemTray(app)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// setupSystemTray 注册菜单栏（状态栏）托盘图标：
// 系统页面为全屏展示（无任何应用内顶栏），"返回启动器 / 刷新系统 / 退出" 都放在托盘菜单里。
func setupSystemTray(app *application.App) {
	tray := app.SystemTray.New()
	tray.SetTooltip("KESI Launcher")
	if runtime.GOOS == "darwin" {
		// macOS 菜单栏使用模板图标（自动适配深浅色）
		tray.SetTemplateIcon(icons.SystrayMacTemplate)
	}

	menu := app.NewMenu()
	menu.Add("返回启动器").OnClick(func(ctx *application.Context) {
		app.Event.Emit("launcher:home")
	})
	menu.Add("刷新系统").OnClick(func(ctx *application.Context) {
		app.Event.Emit("system:reload")
	})
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(ctx *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)
}
