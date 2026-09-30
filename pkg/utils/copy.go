package utils

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CopyFiles 将指定目录下所有的目录和文件复制到目标目录
//
// sourceDir: 源目录
//
// targetDir: 目标目录
//
// batch: 每复制 batch 个文件后调用一次 callback
//
// callback: 回调. 参数为: 当前复制了多少个文件, 是否复完结束(复制失败也为 true), 复制文件时产生的错误
func CopyFiles(sourceDir, targetDir string) error {
	err := filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relativePath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return fmt.Errorf("复制文件 '%s' 失败, %s", path, err)
		}

		targetPath := filepath.Join(targetDir, relativePath)
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(targetDir, relativePath), 0755)
		}

		sourceFile, err := os.OpenFile(path, os.O_RDONLY, 0755)
		if err != nil {
			return fmt.Errorf("复制文件 '%s' 失败, %+v", path, err)
		}
		defer func() {
			_ = sourceFile.Close()
		}()

		targetFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY, 0755)
		if err != nil {
			return fmt.Errorf("复制文件 '%s' 到 '%s' 失败, %+v", path, targetPath, err)
		}
		defer func() {
			_ = targetFile.Close()
		}()

		_, err = io.Copy(targetFile, sourceFile)

		return err
	})

	return err
}
