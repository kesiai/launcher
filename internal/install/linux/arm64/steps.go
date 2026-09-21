package linux_arm64

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

type envCheckStep struct {
}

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
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	if _, err := os.Stat(configs.Path); err == nil {
		entries, err := os.ReadDir(configs.Path)
		if err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.dir-stat-failed", err))
		} else if len(entries) > 0 {
			return fmt.Errorf("%s", i18n.T("err.common.dir-not-empty"))
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(configs.Path, 0755); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.dir-create-failed", err))
		}
	}

	progress.OnProgress(ctx, e, i18n.T("sub.port-check"), 0.2)

	// 端口检查: 3030, 13030, 5432, 6379, 1883, 9224, 8086
	ports := []uint16{3030, 13030, 5432, 6379, 1883, 9224, 8086}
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

type initServiceStep struct {
}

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
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	cred, err := InitServices(ctx, i, configs.Path, progress)
	if err != nil {
		return err
	}
	_ = cred
	return nil
}

func (i *initServiceStep) After(ctx context.Context) error {
	return nil
}

func (i *initServiceStep) Finally(ctx context.Context, success bool) {

}

// releaseUninstallerStep 释放内嵌的卸载程序到安装目录。
// 卸载器在打包阶段先编译（task linux:embed:uninstaller），放置到本包的 Uninstall（无 .exe，
// 见 assets.go 的 //go:embed），由安装器内嵌；安装时释放为 <安装目录>/uninstall。
type releaseUninstallerStep struct{}

func (r *releaseUninstallerStep) Name() string {
	return "release-uninstaller"
}

func (r *releaseUninstallerStep) Title() string {
	return "安装卸载程序"
}

func (r *releaseUninstallerStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (r *releaseUninstallerStep) Before(ctx context.Context) error {
	return nil
}

func (r *releaseUninstallerStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)

	src, err := Uninstall.Open("Uninstall")
	if err != nil {
		return fmt.Errorf("读取内嵌卸载程序失败, %+v", err)
	}
	defer src.Close()

	target, err := os.OpenFile(filepath.Join(configs.Path, "uninstall"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("释放卸载程序失败, %+v", err)
	}
	defer target.Close()

	if _, err := io.Copy(target, src); err != nil {
		return fmt.Errorf("释放卸载程序失败, %+v", err)
	}

	slog.Info("释放卸载程序: 完成")
	progress.OnProgress(ctx, r, "", 1)
	return nil
}

func (r *releaseUninstallerStep) After(ctx context.Context) error {
	return nil
}

func (r *releaseUninstallerStep) Finally(ctx context.Context, success bool) {
	if !success {
		configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
		_ = os.Remove(filepath.Join(configs.Path, "uninstall"))
	}
}
