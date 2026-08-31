package utils

import (
	"os"
	"runtime"
)

// IsAlpine 判断是否为 alpine 系统
func IsAlpine() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := os.Stat("/etc/alpine-release"); err == nil {
		return true
	}
	return false
}
