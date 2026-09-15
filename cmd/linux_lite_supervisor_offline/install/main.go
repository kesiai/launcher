package main

import (
	"fmt"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/linux/arm64"
	"kesi/launcher/pkg/config"
	"log"
	"os"
	"os/exec"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// 窗口引用：服务方法与托盘菜单都需要操作这些窗口，故提升为包级变量。
var (
	launcherWindow *application.WebviewWindow
	systemWindow   *application.WebviewWindow
	opsWindow      *application.WebviewWindow
)

// closeConfirming 关闭确认框展示中，防止重复弹窗。
var closeConfirming bool

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 安装进度通过 "install:progress" 事件推送 InstallProgress。
	application.RegisterEvent[install.InstallProgress]("install:progress")
}

func main() {
	// 安装需要写 /opt、useradd、装 systemd 服务 —— 必须 root。
	// 双击启动无 root：经 pkexec 自提权重启（弹图形密码框），保持 DISPLAY 等环境传递 GUI。
	if err := ensureRoot(); err != nil {
		log.Fatal(err)
	}

	// 注入窗口/卸载钩子：服务层（internal/install）通过钩子调用 main 包的窗口管理。
	install.SetEnterSystemFn(EnterSystem)
	install.SetOpenOpsFn(OpenOpsConsole)
	install.SetUninstallFn(UninstallSystem)

	app := application.New(application.Options{
		Name:        "KESI Launcher",
		Description: "KESI 系统启动器：检查系统安装状态，直达系统页面或引导安装",
		Services: []application.Service{
			application.NewService(install.NewLauncherService(linux_arm64.NewLinuxLiteOfflineService())),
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
		Title:  "企业级 IoT AI 综合管理平台",
		Width:  640,
		Height: 720,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})
	// 关闭启动器窗口 → 弹窗确认后隐藏到托盘（应用保持运行，不退出）。
	// 确认（是）→ 隐藏到托盘；取消（否）→ 保持窗口打开。
	launcherWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		if closeConfirming {
			return
		}
		closeConfirming = true
		defer func() { closeConfirming = false }()

		// 原生确认框：按钮由系统按区域设置本地化显示（中文系统为「是/否」），
		// 回调按 "Yes"/"No" 标签匹配（Wails MessageBox 约定）。
		dlg := app.Dialog.Question().
			SetTitle("关闭窗口").
			SetMessage("关闭窗口后, 不会停止平台服务. 可从托盘重新打开该窗口").
			AttachToWindow(launcherWindow)
		dlg.AddButton("Yes").OnClick(func() {
			launcherWindow.Hide()
		})
		dlg.AddButton("No")
		dlg.Show()
	})

	// 系统窗口：以【顶层页面】直接加载系统地址，默认隐藏。
	// 注意：必须是顶层加载而不是 iframe —— 顶层属于 first-party 上下文，
	// localStorage / cookies 等才能持久化（跨源 iframe 会被 WebKit 当第三方数据清除）。
	systemWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            config.SystemName,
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
		Title:            config.OpsName,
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
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	// 安装成功后, 进入系统
	if err := EnterSystem(); err != nil {
		log.Fatal(err)
	}
}

// ensureRoot 非 root 时经 pkexec 以 root 重启自身（双击运行场景的图形提权）。
// 已是 root（终端 sudo / 已提权重启）则直接返回。
func ensureRoot() error {
	if os.Geteuid() == 0 {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位自身可执行文件失败: %w", err)
	}

	// pkexec 弹图形密码框；-u root 明确目标用户。
	// 传递 XDG_RUNTIME_DIR/DBUS 会话变量，root 会话内 GUI/Wayland-PulseAudio 可用；
	// X11 下 root 需要读用户 xauth —— 用 xhost 授权（多数桌面发行版 pkexec 已处理）。
	cmd := exec.Command("pkexec", "--disable-internal-agent", "-u", "root", exe)
	cmd.Env = append(os.Environ(),
		"PKEXEC_UID="+fmt.Sprint(os.Getuid()),
	)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("需要 root 权限运行安装（pkexec 提权失败: %w）", err)
	}
	// 提权后的实例接管流程，本实例退出。
	os.Exit(0)
	return nil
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

// UninstallSystem Linux 暂未落地安装状态检测/从启动器内启动卸载（区别于 Windows 走注册表 +
// 安装目录下 Uninstall.exe）。卸载流程由同 variant 的独立卸载器（cmd/<variant>/uninstall）
// 负责，此处仅作占位。
func UninstallSystem() (install.InstallResult, error) {
	return install.InstallResult{
		Success: false,
		Message: "Linux 暂不支持从启动器内卸载，请直接运行安装目录下的 uninstall",
	}, nil
}
