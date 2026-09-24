//go:build windows

package lite

import (
	"context"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/common"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"time"
)

var _ install.InstallService = (*windowsOnlineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*preparePackageStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewWindowsLiteOnlineService() install.InstallService {
	return &windowsOnlineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			&common.PrepareOnlinePackageStep{
				DataFilename:   "data.zip",
				LibVersion:     "v1.0.0",
				LibFilename:    "lib.zip",
				AppendLiteMode: true,
			},
			&initServiceStep{},
			&releaseUninstallerStep{},
			&registryStep{},
		},
	}
}

type windowsOnlineInstallService struct {
	// serviceControl 提供服务启停能力（install.ServiceController）
	serviceControl
	steps []task.Step
}

func (s *windowsOnlineInstallService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       "C:\\kesi",
		DisableSelectInstallPath: false,
	}
}

func (s *windowsOnlineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *windowsOnlineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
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

func (s *windowsOnlineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *windowsOnlineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
