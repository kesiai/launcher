package common

import (
	"context"
	"embed"
	"fmt"
	"io"
	"kesi/launcher/internal/install"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"os"
	"path/filepath"
)

var _ task.Step = (*ExtractEmbedPackage)(nil)

type ExtractEmbedPackage struct {
	file embed.FS
}

func NewUnpackEmbedPackage(file embed.FS) *ExtractEmbedPackage {
	return &ExtractEmbedPackage{
		file: file,
	}
}

func (u ExtractEmbedPackage) Name() string {
	return "extract_embed_package"
}

func (u ExtractEmbedPackage) Title() string {
	// 标题带安装包文件名参数，在 Title() 里直接完成带参翻译
	// （服务层 StepTitle 边界拿不到文件名，会回退到本标题）。
	return i18n.Tf("step.extract_embed_package", "Package.zip")
}

func (u ExtractEmbedPackage) Prepare(ctx context.Context) (bool, error) {
	return true, nil
}

func (u ExtractEmbedPackage) Before(ctx context.Context) error {
	return nil
}

func (u ExtractEmbedPackage) Execute(ctx context.Context, progress task.Progress) error {
	configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)

	f, err := u.file.Open("Package.zip")
	defer f.Close()

	fInfo, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.package-info-unreadable", err))
	}

	target, err := os.OpenFile(filepath.Join(configs.Path, "Package.zip"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.extract-failed", err))
	}
	defer target.Close()

	reader := io.TeeReader(f, utils.NewProgressWriter(fInfo.Size(), func(ratio float64) {
		progress.OnProgress(ctx, u, "", ratio)
	}))

	if _, err = io.Copy(target, reader); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.extract-failed", err))
	}

	return nil
}

func (u ExtractEmbedPackage) After(ctx context.Context) error {
	return nil
}

func (u ExtractEmbedPackage) Finally(ctx context.Context, success bool) {
	if !success {
		configs := ctx.Value(task.TaskConfigsCtxKey).(install.InstallConfigs)
		_ = os.RemoveAll(filepath.Join(configs.Path, "Package.zip"))
	}
}
