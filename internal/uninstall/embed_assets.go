package uninstall

import (
	"embed"
	_ "embed"
)

// Frontend Wails 使用 Go 的 embed 包把前端产物嵌入二进制。
// frontend/dist 下的所有文件都会被嵌入并交给前端使用。
//
//go:embed all:assets/dist
var Frontend embed.FS
