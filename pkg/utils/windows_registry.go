//go:build windows

package utils

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// RegistryInfo 注册表信息
type RegistryInfo struct {
	DisplayName     string
	DisplayVersion  string
	DisplayIcon     string
	SystemType      string
	Publisher       string
	InstallAt       string
	UninstallString string
}

// GetInstallPath 获取安装目录
func (r RegistryInfo) GetInstallPath() string {
	return filepath.Dir(r.UninstallString)
}

// ReadRegistryInfo 读取注册表信息
func ReadRegistryInfo() (*RegistryInfo, error) {
	key := "SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\kesi"
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if os.IsNotExist(err) {
		return nil, nil
	}
	defer k.Close()

	displayName, _, err := k.GetStringValue("DisplayName")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	displayVersion, _, err := k.GetStringValue("DisplayVersion")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	displayIcon, _, err := k.GetStringValue("DisplayIcon")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	systemType, _, err := k.GetStringValue("SystemType")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	publisher, _, err := k.GetStringValue("Publisher")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	installAt, _, err := k.GetStringValue("InstallAt")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}
	uninstallString, _, err := k.GetStringValue("UninstallString")
	if err != nil {
		return nil, fmt.Errorf("读取注册表失败, %+v", err)
	}

	return &RegistryInfo{
		DisplayName:     displayName,
		DisplayVersion:  displayVersion,
		DisplayIcon:     displayIcon,
		SystemType:      systemType,
		Publisher:       publisher,
		InstallAt:       installAt,
		UninstallString: uninstallString,
	}, nil
}

// WriteRegistryInfo 写入注册表信息
func WriteRegistryInfo(info RegistryInfo) error {
	key := "SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\kesi"
	k, openedExisting, err := registry.CreateKey(registry.LOCAL_MACHINE, key, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("创建或打开注册表键失败: %+v", err)
	}
	defer k.Close()

	if openedExisting {
		return fmt.Errorf("当前主机已安装平台, 如需重新安装, 请先卸载当前平台")
	}

	err = k.SetStringValue("DisplayName", info.DisplayName)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("DisplayVersion", info.DisplayVersion)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("DisplayIcon", info.DisplayIcon)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("Publisher", info.Publisher)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("InstallAt", info.InstallAt)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("SystemType", info.SystemType)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	err = k.SetStringValue("UninstallString", info.UninstallString)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}

	// 可选：禁用“修改”和“修复”按钮
	err = k.SetDWordValue("NoModify", 1)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}
	err = k.SetDWordValue("NoRepair", 1)
	if err != nil {
		return fmt.Errorf("写入注册表失败: %+v", err)
	}
	return nil
}

// RemoveRegistryInfo 删除注册表信息
func RemoveRegistryInfo() error {
	key := "SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\kesi"
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, key); err != nil {
		return fmt.Errorf("删除注册表信息失败: %+v", err)
	}
	return nil
}
