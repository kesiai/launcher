package install

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// InstallationState 是持久化到本地的安装状态。
type InstallationState struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
	InstallPath string `json:"installPath,omitempty"`
}

// StateFilePath 返回安装状态文件的路径。
//
// 优先级：环境变量 LAUNCHER_STATE_FILE（便于测试）> 平台默认路径。
// darwin 便携模式不使用状态文件（CheckInstallation 恒返回已安装）。
func StateFilePath() string {
	if p := os.Getenv("LAUNCHER_STATE_FILE"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".kesi-launcher-state.json"
	}
	return filepath.Join(home, ".kesi-launcher", "state.json")
}

// LoadInstallationState 读取本地安装状态；文件不存在时视为未安装。
// 如果状态文件记录了安装路径，还会验证该路径是否存在。
func LoadInstallationState() (InstallationState, error) {
	var state InstallationState
	data, err := os.ReadFile(StateFilePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InstallationState{}, nil
		}
		return InstallationState{}, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return InstallationState{}, err
	}

	// 如果记录了安装路径，验证目录是否存在
	if state.Installed && state.InstallPath != "" {
		if _, err := os.Stat(state.InstallPath); os.IsNotExist(err) {
			// 安装目录不存在，视为未安装
			return InstallationState{}, nil
		}
	}

	return state, nil
}

// SaveInstallationState 把安装状态写入本地文件。
//
// 目录 0755 / 文件 0644：状态文件在 darwin 上是 world-readable 的 —— 未提权的
// 启动器（普通用户）必须能读到它，而写入只由提权后的安装器完成。
func SaveInstallationState(state InstallationState) error {
	path := StateFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ResetInstallationState 清除本地安装状态（用于测试/演示时"卸载"）。
func ResetInstallationState() error {
	path := StateFilePath()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
