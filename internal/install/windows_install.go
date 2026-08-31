//go:build windows

package install

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
	"os"
)

var _ task.Step = (*envCheckStep)(nil)
var _ InstallService = (*windowsInstallService)(nil)

func init() {
	Register(func() InstallService {
		return &windowsInstallService{}
	})
}

type windowsInstallService struct{}

func (s *windowsInstallService) GetSystemInfo() (SystemInfo, error) {
	return SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *windowsInstallService) CheckInstallation(ctx context.Context) (InstallationStatus, error) {
	return InstallationStatus{}, nil
}

func (s *windowsInstallService) GetSteps(_ context.Context) []InstallStep {
	return []InstallStep{
		{
			ID:    "env-check",
			Title: "环境检查",
		},
		{
			ID:    "download",
			Title: "下载安装包",
		},
		{
			ID:    "uncompress",
			Title: "解压安装包",
		},
		{
			ID:    "install",
			Title: "安装平台",
		},
	}
}

func (s *windowsInstallService) CreateExecutor(ctx context.Context, configs InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, []task.Step{
		&envCheckStep{},
		&downloadSetupPackage{},
	})
}

type envCheckStep struct {
}

func (e *envCheckStep) Name() string {
	return "env-check"
}
func (e *envCheckStep) Title() string {
	return "正在检查运行环境…"
}

func (e *envCheckStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (e *envCheckStep) Before(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(InstallConfigs)
	if _, err := os.Stat(configs.Path); err == nil {
		entries, err := os.ReadDir(configs.Path)
		if err != nil {
			return fmt.Errorf("检查安装目录失败, %+v", err)
		} else if len(entries) > 0 {
			return fmt.Errorf("安装目录不是空目录, 无法安装")
		}
		return nil
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(configs.Path, 0755); err != nil {
			return fmt.Errorf("安装目录不存在, 创建目录失败, %+v", err)
		}
	}

	return nil
}

func (e *envCheckStep) After(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Finally(ctx context.Context, success bool) {

}
