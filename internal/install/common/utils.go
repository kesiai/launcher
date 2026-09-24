package common

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexmullins/zip"
)

func UnpackFile(ctx context.Context, u task.Step, zipFile string, targetDir string, progress task.Progress) error {
	if strings.HasSuffix(zipFile, ".zip") {
		if err := UnpackZipFile(ctx, u, zipFile, targetDir, progress); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", zipFile, err))
		}
	} else if strings.HasSuffix(zipFile, ".tar.gz") {
		if err := UnpackGZipFile(ctx, u, zipFile, targetDir, progress); err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", zipFile, err))
		}
	} else {
		return fmt.Errorf("%s", i18n.Tf("err.common.unsupport-file-type", zipFile))
	}
	return nil
}

func UnpackZipFile(ctx context.Context, u task.Step, zipFile string, targetDir string, progress task.Progress) error {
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

func UnpackGZipFile(ctx context.Context, u task.Step, zipFile string, targetDir string, progress task.Progress) error {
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

	gr, err := gzip.NewReader(utils.NewProgressReader(f, fInfo.Size(), func(ratio float64) {
		progress.OnProgress(ctx, u, i18n.Tf("sub.unpack-package", filepath.Base(zipFile)), ratio)
	}))
	if err != nil {
		return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
	}
	defer gr.Close()

	reader := tar.NewReader(gr)
	for {
		file, err := reader.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("%s", i18n.Tf("err.common.unpack-failed", err))
		}

		fInfo := file.FileInfo()
		target := filepath.Join(targetDir, file.Name)
		if fInfo.IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.mkdir-failed", file.Name, err))
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.mkdir-failed", filepath.Dir(target), err))
			}

			targetFile, err := os.OpenFile(target, os.O_RDWR|os.O_CREATE|os.O_TRUNC, fInfo.Mode())
			if err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.open-output-failed", file.Name, err))
			}

			_, err = io.Copy(targetFile, reader)
			targetFile.Close()

			if err != nil {
				return fmt.Errorf("%s", i18n.Tf("err.common.unpack-file-failed", file.Name, err))
			}
		}
	}

	return nil
}
