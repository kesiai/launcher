package main

import (
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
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
}

// SystemInfo 系统信息（用于启动器/安装页展示）。
type SystemInfo struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	URL             string `json:"url"`
	Version         string `json:"version"`
	LauncherVersion string `json:"launcherVersion"`
}

// InstallStep 安装步骤状态。
type InstallStep struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"` // pending | running | done | error
	Message string `json:"message"`
}

// InstallProgress 安装进度事件（事件名：install:progress）负载。
type InstallProgress struct {
	Percent int           `json:"percent"`
	Current string        `json:"current"` // 当前步骤 ID
	Message string        `json:"message"`
	Steps   []InstallStep `json:"steps"`
}

// InstallResult 安装结果。
type InstallResult struct {
	Success bool   `json:"success"`
	Version string `json:"version"`
	Message string `json:"message"`
}

// ---------------------------------------------------------------------------
// LauncherService：启动器后端服务，注册给前端调用。
// ---------------------------------------------------------------------------

// LauncherService 启动器后端服务。
type LauncherService struct{}

// CheckInstallation 检查系统是否已安装。
//
// TODO(mock): 目前根据本地状态文件判断，请替换为真实的安装探测逻辑
// （例如探测系统服务端口 / 健康检查接口 / 安装目录等）。
func (s *LauncherService) CheckInstallation() (InstallationStatus, error) {
	state, err := loadInstallationState()
	if err != nil {
		return InstallationStatus{}, fmt.Errorf("读取安装状态失败: %w", err)
	}

	status := InstallationStatus{
		Installed:   state.Installed,
		Version:     state.Version,
		InstalledAt: state.InstalledAt,
		CheckedAt:   time.Now().Format(time.RFC3339),
	}
	if state.Installed {
		status.Message = "检测到系统已安装，正在进入系统…"
	} else {
		status.Message = "检测到系统尚未安装，请根据引导完成安装。"
	}
	return status, nil
}

// GetSystemInfo 返回系统信息。
func (s *LauncherService) GetSystemInfo() (SystemInfo, error) {
	return SystemInfo{
		Name:            SystemName,
		Description:     SystemDescription,
		URL:             SystemURL,
		Version:         SystemVersion,
		LauncherVersion: LauncherVersion,
	}, nil
}

// InstallSystem 执行系统安装。
//
// TODO(mock): 当前为模拟安装 —— 按步骤休眠并推送进度事件，
// 最后写入本地状态文件。请替换为真实安装逻辑：
//   - 校验运行环境（操作系统/依赖/端口占用等）；
//   - 下载/解压安装包；
//   - 部署并启动系统服务；
//   - 健康检查通过后返回成功。
//
// 进度事件契约保持不变：通过 "install:progress" 事件推送 InstallProgress。
func (s *LauncherService) InstallSystem() (InstallResult, error) {
	steps := []InstallStep{
		{ID: "env-check", Title: "环境检查", Status: "pending", Message: "等待开始"},
		{ID: "download", Title: "下载安装包", Status: "pending", Message: "等待开始"},
		{ID: "deploy", Title: "安装部署", Status: "pending", Message: "等待开始"},
	}

	emit := func(percent int, current, message string) {
		application.Get().Event.Emit("install:progress", InstallProgress{
			Percent: percent,
			Current: current,
			Message: message,
			Steps:   steps,
		})
	}
	setStep := func(id, status, message string) {
		for i := range steps {
			if steps[i].ID == id {
				steps[i].Status = status
				steps[i].Message = message
			}
		}
	}

	// 步骤 1：环境检查（0% → 20%）
	setStep("env-check", "running", "正在检查运行环境（操作系统 / 磁盘空间 / 端口占用）…")
	emit(5, "env-check", steps[0].Message)
	time.Sleep(900 * time.Millisecond)
	setStep("env-check", "done", "环境检查通过")
	emit(20, "env-check", "环境检查通过")

	// 步骤 2：下载安装包（20% → 75%）
	setStep("download", "running", "正在下载安装包…")
	emit(25, "download", steps[1].Message)
	for i := 0; i < 5; i++ {
		time.Sleep(400 * time.Millisecond)
		percent := 25 + (i+1)*10
		steps[1].Message = fmt.Sprintf("正在下载安装包… %d%%", percent)
		emit(percent, "download", steps[1].Message)
	}
	setStep("download", "done", "安装包下载完成")
	emit(75, "download", "安装包下载完成")

	// 步骤 3：安装部署（75% → 100%）
	setStep("deploy", "running", "正在解压并部署系统服务…")
	emit(80, "deploy", steps[2].Message)
	time.Sleep(800 * time.Millisecond)
	steps[2].Message = "正在启动系统服务…"
	emit(92, "deploy", steps[2].Message)
	time.Sleep(800 * time.Millisecond)
	setStep("deploy", "done", "系统服务启动完成")
	emit(100, "deploy", "系统服务启动完成")

	// 写入本地安装状态（Mock：真实安装后由探测逻辑接管）
	now := time.Now().Format(time.RFC3339)
	if err := saveInstallationState(InstallationState{
		Installed:   true,
		Version:     SystemVersion,
		InstalledAt: now,
	}); err != nil {
		return InstallResult{}, fmt.Errorf("写入安装状态失败: %w", err)
	}

	return InstallResult{
		Success: true,
		Version: SystemVersion,
		Message: "系统安装成功！",
	}, nil
}

// UninstallResult 卸载结果。
type UninstallResult struct {
	Success  bool   `json:"success"`
	KeepData bool   `json:"keepData"`
	Message  string `json:"message"`
}

// UninstallSystem 卸载系统。
//
// keepData 为 true 时保留系统数据（仅卸载程序）；false 时连同数据一起删除。
//
// TODO(mock): 当前为模拟卸载 —— 按步骤休眠并推送进度事件，
// 最后清除本地安装状态。请替换为真实卸载逻辑：
//   - 停止并摘除系统服务；
//   - 删除安装目录 / 文件 / 注册项；
//   - 按 keepData 决定是否删除数据目录。
//
// 进度事件契约：通过 "uninstall:progress" 事件推送 InstallProgress。
func (s *LauncherService) UninstallSystem(keepData bool) (UninstallResult, error) {
	steps := []InstallStep{
		{ID: "stop", Title: "停止系统服务", Status: "pending", Message: "等待开始"},
		{ID: "remove", Title: "卸载程序文件", Status: "pending", Message: "等待开始"},
	}
	if !keepData {
		steps = append(steps, InstallStep{ID: "data", Title: "删除系统数据", Status: "pending", Message: "等待开始"})
	}

	emit := func(percent int, current, message string) {
		application.Get().Event.Emit("uninstall:progress", InstallProgress{
			Percent: percent,
			Current: current,
			Message: message,
			Steps:   steps,
		})
	}
	setStep := func(id, status, message string) {
		for i := range steps {
			if steps[i].ID == id {
				steps[i].Status = status
				steps[i].Message = message
			}
		}
	}

	// 步骤 1：停止系统服务（0% → 40%）
	setStep("stop", "running", "正在停止系统服务…")
	emit(10, "stop", steps[0].Message)
	time.Sleep(700 * time.Millisecond)
	setStep("stop", "done", "系统服务已停止")
	emit(40, "stop", "系统服务已停止")

	// 步骤 2：卸载程序文件（40% → 75%）
	setStep("remove", "running", "正在删除程序文件…")
	emit(50, "remove", steps[1].Message)
	time.Sleep(900 * time.Millisecond)
	setStep("remove", "done", "程序文件已删除")
	emit(75, "remove", "程序文件已删除")

	// 步骤 3（仅当不保留数据）：删除系统数据（75% → 100%）
	if !keepData {
		setStep("data", "running", "正在删除系统数据…")
		emit(85, "data", steps[2].Message)
		time.Sleep(800 * time.Millisecond)
		setStep("data", "done", "系统数据已删除")
	} else {
		time.Sleep(400 * time.Millisecond)
	}
	emit(100, "remove", "卸载完成")

	// 清除本地安装状态（无论是否保留数据，都标记为未安装）
	if err := resetInstallationState(); err != nil {
		return UninstallResult{}, fmt.Errorf("清除安装状态失败: %w", err)
	}

	// 系统窗口可能还开着，卸载后隐藏
	if systemWindow != nil {
		systemWindow.Hide()
	}

	message := "系统已卸载"
	if keepData {
		message += "（已保留系统数据）"
	} else {
		message += "（系统数据已删除）"
	}
	return UninstallResult{
		Success:  true,
		KeepData: keepData,
		Message:  message,
	}, nil
}

// EnterSystem 打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器）。
// 启动器窗口会隐藏，通过系统菜单栏托盘可随时返回。
func (s *LauncherService) EnterSystem() error {
	return EnterSystem()
}

// EnterOps 打开运维窗口（顶层加载运维页面，端口 13030），隐藏启动器窗口。
func (s *LauncherService) EnterOps() error {
	return EnterOps()
}

// QuitApp 退出启动器。
func (s *LauncherService) QuitApp() error {
	application.Get().Quit()
	return nil
}

// ResetInstallState 清除本地安装状态（Mock 专用，便于反复演示安装流程）。
func (s *LauncherService) ResetInstallState() error {
	return resetInstallationState()
}
