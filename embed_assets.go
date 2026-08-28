package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed kesiLite.zip
var kesiLiteZip []byte

//go:embed uninstall.exe
var uninstallExe []byte

// extractAssetsZip 将嵌入的 kesiLite.zip 解压到目标目录。
// progressFn 用于上报解压进度（百分比，当前消息）。
func extractAssetsZip(destDir string, progressFn func(percent int, message string) error) error {
	// 从嵌入的字节创建 zip reader
	zipReader, err := zip.NewReader(bytes.NewReader(kesiLiteZip), int64(len(kesiLiteZip)))
	if err != nil {
		return fmt.Errorf("创建 zip 读取器失败: %w", err)
	}

	total := len(zipReader.File)
	if total == 0 {
		return fmt.Errorf("zip 文件为空")
	}

	// 解压所有文件
	for i, f := range zipReader.File {
		if progressFn != nil {
			percent := (i + 1) * 100 / total
			if err := progressFn(percent, fmt.Sprintf("解压: %s", f.Name)); err != nil {
				return err
			}
		}

		destPath := filepath.Join(destDir, f.Name)

		// 检查路径安全性（防止 zip slip 漏洞）
		cleanDest := filepath.Clean(destPath)
		cleanBase := filepath.Clean(destDir) + string(os.PathSeparator)
		if !strings.HasPrefix(cleanDest, cleanBase) && cleanDest != filepath.Clean(destDir) {
			return fmt.Errorf("非法的 zip 路径: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0755); err != nil {
				return fmt.Errorf("创建目录 %s 失败: %w", destPath, err)
			}
			continue
		}

		// 创建父目录
		parentDir := filepath.Dir(destPath)
		if err := os.MkdirAll(parentDir, 0755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", parentDir, err)
		}

		// 打开 zip 中的文件
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("打开 zip 文件 %s 失败: %w", f.Name, err)
		}

		// 创建目标文件
		outFile, err := os.Create(destPath)
		if err != nil {
			rc.Close()
			return fmt.Errorf("创建文件 %s 失败: %w", destPath, err)
		}

		// 复制内容
		if _, err := io.Copy(outFile, rc); err != nil {
			rc.Close()
			outFile.Close()
			return fmt.Errorf("写入文件 %s 失败: %w", destPath, err)
		}

		rc.Close()
		outFile.Close()
	}

	return nil
}
