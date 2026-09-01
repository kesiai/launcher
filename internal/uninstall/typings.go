package uninstall

const (
	StepStatusPending = "pending"
	StepStatusRunning = "running"
	StepStatusDone    = "done"
	StepStatusError   = "error"
)

// ---------------------------------------------------------------------------
// 与前端交互的数据结构（绑定生成器会为这些类型生成 TypeScript 定义）
// ---------------------------------------------------------------------------

// InstallationState 与 launcher 共享的状态文件格式。
type InstallationState struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
	InstallPath string `json:"installPath,omitempty"`
}

// UninstallStep 卸载步骤定义（用于 GetSteps 返回值，供前端展示）。
type UninstallStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// UninstallStepStatus 卸载步骤状态。
type UninstallStepStatus struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// UninstallProgress 卸载进度事件（事件名：uninstall:progress）负载。
type UninstallProgress struct {
	Percent int                  `json:"percent"`
	Current string               `json:"current"` // 当前步骤 ID
	Message string               `json:"message"`
	Steps   []UninstallStepStatus `json:"steps"`
}

// UninstallResult 卸载结果。
type UninstallResult struct {
	Success bool   `json:"success"`
	Version string `json:"version"`
	Message string `json:"message"`
}
