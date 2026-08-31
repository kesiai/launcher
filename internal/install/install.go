package install

import (
	"context"
	"kesi/launcher/pkg/task"
	"sync"
)

type CreateInstallService func() InstallService

var Creator CreateInstallService

func Register(creator CreateInstallService) {
	sync.OnceFunc(func() {
		Creator = creator
	})()
}

type InstallConfigs struct {
	Path string `json:"path"`
}

type InstallService interface {
	// CheckInstallation 检查是否已经安装平台
	CheckInstallation(ctx context.Context) (InstallationStatus, error)
	// GetSystemInfo 获取当前安装包信息
	GetSystemInfo() (SystemInfo, error)
	// GetSteps 获取安装步骤列表
	GetSteps(ctx context.Context) []InstallStep
	// CreateExecutor 创建安装执行器
	CreateExecutor(ctx context.Context, configs InstallConfigs) *task.Executor
}
