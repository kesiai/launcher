//go:build windows

package lite

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/config"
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
			return fmt.Errorf("检查安装目录失败, %+v", err)
		} else if len(entries) > 0 {
			return fmt.Errorf("安装目录不是空目录, 无法安装")
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(configs.Path, 0755); err != nil {
			return fmt.Errorf("安装目录不存在, 创建目录失败, %+v", err)
		}
	}

	progress.OnProgress(ctx, e, "端口检测", 0.2)

	// 端口检查: 3030, 13030, 5432, 6379, 1883, 9224, 8086
	ports := []uint16{3030, 13030, 5432, 6379, 1883, 9224, 8086}
	portPercent := 0.8 / float64(len(ports))
	for i, port := range ports {
		if v, err := utils.CheckIfPortUsed("tcp", port); err != nil {
			return fmt.Errorf("检测端口 %d 是否被占用失败, %+v", port, err)
		} else if v {
			return fmt.Errorf("端口 %d 已经占用", port)
		}
		slog.Info(fmt.Sprintf("环境检测: 检测端口 %d 是否可用, 通过", port))
		progress.OnProgress(ctx, e, "端口检测", 0.2+float64(i+1)*portPercent)
		time.Sleep(100 * time.Millisecond)
	}

	progress.OnProgress(ctx, e, "端口检测", 1)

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
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	nodePath := filepath.FromSlash(filepath.ToSlash(filepath.Join(configs.Path, "lib", "node")))
	if err := utils.AppendEnvironment("PATH", nodePath); err != nil {
		return fmt.Errorf("设置 NODE 环境变量失败: %+v", err)
	}
	if err := utils.AppendProcessEnvironment("PATH", nodePath); err != nil {
		return fmt.Errorf("设置进程 NODE 环境变量失败: %+v", err)
	}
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
// 卸载器在打包阶段先编译（task embed:uninstaller），放置到本包的 Uninstall.exe，
// 由安装器 //go:embed 内嵌；安装时释放为 <安装目录>/Uninstall.exe，
// 注册表的 UninstallString 即指向该文件。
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

	src, err := Uninstall.Open("Uninstall.exe")
	if err != nil {
		return fmt.Errorf("读取内嵌卸载程序失败, %+v", err)
	}
	defer src.Close()

	target, err := os.OpenFile(filepath.Join(configs.Path, "Uninstall.exe"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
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
		_ = os.Remove(filepath.Join(configs.Path, "Uninstall.exe"))
	}
}

// 写入注册表
type registryStep struct{}

func (r *registryStep) Name() string {
	return "registry"
}

func (r *registryStep) Title() string {
	return "注册平台信息"
}

func (r *registryStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (r *registryStep) Before(ctx context.Context) error {
	return nil
}

func (r *registryStep) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	registry := utils.RegistryInfo{
		DisplayName:     config.SystemName,
		DisplayVersion:  config.SystemVersion,
		DisplayIcon:     filepath.Join(configs.Path, "Uninstall.exe"),
		SystemType:      "Lite",
		Publisher:       "KESI",
		InstallAt:       time.Now().Format(time.DateTime),
		UninstallString: filepath.Join(configs.Path, "Uninstall.exe"),
	}

	if err := utils.WriteRegistryInfo(registry); err != nil {
		return err
	}

	slog.Info("写入注册表: 完成")

	return nil
}

func (r *registryStep) After(ctx context.Context) error {
	return nil
}

func (r *registryStep) Finally(ctx context.Context, success bool) {

}
