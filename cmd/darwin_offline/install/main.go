package main

import (
	"kesi/launcher/internal/appicon"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/darwin"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/i18n"
	"log"
	"runtime"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// 便携 .app 模式：.app 包即安装产物（载荷 lib/、data/ 随包分发在
// Contents/MacOS 下），没有安装过程 —— 启动器打开即进入"已安装"界面，
// supervisor / operation 两个服务在后台自动拉起（无需提权）。

// 窗口引用：服务方法与托盘菜单都需要操作这些窗口，故提升为包级变量。
var (
	launcherWindow *application.WebviewWindow
	systemWindow   *application.WebviewWindow
	opsWindow      *application.WebviewWindow
	tray           *application.SystemTray
)

// quitAllowed 退出放行标志（单向闩锁）：ShouldQuit 默认拦截 Dock 菜单"退出"/
// Cmd+Q 的 terminate 并弹确认组件；确认链路（QuitApp/QuitFromTray）经
// SetAllowQuitFn 置位后，下一次 terminate 不再拦截、直接放行退出。
var quitAllowed atomic.Bool

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 安装进度通过 "install:progress" 事件推送 InstallProgress。
	application.RegisterEvent[install.InstallProgress]("install:progress")
}

func main() {
	// 注入窗口钩子：服务层（internal/install）通过钩子调用 main 包的窗口管理。
	install.SetEnterSystemFn(EnterSystem)
	install.SetOpenOpsFn(OpenOpsConsole)
	install.SetHideToTrayFn(func() { launcherWindow.Hide() })
	// 确认后的退出（QuitApp/QuitFromTray）先放行 ShouldQuit 拦截，见 quitAllowed。
	install.SetAllowQuitFn(func() { quitAllowed.Store(true) })

	app := application.New(application.Options{
		Name: "KESI",
		// Description 在 New 时固定、事后不可改（语言随后端 SetLocale 才同步），
		// 这里取默认中文文案；窗口标题与托盘菜单可重建，见 applyLocale。
		Description: i18n.T("native.launcher-title"),
		Icon:        appicon.Icon,
		Services: []application.Service{
			application.NewService(install.NewLauncherService(darwin.NewDarwinOfflineInstallService())),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(install.Frontend),
		},
		Mac: application.MacOptions{
			// 托盘常驻应用：最后一个窗口关闭时【不要】退出应用。
			// 启动器进程同时负责后台拉起 supervisor / operation 服务，
			// 若在这里退出（macOS 默认行为之外的显式开启），任何绕过关闭
			// 拦截钩子的关闭路径都会连带杀掉平台服务。退出统一走托盘菜单。
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// 真正退出（托盘"退出"/确认后的 Dock 退出/Cmd+Q）时停止平台服务；
		// 隐藏到托盘不触发（OnShutdown 在 wails 生命周期中最先且阻塞执行，
		// 覆盖所有退出路径）。
		OnShutdown: func() {
			if err := darwin.StopPlatformServices(darwin.AppRoot()); err != nil {
				log.Printf("退出时停止平台服务: %v", err)
			}
		},
		// Dock 菜单"退出"/Cmd+Q 走 NSApplication terminate: 路径，不经过窗口
		// 关闭钩子，也不经过托盘菜单 —— 在 ShouldQuit 里拦截：先取消本次退出，
		// 弹出与托盘退出相同的 web 确认组件（"launcher:quit-confirm"，附带确认
		// 前窗口是否可见的标记），确认后前端先 StopServices 再 QuitFromTray：
		// 置位放行标志后 Quit 正式退出。
		// 注意：本回调在主线程同步执行，不能直接调窗口/事件 API（都会经
		// InvokeSync 派回主线程等待执行，死锁），弹窗动作放 goroutine。
		// 强制退出不走 terminate: 路径，系统直接杀进程，无法拦截。
		ShouldQuit: func() bool {
			if quitAllowed.Load() {
				return true
			}
			go func() {
				wasVisible := launcherWindow.IsVisible()
				_ = BackToLauncher()
				application.Get().Event.Emit("launcher:quit-confirm", wasVisible)
			}()
			return false
		},
	})

	// 启动器窗口（应用自身 UI）。
	// 初始尺寸仅占位：窗口大小由前端按内容自适应调整（internal/install/assets/src/fit-window.ts），
	// 不设 Min 约束，避免挡住按内容收缩。
	launcherWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  i18n.T("native.launcher-title"),
		Width:  640,
		Height: 720,
		Mac: application.MacWindow{
			// 不可见标题栏（拖拽区）高度：前端 style.css 的 html.platform-mac
			// 顶部让位与此值对应，改动需两处同步
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
		// 禁止用户拖拽改变窗口大小；尺寸仍由前端按内容自适应调整
		// （SetSize/Maximise 是程序调用，不受 DisableResize 影响）。
		DisableResize: true,
	})
	// 关闭启动器窗口 → 前端弹出 web 确认组件（"launcher:close-confirm" 事件）：
	// 确认 → LauncherService.HideToTray() 隐藏到托盘；取消 → 保持窗口打开。
	registerCloseInterceptor(launcherWindow, func(e *application.WindowEvent) {
		e.Cancel()
		application.Get().Event.Emit("launcher:close-confirm")
	})

	// 系统窗口：以【顶层页面】直接加载系统地址，默认隐藏。
	// 注意：必须是顶层加载而不是 iframe —— 顶层属于 first-party 上下文，
	// localStorage / cookies 等才能持久化（跨源 iframe 会被 WebKit 当第三方数据清除）。
	systemWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            i18n.T("native.system-name"),
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        840,
		Hidden:           true,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              config.SystemURL,
	})
	// 关闭系统窗口 → 不退出应用，回到启动器
	registerCloseInterceptor(systemWindow, func(e *application.WindowEvent) {
		e.Cancel()
		systemWindow.Hide()
		launcherWindow.Show()
		launcherWindow.Focus()
	})

	// 运维管理窗口：同样以【顶层页面】加载运维地址，默认隐藏。
	opsWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            i18n.T("native.ops-name"),
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        840,
		Hidden:           true,
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              config.OpsURL,
	})
	// 关闭运维窗口 → 不退出应用，回到启动器
	registerCloseInterceptor(opsWindow, func(e *application.WindowEvent) {
		e.Cancel()
		opsWindow.Hide()
		launcherWindow.Show()
		launcherWindow.Focus()
	})

	setupSystemTray(app)
	// 语言切换：前端启动/手动切换时经 SetLocale 广播 "locale:changed"，
	// 按当前语言重建原生界面文案（窗口/托盘在 SetLocale 之前已按默认中文创建）。
	app.Event.On("locale:changed", func(*application.CustomEvent) { applyLocale() })

	// 便携模式核心：已初始化（credentials.txt 在）→ 后台自动拉起
	// supervisor / operation；未初始化 → 等待用户在安装引导界面触发初始化
	// （初始化的最后一步同样会拉起服务）。窗口立即显示，不等服务就绪。
	go darwin.EnsureServicesRunning()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// registerCloseInterceptor 同时在通用事件 Common.WindowClosing 与 macOS 原生事件
// Mac.WindowShouldClose 上挂关闭拦截钩子。
//
// 双保险：通用事件由 wails 内部的"平台事件 → 通用事件"映射（监听器）转发而来，
// 若该映射链路失效，只挂通用事件的钩子不会触发，窗口会走默认关闭流程被销毁
// （销毁后无法再打开）。原生钩子不依赖这条映射；两条链路先触发的一方取消事件
// 后另一方不会再派发，因此 handler 每次关闭尝试只会执行一次。
func registerCloseInterceptor(w *application.WebviewWindow, handler func(e *application.WindowEvent)) {
	w.RegisterHook(events.Common.WindowClosing, handler)
	w.RegisterHook(events.Mac.WindowShouldClose, handler)
}

// setupSystemTray 注册菜单栏（状态栏）托盘图标。
// 系统页面是全屏窗口（无地址栏、无顶栏），"打开窗口 / 刷新系统 / 退出" 都在托盘菜单里；
// 点击托盘图标同样打开启动器窗口。
func setupSystemTray(app *application.App) {
	tray = app.SystemTray.New()
	tray.SetTooltip("KESI Launcher")
	// 托盘图标统一使用应用图标（build/appicon.png，内嵌于 internal/appicon）
	if runtime.GOOS == "darwin" {
		// macOS 菜单栏使用模板图标（黑色图形+透明底，自动适配菜单栏深浅色）。
		// 不能传彩色 appicon.Icon：模板模式只用 alpha 通道，会渲染成整块深色。
		tray.SetTemplateIcon(appicon.TemplateIcon)
	} else {
		tray.SetIcon(appicon.Icon)
	}

	// 点击托盘图标 → 打开启动器窗口
	tray.OnClick(func() {
		_ = BackToLauncher()
	})

	tray.SetMenu(buildTrayMenu(app))
}

// buildTrayMenu 按当前语言构建托盘菜单（启动时与语言切换后各构建一次）。
func buildTrayMenu(app *application.App) *application.Menu {
	menu := app.NewMenu()
	menu.Add(i18n.T("native.tray-open")).OnClick(func(ctx *application.Context) {
		_ = BackToLauncher()
	})
	menu.Add(i18n.T("native.tray-reload")).OnClick(func(ctx *application.Context) {
		_ = ReloadSystem()
	})
	menu.AddSeparator()
	// 退出前确认：先显示启动器窗口承载 web 确认组件（"launcher:quit-confirm"
	// 事件，附带确认前窗口是否可见的标记）。用户确认后前端调用
	// LauncherService.QuitFromTray：darwin 先停止平台服务再退出；取消时若
	// 确认前是托盘态（窗口不可见），前端隐藏窗口退回托盘。
	menu.Add(i18n.T("native.tray-quit")).OnClick(func(ctx *application.Context) {
		wasVisible := launcherWindow.IsVisible()
		_ = BackToLauncher()
		application.Get().Event.Emit("launcher:quit-confirm", wasVisible)
	})
	return menu
}

// applyLocale 按当前语言刷新原生界面：窗口标题与托盘菜单。
// 语言由前端启动/手动切换时经 SetLocale 同步（"locale:changed" 事件触发）。
func applyLocale() {
	if launcherWindow != nil {
		launcherWindow.SetTitle(i18n.T("native.launcher-title"))
	}
	if systemWindow != nil {
		systemWindow.SetTitle(i18n.T("native.system-name"))
	}
	if opsWindow != nil {
		opsWindow.SetTitle(i18n.T("native.ops-name"))
	}
	if tray != nil {
		tray.SetMenu(buildTrayMenu(application.Get()))
	}
}

// windows.go —— 启动器窗口与系统窗口的管理。
//
// 系统页面在独立窗口中以【顶层页面】加载（见 main.go），而不是 iframe：
// 顶层加载属于 first-party 上下文，localStorage / cookies / IndexedDB 等
// 由 WKWebView 的持久化数据存储正常保存，重启应用后依然存在；
// 而跨源 iframe 的存储会被 WebKit 的智能防跟踪（ITP）当作第三方数据清除。

// EnterSystem 打开系统窗口（默认最大化，并重新加载页面），隐藏启动器窗口。
func EnterSystem() error {
	if systemWindow == nil {
		return nil
	}
	systemWindow.SetURL(config.SystemURL)
	systemWindow.Show()
	systemWindow.Maximise()
	systemWindow.Focus()
	systemWindow.Reload()
	if launcherWindow != nil {
		launcherWindow.Hide()
	}
	return nil
}

// OpenOpsConsole 打开运维管理窗口（默认最大化，并重新加载页面），隐藏启动器窗口。
func OpenOpsConsole() error {
	if opsWindow == nil {
		return nil
	}
	opsWindow.SetURL(config.OpsURL)
	opsWindow.Show()
	opsWindow.Maximise()
	opsWindow.Focus()
	opsWindow.Reload()
	if launcherWindow != nil {
		launcherWindow.Hide()
	}
	return nil
}

// BackToLauncher 显示启动器窗口，隐藏系统/运维窗口。
func BackToLauncher() error {
	if launcherWindow != nil {
		launcherWindow.Show()
		launcherWindow.Focus()
	}
	if systemWindow != nil {
		systemWindow.Hide()
	}
	if opsWindow != nil {
		opsWindow.Hide()
	}
	return nil
}

// ReloadSystem 重新加载系统窗口页面。
func ReloadSystem() error {
	if systemWindow == nil {
		return nil
	}
	systemWindow.Reload()
	return nil
}
