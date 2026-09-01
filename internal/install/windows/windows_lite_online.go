//go:build windows

package windows

import (
	"context"
	"fmt"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/common"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

var _ install.InstallService = (*windowsInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewWindowsLiteOnlineService() install.InstallService {
	return &windowsInstallService{}
}

type windowsInstallService struct{}

func (s *windowsInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *windowsInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
	registry, err := utils.ReadRegistryInfo()
	if err != nil {
		return install.InstallationStatus{}, err
	} else if registry == nil {
		return install.InstallationStatus{}, nil
	}

	return install.InstallationStatus{
		Installed:   true,
		Version:     registry.DisplayVersion,
		InstalledAt: registry.InstallAt,
		CheckedAt:   time.Now().Format(time.DateTime),
		Message:     "",
	}, nil
}

func (s *windowsInstallService) GetSteps(_ context.Context) []install.InstallStep {
	return []install.InstallStep{
		{
			ID:    "env-check",
			Title: "环境检查",
		},
		{
			ID:    "download",
			Title: "下载安装包",
		},
		{
			ID:    "unpack",
			Title: "解压安装包",
		},
		{
			ID:    "init-service",
			Title: "初始化服务",
		},
		{
			ID:    "registry",
			Title: "写入注册表",
		},
	}
}

func (s *windowsInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, []task.Step{
		&envCheckStep{},
		&common.DownloadSetupPackage{},
		&common.UnpackPackage{},
		&initServiceStep{},
		&registryStep{},
	})
}

type envCheckStep struct {
}

func (e *envCheckStep) Name() string {
	return "env-check"
}
func (e *envCheckStep) Title() string {
	return "运行环境检查"
}

func (e *envCheckStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (e *envCheckStep) Before(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	if _, err := os.Stat(configs.Path); err == nil {
		entries, err := os.ReadDir(configs.Path)
		if err != nil {
			return fmt.Errorf("检查安装目录失败, %+v", err)
		} else if len(entries) > 0 {
			return fmt.Errorf("安装目录不是空目录, 无法安装")
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(configs.Path, 0755); err != nil {
			return fmt.Errorf("安装目录不存在, 创建目录失败, %+v", err)
		}
	}

	progress.OnProgress(ctx, e, "端口检测", 0.2)

	// 端口检查: 3030, 13030, 5432, 6379, 1883, 9224, 8086
	ports := []uint16{3030, 13030, 5432, 6379, 1883, 9224, 8086}
	portPercent := 0.8 / float64(len(ports))
	for i, port := range ports {
		if v, err := utils.CheckIfPortUsed("tcp", port); err != nil {
			return fmt.Errorf("检测端口 %d 是否被占用失败, %+v", port, err)
		} else if v {
			return fmt.Errorf("端口 %d 已经占用", port)
		}
		slog.Info(fmt.Sprintf("环境检测: 检测端口 %d 是否可用, 通过", port))
		progress.OnProgress(ctx, e, "端口检测", 0.2+float64(i)*portPercent)
		time.Sleep(100 * time.Millisecond)
	}

	progress.OnProgress(ctx, e, "端口检测", 1)

	return nil
}

func (e *envCheckStep) After(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Finally(ctx context.Context, success bool) {

}

type initServiceStep struct {
}

func (i *initServiceStep) Name() string {
	return "init-service"
}

func (i *initServiceStep) Title() string {
	return "初始化服务"
}

func (i *initServiceStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (i *initServiceStep) Before(ctx context.Context) error {
	return nil
}

func (i *initServiceStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	cred, err := InitServices(ctx, i, configs.Path, progress)
	if err != nil {
		return err
	}
	_ = cred
	return nil
}

func (i *initServiceStep) After(ctx context.Context) error {
	return nil
}

func (i *initServiceStep) Finally(ctx context.Context, success bool) {

}

// 写入注册表
type registryStep struct{}

func (r *registryStep) Name() string {
	return "registry"
}

func (r *registryStep) Title() string {
	return "写入注册表"
}

func (r *registryStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (r *registryStep) Before(ctx context.Context) error {
	return nil
}

func (r *registryStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	registry := utils.RegistryInfo{
		DisplayName:     config.SystemName,
		DisplayVersion:  config.SystemVersion,
		SystemType:      "Lite",
		Publisher:       "Kesi",
		InstallAt:       time.Now().Format(time.DateTime),
		UninstallString: filepath.Join(configs.Path, "Uninstall.exe"),
	}
	
	if err := utils.WriteRegistryInfo(registry); err != nil {
		return err
	}

	slog.Info("写入注册表: 完成")

	return nil
}

func (r *registryStep) After(ctx context.Context) error {
	return nil
}

func (r *registryStep) Finally(ctx context.Context, success bool) {

}
