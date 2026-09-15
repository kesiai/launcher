//go:build windows

package lite_supervisor

import "embed"

// Uninstall 卸载程序
//
//go:embed Uninstall.exe
var Uninstall embed.FS
