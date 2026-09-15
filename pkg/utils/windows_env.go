//go:build windows

package utils

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// SetEnvironment 设置环境变量
func SetEnvironment(key string, value string) error {
	// 打开系统环境变量注册表路径
	envKey, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %v", err)
	}
	defer envKey.Close()

	// 设置环境变量值
	err = envKey.SetStringValue(key, value)
	if err != nil {
		return fmt.Errorf("设置环境变量失败: %v", err)
	}

	return nil
}

// SetProcessEnvironment 设置当前进程的环境变量
func SetProcessEnvironment(key string, value string) error {
	return os.Setenv(key, value)
}

// AppendEnvironment 修改环境变量追加值
func AppendEnvironment(key string, value string) error {
	// 打开系统环境变量注册表路径
	envKey, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %v", err)
	}
	defer envKey.Close()

	envValue, _, err := envKey.GetStringValue(key)
	if err != nil {
		return fmt.Errorf("查看当前环境变量 %s 失败: %v", key, err)
	}

	slog.Info(fmt.Sprintf("追加环境变量: 当前值, %s=%s", key, envValue))

	envValues := strings.SplitSeq(envValue, ";")
	for pv := range envValues {
		if pv == value {
			return nil
		}
	}

	envValue = value + ";" + envValue

	slog.Info("追加环境变量: 修改后的值, %s=%s", key, envValue)

	// 设置环境变量值
	err = envKey.SetStringValue(key, envValue)
	if err != nil {
		return fmt.Errorf("设置环境变量失败: %s=%s, %v", key, envValue, err)
	}

	return nil
}

// AppendProcessEnvironment 修改当前进程的环境变量追加值
func AppendProcessEnvironment(key string, value string) error {
	envValue := os.Getenv(key)
	envValues := strings.SplitSeq(envValue, ";")
	for pv := range envValues {
		if pv == value {
			return nil
		}
	}

	envValue = value + ";" + envValue
	slog.Info(fmt.Sprintf("追加环境变量: 修改后的值, %s=%s", key, envValue))

	// 设置环境变量值
	err := os.Setenv(key, envValue)
	if err != nil {
		return fmt.Errorf("设置环境变量失败: %s=%s, %v", key, envValue, err)
	}

	return nil
}

// DeleteEnvironment 删除环境变量
func DeleteEnvironment(key string) error {
	// 打开系统环境变量注册表路径
	envKey, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %v", err)
	}
	defer envKey.Close()

	return envKey.DeleteValue(key)
}

// DeleteProcessEnvironment 删除进程环境变量
func DeleteProcessEnvironment(key string) error {
	return os.Unsetenv(key)
}

func DeleteFromEnvironment(key string, value string) error {
	// 打开系统环境变量注册表路径
	envKey, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %v", err)
	}
	defer envKey.Close()

	pathValue, _, err := envKey.GetStringValue(key)
	if err != nil {
		return fmt.Errorf("查看当前环境变量 %s 失败: %v", key, err)
	}

	pathValues := strings.Split(pathValue, ";")
	newValues := make([]string, 0, len(pathValues))
	for _, pv := range pathValues {
		if pv != value {
			newValues = append(newValues, pv)
		}
	}

	// 设置环境变量值
	err = envKey.SetStringValue(key, strings.Join(newValues, ";"))
	if err != nil {
		return fmt.Errorf("设置环境变量失败: %v", err)
	}

	return nil
}

func DeleteProcessFromEnvironment(key string, value string) error {
	pathValue := os.Getenv(key)
	if pathValue == "" {
		return nil
	}

	pathValues := strings.Split(pathValue, ";")
	newValues := make([]string, 0, len(pathValues))
	for _, pv := range pathValues {
		if pv != value {
			newValues = append(newValues, pv)
		}
	}

	// 设置环境变量值
	err := os.Setenv(key, strings.Join(newValues, ";"))
	if err != nil {
		return fmt.Errorf("设置环境变量失败: %v", err)
	}

	return nil
}
