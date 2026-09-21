package uninstall

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ---------------------------------------------------------------------------
// LauncherService：卸载启动器后端服务，注册给前端调用。
//
// 命名上与 install 的 LauncherService 对齐（两个服务都在 Wails 注册时使用
// 相同的类型名，区别仅来自包路径）。
// ---------------------------------------------------------------------------

// LauncherService 卸载启动器后端服务。
type LauncherService struct {
	svc   UninstallService
	steps []UninstallStepStatus
}

// NewLauncherService 使用指定的平台实现构造 Wails 服务。
func NewLauncherService(svc UninstallService) *LauncherService {
	var steps []UninstallStepStatus
	for _, step := range svc.GetSteps(context.Background()) {
		steps = append(steps, UninstallStepStatus{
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

// SetLocale 设置界面语言（前端启动时与手动切换「中 / EN」时调用）。
// 每次调用记录语言日志（前端每次启动都会先调一次，即为启动语言日志）。
// 设置后广播 "locale:changed" 事件：cmd main 在 Go 侧订阅并重建窗口标题。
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
func (s *LauncherService) displaySteps() []UninstallStepStatus {
	steps := make([]UninstallStepStatus, len(s.steps))
	copy(steps, s.steps)
	for i := range steps {
		steps[i].Title = i18n.StepTitle(steps[i].ID, steps[i].Title)
		if steps[i].Status == StepStatusPending {
			steps[i].Message = i18n.T("msg.pending")
		}
	}
	return steps
}

// stepIndex 返回步骤在列表中的下标，找不到时返回 0。
func (s *LauncherService) stepIndex(id string) int {
	for i := range s.steps {
		if s.steps[i].ID == id {
			return i
		}
	}
	return 0
}

// GetSteps 获取当前平台的卸载步骤列表（供前端展示）。
func (s *LauncherService) GetSteps() ([]UninstallStepStatus, error) {
	return s.displaySteps(), nil
}

// GetInstallPath 读取平台安装路径（由平台 UninstallService 实现提供）。
func (s *LauncherService) GetInstallPath() (string, error) {
	return s.svc.GetInstallPath()
}

// UninstallSystem 执行系统卸载。
//
// 进度事件契约：通过 "uninstall:progress" 事件推送 UninstallProgress。
func (s *LauncherService) UninstallSystem() (UninstallResult, error) {
	installPath, err := s.GetInstallPath()
	if err != nil {
		return UninstallResult{}, err
	}

	emit := func(percent int, current, message string) {
		application.Get().Event.Emit("uninstall:progress", UninstallProgress{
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

	// 每个步骤均分整个进度区间；起始 0%，收尾由卸载成功后的 emit(100) 完成。
	total := len(s.steps)
	if total == 0 {
		total = 1
	}
	span := 100 / total
	stepRange := func(idx int) (start, end int) {
		return idx * span, (idx + 1) * span
	}

	executor := s.svc.CreateExecutor(context.Background(), UninstallConfigs{Path: installPath})
	executor.OnNextStep(func(step task.Step) {
		slog.Info(fmt.Sprintf("卸载平台: 执行卸载步骤 '%s'", step.Title()))
		start, _ := stepRange(s.stepIndex(step.Name()))
		title := i18n.StepTitle(step.Name(), step.Title())
		setStep(step.Name(), StepStatusRunning, title)
		emit(max(start, 1), step.Name(), i18n.Tf("msg.executing", title))
	})
	executor.OnStepComplete(func(step task.Step, err error) {
		idx := s.stepIndex(step.Name())
		if err != nil {
			slog.Info(fmt.Sprintf("卸载平台: 执行卸载步骤 '%s' 失败, %+v", step.Title(), err))
			setStep(step.Name(), StepStatusError, i18n.Tf("msg.step-failed", err))
			_, end := stepRange(idx)
			emit(end, step.Name(), s.steps[idx].Message)
			return
		}
		slog.Info(fmt.Sprintf("卸载平台: 已完成卸载步骤 '%s'", step.Title()))
		setStep(step.Name(), StepStatusDone, i18n.T("msg.done"))
		_, end := stepRange(idx)
		emit(end, step.Name(), i18n.T("msg.done"))
	})

	err = executor.Start(context.Background(), task.ProgressFn(func(ctx context.Context, step task.Step, subStep string, progress float64) {
		// 步骤内进度 0-1 映射到该步骤占用的全局百分比区间
		idx := s.stepIndex(step.Name())
		start, end := stepRange(idx)
		percent := start + int(progress*float64(end-start))
		title := i18n.StepTitle(step.Name(), step.Title())
		if subStep != "" {
			setStep(step.Name(), StepStatusRunning, i18n.Tf("msg.substep-progress", title, subStep, int(progress*100)))
		} else {
			setStep(step.Name(), StepStatusRunning, i18n.Tf("msg.step-progress", title, int(progress*100)))
		}
		emit(percent, step.Name(), s.steps[idx].Message)
	}))
	if err != nil {
		return UninstallResult{}, err
	}

	emit(100, "done", i18n.T("msg.uninstall-complete"))

	return UninstallResult{
		Success: true,
		Version: config.SystemVersion,
		Message: i18n.Tf("msg.uninstalled", installPath),
	}, nil
}

// QuitApp 退出卸载程序。
func (s *LauncherService) QuitApp() error {
	application.Get().Quit()
	return nil
}
