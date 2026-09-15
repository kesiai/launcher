package linux_arm64

import (
	"context"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/common"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
)

var _ install.InstallService = (*linuxOnlineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)

func NewLinuxLiteOnlineService() install.InstallService {
	return &linuxOnlineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			&common.DownloadSetupPackage{},
			&common.UnpackPackage{},
			&initServiceStep{},
			&releaseUninstallerStep{},
		},
	}
}

type linuxOnlineInstallService struct {
	steps []task.Step
}

func (s *linuxOnlineInstallService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       "/opt/kesi",
		DisableSelectInstallPath: false,
	}
}

func (s *linuxOnlineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

// CheckInstallation Linux 平台安装状态检测暂未落地（区别于 Windows 用注册表）。
// 一律返回未安装，交由前端引导安装。
func (s *linuxOnlineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
	return install.InstallationStatus{}, nil
}

func (s *linuxOnlineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *linuxOnlineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
