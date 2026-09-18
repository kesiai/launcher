package install

const (
	StepStatusPending = "pending"
	StepStatusRunning = "running"
	StepStatusDone    = "done"
	StepStatusError   = "error"
)

// ---------------------------------------------------------------------------
// 与前端交互的数据结构（绑定生成器会为这些类型生成 TypeScript 定义）
// ---------------------------------------------------------------------------

// InstallationStatus 安装状态检查结果。
type InstallationStatus struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
	CheckedAt   string `json:"checkedAt"`
	Message     string `json:"message"`
	// Running 所有平台服务都在运行为 true；平台不支持服务控制时为 false。
	Running bool `json:"running"`
}

// SystemInfo 系统信息（用于启动器/安装页展示）。
type SystemInfo struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	URL             string `json:"url"`
	OpsURL          string `json:"opsUrl"`
	Version         string `json:"version"`
	LauncherVersion string `json:"launcherVersion"`
}

// InstallConfig 安装配置
type InstallConfig struct {
	// 默认安装路径
	DefaultInstallPath string `json:"defaultInstallPath"`
	// 禁止选择安装路径
	DisableSelectInstallPath bool `json:"disableSelectInstallPath"`
	// 禁止卸载（便携包没有卸载器，前端隐藏卸载入口）
	DisableUninstall bool `json:"disableUninstall"`
}

// InstallStep 安装步骤状态。
type InstallStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// InstallStepStatus 安装步骤状态。
type InstallStepStatus struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// InstallProgress 安装进度事件（事件名：install:progress）负载。
type InstallProgress struct {
	Percent int                 `json:"percent"`
	Current string              `json:"current"` // 当前步骤 ID
	Message string              `json:"message"`
	Steps   []InstallStepStatus `json:"steps"`
}

// InstallResult 安装结果。
type InstallResult struct {
	Success bool   `json:"success"`
	Version string `json:"version"`
	Message string `json:"message"`
}
