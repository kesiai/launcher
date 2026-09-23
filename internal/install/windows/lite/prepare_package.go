//go:build windows

package lite

import (
	"context"
	"embed"
	"fmt"
	"kesi/launcher/internal/install/common"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
)

var _ task.Step = (*preparePackageStep)(nil)

// preparePackageStep 准备安装步骤：把「提取安装包」与「解压安装包」合并为一个步骤，
// 两者作为子步骤依次执行，子步骤标题随进度展示（提取安装包 50% / 解压安装包 80%）。
//
// 复用 common.ExtractEmbedPackage / common.UnpackPackage 的实现，
// 不改动这两个现有步骤（其他安装变体仍在独立使用）。
type preparePackageStep struct {
	extract *common.ExtractEmbedPackage
	unpack  *common.UnpackPackage
}

func newPreparePackageStep(file embed.FS) *preparePackageStep {
	return &preparePackageStep{
		extract: common.NewUnpackEmbedPackage(file),
		unpack:  &common.UnpackPackage{},
	}
}

func (p *preparePackageStep) Name() string {
	return "prepare_package"
}

func (p *preparePackageStep) Title() string {
	return "准备安装"
}

func (p *preparePackageStep) Prepare(ctx context.Context) (bool, error) {
	if ok, err := p.extract.Prepare(ctx); err != nil || !ok {
		return ok, err
	}
	return p.unpack.Prepare(ctx)
}

func (p *preparePackageStep) Before(ctx context.Context) error {
	// 子步骤的 Before 在各自执行前运行（解压的 Before 依赖提取产物 Package.zip），
	// 因此此处不做处理。
	return nil
}

func (p *preparePackageStep) Execute(ctx context.Context, progress task.Progress) error {
	// sub 把子步骤 0-1 的进度映射到本步骤的 [begin, end) 区间，
	// 并以子步骤标题上报（服务层按「子步骤标题 百分比」展示）。
	sub := func(title string, begin, end float64) task.Progress {
		return task.ProgressFn(func(ctx context.Context, _ task.Step, _ string, pr float64) {
			progress.OnProgress(ctx, p, title, begin+pr*(end-begin))
		})
	}

	// 子步骤 1：提取安装包（内嵌 Package.zip 写入安装目录），占前半进度
	if err := p.extract.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}
	if err := p.extract.Execute(ctx, sub(i18n.Tf("sub.extract-package", "Package.zip"), 0, 0.5)); err != nil {
		return err
	}
	if err := p.extract.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.prepare-extract-failed", err))
	}

	// 子步骤 2：解压安装包（解压到安装目录并删除压缩包），占后半进度
	if err := p.unpack.Before(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
	}
	if err := p.unpack.Execute(ctx, sub(i18n.Tf("sub.unpack-package", "Package.zip"), 0.5, 1)); err != nil {
		return err
	}
	if err := p.unpack.After(ctx); err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
	}

	return nil
}

func (p *preparePackageStep) After(ctx context.Context) error {
	return nil
}

func (p *preparePackageStep) Finally(ctx context.Context, success bool) {
	// 执行器只调用外层步骤的 Finally，转调子步骤以保留其失败清理逻辑
	// （ExtractEmbedPackage 失败时删除半成品 Package.zip）。
	p.extract.Finally(ctx, success)
	p.unpack.Finally(ctx, success)
}
