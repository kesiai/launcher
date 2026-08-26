package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// InstallationState 是持久化到本地的安装状态。
//
// TODO(mock): 当前安装状态只是写入本地的一个 JSON 文件，用于串通
// "未安装 → 引导安装 → 已安装 → 直达系统页面" 的完整流程。
// 接入真实系统后，应由真实的探测逻辑替代：
//   - 例如检查系统服务是否在运行（端口探测 / 健康检查接口 / 进程存在性），
//   - 或检查本地安装目录 / 注册表（Windows）/ LaunchAgent（macOS）等。
//
// 到那时可以删除本文件，或仅保留作为缓存。
type InstallationState struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
}

// stateFilePath 返回安装状态文件的路径。
// 默认放在用户主目录 ~/.kesi-launcher/state.json 下；
// 可通过环境变量 LAUNCHER_STATE_FILE 覆盖（便于测试）。
func stateFilePath() string {
	if p := os.Getenv("LAUNCHER_STATE_FILE"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".kesi-launcher-state.json"
	}
	return filepath.Join(home, ".kesi-launcher", "state.json")
}

// loadInstallationState 读取本地安装状态；文件不存在时视为未安装。
func loadInstallationState() (InstallationState, error) {
	var state InstallationState
	data, err := os.ReadFile(stateFilePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InstallationState{}, nil
		}
		return InstallationState{}, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return InstallationState{}, err
	}
	return state, nil
}

// saveInstallationState 把安装状态写入本地文件。
func saveInstallationState(state InstallationState) error {
	path := stateFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// resetInstallationState 清除本地安装状态（用于测试/演示时"卸载"）。
func resetInstallationState() error {
	path := stateFilePath()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
