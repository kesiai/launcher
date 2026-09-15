//go:build windows

package lite

import "embed"

// Uninstall 卸载程序
//
//go:embed Uninstall.exe
var Uninstall embed.FS
