//go:build windows

package lite_supervisor

import (
	"context"
	"errors"
	"fmt"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"time"

	syswindows "golang.org/x/sys/windows"
)

var _ install.ServiceController = (*windowsOfflineInstallService)(nil)
var _ install.ServiceController = (*windowsOnlineInstallService)(nil)

// serviceStartOrder 服务启动顺序（停止时反序）：
// 先进程管理服务，再数据库，最后平台服务。
var serviceStartOrder = []string{"KesiPgsql", "kesi-supervisor", "Kesi"}

// serviceStopRetryTimes 各服务停止的重试次数（StopService 每轮约 1.5s），
// 取值对齐卸载器（internal/uninstall/windows_supervisor）：
// kesi-supervisor 需等待其管理的子进程退出，耗时最长。
var serviceStopRetryTimes = map[string]int{
	"Kesi":            50,
	"KesiPgsql":       120,
	"kesi-supervisor": 300,
}

// 启动后轮询等待服务进入 RUNNING 状态的参数。
const (
	startWaitTimeout  = 60 * time.Second
	startWaitInterval = 500 * time.Millisecond
)

// serviceControl 实现 install.ServiceController：
// lite_supervisor 平台三个 Windows 服务（kesi-supervisor / KesiPgsql / Kesi）
// 的运行状态查询与启停，由 offline / online 两个安装服务嵌入共享。
type serviceControl struct{}

var _ install.ServiceController = (*serviceControl)(nil)

// ServicesRunning 所有平台服务都在运行才返回 true。
// 服务不存在视为未运行（CheckServiceIsRunning 对不存在的服务返回 false, nil）。
func (serviceControl) ServicesRunning(ctx context.Context) (bool, error) {
	for _, name := range serviceStartOrder {
		running, err := utils.CheckServiceIsRunning(name)
		if err != nil {
			return false, fmt.Errorf("检查服务 %s 运行状态失败: %w", name, err)
		}
		if !running {
			return false, nil
		}
	}
	return true, nil
}

// StartServices 按顺序启动服务：kesi-supervisor → KesiPgsql → Kesi。
// 已在运行的服务跳过，只有停止状态才启动；启动后等待服务真正进入运行状态，
// 保证后续依赖它的服务启动时它已就绪。
// 某个服务启动失败时立即返回，已启动成功的前序服务保持运行（不回滚）。
func (serviceControl) StartServices(ctx context.Context) error {
	for _, name := range serviceStartOrder {
		exist, err := utils.CheckServiceExist(name)
		if err != nil {
			return fmt.Errorf("检查服务 %s 失败: %w", name, err)
		}
		if !exist {
			return fmt.Errorf("服务 %s 不存在，系统可能未正确安装，请重新安装", name)
		}

		running, err := utils.CheckServiceIsRunning(name)
		if err != nil {
			return fmt.Errorf("检查服务 %s 运行状态失败: %w", name, err)
		}
		if running {
			slog.Info(fmt.Sprintf("服务启停: %s 已在运行, 跳过", name))
			continue
		}

		slog.Info(fmt.Sprintf("服务启停: 启动服务 %s", name))
		// START_PENDING 竞态下 SCM 报"服务已在运行"，视作已提交启动，继续等待就绪
		if err := utils.StartService(name); err != nil && !errors.Is(err, syswindows.ERROR_SERVICE_ALREADY_RUNNING) {
			return fmt.Errorf("启动服务 %s 失败: %w", name, err)
		}

		if err := waitServiceRunning(ctx, name); err != nil {
			return err
		}
		slog.Info(fmt.Sprintf("服务启停: 服务 %s 已启动", name))
	}
	return nil
}

// StopServices 反序停止服务：Kesi → KesiPgsql → kesi-supervisor。
// 已停止的服务跳过。某个服务停止失败时立即返回，不再继续停后续服务
// （依赖它的服务未停止时，SCM 会拒绝停止被依赖服务）。
func (serviceControl) StopServices(ctx context.Context) error {
	for i := len(serviceStartOrder) - 1; i >= 0; i-- {
		name := serviceStartOrder[i]

		running, err := utils.CheckServiceIsRunning(name)
		if err != nil {
			return fmt.Errorf("检查服务 %s 运行状态失败: %w", name, err)
		}
		if !running {
			slog.Info(fmt.Sprintf("服务启停: %s 未在运行, 跳过", name))
			continue
		}

		slog.Info(fmt.Sprintf("服务启停: 停止服务 %s", name))
		if err := utils.StopService(name, serviceStopRetryTimes[name]); err != nil {
			return fmt.Errorf("停止服务 %s 失败: %w", name, err)
		}
		slog.Info(fmt.Sprintf("服务启停: 服务 %s 已停止", name))
	}
	return nil
}

// waitServiceRunning 轮询等待服务进入 RUNNING 状态。
// SCM 的 Start 调用返回时服务可能仍处于 START_PENDING。
func waitServiceRunning(ctx context.Context, name string) error {
	deadline := time.Now().Add(startWaitTimeout)
	for {
		running, err := utils.CheckServiceIsRunning(name)
		if err != nil {
			return fmt.Errorf("检查服务 %s 运行状态失败: %w", name, err)
		}
		if running {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("启动服务 %s 超时（%s 内未进入运行状态）", name, startWaitTimeout)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待服务 %s 启动被取消: %w", name, ctx.Err())
		case <-time.After(startWaitInterval):
		}
	}
}
