package linux

import (
	"context"
	"fmt"
	"kesi/launcher/internal/uninstall"
	"kesi/launcher/pkg/task"
)

// Linux 平台卸载服务占位实现。
//
// 当前仅打通编译与运行链路（linux 卸载器入口引用本包）：
// GetInstallPath / GetSteps / CreateExecutor 均不落地真实卸载流程，
// 安装状态检测亦未实现（见 internal/install/linux/arm64 的 CheckInstallation）。
// 后续实现真实卸载时：读取安装状态（安装目录）→ 停止 systemd 服务 → 删除文件/状态。

var _ uninstall.UninstallService = (*linuxUninstallService)(nil)

type linuxUninstallService struct{}

// NewLinuxUninstallService 返回 Linux 平台的 UninstallService 实现。
func NewLinuxUninstallService() uninstall.UninstallService {
	return &linuxUninstallService{}
}

// GetInstallPath 返回已安装的 Linux 系统安装目录。
// 安装状态存储未落地，返回明确错误。
func (s *linuxUninstallService) GetInstallPath() (string, error) {
	return "", fmt.Errorf("Linux 暂未实现安装状态检测，无法定位安装目录")
}

func (s *linuxUninstallService) GetSteps(_ context.Context) []uninstall.UninstallStep {
	return nil
}

func (s *linuxUninstallService) CreateExecutor(_ context.Context, _ uninstall.UninstallConfigs) *task.Executor {
	return task.NewExecutor(uninstall.UninstallConfigs{}, nil)
}
