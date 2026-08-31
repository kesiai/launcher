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
// 如果状态文件记录了安装路径，还会验证该路径是否存在。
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

	// 如果记录了安装路径，验证目录是否存在
	if state.Installed && state.InstallPath != "" {
		if _, err := os.Stat(state.InstallPath); os.IsNotExist(err) {
			// 安装目录不存在，视为未安装
			return InstallationState{}, nil
		}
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
