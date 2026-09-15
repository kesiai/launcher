package config

// 系统配置：启动器所管理的"系统"的全部配置集中在这里。
// 后续接入真实系统时，只需要修改本文件中的常量。
const (
	// SystemName 系统名称（展示在启动器与安装引导页）
	SystemName = "KESI 系统"

	// SystemDescription 系统简介（展示在启动器与安装引导页）
	SystemDescription = "基于 Web 的企业软件系统"

	// SystemURL 系统页面地址（平台访问地址）。
	// 已安装时，启动器会在独立窗口（顶层加载）进入该地址；
	// 安装完成后点击"进入平台"同样在应用内打开。
	SystemURL = "http://localhost:3030"

	// OpsName 运维管理名称（展示与运维窗口标题）。
	OpsName = "运维管理"

	// OpsURL 运维管理地址（已安装时在启动器内独立窗口打开）。
	OpsURL = "http://localhost:13030"

	// SystemVersion 系统当前版本（安装成功后写入本地状态）
	SystemVersion = "1.0.0"

	// LauncherVersion 启动器自身版本
	LauncherVersion = "0.1.0"
)
