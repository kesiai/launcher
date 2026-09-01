package uninstall

import (
	"context"
	"kesi/launcher/pkg/task"
)

// UninstallConfigs 卸载执行上下文配置。
type UninstallConfigs struct {
	// Path 安装路径（来自本地安装状态文件）。
	Path string `json:"path"`
}

// UninstallService 平台相关卸载服务接口。
//
// 实现方负责：
//   - 列出当前平台的卸载步骤（GetSteps）
//   - 构造 task.Executor，把每个步骤实现为 task.Step（CreateExecutor）
type UninstallService interface {
	GetInstallPath() (string, error)
	// GetSteps 获取当前平台的卸载步骤列表（用于前端展示）。
	GetSteps(ctx context.Context) []UninstallStep
	// CreateExecutor 创建卸载执行器。
	CreateExecutor(ctx context.Context, configs UninstallConfigs) *task.Executor
}
