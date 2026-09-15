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

var _ install.InstallService = (*darwinOnlineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewDarwinLiteOnlineService() install.InstallService {
	return &darwinOnlineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			&common.DownloadSetupPackage{},
			&common.UnpackPackage{},
			&initServiceStep{},
			&releaseUninstallerStep{},
			&registryStep{},
		},
	}
}

type darwinOnlineInstallService struct {
	steps []task.Step
}

func (s *darwinOnlineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *darwinOnlineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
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

func (s *darwinOnlineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *darwinOnlineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
