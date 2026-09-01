//go:build linux

package linux

import (
	"kesi/launcher/internal/uninstall"
	"kesi/launcher/pkg/task"
	"context"
)

// 预留 Linux 平台占位实现：当前只暴露类型以保持与 install 对齐。
// 当后续需要支持 Linux 卸载时，在此处实现 uninstall.UninstallService。

var _ uninstall.UninstallService = (*linuxUninstallService)(nil)

type linuxUninstallService struct{}

func (s *linuxUninstallService) GetSteps(_ context.Context) []uninstall.UninstallStep {
	return nil
}

func (s *linuxUninstallService) CreateExecutor(_ context.Context, _ uninstall.UninstallConfigs) *task.Executor {
	return nil
}
