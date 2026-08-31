package install

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/task"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ---------------------------------------------------------------------------
// LauncherService：启动器后端服务，注册给前端调用。
// ---------------------------------------------------------------------------

// LauncherService 启动器后端服务。
type LauncherService struct {
	svc   InstallService
	steps []InstallStepStatus
}

func NewLauncherService(svc InstallService) *LauncherService {
	var steps []InstallStepStatus
	for _, step := range svc.GetSteps(context.Background()) {
		steps = append(steps, InstallStepStatus{
			ID:      step.ID,
			Title:   step.Title,
			Status:  StepStatusPending,
			Message: "等待开始",
		})
	}
	return &LauncherService{
		svc:   svc,
		steps: steps,
	}
}

// GetSteps 获取当前系统的安装步骤列表
func (s *LauncherService) GetSteps() ([]InstallStepStatus, error) {
	return s.steps, nil
}

// CheckInstallation 检查系统是否已安装。
//
// TODO(mock): 目前根据本地状态文件判断，请替换为真实的安装探测逻辑
// （例如探测系统服务端口 / 健康检查接口 / 安装目录等）。
func (s *LauncherService) CheckInstallation() (InstallationStatus, error) {
	state, err := s.svc.CheckInstallation(context.Background())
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
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

// InstallSystem 执行系统安装。
// 将嵌入的 kesiLite 资源解压到指定的安装目录，然后初始化服务。
//
// 进度事件契约：通过 "install:progress" 事件推送 InstallProgress。
func (s *LauncherService) InstallSystem(installPath string) (InstallResult, error) {
	emit := func(percent int, current, message string) {
		application.Get().Event.Emit("install:progress", InstallProgress{
			Percent: percent,
			Current: current,
			Message: message,
			Steps:   s.steps,
		})
	}
	setStep := func(id, status, message string) {
		for i := range s.steps {
			if s.steps[i].ID == id {
				s.steps[i].Status = status
				s.steps[i].Message = message
			}
		}
	}

	executor := s.svc.CreateExecutor(context.Background(), InstallConfigs{Path: installPath})
	executor.OnNextStep(func(step task.Step) {
		slog.Info(fmt.Sprintf("安装平台: 执行安装步骤 '%s'", step.Title()))
		setStep(step.Name(), StepStatusRunning, fmt.Sprintf(step.Title()))
		emit(3, step.Name(), step.Title())
	})
	executor.OnStepComplete(func(step task.Step, err error) {
		if err != nil {
			slog.Info(fmt.Sprintf("安装平台: 执行安装步骤 '%s' 失败, %+v", step.Title(), err))
			return
		}
		slog.Info(fmt.Sprintf("安装平台: 已完成安装步骤 '%s'", step.Title()))
		setStep(step.Name(), StepStatusDone, "已完成")
	})

	time.Sleep(1 * time.Second)

	err := executor.Start(context.Background(), task.ProgressFn(func(ctx context.Context, step task.Step, progress float64) {

	}))
	if err != nil {
		return InstallResult{}, err
	}

	//// 步骤 1：环境检查（0% → 10%）
	//setStep("env-check", "running", "正在检查运行环境…")
	//emit(3, "env-check", steps[0].Message)
	//time.Sleep(300 * time.Millisecond)
	//
	//// 检查安装路径是否存在，不存在则创建
	//if err := os.MkdirAll(installPath, 0755); err != nil {
	//	setStep("env-check", "error", fmt.Sprintf("无法创建安装目录: %v", err))
	//	emit(5, "env-check", steps[0].Message)
	//	return Result{}, fmt.Errorf("创建安装目录失败: %w", err)
	//}
	//
	//setStep("env-check", "done", "环境检查通过")
	//emit(10, "env-check", "环境检查通过")
	//
	//// 步骤 2：准备安装（10% → 15%）
	//setStep("prepare", "running", "正在准备安装文件…")
	//emit(12, "prepare", steps[1].Message)
	//time.Sleep(200 * time.Millisecond)
	//setStep("prepare", "done", "安装文件准备完成")
	//emit(15, "prepare", "安装文件准备完成")
	//
	//// 步骤 3：解压文件（15% → 50%）
	//setStep("deploy", "running", "正在解压系统文件…")
	//emit(18, "deploy", steps[2].Message)
	//
	//err := extractAssetsZip(installPath, func(percent int, message string) error {
	//	// 将解压进度映射到 18% - 48%
	//	mappedPercent := 18 + percent*30/100
	//	steps[2].Message = message
	//	emit(mappedPercent, "deploy", message)
	//	return nil
	//})
	//
	//if err != nil {
	//	setStep("deploy", "error", fmt.Sprintf("解压失败: %v", err))
	//	emit(30, "deploy", steps[2].Message)
	//	return Result{}, fmt.Errorf("解压资源失败: %w", err)
	//}
	//
	//setStep("deploy", "done", "文件解压完成")
	//emit(50, "deploy", "文件解压完成")
	//
	//// 步骤 4：初始化服务（50% → 95%）
	//setStep("init", "running", "正在生成凭证并初始化服务…")
	//emit(55, "init", steps[3].Message)
	//
	//_, err = InitServices(installPath, func(step, message string, percent int) error {
	//	// 将初始化进度映射到 55% - 92%
	//	mappedPercent := 55 + percent*37/100
	//	steps[3].Message = message
	//	emit(mappedPercent, "init", message)
	//	return nil
	//})
	//
	//if err != nil {
	//	setStep("init", "error", fmt.Sprintf("服务初始化失败: %v", err))
	//	emit(70, "init", steps[3].Message)
	//	return Result{}, fmt.Errorf("初始化服务失败: %w", err)
	//}
	//
	//setStep("init", "done", "服务初始化完成")
	//emit(95, "init", "服务初始化完成")
	//
	//// 步骤 5：完成（95% → 100%）
	//emit(97, "init", "正在生成卸载程序…")
	//time.Sleep(200 * time.Millisecond)
	//
	//// 释放卸载程序到安装目录
	//uninstallPath := filepath.Join(installPath, "uninstall.exe")
	//if err := os.WriteFile(uninstallPath, uninstallExe, 0755); err != nil {
	//	return Result{}, fmt.Errorf("写入卸载程序失败: %w", err)
	//}
	//
	//emit(98, "init", "正在保存安装状态…")
	//time.Sleep(200 * time.Millisecond)
	//
	//// 写入本地安装状态
	//now := time.Now().Format(time.RFC3339)
	//if err := saveInstallationState(InstallationState{
	//	Installed:   true,
	//	Version:     config.SystemVersion,
	//	InstalledAt: now,
	//	InstallPath: installPath,
	//}); err != nil {
	//	return Result{}, fmt.Errorf("写入安装状态失败: %w", err)
	//}

	emit(100, "init", "安装完成")

	return InstallResult{
		Success: true,
		Version: config.SystemVersion,
		Message: fmt.Sprintf("系统已安装到 %s\n凭证已保存到: %s\\credentials.txt\n卸载程序: %s\\uninstall.exe", installPath, installPath, installPath),
	}, nil
}

// EnterSystem 打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器）。
// 启动器窗口会隐藏，通过系统菜单栏托盘可随时返回。
func (s *LauncherService) EnterSystem() error {
	panic("EnterSystem")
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
