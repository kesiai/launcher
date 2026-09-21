//go:build windows

package main

import (
	"fmt"
	"kesi/launcher/internal/appicon"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/windows/lite"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/utils"
	"log"
	"os/exec"
	"runtime"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// 窗口引用：服务方法与托盘菜单都需要操作这些窗口，故提升为包级变量。
var (
	launcherWindow *application.WebviewWindow
	systemWindow   *application.WebviewWindow
	opsWindow      *application.WebviewWindow
	tray           *application.SystemTray
)

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 安装进度通过 "install:progress" 事件推送 InstallProgress。
	application.RegisterEvent[install.InstallProgress]("install:progress")
}

func main() {
	// 注入窗口/卸载钩子：服务层（internal/install）通过钩子调用 main 包的窗口管理。
	install.SetEnterSystemFn(EnterSystem)
	install.SetOpenOpsFn(OpenOpsConsole)
	install.SetHideToTrayFn(func() { launcherWindow.Hide() })
	install.SetUninstallFn(UninstallSystem)

	app := application.New(application.Options{
		Name: "KESI",
		// Description 在 New 时固定、事后不可改（语言随后端 SetLocale 才同步），
		// 这里取默认中文文案；窗口标题与托盘菜单可重建，见 applyLocale。
		Description: i18n.T("native.launcher-title"),
		Icon:        appicon.Icon,
		Services: []application.Service{
			application.NewService(install.NewLauncherService(lite.NewWindowsLiteOfflineService())),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(install.Frontend),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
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
	launcherWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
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
	systemWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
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
	opsWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		opsWindow.Hide()
		launcherWindow.Show()
		launcherWindow.Focus()
	})

	setupSystemTray(app)
	// 语言切换：前端启动/手动切换时经 SetLocale 广播 "locale:changed"，
	// 按当前语言重建原生界面文案（窗口/托盘在 SetLocale 之前已按默认中文创建）。
	app.Event.On("locale:changed", func(*application.CustomEvent) { applyLocale() })
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	// 安装成功后, 进入系统
	if err := EnterSystem(); err != nil {
		log.Fatal(err)
	}
}

// setupSystemTray 注册菜单栏（状态栏）托盘图标。
// 系统页面是全屏窗口（无地址栏、无顶栏），"打开窗口 / 刷新系统 / 退出" 都在托盘菜单里；
// 点击托盘图标同样打开启动器窗口。
func setupSystemTray(app *application.App) {
	tray = app.SystemTray.New()
	tray.SetTooltip("KESI Launcher")
	// 托盘图标统一使用应用图标（build/appicon.png，内嵌于 internal/appicon）
	if runtime.GOOS == "darwin" {
		// macOS 菜单栏使用模板图标（自动适配深浅色）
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
	// LauncherService.QuitFromTray（服务独立运行，直接退出）；取消时若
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

// UninstallSystem 启动独立卸载程序（安装目录下的 Uninstall.exe，路径来自注册表），
// 然后退出启动器。卸载流程由同安装方式的独立卸载器（cmd/<variant>/uninstall）完成。
func UninstallSystem() (install.InstallResult, error) {
	registry, err := utils.ReadRegistryInfo()
	if err != nil {
		return install.InstallResult{}, fmt.Errorf("%s", i18n.Tf("err.common.uninstall-info-read-failed", err))
	} else if registry == nil {
		return install.InstallResult{Success: true, Message: i18n.T("native.uninstall-not-needed")}, nil
	}

	uninstallExe := registry.UninstallString
	cmd := exec.Command(uninstallExe)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    false,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	if err := cmd.Start(); err != nil {
		return install.InstallResult{}, fmt.Errorf("%s", i18n.Tf("native.uninstall-launch-failed", err))
	}

	// 卸载器接管后续流程，启动器退出。
	application.Get().Quit()
	return install.InstallResult{
		Success: true,
		Message: i18n.T("native.uninstall-launched"),
	}, nil
}
