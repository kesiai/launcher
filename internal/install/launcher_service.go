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

// GetConfig 获取当前系统的安装配置
func (s *LauncherService) GetConfig() InstallConfig {
	return s.svc.GetConfig()
}

// GetSteps 获取当前系统的安装步骤列表
func (s *LauncherService) GetSteps() ([]InstallStepStatus, error) {
	return s.steps, nil
}

// stepIndex 返回步骤在列表中的下标，找不到时返回 0
func (s *LauncherService) stepIndex(id string) int {
	for i := range s.steps {
		if s.steps[i].ID == id {
			return i
		}
	}
	return 0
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
		OpsURL:          config.OpsURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

// InstallSystem 执行系统安装。
// 将安装包（在线下载或内嵌）解压到指定的安装目录，然后初始化服务。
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

	// 每个步骤均分整个进度区间；起始 0%，收尾由安装成功后的 emit(100) 完成。
	total := len(s.steps)
	if total == 0 {
		total = 1
	}
	span := 100 / total
	stepRange := func(idx int) (start, end int) {
		return idx * span, (idx + 1) * span
	}

	executor := s.svc.CreateExecutor(context.Background(), InstallConfigs{Path: installPath})
	executor.OnNextStep(func(step task.Step) {
		slog.Info(fmt.Sprintf("安装平台: 执行安装步骤 '%s'", step.Title()))
		start, _ := stepRange(s.stepIndex(step.Name()))
		setStep(step.Name(), StepStatusRunning, step.Title())
		emit(max(start, 1), step.Name(), fmt.Sprintf("正在执行 %s", step.Title()))
	})
	executor.OnStepComplete(func(step task.Step, err error) {
		idx := s.stepIndex(step.Name())
		if err != nil {
			slog.Info(fmt.Sprintf("安装平台: 执行安装步骤 '%s' 失败, %+v", step.Title(), err))
			setStep(step.Name(), StepStatusError, fmt.Sprintf("执行失败: %v", err))
			_, end := stepRange(idx)
			emit(end, step.Name(), s.steps[idx].Message)
			return
		}
		slog.Info(fmt.Sprintf("安装平台: 已完成安装步骤 '%s'", step.Title()))
		setStep(step.Name(), StepStatusDone, "已完成")
		_, end := stepRange(idx)
		emit(end, step.Name(), "已完成")
	})

	err := executor.Start(context.Background(), task.ProgressFn(func(ctx context.Context, step task.Step, subStep string, progress float64) {
		// 步骤内进度 0-1 映射到该步骤占用的全局百分比区间
		idx := s.stepIndex(step.Name())
		start, end := stepRange(idx)
		percent := start + int(progress*float64(end-start))
		if subStep != "" {
			setStep(step.Name(), StepStatusRunning, fmt.Sprintf("%s %d%%", subStep, int(progress*100)))
		} else {
			setStep(step.Name(), StepStatusRunning, fmt.Sprintf("%s %d%%", step.Title(), int(progress*100)))
		}
		emit(percent, step.Name(), s.steps[idx].Message)
	}))
	if err != nil {
		return InstallResult{}, err
	}

	emit(100, "init", "安装完成")

	return InstallResult{
		Success: true,
		Version: config.SystemVersion,
		Message: fmt.Sprintf("系统已安装到 %s\n凭证已保存到: %s\\credentials.txt\n卸载程序: %s\\uninstall.exe", installPath, installPath, installPath),
	}, nil
}

// EnterSystem 打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器）。
// 启动器窗口会隐藏，通过系统菜单栏托盘可随时返回。
//
// 窗口操作由各入口（cmd/<binary>/main.go）通过 SetEnterSystemFn 注入，
// 因为窗口对象定义在 main 包中。
func (s *LauncherService) EnterSystem() error {
	if enterSystemFn != nil {
		return enterSystemFn()
	}
	return fmt.Errorf("未配置进入系统的窗口处理函数")
}

// OpenOpsConsole 打开运维管理窗口（顶层加载运维页面，应用内展示）。
// 启动器窗口会隐藏，通过系统菜单栏托盘可随时返回。
//
// 窗口操作由各入口（cmd/<binary>/main.go）通过 SetOpenOpsFn 注入，
// 因为窗口对象定义在 main 包中。
func (s *LauncherService) OpenOpsConsole() error {
	if openOpsFn != nil {
		return openOpsFn()
	}
	return fmt.Errorf("未配置打开运维管理的窗口处理函数")
}

// HideToTray 隐藏启动器窗口到系统托盘（应用与平台服务保持运行）。
// 由前端关闭确认组件在用户点击「确认」后调用。
//
// 窗口操作由各入口（cmd/<binary>/main.go）通过 SetHideToTrayFn 注入。
func (s *LauncherService) HideToTray() error {
	if hideToTrayFn != nil {
		hideToTrayFn()
		return nil
	}
	return fmt.Errorf("未配置隐藏到托盘的窗口处理函数")
}

// UninstallSystem 启动独立卸载程序（安装目录下的 Uninstall.exe，路径来自注册表），
// 然后退出启动器。卸载流程由同安装方式的独立卸载器（cmd/<variant>/uninstall）完成。
func (s *LauncherService) UninstallSystem() (InstallResult, error) {
	if uninstallFn != nil {
		return uninstallFn()
	}
	return InstallResult{}, fmt.Errorf("未配置卸载处理函数")
}

// QuitApp 退出启动器。
func (s *LauncherService) QuitApp() error {
	application.Get().Quit()
	return nil
}
