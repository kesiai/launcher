package main

// 系统配置：启动器所管理的"系统"的全部配置集中在这里。
// 后续接入真实系统时，只需要修改本文件中的常量。
const (
	// SystemName 系统名称（展示在启动器与安装引导页）
	SystemName = "KESI 系统"

	// SystemDescription 系统简介（展示在启动器与安装引导页）
	SystemDescription = "基于 Web 的企业软件系统"

	// SystemURL 系统页面地址。
	// 已安装时，启动器会在独立窗口（顶层加载）进入该地址；
	// 安装完成后点击"打开系统"同样在应用内打开。
	SystemURL = "http://localhost:5173"

	// SystemVersion 系统当前版本（安装成功后写入本地状态）
	SystemVersion = "1.0.0"

	// OpsURL 运维页面地址。
	// 点击"打开运维"时，启动器在独立窗口（顶层加载）进入该地址。
	OpsURL = "http://localhost:13030"

	// LauncherVersion 启动器自身版本
	LauncherVersion = "0.1.0"
)
