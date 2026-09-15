//go:build windows

package windows_supervisor

import (
	"context"
	"kesi/launcher/pkg/task"
)

var _ task.Step = (*stopServicesStep)(nil)

// stopServicesStep 停止平台服务步骤：把 Kesi / kesi-supervisor / KesiPgsql 三个服务的
// 停止合并为一个步骤，各服务作为子步骤依次执行，服务名随进度展示
// （如「停止平台服务-kesi-supervisor 50%」）。
//
// 复用现有 stopServiceStep 的实现，不改动该步骤（子步骤结构完全一致）。
type stopServicesStep struct {
	services []*stopServiceStep
}

func newStopServicesStep(services ...*stopServiceStep) *stopServicesStep {
	return &stopServicesStep{services: services}
}

func (s *stopServicesStep) Name() string {
	return "stop-services"
}

func (s *stopServicesStep) Title() string {
	return "停止平台服务"
}

func (s *stopServicesStep) Prepare(ctx context.Context) (bool, error) {
	for _, svc := range s.services {
		if ok, err := svc.Prepare(ctx); err != nil || !ok {
			return ok, err
		}
	}
	return true, nil
}

func (s *stopServicesStep) Before(ctx context.Context) error {
	// 子步骤的 Before 在各自执行前运行
	return nil
}

func (s *stopServicesStep) Execute(ctx context.Context, progress task.Progress) error {
	total := len(s.services)
	for i, svc := range s.services {
		begin := float64(i) / float64(total)
		end := float64(i+1) / float64(total)

		// 子步骤进度均匀映射到本步骤区间；服务停止无细粒度进度，
		// 在子步骤开始/完成时分别推进到区间起点/终点。
		progress.OnProgress(ctx, s, svc.serviceName, begin)
		if err := svc.Before(ctx); err != nil {
			return err
		}
		if err := svc.Execute(ctx, task.ProgressFn(func(ctx context.Context, _ task.Step, _ string, pr float64) {
			progress.OnProgress(ctx, s, svc.serviceName, begin+pr*(end-begin))
		})); err != nil {
			return err
		}
		if err := svc.After(ctx); err != nil {
			return err
		}
		progress.OnProgress(ctx, s, svc.serviceName, end)
	}
	return nil
}

func (s *stopServicesStep) After(ctx context.Context) error {
	return nil
}

func (s *stopServicesStep) Finally(ctx context.Context, success bool) {
	// 执行器只调用外层步骤的 Finally，转调子步骤（当前为空实现，保留扩展语义）
	for _, svc := range s.services {
		svc.Finally(ctx, success)
	}
}
