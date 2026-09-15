package main

import (
	"fmt"
	"kesi/launcher/internal/appicon"
	"kesi/launcher/internal/uninstall"
	uninstall_linux "kesi/launcher/internal/uninstall/linux"
	"log"
	"os"
	"os/exec"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() {
	// 注册自定义事件：绑定生成器会为已注册事件生成强类型 TS 定义。
	// 卸载进度通过 "uninstall:progress" 事件推送 UninstallProgress。
	application.RegisterEvent[uninstall.UninstallProgress]("uninstall:progress")
}

func main() {
	// 卸载要停 systemd 服务、删 /opt 安装目录 —— 必须 root。
	// 双击启动无 root：经 pkexec 自提权重启（弹图形密码框）。
	if err := ensureRoot(); err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        "KESI Uninstaller",
		Description: "KESI 系统卸载程序",
		Icon:        appicon.Icon,
		Services: []application.Service{
			application.NewService(uninstall.NewLauncherService(uninstall_linux.NewLinuxUninstallService())),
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
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// ensureRoot 非 root 时经 pkexec 以 root 重启自身（双击运行场景的图形提权）。
// 与 install 入口同款实现（卸载器作为独立二进制内嵌分发，不便共享内部包，保持两份）。
func ensureRoot() error {
	if os.Geteuid() == 0 {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位自身可执行文件失败: %w", err)
	}

	cmd := exec.Command("pkexec", "--disable-internal-agent", "-u", "root", exe)
	cmd.Env = append(os.Environ(),
		"PKEXEC_UID="+fmt.Sprint(os.Getuid()),
	)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("需要 root 权限运行卸载（pkexec 提权失败: %w）", err)
	}
	// 提权后的实例接管流程，本实例退出。
	os.Exit(0)
	return nil
}
