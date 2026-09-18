//go:build windows

package lite_supervisor

import (
	"context"
	"embed"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"time"
)

//go:embed Package.zip
var packageFile embed.FS

var _ install.InstallService = (*windowsOfflineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewWindowsLiteOfflineService() install.InstallService {
	return &windowsOfflineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			// 准备安装 = 提取安装包 + 解压安装包（合并为一个步骤，两者作为子步骤执行）
			newPreparePackageStep(packageFile),
			&initServiceStep{},
			&releaseUninstallerStep{},
			&registryStep{},
		},
	}
}

type windowsOfflineInstallService struct {
	// serviceControl 提供服务启停能力（install.ServiceController）
	serviceControl
	steps []task.Step
}

func (s *windowsOfflineInstallService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       "C:\\kesi",
		DisableSelectInstallPath: false,
	}
}

func (s *windowsOfflineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *windowsOfflineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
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

func (s *windowsOfflineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *windowsOfflineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
