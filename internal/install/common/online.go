package common

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/kesi"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-resty/resty/v2"
)

const (
	DownloadBase  = "https://d.gtsiot.cn/download"
	GTSIOTHubBase = "https://d.gtsiot.cn/gtsiot-hub"
)

var _ task.Step = (*PrepareOnlinePackageStep)(nil)
var _ task.Step = (*downloadFileStep)(nil)
var _ task.Step = (*unpackFileStep)(nil)

type PrepareOnlinePackageStep struct {
	DataFilename string
	// lib 的版本号
	LibVersion   string
	LibFilename  string
	LiteMode     bool
	KesiDatabase *string
}

func (p *PrepareOnlinePackageStep) Name() string {
	return "prepare"
}

func (p *PrepareOnlinePackageStep) Title() string {
	return "准备安装"
}

func (p *PrepareOnlinePackageStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (p *PrepareOnlinePackageStep) Before(ctx context.Context) error {
	return nil
}

func (p *PrepareOnlinePackageStep) Execute(ctx context.Context, progress task.Progress) error {
	// sub 把子步骤 0-1 的进度映射到本步骤的 [begin, end) 区间，
	// 并以子步骤标题上报（服务层按「子步骤标题 百分比」展示）。
	sub := func(title string, begin, end float64) task.Progress {
		return task.ProgressFn(func(ctx context.Context, _ task.Step, _ string, pr float64) {
			progress.OnProgress(ctx, p, title, begin+pr*(end-begin))
		})
	}

	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)

	d1 := downloadFileStep{
		target:   "data",
		filename: p.DataFilename,
		url:      fmt.Sprintf("%s/online_setup_packages/data/%s", DownloadBase, p.DataFilename),
	}

	// 1. 下载 data.zip
	if err := d1.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}
	if err := d1.Execute(ctx, sub(i18n.Tf("sub.download-package", p.DataFilename), 0, 0.1)); err != nil {
		return err
	}
	if err := d1.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}

	// 2. 解压 data.zip 文件
	u1 := unpackFileStep{
		filename:  filepath.Join(configs.Path, p.DataFilename),
		targetDir: configs.Path,
	}
	if err := u1.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := u1.Execute(ctx, sub(i18n.Tf("sub.unpack-package", p.DataFilename), 0.1, 0.2)); err != nil {
		return err
	}
	if err := u1.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	osArch := fmt.Sprintf("%s_%s", runtime.GOOS, runtime.GOARCH)
	d2 := downloadFileStep{
		target:   "lib",
		filename: p.LibFilename,
		url:      fmt.Sprintf("%s/online_setup_packages/%s/lite/%s/%s", DownloadBase, osArch, p.LibVersion, p.LibFilename),
	}

	// 1. 下载 lib.zip
	if err := d2.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}
	if err := d2.Execute(ctx, sub(i18n.Tf("sub.download-package", p.LibFilename), 0.2, 0.3)); err != nil {
		return err
	}
	if err := d2.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}

	// 2. 解压 data.zip 文件
	u2 := unpackFileStep{
		filename:  filepath.Join(configs.Path, p.LibFilename),
		targetDir: configs.Path,
	}
	if err := u2.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := u2.Execute(ctx, sub(i18n.Tf("sub.unpack-package", p.LibFilename), 0.3, 0.4)); err != nil {
		return err
	}
	if err := u2.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 3. 下载 kesi 服务安装包
	d4 := downloadServicePackageStep{
		serviceName: "operation",
		liteMode:    p.LiteMode,
		unzipDir:    filepath.Join("lib", "operation"),
	}
	if err := d4.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := d4.Execute(ctx, sub(i18n.Tf("sub.download-package", "operation"), 0.4, 0.5)); err != nil {
		return err
	}
	if err := d4.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 4. 下载 kesi 服务安装包
	d3 := downloadServicePackageStep{
		serviceName:  "kesi",
		kesiDatabase: p.KesiDatabase,
		unzipDir:     filepath.Join("lib", "service", "kesi"),
	}
	if err := d3.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := d3.Execute(ctx, sub(i18n.Tf("sub.download-package", "kesi"), 0.5, 0.6)); err != nil {
		return err
	}
	if err := d3.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	d5 := downloadFileStep{
		target:   "skills.zip",
		filename: "skills.zip",
		url:      fmt.Sprintf("%s/files/download-dir?path=skills", GTSIOTHubBase),
	}

	// 5. 下载 skills.zip
	if err := d5.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}
	if err := d5.Execute(ctx, sub(i18n.Tf("sub.download-package", "skills.zip"), 0.6, 0.7)); err != nil {
		return err
	}
	if err := d5.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}

	u6 := unpackFileStep{
		filename:  filepath.Join(configs.Path, "skills.zip"),
		targetDir: filepath.Join(configs.Path, "lib", "service", "kesi", "data"),
	}
	if err := u6.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := u6.Execute(ctx, sub(i18n.Tf("sub.unpack-package", "lib.zip"), 0.7, 0.8)); err != nil {
		return err
	}
	if err := u6.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 下载 kesi_admin 前端包
	d6 := downloadServicePackageStep{
		serviceName:    "kesi_admin",
		unzipDir:       filepath.Join("data", "web", "html"),
		ignorePlatform: true,
	}
	if err := d6.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := d6.Execute(ctx, sub(i18n.Tf("sub.download-package", "kesi-admin"), 0.8, 0.9)); err != nil {
		return err
	}
	if err := d6.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 下载 kesi_operation 前端包
	d7 := downloadServicePackageStep{
		serviceName:    "kesi_operation",
		unzipDir:       filepath.Join("lib", "operation", "build"),
		ignorePlatform: true,
	}
	if err := d7.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := d7.Execute(ctx, sub(i18n.Tf("sub.download-package", "kesi-operation"), 0.9, 0.95)); err != nil {
		return err
	}
	if err := d7.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 下载 i18n-errors
	d8 := downloadServicePackageStep{
		serviceName:    "i18n-errcode",
		unzipDir:       "i18n-errcode",
		platform:       new("windows-x86_64"),
		ignorePlatform: false,
	}
	if err := d8.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := d8.Execute(ctx, sub(i18n.Tf("sub.download-package", "i18n"), 0.95, 1.0)); err != nil {
		return err
	}
	if err := d8.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	return nil
}

func (p *PrepareOnlinePackageStep) After(ctx context.Context) error {
	return nil
}

func (p *PrepareOnlinePackageStep) Finally(ctx context.Context, success bool) {

}

type downloadFileStep struct {
	target   string
	filename string
	url      string
}

func (d *downloadFileStep) Name() string {
	return "download"
}

func (d *downloadFileStep) Title() string {
	return "下载文件"
}

func (d *downloadFileStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (d *downloadFileStep) Before(ctx context.Context) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	target := filepath.Join(configs.Path, d.target)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-dir-exists", target))
	}
	return nil
}

func (d *downloadFileStep) Execute(ctx context.Context, progress task.Progress) error {
	resp, err := http.DefaultClient.Get(d.url)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}

	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return fmt.Errorf("%s", i18n.Tf("err.common.package-not-exists", d.filename))
	} else if resp.StatusCode != 200 {
		if data, err := io.ReadAll(resp.Body); err == nil && len(data) > 0 {
			return fmt.Errorf("%s", i18n.Tf("err.common.download-failed-body", string(data)))
		}
		return fmt.Errorf("%s", i18n.T("err.common.download-failed-plain"))
	}

	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	f, err := os.OpenFile(filepath.Join(configs.Path, d.filename), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}
	defer f.Close()

	writer := utils.NewProgressWriter(resp.ContentLength, func(ratio float64) {
		progress.OnProgress(ctx, d, "", ratio)
	})
	_, err = io.Copy(f, io.TeeReader(resp.Body, writer))

	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}
	return nil
}

func (d *downloadFileStep) After(ctx context.Context) error {
	return nil
}

func (d *downloadFileStep) Finally(ctx context.Context, success bool) {
	if !success {
		configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
		if err := os.RemoveAll(filepath.Join(configs.Path, filepath.Base(d.target))); err != nil {
			fmt.Printf("删除下载文件 %s 失败, %+v", d.target, err)
		}
	}
}

// 下载服务安装包
type downloadServicePackageStep struct {
	serviceName    string
	unzipDir       string
	liteMode       bool
	ignorePlatform bool
	platform       *string
	kesiDatabase   *string
}

func (d *downloadServicePackageStep) Name() string {
	return "downloadService"
}

func (d *downloadServicePackageStep) Title() string {
	return "下载服务安装包"
}

func (d *downloadServicePackageStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (d *downloadServicePackageStep) Before(ctx context.Context) error {
	return nil
}

func (d *downloadServicePackageStep) Execute(ctx context.Context, progress task.Progress) error {
	release := kesi.LatestPublishedRelease{}
	_, err := resty.New().
		R().
		SetResult(&release).
		Get(fmt.Sprintf("%s/release/latest/repo?repoName=%s", GTSIOTHubBase, d.serviceName))
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.query-service-failed", err))
	} else if len(release.Assets) == 0 {
		return fmt.Errorf("%s", i18n.Tf("err.common.service-not-exists", d.serviceName))
	}

	osArch := fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOARCH == "amd64" {
		osArch = fmt.Sprintf("%s-x86_64", runtime.GOOS)
	} else if runtime.GOARCH == "arm64" {
		osArch = fmt.Sprintf("%s-aarch64", runtime.GOOS)
	}

	var downloadUrl string
	var filename string
	if d.ignorePlatform {
		filename = release.Assets[0].Name
		downloadUrl = release.Assets[0].Url
	} else {
		if d.platform != nil && *d.platform != "" {
			osArch = *d.platform
		}

		if d.liteMode {
			osArch = osArch + "-binary"
		}

		for _, asset := range release.Assets {
			if strings.Contains(asset.Name, osArch) {
				filename = asset.Name
				downloadUrl = asset.Url
				break
			}
		}
	}

	if downloadUrl == "" {
		return fmt.Errorf("%s", i18n.Tf("err.common.service-not-exists", d.serviceName))
	}

	downloadResp, err := http.DefaultClient.Get(downloadUrl)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}

	defer downloadResp.Body.Close()
	if downloadResp.StatusCode == 404 {
		return fmt.Errorf("%s", i18n.Tf("err.common.package-not-exists", filename))
	} else if downloadResp.StatusCode != 200 {
		if data, err := io.ReadAll(downloadResp.Body); err == nil && len(data) > 0 {
			return fmt.Errorf("%s", i18n.Tf("err.common.download-failed-body", string(data)))
		}
		return fmt.Errorf("%s", i18n.T("err.common.download-failed-plain"))
	}

	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	zipFile := filepath.Join(configs.Path, filename)

	defer func() {
		_ = os.Remove(zipFile)
	}()

	f, err := os.OpenFile(zipFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}

	writer := utils.NewProgressWriter(downloadResp.ContentLength, func(ratio float64) {
		progress.OnProgress(ctx, d, i18n.Tf("sub.download-package", d.serviceName), ratio)
	})
	_, err = io.Copy(f, io.TeeReader(downloadResp.Body, writer))

	if err != nil {
		f.Close()
		return fmt.Errorf("%s", i18n.Tf("err.common.download-failed", err))
	}
	f.Close()

	if err := UnpackFile(ctx, d, zipFile, filepath.Join(configs.Path, d.unzipDir), progress); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", filename, err))
	}

	switch d.serviceName {
	case "kesi":
		if err := kesi.UpdateProgramsYml(filepath.Join(configs.Path, "lib", "operation", "programs.yml"), map[string]string{
			d.serviceName: release.TagName,
		}); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.update-config-failed", err))
		}
		if err := kesi.UpdateSupervisorConf(filepath.Join(configs.Path, "lib", "supervisor", "supervisor.conf"), map[string]string{
			d.serviceName: release.TagName,
		}); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.update-config-failed", err))
		}

		if d.kesiDatabase != nil {
			configFile := filepath.Join(configs.Path, "lib", "service", "kesi", "configs", "config.yaml")
			if err := kesi.UpdateYamlFile(configFile, map[string]string{
				"App.Gorm.DBType": "sqlite3",
			}); err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.update-config-failed", err))
			}
		}
	case "operation":
		if d.liteMode {

		}
	case "i18n-errcode":
		if err := utils.CopyFiles(filepath.Join(configs.Path, "i18n-errcode", "i18n"), filepath.Join(configs.Path, "data", "i18n")); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
		}
		_ = os.RemoveAll(filepath.Join(configs.Path, "i18n-errcode"))
	}
	return nil
}

func (d *downloadServicePackageStep) After(ctx context.Context) error {
	return nil
}

func (d *downloadServicePackageStep) Finally(ctx context.Context, success bool) {

}

// 解析 zip 文件到指定目录
type unpackFileStep struct {
	filename  string
	targetDir string
}

func (u *unpackFileStep) Name() string {
	return "unpack"
}

func (u *unpackFileStep) Title() string {
	return "解压文件"
}

func (u *unpackFileStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (u *unpackFileStep) Before(ctx context.Context) error {
	if _, err := os.Stat(u.filename); os.IsNotExist(err) {
		return fmt.Errorf("%s", i18n.T("err.common.package-missing-reinstall"))
	}

	return nil
}

func (u *unpackFileStep) Execute(ctx context.Context, progress task.Progress) error {
	if strings.HasSuffix(u.filename, ".zip") {
		if err := UnpackZipFile(ctx, u, u.filename, u.targetDir, progress); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", u.filename, err))
		}
	} else if strings.HasSuffix(u.filename, ".tar.gz") {
		if err := UnpackGZipFile(ctx, u, u.filename, u.targetDir, progress); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", u.filename, err))
		}
	} else {
		return fmt.Errorf("%s", i18n.Tf("err.common.unsupport-file-type", u.filename))
	}

	return UnpackFile(ctx, u, u.filename, u.targetDir, progress)
}

func (u *unpackFileStep) After(ctx context.Context) error {
	_ = os.Remove(u.filename)
	return nil
}

func (u *unpackFileStep) Finally(ctx context.Context, success bool) {

}
