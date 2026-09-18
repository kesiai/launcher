// Package appicon 内嵌应用图标（与 build/appicon.png 保持一致），供托盘等运行时图标使用。
//
// 注意：go:embed 只能引用包目录内的文件，修改 build/appicon.png 后需同步拷贝到本目录。
package appicon

import _ "embed"

// Icon 应用图标 PNG 字节。
//
//go:embed appicon.png
var Icon []byte

// TemplateIcon 菜单栏模板图标 PNG 字节（黑色图形 + 透明底，alpha 即图形形状）。
// macOS 托盘以 SetTemplateIcon 使用：模板模式只用 alpha 通道渲染、随菜单栏
// 深浅色自动反色 —— 传入彩色 appicon.png 会整个变成深色色块。
// 由 build/appicon.png 按亮度提取生成（黑色 RGB、alpha=亮度线性映射后裁剪外接框）。
//
//go:embed appicon_template.png
var TemplateIcon []byte
