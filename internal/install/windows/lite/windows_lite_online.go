//go:build windows

package lite

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/config"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/kesi"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/alexmullins/zip"
	"github.com/go-resty/resty/v2"
)

const (
	DownloadBase  = "https://d.gtsiot.cn/download"
	GtsiotHubBase = "https://d.gtsiot.cn/gtsiot-hub"
	//DownloadBase  = "http://127.0.0.1:3032/download"
)

var _ install.InstallService = (*windowsOnlineInstallService)(nil)
var _ task.Step = (*envCheckStep)(nil)
var _ task.Step = (*preparePackageStep)(nil)
var _ task.Step = (*downloadFileStep)(nil)
var _ task.Step = (*unpackZipFileStep)(nil)
var _ task.Step = (*initServiceStep)(nil)
var _ task.Step = (*releaseUninstallerStep)(nil)
var _ task.Step = (*registryStep)(nil)

func NewWindowsLiteOnlineService() install.InstallService {
	return &windowsOnlineInstallService{
		steps: []task.Step{
			&envCheckStep{},
			&prepareOnlinePackageStep{},
			&initServiceStep{},
			&releaseUninstallerStep{},
			&registryStep{},
		},
	}
}

type windowsOnlineInstallService struct {
	// serviceControl 提供服务启停能力（install.ServiceController）
	serviceControl
	steps []task.Step
}

func (s *windowsOnlineInstallService) GetConfig() install.InstallConfig {
	return install.InstallConfig{
		DefaultInstallPath:       "C:\\kesi",
		DisableSelectInstallPath: false,
	}
}

func (s *windowsOnlineInstallService) GetSystemInfo() (install.SystemInfo, error) {
	return install.SystemInfo{
		Name:            config.SystemName,
		Description:     config.SystemDescription,
		URL:             config.SystemURL,
		Version:         config.SystemVersion,
		LauncherVersion: config.LauncherVersion,
	}, nil
}

func (s *windowsOnlineInstallService) CheckInstallation(ctx context.Context) (install.InstallationStatus, error) {
	registry, err := utils.ReadRegistryInfo()
	if err != nil {
		return install.InstallationStatus{}, err
	} else if registry == nil {
		return install.InstallationStatus{}, nil
	}

	return install.InstallationStatus{
		Installed:   true,
		Version:     registry.DisplayVersion,
		InstalledAt: registry.InstallAt,
		CheckedAt:   time.Now().Format(time.DateTime),
		Message:     "",
	}, nil
}

func (s *windowsOnlineInstallService) GetSteps(_ context.Context) []install.InstallStep {
	steps := make([]install.InstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, install.InstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

func (s *windowsOnlineInstallService) CreateExecutor(ctx context.Context, configs install.InstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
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
	ignorePlatform bool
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
		Get(fmt.Sprintf("%s/release/latest/repo?repoName=%s", GtsiotHubBase, d.serviceName))
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.query-service-failed", err))
	} else if len(release.Assets) == 0 {
		return fmt.Errorf("%s", i18n.Tf("err.common.service-not-exists", d.serviceName))
	}

	osArch := fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOARCH == "amd64" {
		osArch = fmt.Sprintf("%s-x86_64", runtime.GOOS)
	}

	var downloadUrl string
	var filename string
	if d.ignorePlatform {
		filename = release.Assets[0].Name
		downloadUrl = release.Assets[0].Url
	} else {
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

	if err := unpackZipFile(ctx, d, zipFile, filepath.Join(configs.Path, d.unzipDir), progress); err != nil {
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
	case "operation":
		if err := kesi.UpdateExtraConfigPath(filepath.Join(configs.Path, "lib", "operation", "configs", "config.yaml")); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.update-config-failed", err))
		}
		if err := kesi.AppendOperationLiteConfig(filepath.Join(configs.Path, "lib", "operation", "configs", "config.yaml")); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.update-config-failed", err))
		}
	}
	return nil
}

func (d *downloadServicePackageStep) After(ctx context.Context) error {
	return nil
}

func (d *downloadServicePackageStep) Finally(ctx context.Context, success bool) {

}

type prepareOnlinePackageStep struct {
}

func (p *prepareOnlinePackageStep) Name() string {
	return "prepare"
}

func (p *prepareOnlinePackageStep) Title() string {
	return "准备安装"
}

func (p *prepareOnlinePackageStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (p *prepareOnlinePackageStep) Before(ctx context.Context) error {
	return nil
}

func (p *prepareOnlinePackageStep) Execute(ctx context.Context, progress task.Progress) error {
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
		filename: "data.zip",
		url:      fmt.Sprintf("%s/online_setup_packages/data/data.zip", DownloadBase),
	}

	// 1. 下载 data.zip
	if err := d1.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}
	if err := d1.Execute(ctx, sub(i18n.Tf("sub.download-package", "data.zip"), 0, 0.1)); err != nil {
		return err
	}
	if err := d1.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}

	// 2. 解压 data.zip 文件
	u1 := unpackZipFileStep{
		filename:  filepath.Join(configs.Path, "data.zip"),
		targetDir: configs.Path,
	}
	if err := u1.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := u1.Execute(ctx, sub(i18n.Tf("sub.unpack-package", "data.zip"), 0.1, 0.2)); err != nil {
		return err
	}
	if err := u1.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	d2 := downloadFileStep{
		target:   "lib",
		filename: "lib.zip",
		url:      fmt.Sprintf("%s/online_setup_packages/windows_amd64/lite/v1.0.0/lib.zip", DownloadBase),
	}

	// 1. 下载 lib.zip
	if err := d2.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}
	if err := d2.Execute(ctx, sub(i18n.Tf("sub.download-package", "lib.zip"), 0.2, 0.3)); err != nil {
		return err
	}
	if err := d2.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-download-failed", err))
	}

	// 2. 解压 data.zip 文件
	u2 := unpackZipFileStep{
		filename:  filepath.Join(configs.Path, "lib.zip"),
		targetDir: configs.Path,
	}
	if err := u2.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := u2.Execute(ctx, sub(i18n.Tf("sub.unpack-package", "lib.zip"), 0.3, 0.4)); err != nil {
		return err
	}
	if err := u2.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 3. 下载 kesi 服务安装包
	d4 := downloadServicePackageStep{
		serviceName: "operation",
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
		serviceName: "kesi",
		unzipDir:    filepath.Join("lib", "service", "kesi"),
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
		url:      fmt.Sprintf("%s/files/download-dir?path=skills", GtsiotHubBase),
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

	u6 := unpackZipFileStep{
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
	if err := d6.Execute(ctx, sub(i18n.Tf("sub.download-package", "kesi"), 0.8, 0.9)); err != nil {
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
	if err := d7.Execute(ctx, sub(i18n.Tf("sub.download-package", "kesi"), 0.9, 1.0)); err != nil {
		return err
	}
	if err := d7.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	return nil
}

func (p *prepareOnlinePackageStep) After(ctx context.Context) error {
	return nil
}

func (p *prepareOnlinePackageStep) Finally(ctx context.Context, success bool) {

}

// 解析 zip 文件到指定目录
type unpackZipFileStep struct {
	filename  string
	targetDir string
}

func (u *unpackZipFileStep) Name() string {
	return "unpack"
}

func (u *unpackZipFileStep) Title() string {
	return "解压文件"
}

func (u *unpackZipFileStep) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (u *unpackZipFileStep) Before(ctx context.Context) error {
	if _, err := os.Stat(u.filename); os.IsNotExist(err) {
		return fmt.Errorf("%s", i18n.T("err.common.package-missing-reinstall"))
	}

	return nil
}

func (u *unpackZipFileStep) Execute(ctx context.Context, progress task.Progress) error {
	if err := unpackZipFile(ctx, u, u.filename, u.targetDir, progress); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", u.filename, err))
	}
	return nil
}

func (u *unpackZipFileStep) After(ctx context.Context) error {
	_ = os.Remove(u.filename)
	return nil
}

func (u *unpackZipFileStep) Finally(ctx context.Context, success bool) {

}

func unpackZipFile(ctx context.Context, u task.Step, zipFile string, targetDir string, progress task.Progress) error {
	f, err := os.OpenFile(zipFile, os.O_RDONLY, 0755)
	if os.IsNotExist(err) {
		return fmt.Errorf("%s", i18n.T("err.common.package-missing-reinstall"))
	} else if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
	}
	defer f.Close()

	fInfo, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.package-info-unreadable", err))
	}

	reader, err := zip.NewReader(f, fInfo.Size())
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
	}

	fileCount := len(reader.File)
	readFileCount := 0
	lastPercent := 0.0
	for _, file := range reader.File {
		target := filepath.Join(targetDir, file.Name)
		if file.FileInfo().IsDir() || strings.HasSuffix(file.Name, "/") || strings.HasSuffix(file.Name, "\\") {
			if err := os.MkdirAll(target, 0755); err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.mkdir-failed", file.Name, err))
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.mkdir-failed", filepath.Dir(target), err))
			}

			targetFile, err := os.OpenFile(target, os.O_RDWR|os.O_CREATE|os.O_TRUNC, file.Mode())
			if err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.open-output-failed", file.Name, err))
			}
			sourceFile, err := file.Open()
			if err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.read-packed-file-failed", file.Name, err))
			}

			_, err = io.Copy(targetFile, sourceFile)
			targetFile.Close()
			sourceFile.Close()

			if err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", file.Name, err))
			}
		}

		readFileCount += 1
		newPercent := float64(readFileCount) / float64(fileCount)
		if newPercent-lastPercent > 0.01 {
			lastPercent = newPercent
			progress.OnProgress(ctx, u, i18n.Tf("sub.unpack-package", filepath.Base(zipFile)), newPercent)
		}
	}

	return nil
}
