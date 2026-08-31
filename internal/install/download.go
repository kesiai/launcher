package install

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"runtime"
	"time"
)

var _ task.Step = (*downloadSetupPackage)(nil)

// 下载安装包
type downloadSetupPackage struct {
}

func (d *downloadSetupPackage) Name() string {
	return "download"
}

func (d *downloadSetupPackage) Title() string {
	return "正在下载安装包…"
}

func (d *downloadSetupPackage) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (d *downloadSetupPackage) Before(ctx context.Context) error {
	return nil
}

func (d *downloadSetupPackage) Execute(ctx context.Context, progress task.Progress) error {
	os := ""
	arch := ""

	switch runtime.GOOS {
	case "darwin":
		os = "darwin"
	case "linux":
		if utils.IsAlpine() {
			os = "alpine"
		} else {
			os = "linux"
		}
	case "windows":
		os = "windows"
	default:
		return fmt.Errorf("平台不支持 %s 系统", runtime.GOOS)
	}

	switch runtime.GOARCH {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	case "loong64":
		arch = "loong64"
	default:
		return fmt.Errorf("平台不支持 %s CPU 架构", runtime.GOARCH)
	}

	_ = os
	_ = arch

	time.Sleep(120 * time.Second)

	return nil
}

func (d *downloadSetupPackage) After(ctx context.Context) error {
	return nil
}

func (d *downloadSetupPackage) Finally(ctx context.Context, success bool) {

}
