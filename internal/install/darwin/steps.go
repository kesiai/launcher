package darwin

import (
	"context"
	"fmt"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// 便携模式的安装引导步骤（安装目标固定为应用根目录，无路径选择）：
//
//	env-check      运行环境检查（端口占用）
//	init-service   系统初始化：替换配置占位符、初始化 InfluxDB、
//	               落盘凭证 credentials.txt（"已初始化"的判定依据）
//	start-service  启动 supervisor 与 operation（与启动器后台启动共用逻辑）

var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*startServiceStep)(nil)

// portableSteps 返回便携模式的安装步骤列表。
func portableSteps() []task.Step {
	return []task.Step{
		&envCheckStep{},
		&initServiceStep{},
		&startServiceStep{},
	}
}

// installRoot 从执行器上下文取安装根目录（便携模式下即应用根目录）。
func installRoot(ctx context.Context) string {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	return configs.Path
}

// ---------------------------------------------------------------------------
// 环境检查
// ---------------------------------------------------------------------------

// envCheckStep 运行环境检查：平台依赖的端口是否被占用。
// 便携模式不做安装目录检查 —— 载荷已在 .app 内，目录必然非空。
type envCheckStep struct{}

func (e *envCheckStep) Name() string {
	return "env-check"
}

func (e *envCheckStep) Title() string {
	return "运行环境检查"
}

func (e *envCheckStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (e *envCheckStep) Before(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Execute(ctx context.Context, progress task.Progress) error {
	// 端口检查: 3030, 13030, 6379, 1883, 9224, 8086
	// （平台数据库已换 SQLite 内嵌，无 5432）
	ports := []uint16{3030, 13030, 6379, 1883, 9224, 8086}
	portPercent := 0.8 / float64(len(ports))
	for i, port := range ports {
		if v, err := utils.CheckIfPortUsed("tcp", port); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.port-check-failed", port, err))
		} else if v {
			return fmt.Errorf("%s", i18n.Tf("err.common.port-in-use", port))
		}
		slog.Info(fmt.Sprintf("环境检测: 检测端口 %d 是否可用, 通过", port))
		progress.OnProgress(ctx, e, i18n.T("sub.port-check"), 0.2+float64(i+1)*portPercent)
		time.Sleep(100 * time.Millisecond)
	}

	progress.OnProgress(ctx, e, i18n.T("sub.port-check"), 1)
	return nil
}

func (e *envCheckStep) After(ctx context.Context) error {
	return nil
}

func (e *envCheckStep) Finally(ctx context.Context, success bool) {
}

// ---------------------------------------------------------------------------
// 系统初始化
// ---------------------------------------------------------------------------

// initServiceStep 系统初始化：规范化载荷、替换配置占位符、初始化
// InfluxDB、落盘凭证（详见 init_services.go 的 InitServices）。
//
// credentials.txt 在流程最后才写入，是"已初始化"的判定依据
// （run_services.go 的 Initialized），因此本步骤失败时不会留下
// "看起来已初始化"的半成品状态。
type initServiceStep struct{}

func (i *initServiceStep) Name() string {
	return "init-service"
}

func (i *initServiceStep) Title() string {
	return "初始化服务"
}

func (i *initServiceStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (i *initServiceStep) Before(ctx context.Context) error {
	return nil
}

func (i *initServiceStep) Execute(ctx context.Context, progress task.Progress) error {
	root := installRoot(ctx)

	progress.OnProgress(ctx, i, i18n.T("sub.check-init-status"), 0.05)
	if Initialized(root) {
		slog.Info("初始化服务: 检测到凭证已存在，跳过初始化")
		progress.OnProgress(ctx, i, i18n.T("sub.already-init"), 1)
		return nil
	}

	// 多实例互斥：初始化会生成随机凭证并写进配置与数据库，
	// 并发执行会导致密码错乱。锁被另一存活实例持有时等它完成。
	lockPath := filepath.Join(root, initLockFile)
	lock, err := acquireInitLock(lockPath)
	if err != nil {
		if waitErr := waitForCredentials(root, 120*time.Second); waitErr != nil {
			return fmt.Errorf("%v, %w", err, waitErr)
		}
		progress.OnProgress(ctx, i, i18n.T("sub.other-instance-init"), 1)
		return nil
	}
	defer os.Remove(lockPath)
	_, _ = fmt.Fprintf(lock, "%d\n", os.Getpid())
	_ = lock.Close()

	// 双重检查：等锁期间另一实例可能已完成初始化
	if Initialized(root) {
		progress.OnProgress(ctx, i, i18n.T("sub.already-init"), 1)
		return nil
	}

	return InitServices(ctx, i, root, progress)
}

func (i *initServiceStep) After(ctx context.Context) error {
	return nil
}

func (i *initServiceStep) Finally(ctx context.Context, success bool) {
	// 失败无需清理：占位符替换幂等（已替换的不再匹配）、临时 influxd 由
	// InitServices 自行关停；凭证未写入即视为未初始化，下次可安全重试。
}

// ---------------------------------------------------------------------------
// 启动服务
// ---------------------------------------------------------------------------

// startServiceStep 启动 supervisor 与 operation（幂等），安装完成后
// 平台立即可用；后续启动由启动器后台入口（EnsureServicesRunning）拉起。
type startServiceStep struct{}

func (s *startServiceStep) Name() string {
	return "start-service"
}

func (s *startServiceStep) Title() string {
	return "启动平台服务"
}

func (s *startServiceStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (s *startServiceStep) Before(ctx context.Context) error {
	return nil
}

func (s *startServiceStep) Execute(ctx context.Context, progress task.Progress) error {
	root := installRoot(ctx)

	progress.OnProgress(ctx, s, i18n.T("sub.start-supervisor-op"), 0.5)
	if err := StartPlatformServices(root); err != nil {
		return err
	}

	progress.OnProgress(ctx, s, "", 1)
	return nil
}

func (s *startServiceStep) After(ctx context.Context) error {
	return nil
}

func (s *startServiceStep) Finally(ctx context.Context, success bool) {
}
