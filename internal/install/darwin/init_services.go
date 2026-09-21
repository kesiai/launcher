package darwin

import (
	"context"
	"fmt"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 本文件是 darwin 便携模式（免安装 .app）的系统初始化流程，对应 linux 的
// internal/install/linux/arm64/init_services.go。
//
// 与安装器模式的差异：
//   - 没有 systemd/dscl/LaunchDaemon 注册：载荷随 .app 自带，服务由
//     run_services.go 以子进程方式拉起，整个流程无需 root。
//   - 平台数据库已从 PostgreSQL 换成 SQLite（内嵌、无需初始化），
//     初始化只剩 InfluxDB（建管理员用户）。
//
// 其余部分（凭证生成、配置占位符替换、凭证落盘）与 linux 保持一致。

// ---------------------------------------------------------------------------
// 初始化日志
// ---------------------------------------------------------------------------

// InstallLogger 安装日志记录器。
type InstallLogger struct {
	mu      sync.Mutex
	file    *os.File
	logPath string
}

func (l *InstallLogger) Write(p []byte) (n int, err error) {
	if l == nil || l.file == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.file.Write(p)
}

var installLogger *InstallLogger

// InitInstallLogger 初始化安装日志。
func InitInstallLogger(installPath string) error {
	logDir := filepath.Join(installPath, "installLog")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("创建日志目录失败: %w", err)
	}

	logPath := filepath.Join(logDir, "install.log")
	f, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("创建日志文件失败: %w", err)
	}

	installLogger = &InstallLogger{
		file:    f,
		logPath: logPath,
	}

	installLogger.Log("==========================================")
	installLogger.Log("KESI 系统安装日志")
	installLogger.Log("时间: " + time.Now().Format("2006-01-02 15:04:05"))
	installLogger.Log("安装路径: " + installPath)
	installLogger.Log("==========================================")
	installLogger.Log("")

	return nil
}

// Log 记录日志。
func (l *InstallLogger) Log(message string) {
	if l == nil || l.file == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.file.WriteString("[" + time.Now().Format("2006-01-02 15:04:05") + "] " + message + "\n")
	l.file.Sync()
}

// Close 关闭日志文件。
func (l *InstallLogger) Close() {
	if l != nil && l.file != nil {
		l.file.Close()
	}
}

// LogInstall 记录安装日志的便捷函数。
func LogInstall(message string) {
	if installLogger != nil {
		installLogger.Log(message)
	}
}

// ---------------------------------------------------------------------------
// 凭证
// ---------------------------------------------------------------------------

// Credentials 存储生成的随机凭证。
type Credentials struct {
	Password        string `json:"password"`
	SigningKey      string `json:"signingKey"`
	AK              string `json:"ak"`
	SK              string `json:"sk"`
	OperationAPIKey string `json:"operationAPIKey"`
}

// InitServicesProgress 初始化服务进度事件。
type InitServicesProgress struct {
	Step    string `json:"step"`
	Message string `json:"message"`
	Percent int    `json:"percent"`
}

// generateRandomString 生成指定长度的随机字符串。
func generateRandomString(length int) string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, length)
	for i := range result {
		result[i] = chars[rand.Intn(len(chars))]
	}
	return string(result)
}

// GenerateCredentials 生成所有随机凭证。
func GenerateCredentials() Credentials {
	return Credentials{
		Password:        generateRandomString(10),
		SigningKey:      generateRandomString(16),
		AK:              generateRandomString(24),
		SK:              generateRandomString(24),
		OperationAPIKey: utils.GenerateOperationAPIKey(),
	}
}

// ---------------------------------------------------------------------------
// 主流程
// ---------------------------------------------------------------------------

// InitServices 执行便携模式的系统初始化（安装向导"初始化服务"步骤调用，
// 见 steps.go）。流程：生成凭证 → 规范化载荷 → 替换配置占位符 →
// 初始化 InfluxDB → 落盘凭证（平台数据库 SQLite 内嵌，无需初始化）。
// 全程以登录用户运行，无需提权。
//
// 注意：credentials.txt 是"已初始化"的判定依据（见 run_services.go 的
// Initialized），且在最后一步才写入 —— 凭证在即代表整个流程已完整走完。
func InitServices(ctx context.Context, step task.Step, installPath string, progress task.Progress) error {
	// 初始化日志
	if err := InitInstallLogger(installPath); err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	defer installLogger.Close()

	LogInstall("开始系统初始化（便携模式）")

	// 生成凭证
	creds := GenerateCredentials()
	LogInstall("已生成随机凭证")

	libDir := filepath.Join(installPath, "lib")
	dataDir := filepath.Join(installPath, "data")

	progress.OnProgress(ctx, step, i18n.T("sub.gen-credentials"), 0.10)

	// 步骤 1: 规范化安装包内的非 macOS 残留（必须在占位符替换之前，
	// 让 {SCRIPT_DIR} 落在已经规范化过的文本上）。
	LogInstall("步骤 1: 规范化安装包配置")
	if err := normalizeDarwinPayload(installPath); err != nil {
		LogInstall("规范化安装包配置失败: " + err.Error())
		return fmt.Errorf("规范化安装包配置失败: %w", err)
	}

	// 步骤 2: 替换配置文件中的占位符
	LogInstall("步骤 2: 替换配置文件中的凭证")
	if err := replaceConfigFiles(libDir, creds); err != nil {
		LogInstall("替换配置文件失败: " + err.Error())
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	LogInstall("配置文件更新完成")

	progress.OnProgress(ctx, step, i18n.T("sub.gen-config"), 0.25)

	// 步骤 3: 初始化时序数据库（临时拉起 influxd 建管理员用户后关停，
	// 之后由 supervisor 托管）。初始化的大头耗时在这里（等待就绪 + 关停），
	// 进度占本步骤的大部分区间。
	LogInstall("步骤 3: 初始化时序数据库")
	if err := initInfluxDB(ctx, step, libDir, dataDir, creds.Password, progress); err != nil {
		LogInstall("初始化 InfluxDB 失败: " + err.Error())
		return fmt.Errorf("初始化 InfluxDB 失败: %w", err)
	}
	LogInstall("InfluxDB 初始化完成")

	progress.OnProgress(ctx, step, i18n.T("sub.save-credentials"), 0.90)

	// 步骤 4: 保存凭证到文件（"已初始化"的判定依据）
	LogInstall("步骤 4: 保存凭证到文件")
	if err := saveCredentials(installPath, creds); err != nil {
		LogInstall("保存凭证失败: " + err.Error())
		return fmt.Errorf("保存凭证失败: %w", err)
	}
	LogInstall("凭证已保存到: " + filepath.Join(installPath, "credentials.txt"))

	LogInstall("")
	LogInstall("==========================================")
	LogInstall("系统初始化完成")
	LogInstall("==========================================")

	progress.OnProgress(ctx, step, "", 1)

	return nil
}

// ---------------------------------------------------------------------------
// 配置文件
// ---------------------------------------------------------------------------

// replaceConfigFiles 替换配置文件中的占位符。
func replaceConfigFiles(libDir string, creds Credentials) error {
	scriptDir := filepath.ToSlash(filepath.Dir(libDir))
	replacements := []struct {
		file     string
		replaces map[string]string
	}{
		{
			file: filepath.Join(libDir, "service", "kesi", "configs", "config.yaml"),
			replaces: map[string]string{
				"{SCRIPT_DIR}":        scriptDir,
				"{NEW_PASSWORD}":      creds.Password,
				"{NEW_SIGNING_KEY}":   creds.SigningKey,
				"{AK}":                creds.AK,
				"{SK}":                creds.SK,
				"{OPERATION_API_KEY}": creds.OperationAPIKey,
			},
		},
		{
			file: filepath.Join(libDir, "base", "mqtt", "config.yaml"),
			replaces: map[string]string{
				"{NEW_PASSWORD}": creds.Password,
			},
		},
		{
			// 注意：包内实际路径是 base/redis/conf/redis.conf，
			// 不是 linux 表里写的 base/redis/redis.conf。
			file: filepath.Join(libDir, "base", "redis", "conf", "redis.conf"),
			replaces: map[string]string{
				"${NEW_PASSWORD}": creds.Password,
				"{NEW_PASSWORD}":  creds.Password,
			},
		},
		{
			file: filepath.Join(libDir, "operation", "configs", "config.yaml"),
			replaces: map[string]string{
				"{OPERATION_API_KEY}": creds.OperationAPIKey,
				"{SCRIPT_DIR}":        scriptDir,
			},
		},
		{
			file: filepath.Join(libDir, "supervisor", "supervisor.conf"),
			replaces: map[string]string{
				"{SCRIPT_DIR}": scriptDir,
			},
		},
		{
			// linux 的替换表漏了 loki：不替换会导致 loki 按字面量
			// 创建 "{SCRIPT_DIR}/data/loki" 目录。
			file: filepath.Join(libDir, "base", "loki", "local-config.yaml"),
			replaces: map[string]string{
				"{SCRIPT_DIR}": scriptDir,
			},
		},
	}

	for _, r := range replacements {
		if !fileExists(r.file) {
			continue
		}

		content, err := os.ReadFile(r.file)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", r.file, err)
		}

		newContent := string(content)
		for old, new := range r.replaces {
			newContent = strings.ReplaceAll(newContent, old, new)
		}

		if err := os.WriteFile(r.file, []byte(newContent), 0644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", r.file, err)
		}
	}

	return nil
}

// normalizeDarwinPayload 修正安装包内遗留的非 macOS 配置。
//
// 背景：当前 darwin 的载荷与 linux 共用同一个包，里面的若干配置仍是
// Windows/Linux 形态（.exe 后缀、Linux 专有命令、相对路径依赖 CWD）。
//
// 全部是字面量整体替换，替换结果不会再匹配原字面量，因此重复执行是幂等的；
// 每对只做一次并记录日志，未命中只记 info 不报错。**安装包修好后逐条删除即可**
// （不再匹配的对子自动失效）。
//
// 注意 pairs 的顺序有依赖：postgres→pgsql 的目录名修正必须排在
// `directory: ./lib/` 统一绝对路径化之前，否则会先固化错误的目录名。
func normalizeDarwinPayload(installPath string) error {
	libDir := filepath.Join(installPath, "lib")
	scriptDir := filepath.ToSlash(installPath)

	pairs := []struct {
		file string
		from string
		to   string
		why  string
	}{
		// ---- supervisor.conf ----
		{
			file: filepath.Join(libDir, "supervisor", "supervisor.conf"),
			from: `[supervisord]`,
			to:   "[supervisord]\nnodaemon = true",
			why:  "supervisord 默认 double-fork，作为子进程拉起会秒退，-n/nodaemon 必须保留一个",
		},
		{
			file: filepath.Join(libDir, "supervisor", "supervisor.conf"),
			from: `command                 = ./redis-server.exe redis.conf`,
			to:   `command                 = ./bin/redis-server ../conf/redis.conf`,
			why:  "真实二进制在 lib/base/redis/bin/，配置在 lib/base/redis/conf/；.exe 是 Windows 残留",
		},
		{
			file: filepath.Join(libDir, "supervisor", "supervisor.conf"),
			from: `command                 = ./influxd run -config influxdb.conf`,
			to:   `command                 = ./influxd -config influxdb.conf`,
			why:  "influxd 没有 run 子命令，多余的 run 会被当成参数",
		},

		// ---- redis.conf ----
		{
			file: filepath.Join(libDir, "base", "redis", "conf", "redis.conf"),
			from: `dir ../../../data/db/redisdb`,
			to:   `dir ` + scriptDir + `/data/db/redisdb`,
			why:  "相对路径依赖进程 CWD，改为绝对路径",
		},

		// ---- influxdb.conf ----
		{
			file: filepath.Join(libDir, "base", "influxdb", "influxdb.conf"),
			from: `dir = "../../../data/db/influxdb/meta"`,
			to:   `dir = "` + scriptDir + `/data/db/influxdb/meta"`,
			why:  "相对路径依赖进程 CWD，改为绝对路径",
		},
		{
			file: filepath.Join(libDir, "base", "influxdb", "influxdb.conf"),
			from: `dir = "../../../data/db/influxdb/data"`,
			to:   `dir = "` + scriptDir + `/data/db/influxdb/data"`,
			why:  "相对路径依赖进程 CWD，改为绝对路径",
		},
		{
			file: filepath.Join(libDir, "base", "influxdb", "influxdb.conf"),
			from: `wal-dir = "../../../data/db/influxdb/wal"`,
			to:   `wal-dir = "` + scriptDir + `/data/db/influxdb/wal"`,
			why:  "相对路径依赖进程 CWD，改为绝对路径",
		},

		// ---- service.yml ----
		{
			file: filepath.Join(libDir, "service", "kesi", "service.yml"),
			from: `Command: kesi.exe -c configs/config.yaml`,
			to:   `Command: kesi -c configs/config.yaml`,
			why:  ".exe 是 Windows 残留",
		},

		// ---- operation/programs.yml ----
		{
			file: filepath.Join(libDir, "operation", "programs.yml"),
			from: `directory: ./lib/base/postgres`,
			to:   `directory: ./lib/base/pgsql`,
			why:  "包内目录名是 pgsql，不是 postgres",
		},
		{
			file: filepath.Join(libDir, "operation", "programs.yml"),
			from: `command: runuser -u kesi -- ./bin/postgres -D ../../../data/db/postgres -h 127.0.0.1 -p 5432`,
			to:   `command: ./bin/postgres -D ../../../data/db/postgres/pgdata -h 127.0.0.1 -p 5432`,
			why:  "便携模式以登录用户运行，无需降权（runuser 是 linux 残留）；数据目录是 pgdata",
		},
		{
			// 必须排在上面 postgres→pgsql 之后：先修正目录名，再统一绝对路径化，
			// 否则会把 ./lib/base/postgres 固化成绝对的错误目录。
			file: filepath.Join(libDir, "operation", "programs.yml"),
			from: `directory: ./lib/`,
			to:   `directory: ` + scriptDir + `/lib/`,
			why:  "相对目录依赖 operation 的 CWD，改为绝对路径",
		},
	}

	for _, p := range pairs {
		if !fileExists(p.file) {
			continue
		}

		content, err := os.ReadFile(p.file)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", p.file, err)
		}

		text := string(content)
		if !strings.Contains(text, p.from) {
			// 该残留已不存在（安装包已修好，或此前已规范化过）
			continue
		}

		text = strings.ReplaceAll(text, p.from, p.to)
		if err := os.WriteFile(p.file, []byte(text), 0644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", p.file, err)
		}

		LogInstall(fmt.Sprintf("规范化 %s: %s (%s)",
			filepath.Base(p.file), p.from, p.why))
	}

	return nil
}

// ---------------------------------------------------------------------------
// 数据库初始化
// ---------------------------------------------------------------------------

// initInfluxDB 初始化 InfluxDB。
func initInfluxDB(ctx context.Context, step task.Step, libDir, dataDir, password string, progress task.Progress) error {
	influxDir := filepath.Join(libDir, "base", "influxdb")
	influxdExe := filepath.Join(influxDir, "influxd")
	influxExe := filepath.Join(influxDir, "influx")
	influxConf := filepath.Join(influxDir, "influxdb.conf")

	// 检查 influxd 是否存在
	if !fileExists(influxdExe) {
		LogInstall("influxd 不存在: " + influxdExe)
		return fmt.Errorf("influxd 不存在: %s", influxdExe)
	}
	LogInstall("InfluxDB 目录: " + influxDir)

	// 预检：安装包里的二进制必须是 macOS 可执行文件
	if err := checkMachOExecutable(influxdExe); err != nil {
		LogInstall("influxd 预检失败: " + err.Error())
		return err
	}

	// 终止现有进程
	LogInstall("终止现有 InfluxDB 进程")
	killProcess("influxd")
	time.Sleep(1 * time.Second)

	// 创建数据目录
	metaDir := filepath.Join(dataDir, "db", "influxdb", "meta")
	dbDataDir := filepath.Join(dataDir, "db", "influxdb", "data")
	walDir := filepath.Join(dataDir, "db", "influxdb", "wal")

	for _, dir := range []string{metaDir, dbDataDir, walDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
		}
	}
	LogInstall("InfluxDB 数据目录已创建")

	// 修复配置文件路径。
	// 注意：包内的 influxdb.conf 用的是 "../../../data/db/influxdb/..." 相对路径，
	// linux 版改写的 "/var/lib/influxdb/..." 字面量在本包里并不存在（空操作），
	// 这里直接补齐相对路径形态的改写，双保险。
	if fileExists(influxConf) {
		content, err := os.ReadFile(influxConf)
		if err != nil {
			return fmt.Errorf("读取 influxdb.conf 失败: %w", err)
		}

		confStr := string(content)
		confStr = strings.ReplaceAll(confStr, `"../../../data/db/influxdb/meta"`, `"`+filepath.ToSlash(metaDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"../../../data/db/influxdb/data"`, `"`+filepath.ToSlash(dbDataDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"../../../data/db/influxdb/wal"`, `"`+filepath.ToSlash(walDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/meta"`, `"`+filepath.ToSlash(metaDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/data"`, `"`+filepath.ToSlash(dbDataDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/wal"`, `"`+filepath.ToSlash(walDir)+`"`)

		if err := os.WriteFile(influxConf, []byte(confStr), 0644); err != nil {
			return fmt.Errorf("写入 influxdb.conf 失败: %w", err)
		}
		LogInstall("InfluxDB 配置文件路径已更新")
	}

	progress.OnProgress(ctx, step, i18n.T("sub.init-tsdb"), 0.30)

	// 启动 InfluxDB（一次性，用于建管理员用户后即关停，
	// 之后由 supervisor 托管）
	LogInstall("启动 InfluxDB 服务")
	cmd := command(influxdExe, "-config", influxConf)
	// 显式指定工作目录：配置文件里仍有相对路径时也能正确解析，
	// 与 supervisord 托管的实例保持一致。
	cmd.Dir = influxDir
	if err := cmd.Start(); err != nil {
		output, _ := cmd.CombinedOutput()
		LogInstall("启动 InfluxDB 失败: " + string(output))
		return fmt.Errorf("启动 InfluxDB 失败: %s", string(output))
	}

	// 等待 InfluxDB 就绪
	LogInstall("等待 InfluxDB 就绪...")
	time.Sleep(8 * time.Second)

	progress.OnProgress(ctx, step, i18n.T("sub.init-tsdb"), 0.55)

	// 创建管理员用户
	if fileExists(influxExe) {
		LogInstall("创建 InfluxDB 管理员用户")
		createUserCmd := command(influxExe, "-execute",
			fmt.Sprintf("CREATE USER admin WITH PASSWORD '%s' WITH ALL PRIVILEGES", password))
		output, err := createUserCmd.CombinedOutput()
		if err != nil {
			// 用户可能已存在，记录警告但不返回错误
			LogInstall("InfluxDB 用户创建警告: " + string(output))
		} else {
			LogInstall("InfluxDB 管理员用户创建成功")
		}
	}

	// 停止 InfluxDB
	LogInstall("停止 InfluxDB 服务")
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
		time.Sleep(3 * time.Second)
	}
	killProcess("influxd")
	time.Sleep(2 * time.Second)

	progress.OnProgress(ctx, step, i18n.T("sub.init-tsdb"), 0.80)

	return nil
}

// ---------------------------------------------------------------------------
// 预检
// ---------------------------------------------------------------------------

// checkMachOExecutable 校验待启动的程序是 macOS 可执行文件。
//
// 存在的理由：载荷与 linux 共用打包流水线，若混入 Linux ELF，服务拉起会
// "看起来成功"，但进程只报 "Bad CPU type in executable" 后退出。预检把
// 这类问题变成一条明确的启动期错误。
func checkMachOExecutable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开 %s 失败: %w", path, err)
	}
	defer f.Close()

	// Mach-O magic：32/64 位、大端/小端，以及 universal binary
	magic := make([]byte, 4)
	if _, err := f.Read(magic); err != nil {
		return fmt.Errorf("读取 %s 失败: %w", path, err)
	}

	isMachO := false
	switch {
	case magic[0] == 0xCF && magic[1] == 0xFA && magic[2] == 0xED && magic[3] == 0xFE: // 64 位小端
		isMachO = true
	case magic[0] == 0xCE && magic[1] == 0xFA && magic[2] == 0xED && magic[3] == 0xFE: // 32 位小端
		isMachO = true
	case magic[0] == 0xFE && magic[1] == 0xED && magic[2] == 0xFA && magic[3] == 0xCE: // 32 位大端
		isMachO = true
	case magic[0] == 0xFE && magic[1] == 0xED && magic[2] == 0xFA && magic[3] == 0xCF: // 64 位大端
		isMachO = true
	case string(magic) == "\xCA\xFE\xBA\xBE": // universal binary
		isMachO = true
	}

	if isMachO {
		return nil
	}

	if string(magic) == "\x7FELF" {
		return fmt.Errorf("%s 不是 macOS 可执行文件（Linux ELF），当前安装包不适用于 macOS",
			filepath.Base(path))
	}
	return fmt.Errorf("%s 不是 macOS 可执行文件（无法识别的文件格式），安装包可能已损坏",
		filepath.Base(path))
}

// ---------------------------------------------------------------------------
// 凭证落盘与通用工具
// ---------------------------------------------------------------------------

// saveCredentials 保存凭证到文件。
func saveCredentials(installPath string, creds Credentials) error {
	credFile := filepath.Join(installPath, "credentials.txt")
	content := fmt.Sprintf(`KESI 系统凭证
==========================================
生成时间: %s

密码 (Password):     %s
签名密钥 (SigningKey): %s
AK:                  %s
SK:                  %s
操作API密钥:         %s
==========================================
请妥善保管以上凭证，不要泄露给他人。
`, time.Now().Format("2006-01-02 15:04:05"),
		creds.Password,
		creds.SigningKey,
		creds.AK,
		creds.SK,
		creds.OperationAPIKey)

	LogInstall("保存凭证到: " + credFile)
	return os.WriteFile(credFile, []byte(content), 0644)
}

// fileExists 检查文件是否存在。
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// killProcess 终止指定名称的进程（macOS：按进程名 pkill -f）。
func killProcess(name string) {
	cmd := exec.Command("pkill", "-f", name)
	_ = cmd.Run()
}

// command 创建命令（macOS 无窗口概念，等价 exec.Command）。
func command(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
