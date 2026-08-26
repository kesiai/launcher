package main

import (
	"embed"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// Wails 使用 Go 的 embed 包把前端产物嵌入二进制。
// frontend/dist 下的所有文件都会被嵌入并交给前端使用。

//go:embed all:frontend/dist
var assets embed.FS

// 窗口引用：服务方法与托盘菜单都需要操作这两个窗口，故提升为包级变量。
var (
	launcherWindow *application.WebviewWindow
	systemWindow   *application.WebviewWindow
)

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	application.RegisterEvent[InstallProgress]("install:progress")
	application.RegisterEvent[InstallProgress]("uninstall:progress")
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

	// 启动器窗口（应用自身 UI）
	launcherWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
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
	// 关闭启动器窗口 → 隐藏到托盘（应用保持运行，不退出）
	launcherWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		launcherWindow.Hide()
	})

	// 系统窗口：以【顶层页面】直接加载系统地址，默认隐藏。
	// 注意：必须是顶层加载而不是 iframe —— 顶层属于 first-party 上下文，
	// localStorage / cookies 等才能持久化（跨源 iframe 会被 WebKit 当第三方数据清除）。
	systemWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            SystemName,
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        640,
		Hidden:           true,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              SystemURL,
	})
	// 关闭系统窗口 → 不退出应用，回到启动器
	systemWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		systemWindow.Hide()
		launcherWindow.Show()
		launcherWindow.Focus()
	})

	// 运维窗口：以【顶层页面】直接加载运维地址（端口 13030），默认隐藏。
	opsWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            SystemName + " 运维",
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        640,
		Hidden:           true,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              OpsURL,
	})
	// 关闭运维窗口 → 不退出应用，回到启动器
	opsWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		opsWindow.Hide()
		launcherWindow.Show()
		launcherWindow.Focus()
	})

	setupSystemTray(app)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// setupSystemTray 注册菜单栏（状态栏）托盘图标。
// 系统页面是全屏窗口（无地址栏、无顶栏），"返回启动器 / 刷新系统 / 退出" 都在托盘菜单里。
func setupSystemTray(app *application.App) {
	tray := app.SystemTray.New()
	tray.SetTooltip("KESI Launcher")
	if runtime.GOOS == "darwin" {
		// macOS 菜单栏使用模板图标（自动适配深浅色）
		tray.SetTemplateIcon(icons.SystrayMacTemplate)
	}

	menu := app.NewMenu()
	menu.Add("返回启动器").OnClick(func(ctx *application.Context) {
		_ = BackToLauncher()
	})
	menu.Add("刷新系统").OnClick(func(ctx *application.Context) {
		_ = ReloadSystem()
	})
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(ctx *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)
}
