package task

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/i18n"
)

var TaskConfigsCtxKey = new(configsCtxKey)
var _ Progress = (ProgressFn)(nil)

type configsCtxKey struct{}

// Progress 进度
type Progress interface {
	// OnProgress 更新进度
	//
	// step 当前执行的步骤
	//
	// subStep 子步骤
	//
	// progress 当前步骤的执行进度 0 - 1
	OnProgress(ctx context.Context, step Step, subStep string, progress float64)
}

type ProgressFn func(ctx context.Context, step Step, subString string, progress float64)

func (pf ProgressFn) OnProgress(ctx context.Context, step Step, subString string, progress float64) {
	pf(ctx, step, subString, progress)
}

// Step 执行步骤
type Step interface {
	// Name 步骤名称
	Name() string
	// Title 步骤标题
	Title() string
	// Prepare 执行前置条件检查, 检查失败时返回错误
	//
	// 如果返回 true, 则继续执行当前步骤, 返回 false 表示跳过执行当前步骤.
	Prepare(ctx context.Context) (bool, error)

	// Before 执行安装前置处理
	Before(ctx context.Context) error

	// Execute 执行安装
	Execute(ctx context.Context, progress Progress) error

	// After 执行安装后置处理. 只有当前步骤执行成功时才会执行该步骤
	After(ctx context.Context) error

	// Finally 执行安装后置处理. 无论执行功还是失败都会执行.
	//
	// 只有 Prepare 前置检查通过后, 才会执行该方法
	//
	// success 当前步骤执行结果
	Finally(ctx context.Context, success bool)
}

type Executor struct {
	// 安装配置
	configs any
	// 所有执行步骤
	steps []Step
	// 当前正在执行的步骤
	//
	// -1 表示未开始
	stepIndex int
	// 当前正在执行的步骤进度
	stepProgress float64

	onNext         func(step Step)
	onStepComplete func(step Step, err error)
}

func NewExecutor(configs any, steps []Step) *Executor {
	return &Executor{
		configs:      configs,
		steps:        steps,
		stepIndex:    -1,
		stepProgress: 0,
	}
}

func (e *Executor) OnNextStep(fn func(step Step)) {
	e.onNext = fn
}

func (e *Executor) OnStepComplete(fn func(step Step, err error)) {
	e.onStepComplete = fn
}

// Start 开始执行
func (e *Executor) Start(ctx context.Context, progress Progress) error {
	newCtx := context.WithValue(ctx, TaskConfigsCtxKey, e.configs)
	return e.next(newCtx, progress)
}

// 执行下一步骤
func (e *Executor) next(ctx context.Context, progress Progress) error {
	if e.stepIndex == -1 {
		e.stepIndex = 0
		return e.next(ctx, progress)
	} else if e.stepIndex == len(e.steps) {
		return nil
	}

	step := e.steps[e.stepIndex]
	// 包装错误的步骤标题按 ID 翻译（未命中回退原始标题），随当前语言显示。
	if v, err := step.Prepare(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("task.prepare-failed", i18n.StepTitle(step.Name(), step.Title()), err))
	} else if !v {
		e.stepIndex++
		return e.next(ctx, progress)
	}

	var success bool
	var err error
	defer func() {
		step.Finally(ctx, success)
	}()

	if e.onNext != nil {
		e.onNext(step)
	}

	if err = step.Before(ctx); err != nil {
		success = false
		if e.onStepComplete != nil {
			e.onStepComplete(step, err)
		}
		return fmt.Errorf("%s", i18n.Tf("task.before-failed", i18n.StepTitle(step.Name(), step.Title()), err))
	}

	if err = step.Execute(ctx, progress); err != nil {
		success = false
		if e.onStepComplete != nil {
			e.onStepComplete(step, err)
		}
		return fmt.Errorf("%s", i18n.Tf("task.exec-failed", i18n.StepTitle(step.Name(), step.Title()), err))
	}

	if err = step.After(ctx); err != nil {
		success = false
		if e.onStepComplete != nil {
			e.onStepComplete(step, err)
		}
		return fmt.Errorf("%s", i18n.Tf("task.after-failed", i18n.StepTitle(step.Name(), step.Title()), err))
	}

	if e.onStepComplete != nil {
		e.onStepComplete(step, err)
	}

	success = true
	e.stepIndex++
	return e.next(ctx, progress)
}
