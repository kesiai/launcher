package darwin

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 本文件是 darwin 便携模式的运行时服务管理与初始化判定：
//
//   - 初始化判定：Macos 目录（应用根目录）下存在非空的 credentials.txt
//     即视为已初始化 —— 初始化流程（init_services.go 的 InitServices）的
//     最后一步才写凭证，凭证在即代表配置替换、InfluxDB 初始化全部完成。
//   - 服务拉起：以子进程方式启动 supervisor（supervisord）与
//     operation（-runEnv supervisor），前者托管
//     redis/mqtt/influx/promtail/loki/kesi。（平台数据库已换 SQLite
//     内嵌，不再有 postgres 进程。）
//
// 全程以登录用户运行，无需提权；隐藏到托盘/关闭窗口不会终止子进程，
// 与界面文案"不会停止平台服务"一致；应用【真正退出】时由 StopPlatformServices
// 主动停止（main 的 OnShutdown）。
//
// 本包不带 //go:build darwin（Windows 宿主机也会编译本包做交叉检查），
// 因此只通过 exec.Command 调用 pgrep 等外部命令，不使用平台专属 syscall。

// 首次初始化的互斥锁文件（放应用根目录下，防多实例并发初始化）。
const initLockFile = ".portable-init-lock"

// AppRoot 返回应用根目录（载荷所在：lib/、data/ 与本程序同级）。
// .app 内即 Contents/MacOS。
func AppRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// credentialsPath 返回凭证文件路径。
func credentialsPath(root string) string {
	return filepath.Join(root, "credentials.txt")
}

// Initialized 判断载荷是否已完成初始化：
// 凭证文件存在且非空（凭证是初始化流程的最后一步写入的）。
func Initialized(root string) bool {
	fi, err := os.Stat(credentialsPath(root))
	return err == nil && fi.Size() > 0
}

// EnsureServicesRunning 便携模式的后台启动入口（main 中以 goroutine 调用）：
// 已初始化 → 拉起 supervisor 与 operation；未初始化 → 什么都不做，
// 由用户在安装引导界面（steps.go 的初始化步骤）触发，最后一步同样拉起服务。
// 所有失败只记日志，不影响窗口界面。
func EnsureServicesRunning() {
	root := AppRoot()

	// 单实例守卫：Finder 双击同一 .app 会被 LaunchServices 激活到已运行实例，
	// 但 open -n / 直接执行内部二进制可绕过。另一个实例存在时把服务交给它。
	if anotherLauncherRunning() {
		logRuntime(root, "检测到另一个启动器实例已在运行，跳过服务拉起")
		return
	}

	if !Initialized(root) {
		logRuntime(root, "未检测到初始化凭证（credentials.txt），等待安装引导完成初始化")
		return
	}

	if err := StartPlatformServices(root); err != nil {
		logRuntime(root, "启动平台服务失败: %v", err)
	}
}

// StartPlatformServices 拉起 supervisor 与 operation（幂等：已运行则跳过）。
// 供两处共用：启动器后台启动入口、安装引导的最后一步（steps.go）。
func StartPlatformServices(root string) error {
	if err := startSupervisor(root); err != nil {
		return fmt.Errorf("supervisor: %w", err)
	}
	if err := startOperation(root); err != nil {
		return fmt.Errorf("operation: %w", err)
	}
	return nil
}

// StopPlatformServices 按启动的逆序停止平台服务：先 operation，再 supervisor
// （supervisord 收到 SIGTERM 退出时会一并停掉其托管的 redis/mqtt/influx 等子进程）。
// 幂等：未初始化或进程不在则直接跳过；另一启动器实例在运行时服务归属它，
// 跳过并视为成功。某个服务停止失败时记录并继续停后续服务，最终返回首个错误
// （尽力而为：退出路径下能停多少停多少）。供应用【真正退出】（main 的
// OnShutdown）与前端"停止服务"（serviceControl）调用；隐藏到托盘不会走到这里。
func StopPlatformServices(root string) error {
	if !Initialized(root) {
		return nil
	}

	// 另一实例仍在运行时服务归属它，不能停（对称于 EnsureServicesRunning 的单实例守卫）
	if anotherLauncherRunning() {
		logRuntime(root, "检测到另一个启动器实例仍在运行，跳过停止平台服务")
		return nil
	}

	var firstErr error
	for _, d := range []struct{ name, pattern string }{
		{"operation", operationPattern(root)},
		{"supervisord", supervisorPattern(root)},
	} {
		if err := stopDaemon(root, d.name, d.pattern); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// 停止节奏：SIGTERM 优雅停止最多等 20s，超时 SIGKILL 强制结束再等 5s。
const (
	stopTermTimeout  = 20 * time.Second
	stopKillTimeout  = 5 * time.Second
	stopPollInterval = 500 * time.Millisecond
)

// stopDaemon 停止匹配 pattern 的守护进程（幂等，不在则跳过）：
// 先 SIGTERM 并轮询等待退出，超时后 SIGKILL 强制结束。
// 以轮询结果为准判断成败（pkill 退出码不可靠：1 = 无匹配，进程刚好自退也会报）。
// 强制结束后仍未退出时返回错误。
func stopDaemon(root, name, pattern string) error {
	if !processRunning(pattern) {
		logRuntime(root, "%s 未在运行，跳过停止", name)
		return nil
	}

	logRuntime(root, "停止 %s (SIGTERM)", name)
	if err := killProcessPattern(pattern, "TERM"); err != nil {
		logRuntime(root, "结束 (SIGTERM) %s 失败, %+v", name, err)
	}
	if waitProcessExit(pattern, stopTermTimeout) {
		logRuntime(root, "%s 已停止", name)
		return nil
	}

	logRuntime(root, "%s 等待 %s 未退出，强制结束 (SIGKILL)", name, stopTermTimeout)
	if err := killProcessPattern(pattern, "KILL"); err != nil {
		logRuntime(root, "强制结束 (SIGKILL) %s 失败, %+v", name, err)
	}
	if waitProcessExit(pattern, stopKillTimeout) {
		logRuntime(root, "%s 已强制停止", name)
		return nil
	}

	logRuntime(root, "%s 强制结束后仍未退出，放弃等待", name)
	return fmt.Errorf("停止 %s 失败：强制结束后仍未退出", name)
}

// killProcessPattern 用 pkill -f -<signal> 向匹配（ERE）的进程发信号。
func killProcessPattern(pattern, signalName string) error {
	cmd := exec.Command("pkill", "-"+signalName, "-f", pattern)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s -> %s: %w", cmd.Path, strings.Join(cmd.Args, " "), string(output), err)
	}
	return nil
}

// waitProcessExit 轮询等待匹配进程全部退出；超时仍存在返回 false。
func waitProcessExit(pattern string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processRunning(pattern) {
			return true
		}
		time.Sleep(stopPollInterval)
	}
	return !processRunning(pattern)
}

// ---------------------------------------------------------------------------
// 初始化互斥
// ---------------------------------------------------------------------------

// acquireInitLock 以 O_EXCL 创建锁文件；锁被存活实例持有时返回错误，
// 是崩溃残留（持锁 pid 已退出）则删除后重试一次。
func acquireInitLock(lockPath string) (*os.File, error) {
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err == nil {
		return lock, nil
	}
	if !os.IsExist(err) {
		return nil, err
	}

	// 锁已存在：读持锁 pid，进程还活着就放弃（走等待路径）
	data, readErr := os.ReadFile(lockPath)
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
	if readErr == nil && parseErr == nil && processAlive(pid) {
		return nil, fmt.Errorf("初始化锁被实例 %d 持有", pid)
	}

	// 崩溃残留：清理后重试一次
	logRuntime(filepath.Dir(lockPath), "清理失效的初始化锁 (pid=%d, alive=false)", pid)
	_ = os.Remove(lockPath)
	lock, err = os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("初始化锁被占用，且接管失败: %w", err)
	}
	return lock, nil
}

// waitForCredentials 轮询等待另一实例完成初始化（credentials.txt 出现且非空）。
func waitForCredentials(root string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if Initialized(root) {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("等待另一实例完成初始化超时（%s），请重试或查看 installLog/install.log", timeout)
}

// ---------------------------------------------------------------------------
// 服务拉起
// ---------------------------------------------------------------------------

// supervisorPattern supervisor 的进程匹配模式（pgrep/pkill -f，ERE）：
// 锚定本包的 conf 路径 —— 同一 .app 只匹配一份，
// 不同位置的另一份 .app 互不干扰（各自管理自己的服务）。
func supervisorPattern(root string) string {
	return "supervisord.*" + regexp.QuoteMeta(filepath.Join(root, "lib", "supervisor", "supervisor.conf"))
}

// operationPattern operation 的进程匹配模式（锚定 exe 路径 + 运行环境参数）。
func operationPattern(root string) string {
	return regexp.QuoteMeta(filepath.Join(root, "lib", "operation", "operation")) + ".*-runEnv.*supervisor"
}

// startSupervisor 拉起 supervisord（若未运行）。
// -n 不可省：默认 double-fork 会让父进程秒退，-n 保持前台常驻。
func startSupervisor(root string) error {
	confPath := filepath.Join(root, "lib", "supervisor", "supervisor.conf")
	exe := filepath.Join(root, "lib", "supervisor", "supervisord")

	if err := checkMachOExecutable(exe); err != nil {
		return err
	}

	if processRunning(supervisorPattern(root)) {
		logRuntime(root, "supervisor 已在运行，跳过拉起")
		return nil
	}

	return spawnDaemon(root, exe, []string{"-c", confPath}, filepath.Dir(confPath))
}

// startOperation 拉起 operation（若未运行）。
//
// CWD 必须是应用根目录：programs.yml 里的 directory: <root>/lib/... 与
// 命令里的 ../../../data/... 相对路径都按根目录解析
// （normalizeDarwinPayload 已把 directory 补成绝对路径，这里是双保险）。
func startOperation(root string) error {
	exe := filepath.Join(root, "lib", "operation", "operation")

	if err := checkMachOExecutable(exe); err != nil {
		return err
	}

	if processRunning(operationPattern(root)) {
		logRuntime(root, "operation 已在运行，跳过拉起")
		return nil
	}

	return spawnDaemon(root, exe, []string{"-runEnv", "supervisor"}, root)
}

// spawnDaemon 以独立子进程方式启动一个常驻服务：
// stdout/stderr 追加到 <logPrefix>.out.log / .err.log，
// PATH 前置 lib/base/pgsql/bin（兼容仍引用它的载荷残留，目录不存在时无害）。
// 子进程继承文件句柄，Start 返回后父进程侧即可关闭。
func spawnDaemon(root string, exe string, args []string, dir string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir

	logRuntime(root, "启动 %s (cwd=%s): %s %s", filepath.Base(exe), dir, cmd.Path, strings.Join(cmd.Args, " "))

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 %s 失败: %w", filepath.Base(exe), err)
	}

	logRuntime(root, "已启动 %s (pid=%d, cwd=%s)", filepath.Base(exe), cmd.Process.Pid, dir)
	return nil
}

// ---------------------------------------------------------------------------
// 进程探测
// ---------------------------------------------------------------------------

// processRunning 用 pgrep -f 判断匹配（ERE）的进程是否存在。
func processRunning(pattern string) bool {
	return exec.Command("pgrep", "-f", pattern).Run() == nil
}

// processAlive 判断 pid 对应进程是否存在（kill -0 探测，不发信号）。
func processAlive(pid int) bool {
	return pid > 0 && exec.Command("/bin/kill", "-0", strconv.Itoa(pid)).Run() == nil
}

// anotherLauncherRunning 判断是否有另一个启动器实例在运行
// （命令行里出现本程序路径、且 pid 不是自己）。
func anotherLauncherRunning() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	out, err := exec.Command("pgrep", "-f", regexp.QuoteMeta(exe)).Output()
	if err != nil {
		return false // pgrep 退出码非 0 = 无匹配
	}
	self := os.Getpid()
	for _, field := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(field); err == nil && pid != self {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 运行时日志
// ---------------------------------------------------------------------------

// logRuntime 记录运行时日志：slog（终端可见）+ 追加到 <root>/installLog/launcher.log。
// 初始化日志（install.log）由 InitServices 独占，这里只做追加，不truncate。
func logRuntime(root string, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Info("KESI Launcher: " + msg)

	logDir := filepath.Join(root, "installLog")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logDir, "launcher.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), msg)
}
