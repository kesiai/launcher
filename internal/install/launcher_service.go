package install

import (
	"context"
	"errors"
	"fmt"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"log/slog"
	"runtime"
	"sync"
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

	// serviceMu 互斥服务启停操作：停止可能耗时数分钟，
	// 同一时刻只允许一个启动/停止在执行，并发调用直接返回忙。
	serviceMu sync.Mutex
}

func NewLauncherService(svc InstallService) *LauncherService {
	var steps []InstallStepStatus
	for _, step := range svc.GetSteps(context.Background()) {
		steps = append(steps, InstallStepStatus{
			ID:     step.ID,
			Title:  step.Title,
			Status: StepStatusPending,
			// 占位中文：构造发生在前端 SetLocale 之前，展示时由
			// displaySteps 按 pending 状态重译（见 displaySteps）。
			Message: "等待开始",
		})
	}
	return &LauncherService{
		svc:   svc,
		steps: steps,
	}
}

// SetLocale 设置界面语言（前端启动时与手动切换时调用）。
// 每次调用记录语言日志（前端每次启动都会先调一次，即为启动语言日志）。
// 设置后广播 "locale:changed" 事件：cmd mains 在 Go 侧订阅并重建
// 窗口标题与托盘菜单（它们在 SetLocale 之前已按默认中文创建）。
func (s *LauncherService) SetLocale(locale string) error {
	slog.Info(fmt.Sprintf("界面语言: %s", locale))
	i18n.SetLang(locale)
	application.Get().Event.Emit("locale:changed", locale)
	return nil
}

// displaySteps 返回面向前端的步骤状态副本：标题按稳定步骤 ID 翻译
// （未命中回退平台原始标题）；pending 的 Message 在读取时重译 ——
// 执行期消息由 setStep 以当前语言写入（执行必然发生在前端启动
// await SetLocale 之后），无需重译。
// 回退标题从 svc 现取而非用构造时快照：带参标题（如 "下载安装包
// Package.zip"）由步骤 Title() 自行翻译，构造发生在 SetLocale 之前，
// 快照会把语言固定为中文。
func (s *LauncherService) displaySteps() []InstallStepStatus {
	steps := make([]InstallStepStatus, len(s.steps))
	copy(steps, s.steps)
	fresh := s.svc.GetSteps(context.Background())
	for i := range steps {
		fallback := steps[i].Title
		if i < len(fresh) && fresh[i].ID == steps[i].ID {
			fallback = fresh[i].Title
		}
		steps[i].Title = i18n.StepTitle(steps[i].ID, fallback)
		if steps[i].Status == StepStatusPending {
			steps[i].Message = i18n.T("msg.pending")
		}
	}
	return steps
}

// GetConfig 获取当前系统的安装配置
func (s *LauncherService) GetConfig() InstallConfig {
	return s.svc.GetConfig()
}

// GetSteps 获取当前系统的安装步骤列表
func (s *LauncherService) GetSteps() ([]InstallStepStatus, error) {
	return s.displaySteps(), nil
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
		return InstallationStatus{}, errors.New(i18n.Tf("err.common.read-state", err))
	}

	status := InstallationStatus{
		Installed:   state.Installed,
		Version:     state.Version,
		InstalledAt: state.InstalledAt,
		CheckedAt:   time.Now().Format(time.RFC3339),
	}
	if state.Installed {
		status.Message = i18n.T("msg.check-installed")
	} else {
		status.Message = i18n.T("msg.check-not-installed")
	}

	// 已安装且平台支持服务控制时，填充服务运行状态（所有服务都在运行才为 true）。
	// 查询失败仅记录警告，不影响安装状态判定（前端依赖它决定进入哪个视图）。
	if state.Installed {
		if controller, ok := s.svc.(ServiceController); ok {
			running, err := controller.ServicesRunning(context.Background())
			if err != nil {
				slog.Warn(fmt.Sprintf("安装平台: 查询服务运行状态失败, %+v", err))
			} else {
				status.Running = running
			}
		}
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
			Steps:   s.displaySteps(),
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
		title := i18n.StepTitle(step.Name(), step.Title())
		setStep(step.Name(), StepStatusRunning, title)
		emit(max(start, 1), step.Name(), i18n.Tf("msg.executing", title))
	})
	executor.OnStepComplete(func(step task.Step, err error) {
		idx := s.stepIndex(step.Name())
		if err != nil {
			slog.Info(fmt.Sprintf("安装平台: 执行安装步骤 '%s' 失败, %+v", step.Title(), err))
			setStep(step.Name(), StepStatusError, i18n.Tf("msg.step-failed", err))
			_, end := stepRange(idx)
			emit(end, step.Name(), s.steps[idx].Message)
			return
		}
		slog.Info(fmt.Sprintf("安装平台: 已完成安装步骤 '%s'", step.Title()))
		setStep(step.Name(), StepStatusDone, i18n.T("msg.done"))
		_, end := stepRange(idx)
		emit(end, step.Name(), i18n.T("msg.done"))
	})

	err := executor.Start(context.Background(), task.ProgressFn(func(ctx context.Context, step task.Step, subStep string, progress float64) {
		// 步骤内进度 0-1 映射到该步骤占用的全局百分比区间
		idx := s.stepIndex(step.Name())
		start, end := stepRange(idx)
		percent := start + int(progress*float64(end-start))
		if subStep != "" {
			setStep(step.Name(), StepStatusRunning, i18n.Tf("msg.step-progress", subStep, int(progress*100)))
		} else {
			setStep(step.Name(), StepStatusRunning, i18n.Tf("msg.step-progress", i18n.StepTitle(step.Name(), step.Title()), int(progress*100)))
		}
		emit(percent, step.Name(), s.steps[idx].Message)
	}))
	if err != nil {
		return InstallResult{}, err
	}

	emit(100, "init", i18n.T("msg.install-complete"))

	return InstallResult{
		Success: true,
		Version: config.SystemVersion,
		Message: i18n.Tf("msg.install-result", installPath, installPath, installPath),
	}, nil
}

// serviceController 返回平台的服务控制器；平台未实现时返回 nil。
func (s *LauncherService) serviceController() ServiceController {
	if controller, ok := s.svc.(ServiceController); ok {
		return controller
	}
	return nil
}

// StartServices 启动平台服务。
// 平台按自身规定的顺序启动（如 lite_supervisor：kesi-supervisor → KesiPgsql → Kesi），
// 已在运行的服务跳过。
func (s *LauncherService) StartServices() error {
	controller := s.serviceController()
	if controller == nil {
		return errors.New(i18n.T("err.common.service-ops-unsupported"))
	}
	if !s.serviceMu.TryLock() {
		return errors.New(i18n.T("err.common.service-ops-busy"))
	}
	defer s.serviceMu.Unlock()
	return controller.StartServices(context.Background())
}

// StopServices 停止平台服务。
// 按启动的相反顺序停止（如 lite_supervisor：Kesi → KesiPgsql → kesi-supervisor），
// 已停止的服务跳过。停止可能耗时数分钟，前端应在操作期间禁用按钮。
func (s *LauncherService) StopServices() error {
	controller := s.serviceController()
	if controller == nil {
		return errors.New(i18n.T("err.common.service-ops-unsupported"))
	}
	if !s.serviceMu.TryLock() {
		return errors.New(i18n.T("err.common.service-ops-busy"))
	}
	defer s.serviceMu.Unlock()
	return controller.StopServices(context.Background())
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
	// 先放行 darwin 入口的 ShouldQuit 拦截（未注入时为空操作）
	if allowQuitFn != nil {
		allowQuitFn()
	}
	application.Get().Quit()
	return nil
}

// QuitFromTray 托盘"退出"确认后的退出。
// darwin 便携模式：平台服务随启动器进程存活，先停止服务再退出
// （停止失败仅告警、不阻断退出；OnShutdown 里的停止兜底会跳过已停服务）；
// 其它平台服务独立于启动器运行，直接退出，平台不受影响。
//
// darwin 前端确认后不直接等待本方法（退出会同步销毁 webview，销毁后
// 调用的 Promise 无法 resolve），而是先 await StopServices() 等服务停止
// 完成（确认组件显示"退出中"），再调用本方法 —— 此处的停止通常已是
// 幂等跳过，仅作兜底。
func (s *LauncherService) QuitFromTray() error {
	if runtime.GOOS == "darwin" {
		if err := s.StopServices(); err != nil {
			slog.Warn(fmt.Sprintf("退出前停止平台服务失败, %+v", err))
		}
	}
	// 先放行 darwin 入口的 ShouldQuit 拦截（未注入时为空操作）
	if allowQuitFn != nil {
		allowQuitFn()
	}
	application.Get().Quit()
	return nil
}
