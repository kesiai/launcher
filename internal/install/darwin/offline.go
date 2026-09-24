package darwin

import (
	"context"
	"os"
	"time"

	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
)

// darwinPortableService 是 macOS 便携 .app 模式的启动器服务实现。
//
// .app 包即安装产物：载荷（lib/、data/）随包分发在 Contents/MacOS 下，
// 没有传统安装过程 —— 打开即按初始化状态分流：
//
//   - 未初始化（Macos 目录下无非空 credentials.txt）→ 前端显示安装引导
//     界面，由用户触发初始化（InfluxDB 等，见 steps.go）
//   - 已初始化 → 前端直接显示"安装完成"界面，服务由
//     EnsureServicesRunning（run_services.go）在后台自动拉起
var _ install.InstallService = (*darwinOfflinePortableService)(nil)

// NewDarwinOfflineInstallService 返回 macOS 便携模式的 InstallService。
func NewDarwinOfflineInstallService() install.InstallService {
	return &darwinOfflinePortableService{
		steps: []task.Step{
			&envCheckStep{},
			&initServiceStep{},
			&startServiceStep{},
		},
	}
}

type darwinOfflinePortableService struct {
	// serviceControl 提供服务启停能力（install.ServiceController）
	serviceControl
	steps []task.Step
}

// GetConfig 便携模式安装目标固定为应用根目录（.app 的 Contents/MacOS），
// 没有路径选择，也没有卸载器（.app 拖入废纸篓即"卸载"）。
func (s *darwinOfflinePortableService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       AppRoot(),
		DisableSelectInstallPath: true,
		DisableUninstall:         true,
	}
}

func (s *darwinOfflinePortableService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

// CheckInstallation 以 MacOS 目录下的 credentials.txt 判断是否已初始化：
// 凭证是初始化流程的最后一步写入的，凭证存在且非空即代表配置替换、
// InfluxDB 初始化全部完成。
func (s *darwinOfflinePortableService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
	root := AppRoot()
	if !Initialized(root) {
		return install.InstallationStatus{}, nil
	}

	// 凭证文件的修改时间即"安装时间"（前端可能展示）
	installedAt := ""
	if fi, err := os.Stat(credentialsPath(root)); err == nil {
		installedAt = fi.ModTime().Format(time.RFC3339)
	}

	// 注意：这里【不要】拉起服务（EnsureServicesRunning 只在应用启动时由
	// main.go 调用）。前端"停止服务"后会调 CheckInstallation 刷新运行状态，
	// 若此处自动拉起，服务会被立即复活、停止操作形同虚设。

	return install.InstallationStatus{
		Installed:   true,
		Version:     config.SystemVersion,
		InstalledAt: installedAt,
	}, nil
}

func (s *darwinOfflinePortableService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *darwinOfflinePortableService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
