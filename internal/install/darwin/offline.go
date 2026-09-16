package darwin

import (
	"context"
	"embed"
	"kesi/launcher/internal/install"
	"kesi/launcher/internal/install/common"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
)

//go:embed Package.zip
var packageFile embed.FS

var _ install.InstallService = (*darwinOfflineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewDarwinLiteOfflineService() install.InstallService {
	return &darwinOfflineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			common.NewUnpackEmbedPackage(packageFile),
			&common.UnpackPackage{},
			&initServiceStep{},
			&releaseUninstallerStep{},
			&registryStep{},
		},
	}
}

type darwinOfflineInstallService struct {
	steps []task.Step
}

func (s *darwinOfflineInstallService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       "/Applications/Kesi",
		DisableSelectInstallPath: false,
	}
}

func (s *darwinOfflineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *darwinOfflineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
	//registry, err := utils.ReadRegistryInfo()
	//if err != nil {
	//	return install.InstallationStatus{}, err
	//} else if registry == nil {
	//	return install.InstallationStatus{}, nil
	//}
	//
	//return install.InstallationStatus{
	//	Installed:   true,
	//	Version:     registry.DisplayVersion,
	//	InstalledAt: registry.InstallAt,
	//	CheckedAt:   time.Now().Format(time.DateTime),
	//	Message:     "",
	//}, nil

	return install.InstallationStatus{}, nil
}

func (s *darwinOfflineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *darwinOfflineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}
