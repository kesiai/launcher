package main

// windows.go —— 启动器窗口与系统窗口的管理。
//
// 系统页面在独立窗口中以【顶层页面】加载（见 main.go），而不是 iframe：
// 顶层加载属于 first-party 上下文，localStorage / cookies / IndexedDB 等
// 由 WKWebView 的持久化数据存储正常保存，重启应用后依然存在；
// 而跨源 iframe 的存储会被 WebKit 的智能防跟踪（ITP）当作第三方数据清除。

// EnterSystem 打开系统窗口（并重新加载页面），隐藏启动器窗口。
func EnterSystem() error {
	if systemWindow == nil {
		return nil
	}
	systemWindow.Show()
	systemWindow.Focus()
	systemWindow.Reload()
	if launcherWindow != nil {
		launcherWindow.Hide()
	}
	return nil
}

// BackToLauncher 显示启动器窗口，隐藏系统窗口。
func BackToLauncher() error {
	if launcherWindow != nil {
		launcherWindow.Show()
		launcherWindow.Focus()
	}
	if systemWindow != nil {
		systemWindow.Hide()
	}
	return nil
}

// ReloadSystem 重新加载系统窗口页面。
func ReloadSystem() error {
	if systemWindow == nil {
		return nil
	}
	systemWindow.Reload()
	return nil
}
