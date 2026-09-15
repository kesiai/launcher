// Package appicon 内嵌应用图标（与 build/appicon.png 保持一致），供托盘等运行时图标使用。
//
// 注意：go:embed 只能引用包目录内的文件，修改 build/appicon.png 后需同步拷贝到本目录。
package appicon

import _ "embed"

// Icon 应用图标 PNG 字节。
//
//go:embed appicon.png
var Icon []byte
