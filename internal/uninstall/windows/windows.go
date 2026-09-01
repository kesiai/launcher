//go:build windows

// Package windows 提供 Windows 平台的 UninstallService 实现。
//
// 每个卸载步骤实现为 task.Step：包括 Prepare / Before / Execute / After / Finally
// 五个阶段，由 internal/uninstall 包中的 LauncherService 通过 task.Executor 串联执行。
package windows

import (
	"context"
	"fmt"
	"kesi/launcher/internal/uninstall"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

var _ uninstall.UninstallService = (*windowsUninstallService)(nil)
var _ task.Step = (*stopServiceStep)(nil)
var _ task.Step = (*deleteFilesStep)(nil)
var _ task.Step = (*deletePM2DataStep)(nil)
var _ task.Step = (*deleteRegistry)(nil)

// NewWindowsService 返回 Windows 平台的 UninstallService 实现。
func NewWindowsService() uninstall.UninstallService {
	return &windowsUninstallService{
		steps: []task.Step{
			&stopServiceStep{serviceName: "Kesi", id: "stop-kesi", title: "停止 Kesi 服务"},
			&stopServiceStep{serviceName: "pm2.exe", id: "stop-pm2", title: "停止 pm2 服务"},
			&stopServiceStep{serviceName: "KesiPgsql", id: "stop-pgsql", title: "停止 KesiPgsql 服务"},
			&deletePM2DataStep{id: "delete-pm2-data", title: "清理 PM2 数据"},
			&deleteFilesStep{id: "delete-files", title: "删除安装文件"},
			&deleteRegistry{id: "delete-registry", title: "删除平台安装信息"},
		},
	}
}

type windowsUninstallService struct {
	steps []task.Step
}

func (s *windowsUninstallService) GetInstallPath() (string, error) {
	registry, err := utils.ReadRegistryInfo()
	if err != nil {
		return "", fmt.Errorf("读取平台安装信息失败, %+v", err)
	} else if registry == nil {
		return "", fmt.Errorf("未检测平台安装信息")
	}
	return registry.GetInstallPath(), nil
}

// GetSteps 返回 Windows 平台的卸载步骤列表。
func (s *windowsUninstallService) GetSteps(_ context.Context) []uninstall.UninstallStep {
	steps := make([]uninstall.UninstallStep, 0, len(s.steps))
	for _, step := range s.steps {
		steps = append(steps, uninstall.UninstallStep{
			ID:    step.Name(),
			Title: step.Title(),
		})
	}
	return steps
}

// CreateExecutor 构造 task.Executor，把所有卸载步骤按顺序串联。
func (s *windowsUninstallService) CreateExecutor(_ context.Context, configs uninstall.UninstallConfigs) *task.Executor {
	return task.NewExecutor(configs, s.steps)
}

// ---------------------------------------------------------------------------
// 共享日志工具
// ---------------------------------------------------------------------------

// uninstallLogger 全局卸载日志记录器（在 deleteFilesStep.Before 中初始化）。
type uninstallLogger struct {
	mu      sync.Mutex
	file    *os.File
	logPath string
}

var uninstallLog *uninstallLogger

// initUninstallLogger 初始化卸载日志文件，写入 uninstallPath/installLog/uninstall.log。
func initUninstallLogger(installPath string) error {
	logDir := filepath.Join(installPath, "installLog")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return fmt.Errorf("创建日志目录失败: %w", err)
	}
	logPath := filepath.Join(logDir, "uninstall.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("创建日志文件失败: %w", err)
	}
	uninstallLog = &uninstallLogger{file: f, logPath: logPath}
	uninstallLog.write("===== 卸载开始 =====")
	uninstallLog.write(fmt.Sprintf("安装路径: %s", installPath))
	return nil
}

func (l *uninstallLogger) write(message string) {
	if l == nil || l.file == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), message)
	l.file.WriteString(line)
	_ = l.file.Sync()
}

func (l *uninstallLogger) close() {
	if l == nil || l.file == nil {
		return
	}
	_ = l.file.Close()
	l.file = nil
}

// ---------------------------------------------------------------------------
// Windows 服务相关辅助函数
// ---------------------------------------------------------------------------

// isServiceRunning 查询指定 Windows 服务是否正在运行。
func isServiceRunning(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "RUNNING")
}

// isServiceStopped 查询指定 Windows 服务是否已停止。
func isServiceStopped(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "STOPPED")
}

// serviceExists 查询指定 Windows 服务是否存在。
func serviceExists(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	return !strings.Contains(string(out), "does not exist") &&
		!strings.Contains(string(out), "FAILED")
}

// scCmd 创建一个隐藏窗口的 sc 命令。
func scCmd(args ...string) *exec.Cmd {
	cmd := exec.Command("sc", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}

// stopAndDeleteService 停止并删除指定的 Windows 服务。
// 发送停止命令后轮询等待服务真正停止，期间持续重试 stop，确认停止后才删除。
// 如果超时仍未停止则返回错误。
func stopAndDeleteService(name string) error {
	if !serviceExists(name) {
		return nil // 服务不存在，无需操作
	}

	// 发送停止命令
	_ = scCmd("stop", name).Run()

	// 轮询等待服务停止，最多等待 8 分钟
	const maxWait = 8 * time.Minute
	const pollInterval = 3 * time.Second
	const retryInterval = 5 * time.Second
	deadline := time.Now().Add(maxWait)
	lastRetry := time.Now()

	for time.Now().Before(deadline) {
		if isServiceRunning(name) {
			// 服务仍在运行，停止服务
			_ = scCmd("stop", name).Run()
			continue
		}
		if isServiceStopped(name) {
			// 服务已停止，删除服务
			_ = scCmd("delete", name).Run()
			return nil
		}
		// 每隔 5 秒重试一次 stop
		if time.Since(lastRetry) >= retryInterval {
			_ = scCmd("stop", name).Run()
			lastRetry = time.Now()
		}
		time.Sleep(pollInterval)
	}

	// 超时，服务仍在运行
	return fmt.Errorf("服务 %s 停止超时（%s），仍在运行", name, maxWait)
}

// ---------------------------------------------------------------------------
// 步骤实现
// ---------------------------------------------------------------------------

// stopServiceStep 停止并删除一个 Windows 服务。
type stopServiceStep struct {
	serviceName string
	id          string
	title       string
}

func (s *stopServiceStep) Name() string  { return s.id }
func (s *stopServiceStep) Title() string { return s.title }

func (s *stopServiceStep) Prepare(_ context.Context) (bool, error) {
	return true, nil
}

func (s *stopServiceStep) Before(_ context.Context) error {
	uninstallLog.write(fmt.Sprintf("[步骤] 准备停止服务 %s ...", s.serviceName))
	return nil
}

func (s *stopServiceStep) Execute(_ context.Context, _ task.Progress) error {
	uninstallLog.write(fmt.Sprintf("[步骤] 停止服务 %s ...", s.serviceName))
	if err := stopAndDeleteService(s.serviceName); err != nil {
		uninstallLog.write(fmt.Sprintf("[步骤] %v", err))
		return err
	}
	uninstallLog.write(fmt.Sprintf("[步骤] 服务 %s 已停止并删除", s.serviceName))
	return nil
}

func (s *stopServiceStep) After(_ context.Context) error {
	return nil
}

func (s *stopServiceStep) Finally(_ context.Context, _ bool) {}

// deleteFilesStep 删除安装目录（包含 uninstall.exe 自身）。
type deleteFilesStep struct {
	id    string
	title string
}

func (s *deleteFilesStep) Name() string  { return s.id }
func (s *deleteFilesStep) Title() string { return s.title }

func (s *deleteFilesStep) Prepare(_ context.Context) (bool, error) {
	return true, nil
}

func (s *deleteFilesStep) Before(ctx context.Context) error {
	// 安装路径放在 context 中（task.Executor 通过 context.WithValue 注入 configs）。
	// 此处为了兼容 uninstall 当前的调用方式（NewExecutor 的 configs 为 nil），我们
	// 从 UninstallConfigs 中读取安装路径；如果为 nil 则回退到状态文件。
	configs, _ := ctx.Value(task.TaskConfigsCtxKey).(uninstall.UninstallConfigs)
	installPath := configs.Path
	return initUninstallLogger(installPath)
}

func (s *deleteFilesStep) Execute(ctx context.Context, progress task.Progress) error {
	configs, _ := ctx.Value(task.TaskConfigsCtxKey).(uninstall.UninstallConfigs)
	installPath := configs.Path

	paths := []string{
		filepath.Join(installPath, "lib"),
		filepath.Join(installPath, "data"),
		filepath.Join(installPath, "Uninstall.exe"),
	}

	for i := range paths {
		path := paths[i]
		uninstallLog.write(fmt.Sprintf("[步骤] 删除安装目录: %s", path))
		if fileExists(path) {
			if err := os.RemoveAll(path); err != nil {
				uninstallLog.write(fmt.Sprintf("[步骤] 删除安装目录失败(已跳过): %v", err))
				return fmt.Errorf("删除安装目录失败(已跳过): %w", err)
			}
			uninstallLog.write("[步骤] 安装目录已删除")
		} else {
			uninstallLog.write("[步骤] 安装目录不存在，跳过")
		}
		progress.OnProgress(ctx, s, "", float64(i+1)/float64(len(paths)))
	}

	progress.OnProgress(ctx, s, "", 1)

	return nil
}

func (s *deleteFilesStep) After(ctx context.Context) error {
	// 创建自删除脚本：避免 uninstall.exe 仍在运行时无法删除自身所在目录。
	configs, _ := ctx.Value(task.TaskConfigsCtxKey).(uninstall.UninstallConfigs)
	createSelfDeleteScript(configs.Path)
	return nil
}

func (s *deleteFilesStep) Finally(_ context.Context, _ bool) {
	uninstallLog.write("===== 卸载完成 =====")
	uninstallLog.close()
	uninstallLog = nil
}

// deletePM2DataStep 清理 PM2 数据目录。
type deletePM2DataStep struct {
	id    string
	title string
}

func (s *deletePM2DataStep) Name() string  { return s.id }
func (s *deletePM2DataStep) Title() string { return s.title }

func (s *deletePM2DataStep) Prepare(_ context.Context) (bool, error) {
	return true, nil
}

func (s *deletePM2DataStep) Before(_ context.Context) error {
	return nil
}

func (s *deletePM2DataStep) Execute(_ context.Context, _ task.Progress) error {
	pm2DataDir := `C:\ProgramData\pm2`
	if v := os.Getenv("PM2_HOME"); v != "" {
		pm2DataDir = filepath.Dir(v)
	}

	uninstallLog.write(fmt.Sprintf("[步骤] 清理 PM2 数据目录: %s", pm2DataDir))
	if fileExists(pm2DataDir) {
		if err := os.RemoveAll(pm2DataDir); err != nil {
			uninstallLog.write(fmt.Sprintf("[步骤] 清理 PM2 数据失败(已跳过): %v", err))
			return fmt.Errorf("清理 PM2 数据失败(已跳过): %w", err)
		}
		uninstallLog.write("[步骤] PM2 数据目录已清理")
	} else {
		uninstallLog.write("[步骤] PM2 数据目录不存在，跳过")
	}

	// PM2_HOME
	// PM2_INSTALL_DIRECTORY
	// PM2_SERVICE_DIRECTORY

	return nil
}

func (s *deletePM2DataStep) After(_ context.Context) error {
	return nil
}

func (s *deletePM2DataStep) Finally(_ context.Context, _ bool) {}

// deleteStateStep 删除安装状态文件 state.json。
type deleteRegistry struct {
	id    string
	title string
}

func (s *deleteRegistry) Name() string  { return s.id }
func (s *deleteRegistry) Title() string { return s.title }

func (s *deleteRegistry) Prepare(_ context.Context) (bool, error) {
	return true, nil
}

func (s *deleteRegistry) Before(_ context.Context) error {
	return nil
}

func (s *deleteRegistry) Execute(_ context.Context, _ task.Progress) error {
	return utils.RemoveRegistryInfo()
}

func (s *deleteRegistry) After(_ context.Context) error {
	return nil
}

func (s *deleteRegistry) Finally(_ context.Context, _ bool) {}

// ---------------------------------------------------------------------------
// 其它辅助
// ---------------------------------------------------------------------------

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// createSelfDeleteScript 写入并执行自删除批处理脚本。
func createSelfDeleteScript(installPath string) {
	scriptPath := filepath.Join(os.TempDir(), "kesi_uninstall_cleanup.bat")
	script := fmt.Sprintf(`@echo off
timeout /t 3 /nobreak >nul
rd /s /q "%s" 2>nul
del /f /q "%%~f0"
`, filepath.Join(installPath, "Uninstall.exe"))

	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		slog.Warn("写入自删除脚本失败", "err", err)
		return
	}

	cmd := exec.Command("cmd", "/c", "start", "/b", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}
