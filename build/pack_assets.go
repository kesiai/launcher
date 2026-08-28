//go:build ignore

package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "用法: go run build/pack_assets.go <源目录> <输出zip文件>\n")
		os.Exit(1)
	}

	srcDir := os.Args[1]
	outputFile := os.Args[2]

	fmt.Printf("正在打包 %s 到 %s ...\n", srcDir, outputFile)

	// 创建 zip 文件
	zipFile, err := os.Create(outputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建 zip 文件失败: %v\n", err)
		os.Exit(1)
	}
	defer zipFile.Close()

	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	fileCount := 0

	// 遍历源目录
	err = filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 计算相对路径
		relPath, err := filepath.Rel(srcDir, path)
		if err != nil {
			return fmt.Errorf("计算相对路径失败: %w", err)
		}

		// 使用 Unix 路径分隔符
		zipPath := filepath.ToSlash(relPath)

		// 跳过根目录
		if relPath == "." {
			return nil
		}

		// 如果是目录，创建目录条目
		if info.IsDir() {
			_, err := zipWriter.Create(zipPath + "/")
			if err != nil {
				return fmt.Errorf("创建 zip 目录条目 %s 失败: %w", zipPath, err)
			}
			return nil
		}

		// 创建文件条目
		f, err := zipWriter.Create(zipPath)
		if err != nil {
			return fmt.Errorf("创建 zip 文件条目 %s 失败: %w", zipPath, err)
		}

		// 打开源文件
		srcFile, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("打开源文件 %s 失败: %w", path, err)
		}
		defer srcFile.Close()

		// 复制文件内容
		if _, err := io.Copy(f, srcFile); err != nil {
			return fmt.Errorf("写入 zip 文件 %s 失败: %w", zipPath, err)
		}

		fileCount++
		if fileCount%100 == 0 {
			fmt.Printf("  已处理 %d 个文件...\n", fileCount)
		}

		return nil
	})

	if err != nil {
		fmt.Fprintf(os.Stderr, "打包失败: %v\n", err)
		os.Exit(1)
	}

	// 获取压缩后的文件大小
	zipInfo, err := zipFile.Stat()
	if err != nil {
		fmt.Fprintf(os.Stderr, "获取 zip 文件信息失败: %v\n", err)
		os.Exit(1)
	}

	// 计算原始目录大小
	var totalSize int64
	filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})

	compressionRatio := float64(zipInfo.Size()) / float64(totalSize) * 100

	fmt.Printf("\n打包完成!\n")
	fmt.Printf("  文件数量: %d\n", fileCount)
	fmt.Printf("  原始大小: %.2f MB\n", float64(totalSize)/1024/1024)
	fmt.Printf("  压缩大小: %.2f MB\n", float64(zipInfo.Size())/1024/1024)
	fmt.Printf("  压缩率: %.1f%%\n", compressionRatio)

	// 如果压缩效果不好，给出警告
	if compressionRatio > 95 {
		fmt.Println("\n警告: 压缩效果不明显，文件可能已经是压缩格式")
	}

	_ = strings.Join(nil, "") // 避免未使用的导入错误
}
