//go:build windows

package utils

import (
	"errors"
	"fmt"
	"time"

	syswindows "golang.org/x/sys/windows"
	win_svc "golang.org/x/sys/windows/svc"
	svc_mgr "golang.org/x/sys/windows/svc/mgr"
)

// CheckServiceExist 检查服务是否存在。
// 通过服务控制管理器（SCM）查询，不依赖 sc 命令输出（其文案随系统语言本地化）。
func CheckServiceExist(serviceName string) (bool, error) {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return false, fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return false, nil
		}
		return false, fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}
	defer svc.Close()

	return true, nil
}

// CreateService 创建服务
func CreateService(serviceName, description string, execpath string, dependencies []string, args []string) error {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			_, err = mgr.CreateService(serviceName, execpath, svc_mgr.Config{
				ServiceType:      0,
				StartType:        svc_mgr.StartAutomatic,
				ErrorControl:     svc_mgr.ErrorNormal,
				DisplayName:      serviceName,
				Description:      description,
				DelayedAutoStart: false,
				Dependencies:     dependencies,
			}, args...)
			return err
		}
		return err
	}

	defer svc.Close()

	return nil
}

// DeleteService 删除服务
func DeleteService(serviceName string) error {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}

	defer svc.Close()

	err = svc.Delete()
	if err != nil {
		return fmt.Errorf("删除服务 %s 失败: %w", serviceName, err)
	}
	return nil
}

// CheckServiceIsRunning 检查服务是否在运行。
// 服务必须已存在；不存在视为未运行。
func CheckServiceIsRunning(serviceName string) (bool, error) {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return false, fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return false, nil
		}
		return false, fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}
	defer svc.Close()

	status, err := svc.Query()
	if err != nil {
		return false, fmt.Errorf("查询服务 %s 的信息失败: %w", serviceName, err)
	}

	return status.State == syswindows.SERVICE_RUNNING && status.ProcessId != 0, nil
}

// StartService 启动服务
func StartService(serviceName string) error {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return fmt.Errorf("服务 %s 不存在", serviceName)
		}
		return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}
	defer svc.Close()

	err = svc.Start()
	if err != nil {
		return fmt.Errorf("启动服务 %s 失败: %w", serviceName, err)
	}
	return nil
}

// StopService 停止服务
func StopService(serviceName string, retryTimes int) error {
	mgr, err := svc_mgr.Connect()
	if err != nil {
		return fmt.Errorf("打开服务控制管理器失败: %w", err)
	}
	defer mgr.Disconnect()

	svc, err := mgr.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return fmt.Errorf("打开服务 %s 失败: %w", serviceName, err)
	}
	defer svc.Close()

	var status win_svc.Status
	for range retryTimes {
		status, err = svc.Control(win_svc.Stop)
		if err != nil {
			if errors.Is(err, syswindows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
				time.Sleep(1 * time.Second)
				continue
			}
			if errors.Is(err, syswindows.ERROR_SERVICE_DOES_NOT_EXIST) || errors.Is(err, syswindows.ERROR_SERVICE_NEVER_STARTED) ||
				errors.Is(err, syswindows.ERROR_SERVICE_NOT_ACTIVE) {
				return nil
			}
			return fmt.Errorf("停止服务 %s 失败: %w", serviceName, err)
		}

		time.Sleep(500 * time.Millisecond)

		if status.State == syswindows.SERVICE_STOPPED {
			break
		}

		time.Sleep(1 * time.Second)
	}

	return err
}
