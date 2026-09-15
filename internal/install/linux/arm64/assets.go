package linux_arm64

import "embed"

// Uninstall 卸载程序（本 variant 的 linux 卸载器，由 task linux:embed:uninstaller
// 构建后拷贝到本包，安装器 //go:embed 内嵌并在安装时释放为 <安装目录>/uninstall）。
//
//go:embed Uninstall
var Uninstall embed.FS
