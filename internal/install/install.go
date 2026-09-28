package install

import (
	"context"
	"kesi/launcher/pkg/task"
	"sync"
)

type CreateInstallService func() InstallService

var Creator CreateInstallService

func Register(creator CreateInstallService) {
	sync.OnceFunc(func() {
		Creator = creator
	})()
}

// 窗口/进程操作钩子：窗口对象定义在各入口（cmd/<binary>/main.go）中，
// 服务层通过钩子回调，避免直接依赖 main 包。
var (
	enterSystemFn func() error
	openOpsFn     func() error
	hideToTrayFn  func()
	uninstallFn   func() (InstallResult, error)
	allowQuitFn   func()
)

// SetEnterSystemFn 注入"进入系统"的窗口处理函数（显示系统窗口并隐藏启动器）。
func SetEnterSystemFn(fn func() error) {
	enterSystemFn = fn
}

// SetOpenOpsFn 注入"打开运维管理"的窗口处理函数（显示运维窗口并隐藏启动器）。
func SetOpenOpsFn(fn func() error) {
	openOpsFn = fn
}

// SetHideToTrayFn 注入"隐藏到托盘"的窗口处理函数（用户在关闭确认组件中点击确认后调用）。
func SetHideToTrayFn(fn func()) {
	hideToTrayFn = fn
}

// SetAllowQuitFn 注入"放行退出"函数：darwin 入口用 Options.ShouldQuit 拦截
// Dock/Cmd+Q 退出弹确认组件，确认后的退出（QuitApp/QuitFromTray）必须先经
// 此函数解除拦截，否则 application.Quit 触发的 terminate 会被再次拦下。
// 其它平台不注入（空操作）。
func SetAllowQuitFn(fn func()) {
	allowQuitFn = fn
}

// SetUninstallFn 注入卸载处理函数（启动独立卸载器并退出启动器）。
func SetUninstallFn(fn func() (InstallResult, error)) {
	uninstallFn = fn
}

type InstallConfigs struct {
	Path string `json:"path"`
}

type InstallService interface {
	// GetConfig 安装配置
	GetConfig() InstallConfig
	// CheckInstallation 检查是否已经安装平台
	CheckInstallation(ctx context.Context) (InstallationStatus, error)
	// GetSystemInfo 获取当前安装包信息
	GetSystemInfo() (SystemInfo, error)
	// GetSteps 获取安装步骤列表
	GetSteps(ctx context.Context) []InstallStep
	// CreateExecutor 创建安装执行器
	CreateExecutor(ctx context.Context, configs InstallConfigs) *task.Executor
}

// ServiceController 可选实现：安装后的系统服务运行状态查询与启停控制。
// 未实现该接口的平台，LauncherService 的启停接口返回"暂不支持"。
type ServiceController interface {
	// ServicesRunning 所有平台服务都在运行才返回 true。
	ServicesRunning(ctx context.Context) (bool, error)
	// StartServices 按平台规定的顺序启动服务，已在运行的服务跳过。
	StartServices(ctx context.Context) error
	// StopServices 按启动的相反顺序停止服务，已停止的服务跳过。
	StopServices(ctx context.Context) error
}
