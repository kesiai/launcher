package main

import (
	"fmt"
	"os"
	"path/filepath"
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
// 将嵌入的 kesiLite 资源解压到指定的安装目录，然后初始化服务。
//
// 进度事件契约：通过 "install:progress" 事件推送 InstallProgress。
func (s *LauncherService) InstallSystem(installPath string) (InstallResult, error) {
	steps := []InstallStep{
		{ID: "env-check", Title: "环境检查", Status: "pending", Message: "等待开始"},
		{ID: "prepare", Title: "准备安装", Status: "pending", Message: "等待开始"},
		{ID: "deploy", Title: "解压文件", Status: "pending", Message: "等待开始"},
		{ID: "init", Title: "初始化服务", Status: "pending", Message: "等待开始"},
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

	// 步骤 1：环境检查（0% → 10%）
	setStep("env-check", "running", "正在检查运行环境…")
	emit(3, "env-check", steps[0].Message)
	time.Sleep(300 * time.Millisecond)

	// 检查安装路径是否存在，不存在则创建
	if err := os.MkdirAll(installPath, 0755); err != nil {
		setStep("env-check", "error", fmt.Sprintf("无法创建安装目录: %v", err))
		emit(5, "env-check", steps[0].Message)
		return InstallResult{}, fmt.Errorf("创建安装目录失败: %w", err)
	}

	setStep("env-check", "done", "环境检查通过")
	emit(10, "env-check", "环境检查通过")

	// 步骤 2：准备安装（10% → 15%）
	setStep("prepare", "running", "正在准备安装文件…")
	emit(12, "prepare", steps[1].Message)
	time.Sleep(200 * time.Millisecond)
	setStep("prepare", "done", "安装文件准备完成")
	emit(15, "prepare", "安装文件准备完成")

	// 步骤 3：解压文件（15% → 50%）
	setStep("deploy", "running", "正在解压系统文件…")
	emit(18, "deploy", steps[2].Message)

	err := extractAssetsZip(installPath, func(percent int, message string) error {
		// 将解压进度映射到 18% - 48%
		mappedPercent := 18 + percent*30/100
		steps[2].Message = message
		emit(mappedPercent, "deploy", message)
		return nil
	})

	if err != nil {
		setStep("deploy", "error", fmt.Sprintf("解压失败: %v", err))
		emit(30, "deploy", steps[2].Message)
		return InstallResult{}, fmt.Errorf("解压资源失败: %w", err)
	}

	setStep("deploy", "done", "文件解压完成")
	emit(50, "deploy", "文件解压完成")

	// 步骤 4：初始化服务（50% → 95%）
	setStep("init", "running", "正在生成凭证并初始化服务…")
	emit(55, "init", steps[3].Message)

	_, err = InitServices(installPath, func(step, message string, percent int) error {
		// 将初始化进度映射到 55% - 92%
		mappedPercent := 55 + percent*37/100
		steps[3].Message = message
		emit(mappedPercent, "init", message)
		return nil
	})

	if err != nil {
		setStep("init", "error", fmt.Sprintf("服务初始化失败: %v", err))
		emit(70, "init", steps[3].Message)
		return InstallResult{}, fmt.Errorf("初始化服务失败: %w", err)
	}

	setStep("init", "done", "服务初始化完成")
	emit(95, "init", "服务初始化完成")

	// 步骤 5：完成（95% → 100%）
	emit(97, "init", "正在生成卸载程序…")
	time.Sleep(200 * time.Millisecond)

	// 释放卸载程序到安装目录
	uninstallPath := filepath.Join(installPath, "uninstall.exe")
	if err := os.WriteFile(uninstallPath, uninstallExe, 0755); err != nil {
		return InstallResult{}, fmt.Errorf("写入卸载程序失败: %w", err)
	}

	emit(98, "init", "正在保存安装状态…")
	time.Sleep(200 * time.Millisecond)

	// 写入本地安装状态
	now := time.Now().Format(time.RFC3339)
	if err := saveInstallationState(InstallationState{
		Installed:   true,
		Version:     SystemVersion,
		InstalledAt: now,
		InstallPath: installPath,
	}); err != nil {
		return InstallResult{}, fmt.Errorf("写入安装状态失败: %w", err)
	}

	emit(100, "init", "安装完成")

	return InstallResult{
		Success: true,
		Version: SystemVersion,
		Message: fmt.Sprintf("系统已安装到 %s\n凭证已保存到: %s\\credentials.txt\n卸载程序: %s\\uninstall.exe", installPath, installPath, installPath),
	}, nil
}

// EnterSystem 打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器）。
// 启动器窗口会隐藏，通过系统菜单栏托盘可随时返回。
func (s *LauncherService) EnterSystem() error {
	return EnterSystem()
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

// UninstallSystem 执行系统卸载。
// 卸载顺序：1. 删除 KesiPgsql 服务 2. 卸载 PM2 服务 3. 删除安装目录 4. 删除 pm2 数据目录
func (s *LauncherService) UninstallSystem() (InstallResult, error) {
	state, err := loadInstallationState()
	if err != nil {
		return InstallResult{}, fmt.Errorf("读取安装状态失败: %w", err)
	}

	if !state.Installed || state.InstallPath == "" {
		return InstallResult{Success: true, Message: "系统未安装，无需卸载"}, nil
	}

	installPath := state.InstallPath

	// 执行卸载
	err = UninstallKesi(installPath, func(step, message string, percent int) error {
		// 推送卸载进度事件
		application.Get().Event.Emit("install:progress", InstallProgress{
			Percent: percent,
			Current: step,
			Message: message,
		})
		return nil
	})

	if err != nil {
		return InstallResult{Success: false, Message: fmt.Sprintf("卸载失败: %v", err)}, err
	}

	// 清除安装状态
	if err := resetInstallationState(); err != nil {
		return InstallResult{}, fmt.Errorf("清除安装状态失败: %w", err)
	}

	return InstallResult{
		Success: true,
		Message: "系统已成功卸载",
	}, nil
}
