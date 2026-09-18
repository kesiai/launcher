package darwin

import (
	"context"

	"kesi/launcher/internal/install"
)

var _ install.ServiceController = (*darwinPortableService)(nil)

// serviceControl 实现 install.ServiceController：darwin 便携平台两个服务
// 进程（supervisord / operation）的运行状态查询与启停，
// 由 darwinPortableService 嵌入。启停复用 run_services.go 的既有实现：
// 幂等、启动 supervisor → operation、停止逆序（SIGTERM → 超时 SIGKILL）。
type serviceControl struct{}

var _ install.ServiceController = (*serviceControl)(nil)

// ServicesRunning supervisor 与 operation 进程都在运行才返回 true。
// processRunning 按 pgrep -f 的模式匹配（服务不存在/未运行均返回 false，无 error）。
func (serviceControl) ServicesRunning(ctx context.Context) (bool, error) {
	root := AppRoot()
	return processRunning(supervisorPattern(root)) && processRunning(operationPattern(root)), nil
}

// StartServices 拉起平台服务（幂等：已在运行的跳过）。
func (serviceControl) StartServices(ctx context.Context) error {
	return StartPlatformServices(AppRoot())
}

// StopServices 停止平台服务（幂等：未在运行的跳过）。
// 注意与其它平台的差异：检测到另一个启动器实例仍在运行时不停止
// （服务归属它），此时静默成功。
func (serviceControl) StopServices(ctx context.Context) error {
	return StopPlatformServices(AppRoot())
}
