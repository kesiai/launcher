package common

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

var _ task.Step = (*DownloadSetupPackage)(nil)

// DownloadSetupPackage 下载安装包
type DownloadSetupPackage struct {
}

func (d *DownloadSetupPackage) Name() string {
	return "download"
}

func (d *DownloadSetupPackage) Title() string {
	// 标题带安装包文件名参数，在 Title() 里直接完成带参翻译
	// （服务层 StepTitle 边界拿不到文件名，会回退到本标题）。
	return i18n.Tf("step.download", "Package.zip")
}

func (d *DownloadSetupPackage) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (d *DownloadSetupPackage) Before(ctx context.Context) error {
	return nil
}

func (d *DownloadSetupPackage) Execute(ctx context.Context, progress task.Progress) error {
	osName := ""
	arch := ""

	switch runtime.GOOS {
	case "darwin":
		osName = "darwin"
	case "linux":
		if utils.IsAlpine() {
			osName = "alpine"
		} else {
			osName = "linux"
		}
	case "windows":
		osName = "windows"
	default:
		return fmt.Errorf("%s", i18n.Tf("err.common.unsupported-os", runtime.GOOS))
	}

	switch runtime.GOARCH {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	case "loong64":
		arch = "loong64"
	default:
		return fmt.Errorf("%s", i18n.Tf("err.common.unsupported-arch", runtime.GOARCH))
	}

	_ = osName
	_ = arch

	resp, err := http.DefaultClient.Get("http://192.168.124.35:3030/rest/core/fileServer/mediaLibrary/default/Package.zip")
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return fmt.Errorf("%s", i18n.Tf("err.common.package-not-exists", "Package.zip"))
	} else if resp.StatusCode != 200 {
		if data, err := io.ReadAll(resp.Body); err == nil && len(data) > 0 {
			return fmt.Errorf("%s", i18n.Tf("err.common.download-failed-body", string(data)))
		}
		return fmt.Errorf("%s", i18n.T("err.common.download-failed-plain"))
	}

	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	packageFile := filepath.Join(configs.Path, "Package.zip")
	f, err := os.OpenFile(packageFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}
	defer f.Close()

	var fileSize int64 = 337342659
	writer := utils.NewProgressWriter(fileSize, func(ratio float64) {
		progress.OnProgress(ctx, d, "", ratio)
	})
	_, err = io.Copy(f, io.TeeReader(resp.Body, writer))

	// 写入的同时统计进度并上报（服务端未返回 Content-Length 时无法计算，直接全量拷贝）
	//if fileSize := resp.ContentLength; fileSize > 0 {
	//	writer := utils.NewProgressWriter(fileSize, func(ratio float64) {
	//		progress.OnProgress(ctx, d, ratio)
	//	})
	//	_, err = io.Copy(f, io.TeeReader(resp.Body, writer))
	//} else {
	//	_, err = io.Copy(f, resp.Body)
	//}

	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}

	return nil
}

func (d *DownloadSetupPackage) After(ctx context.Context) error {
	return nil
}

func (d *DownloadSetupPackage) Finally(ctx context.Context, success bool) {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	packageFile := filepath.Join(configs.Path, "Package.zip")
	if !success {
		_ = os.Remove(packageFile)
	}
}
