package uninstall

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ---------------------------------------------------------------------------
// 数据结构
// ---------------------------------------------------------------------------

// InstallationState 与 launcher 共享的状态文件格式。
type InstallationState struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	InstalledAt string `json:"installedAt,omitempty"`
	InstallPath string `json:"installPath,omitempty"`
}

// UninstallStep 卸载步骤状态。
type UninstallStep struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"` // pending | running | done | error
	Message string `json:"message"`
}

// UninstallProgress 卸载进度事件负载。
type UninstallProgress struct {
	Percent int             `json:"percent"`
	Current string          `json:"current"`
	Message string          `json:"message"`
	Steps   []UninstallStep `json:"steps"`
}

// ---------------------------------------------------------------------------
// UninstallService：卸载后端服务
// ---------------------------------------------------------------------------

// UninstallService 卸载后端服务。
type UninstallService struct{}

// stateFilePath 返回安装状态文件的路径。
func stateFilePath() string {
	if p := os.Getenv("LAUNCHER_STATE_FILE"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".kesi-launcher-state.json"
	}
	return filepath.Join(home, ".kesi-launcher", "state.json")
}

// GetInstallPath 从 state.json 读取安装路径。
func (s *UninstallService) GetInstallPath() (string, error) {
	data, err := os.ReadFile(stateFilePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("未找到安装状态文件，系统可能未安装")
		}
		return "", fmt.Errorf("读取安装状态失败: %w", err)
	}

	var state InstallationState
	if err := json.Unmarshal(data, &state); err != nil {
		return "", fmt.Errorf("解析安装状态失败: %w", err)
	}

	if state.InstallPath == "" {
		return "", fmt.Errorf("安装路径为空")
	}

	return state.InstallPath, nil
}

// StartUninstall 执行卸载流程，通过事件推送进度。
func (s *UninstallService) StartUninstall() error {
	installPath, err := s.GetInstallPath()
	if err != nil {
		return err
	}

	// 初始化日志
	logDir := filepath.Join(installPath, "installLog")
	os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, "uninstall.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err == nil {
		defer logFile.Close()
	}

	logMsg := func(format string, args ...any) {
		line := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
		if logFile != nil {
			logFile.WriteString(line)
		}
	}

	logMsg("===== 卸载开始 =====")
	logMsg("安装路径: %s", installPath)

	steps := []UninstallStep{
		{ID: "stop-kesi", Title: "停止 Kesi 服务", Status: "pending", Message: "等待开始"},
		{ID: "stop-pgsql", Title: "停止 KesiPgsql 服务", Status: "pending", Message: "等待开始"},
		{ID: "stop-pm2", Title: "停止 pm2 服务", Status: "pending", Message: "等待开始"},
		{ID: "delete-files", Title: "删除安装文件", Status: "pending", Message: "等待开始"},
		{ID: "delete-pm2-data", Title: "清理 PM2 数据", Status: "pending", Message: "等待开始"},
		{ID: "delete-state", Title: "删除安装配置", Status: "pending", Message: "等待开始"},
	}

	emit := func(percent int, current, message string) {
		application.Get().Event.Emit("uninstall:progress", UninstallProgress{
			Percent: percent,
			Current: current,
			Message: message,
			Steps:   steps,
		})
	}

	setStep := func(id, status, message string) {
		for i := range steps {
			if steps[i].ID == id {
				steps[i].Status = status
				steps[i].Message = message
			}
		}
	}

	// 步骤 1: 停止 Kesi 服务 (0% - 16%)
	setStep("stop-kesi", "running", "正在停止 Kesi 服务...")
	emit(3, "stop-kesi", "正在停止 Kesi 服务...")
	logMsg("[步骤1] 停止 Kesi 服务...")

	if err := stopAndDeleteService("Kesi"); err != nil {
		logMsg("[步骤1] %v", err)
		setStep("stop-kesi", "error", err.Error())
		emit(10, "stop-kesi", err.Error())
		return err
	}

	logMsg("[步骤1] Kesi 服务已停止并删除")
	setStep("stop-kesi", "done", "Kesi 服务已停止并删除")
	emit(16, "stop-kesi", "Kesi 服务已停止并删除")

	// 步骤 2: 停止 KesiPgsql 服务 (16% - 33%)
	setStep("stop-pgsql", "running", "正在停止 KesiPgsql 服务...")
	emit(20, "stop-pgsql", "正在停止 KesiPgsql 服务...")
	logMsg("[步骤2] 停止 KesiPgsql 服务...")

	if err := stopAndDeleteService("KesiPgsql"); err != nil {
		logMsg("[步骤2] %v", err)
		setStep("stop-pgsql", "error", err.Error())
		emit(27, "stop-pgsql", err.Error())
		return err
	}

	logMsg("[步骤2] KesiPgsql 服务已停止并删除")
	setStep("stop-pgsql", "done", "KesiPgsql 服务已停止并删除")
	emit(33, "stop-pgsql", "KesiPgsql 服务已停止并删除")

	// 步骤 3: 停止 pm2 服务 (33% - 50%)
	setStep("stop-pm2", "running", "正在停止 PM2 服务...")
	emit(36, "stop-pm2", "正在停止 PM2 服务...")
	logMsg("[步骤3] 停止 PM2 服务 (pm2.exe)...")

	if err := stopAndDeleteService("pm2.exe"); err != nil {
		logMsg("[步骤3] %v", err)
		setStep("stop-pm2", "error", err.Error())
		emit(43, "stop-pm2", err.Error())
		return err
	}

	logMsg("[步骤3] PM2 服务已停止并删除")
	setStep("stop-pm2", "done", "PM2 服务已停止并删除")
	emit(50, "stop-pm2", "PM2 服务已停止并删除")

	// 步骤 4: 删除安装目录 (50% - 75%)
	setStep("delete-files", "running", "正在删除安装目录...")
	emit(55, "delete-files", "正在删除安装目录...")
	logMsg("[步骤4] 删除安装目录: %s", installPath)

	if fileExists(installPath) {
		if err := os.RemoveAll(installPath); err != nil {
			logMsg("[步骤4] 删除安装目录失败(已跳过): %v", err)
			setStep("delete-files", "error", fmt.Sprintf("删除安装目录失败(已跳过): %v", err))
			emit(70, "delete-files", fmt.Sprintf("删除安装目录失败(已跳过): %v", err))
		} else {
			logMsg("[步骤4] 安装目录已删除")
		}
	} else {
		logMsg("[步骤4] 安装目录不存在，跳过")
	}

	setStep("delete-files", "done", "删除安装文件完成")
	emit(75, "delete-files", "删除安装文件完成")

	// 步骤 5: 删除 PM2 数据目录 (75% - 90%)
	setStep("delete-pm2-data", "running", "正在清理 PM2 数据目录...")
	emit(78, "delete-pm2-data", "正在清理 PM2 数据目录...")
	logMsg("[步骤5] 清理 PM2 数据目录: C:\\ProgramData\\pm2")

	pm2DataDir := `C:\ProgramData\pm2`
	if fileExists(pm2DataDir) {
		if err := os.RemoveAll(pm2DataDir); err != nil {
			logMsg("[步骤5] 清理 PM2 数据失败(已跳过): %v", err)
			setStep("delete-pm2-data", "error", fmt.Sprintf("清理 PM2 数据失败(已跳过): %v", err))
			emit(85, "delete-pm2-data", fmt.Sprintf("清理 PM2 数据失败(已跳过): %v", err))
		} else {
			logMsg("[步骤5] PM2 数据目录已清理")
		}
	} else {
		logMsg("[步骤5] PM2 数据目录不存在，跳过")
	}

	setStep("delete-pm2-data", "done", "清理 PM2 数据完成")
	emit(90, "delete-pm2-data", "清理 PM2 数据完成")

	// 步骤 6: 删除 state.json (90% - 100%)
	setStep("delete-state", "running", "正在删除安装配置...")
	emit(93, "delete-state", "正在删除安装配置...")
	logMsg("[步骤6] 删除安装配置: %s", stateFilePath())

	stateFile := stateFilePath()
	if fileExists(stateFile) {
		if err := os.Remove(stateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			logMsg("[步骤6] 删除配置失败(已跳过): %v", err)
			setStep("delete-state", "error", fmt.Sprintf("删除配置失败(已跳过): %v", err))
			emit(96, "delete-state", fmt.Sprintf("删除配置失败(已跳过): %v", err))
		} else {
			logMsg("[步骤6] 安装配置已删除")
		}
	} else {
		logMsg("[步骤6] 安装配置不存在，跳过")
	}

	setStep("delete-state", "done", "卸载完成")
	emit(100, "delete-state", "卸载完成")
	logMsg("===== 卸载完成 =====")

	// 创建自删除脚本（删除安装目录中可能残留的自身文件）
	createSelfDeleteScript(installPath)

	return nil
}

// ---------------------------------------------------------------------------
// 辅助函数
// ---------------------------------------------------------------------------

// isServiceRunning 查询指定 Windows 服务是否正在运行。
func isServiceRunning(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	// sc query 输出中包含 "RUNNING" 表示服务正在运行
	return strings.Contains(string(out), "RUNNING")
}

// isServiceStopped 查询指定 Windows 服务是否已停止。
func isServiceStopped(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	// sc query 输出中包含 "RUNNING" 表示服务正在运行
	return strings.Contains(string(out), "STOPPED")
}

// serviceExists 查询指定 Windows 服务是否存在。
func serviceExists(name string) bool {
	out, err := exec.Command("sc", "query", name).Output()
	if err != nil {
		return false
	}
	// 如果返回码非 0 或输出包含 "does not exist" 则不存在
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
	scCmd("stop", name).Run()

	// 轮询等待服务停止，最多等待 8 分钟
	const maxWait = 8 * time.Minute
	const pollInterval = 500 * time.Millisecond
	const retryInterval = 5 * time.Second
	deadline := time.Now().Add(maxWait)
	lastRetry := time.Now()

	for time.Now().Before(deadline) {
		if isServiceRunning(name) {
			// 服务仍在运行，停止服务
			scCmd("stop", name).Run()
			continue
		}
		if isServiceStopped(name) {
			// 服务已停止，删除服务
			scCmd("delete", name).Run()
			return nil
		}
		// 每隔 5 秒重试一次 stop
		if time.Since(lastRetry) >= retryInterval {
			scCmd("stop", name).Run()
			lastRetry = time.Now()
		}
		time.Sleep(pollInterval)
	}

	// 超时，服务仍在运行
	return fmt.Errorf("服务 %s 停止超时（%s），仍在运行", name, maxWait)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func createSelfDeleteScript(installPath string) {
	scriptPath := filepath.Join(os.TempDir(), "kesi_uninstall_cleanup.bat")
	script := fmt.Sprintf(`@echo off
timeout /t 3 /nobreak >nul
rd /s /q "%s" 2>nul
del /f /q "%%~f0"
`, installPath)

	os.WriteFile(scriptPath, []byte(script), 0644)

	cmd := exec.Command("cmd", "/c", "start", "/b", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Run()
}
