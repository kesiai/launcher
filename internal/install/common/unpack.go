package common

import (
	"context"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexmullins/zip"
)

var _ task.Step = (*UnpackPackage)(nil)

type UnpackPackage struct {
}

func (u UnpackPackage) Name() string {
	return "unpack"
}

func (u UnpackPackage) Title() string {
	// 标题带安装包文件名参数，在 Title() 里直接完成带参翻译
	// （服务层 StepTitle 边界拿不到文件名，会回退到本标题）。
	return i18n.Tf("step.unpack", "Package.zip")
}

func (u UnpackPackage) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (u UnpackPackage) Before(ctx context.Context) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	packageFile := filepath.Join(configs.Path, "Package.zip")

	if _, err := os.Stat(packageFile); os.IsNotExist(err) {
		return fmt.Errorf("%s", i18n.T("err.common.package-missing-reinstall"))
	}

	return nil
}

func (u UnpackPackage) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	packageFile := filepath.Join(configs.Path, "Package.zip")

	f, err := os.OpenFile(packageFile, os.O_RDONLY, 0755)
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
		target := filepath.Join(configs.Path, file.Name)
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
			progress.OnProgress(ctx, u, "", newPercent)
		}
	}

	return nil
}

func (u UnpackPackage) After(ctx context.Context) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
	packageFile := filepath.Join(configs.Path, "Package.zip")
	_ = os.Remove(packageFile)
	return nil
}

func (u UnpackPackage) Finally(ctx context.Context, success bool) {

}
