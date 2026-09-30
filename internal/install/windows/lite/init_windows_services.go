//go:build windows

package lite

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"kesi/launcher/pkg/i18n"
	"kesi/launcher/pkg/task"
	"kesi/launcher/pkg/utils"
	"log/slog"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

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

func transformGBK2UTF8(data []byte) string {
	// 将 GBK 输出转换为 UTF-8
	reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
	buf := new(bytes.Buffer)
	buf.ReadFrom(reader)
	return buf.String()
}

func transformGBK2UTF8Stream(reader io.Reader, writer io.Writer) error {
	// 将 GBK 输出转换为 UTF-8
	output := transform.NewReader(reader, simplifiedchinese.GBK.NewDecoder())
	_, err := io.Copy(writer, output)
	return err
}

// InitServices 执行服务初始化流程。
// 在文件解压完成后调用，替换配置文件中的占位符并初始化数据库。
func InitServices(ctx context.Context, step task.Step, installPath string, progress task.Progress) (Credentials, error) {
	// 初始化日志
	if err := InitInstallLogger(installPath); err != nil {
		return Credentials{}, fmt.Errorf("初始化日志失败: %w", err)
	}
	defer installLogger.Close()

	LogInstall("开始服务初始化")

	// 设置随机种子
	rand.Seed(time.Now().UnixNano())

	// 生成凭证
	creds := GenerateCredentials()
	LogInstall("已生成随机凭证")

	libDir := filepath.Join(installPath, "lib")
	dataDir := filepath.Join(installPath, "data")

	// 步骤 1: 替换配置文件
	LogInstall("步骤 1: 替换配置文件中的凭证")
	progress.OnProgress(ctx, step, i18n.T("sub.gen-credentials"), 0.10)

	err := replaceConfigFiles(libDir, creds)
	if err != nil {
		LogInstall("替换配置文件失败: " + err.Error())
		return creds, fmt.Errorf("替换配置文件失败: %w", err)
	}
	LogInstall("配置文件更新完成")

	progress.OnProgress(ctx, step, i18n.T("sub.gen-config"), 0.25)

	// 步骤 2: 初始化时序数据库
	LogInstall("步骤 3: 初始化数据库")

	err = initInfluxDB(ctx, step, libDir, dataDir, creds.Password, progress)
	if err != nil {
		LogInstall("初始化 InfluxDB 失败: " + err.Error())
		return creds, fmt.Errorf("初始化 InfluxDB 失败: %w", err)
	}
	LogInstall("InfluxDB 初始化完成")

	progress.OnProgress(ctx, step, i18n.T("sub.init-platform-db"), 0.40)

	// 步骤 3: 初始化 postgres 数据库
	err = initPostgreSQL(ctx, step, libDir, dataDir, creds.Password, progress)
	if err != nil {
		LogInstall("初始化 PostgreSQL 失败: " + err.Error())
		return creds, fmt.Errorf("初始化 PostgreSQL 失败: %w", err)
	}
	LogInstall("PostgreSQL 初始化完成")

	progress.OnProgress(ctx, step, i18n.T("sub.create-db-service"), 0.55)

	// 步骤 4: 创建 postgres 服务
	LogInstall("步骤 4: 创建 PostgreSQL Windows 服务")

	err = createPgsqlService(installPath)
	if err != nil {
		LogInstall("创建 PostgreSQL 服务失败: " + err.Error())
		return creds, fmt.Errorf("创建 PostgreSQL 服务失败: %w", err)
	}
	LogInstall("PostgreSQL 服务创建完成")

	progress.OnProgress(ctx, step, i18n.T("sub.create-platform-service"), 0.70)

	// 步骤 5: 安装 kesi-supervisor 服务
	LogInstall("步骤 5: 安装 kesi-supervisor 服务")

	err = installSupervisorService(ctx, installPath, step, progress)
	if err != nil {
		LogInstall("安装 kesi-supervisor 服务失败: " + err.Error())
		return creds, fmt.Errorf("安装 kesi-supervisor 服务失败: %w", err)
	}
	LogInstall("kesi-supervisor 服务安装完成")

	progress.OnProgress(ctx, step, i18n.T("sub.install-supervisor-done"), 0.80)

	// 步骤 6: 创建 kesi 服务
	err = createKesiService(installPath)
	if err != nil {
		LogInstall("创建 KESI 服务失败: " + err.Error())
		return creds, fmt.Errorf("创建 KESI 服务失败: %w", err)
	}
	LogInstall("KESI 服务创建完成")

	progress.OnProgress(ctx, step, i18n.T("sub.save-credentials"), 0.90)

	// 步骤 6: 保存凭证到文件
	LogInstall("步骤 6: 保存凭证到文件")

	err = saveCredentials(installPath, creds)
	if err != nil {
		LogInstall("保存凭证失败: " + err.Error())
		return creds, fmt.Errorf("保存凭证失败: %w", err)
	}
	LogInstall("凭证已保存到: " + filepath.Join(installPath, "credentials.txt"))

	LogInstall("")
	LogInstall("==========================================")
	LogInstall("服务初始化完成")
	LogInstall("==========================================")

	progress.OnProgress(ctx, step, "", 1)

	return creds, nil
}

// installSupervisorService 安装 kesi-supervisor Windows 服务。
func installSupervisorService(ctx context.Context, installPath string, step task.Step, progress task.Progress) error {
	serviceName := "kesi-supervisor"
	exist, err := utils.CheckServiceExist(serviceName)
	if err != nil {
		return fmt.Errorf("检查 %s 服务失败: %w", serviceName, err)
	}

	progress.OnProgress(ctx, step, i18n.T("sub.create-platform-service"), 0.72)

	if !exist {
		LogInstall("Supervisor 未检测到 " + serviceName + " 服务, 安装服务")
		slog.Info(fmt.Sprintf("Supervisor: 未检测到 %s 服务, 安装服务", serviceName))
		execpath := filepath.Join(installPath, "lib", "supervisor", "supervisord.exe")
		configpath := filepath.Join(installPath, "lib", "supervisor", "supervisor.conf")
		if err = utils.CreateService(serviceName, "Kesi 进程管理服务", filepath.Clean(execpath), []string{}, []string{"-c", filepath.Clean(configpath)}); err != nil {
			return fmt.Errorf("创建 %s 服务失败: %w", serviceName, err)
		}
	} else {
		slog.Info(fmt.Sprintf("Supervisor: 检测到 %s 服务, 不执行安装", serviceName))
		LogInstall("Supervisor 检测到 " + serviceName + " 服务, 不执行安装")
	}

	progress.OnProgress(ctx, step, i18n.T("sub.create-platform-service"), 0.75)

	running, err := utils.CheckServiceIsRunning(serviceName)
	if err != nil {
		return fmt.Errorf("检查 kesi-supervisor 服务失败: %w", err)
	}

	if !running {
		slog.Info(fmt.Sprintf("Supervisor: 检测到 %s 服务, 未运行, 启动服务", serviceName))
		LogInstall("Supervisor 检测到 " + serviceName + " 服务, 未运行, 启动服务")
		if err := utils.StartService(serviceName); err != nil {
			return fmt.Errorf("启动 %s 服务失败: %w", serviceName, err)
		}
	}

	progress.OnProgress(ctx, step, i18n.T("sub.create-platform-service"), 0.78)

	return nil
}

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
			file: filepath.Join(libDir, "base", "redis", "redis.conf"),
			replaces: map[string]string{
				"${NEW_PASSWORD}": creds.Password,
				"{NEW_PASSWORD}":  creds.Password,
			},
		},
		{
			file: filepath.Join(libDir, "operation", "configs", "config.yaml"),
			replaces: map[string]string{
				"{OPERATION_API_KEY}": creds.OperationAPIKey,
				"{NEW_SIGNING_KEY}":   creds.SigningKey,
				"{SCRIPT_DIR}":        scriptDir,
			},
		},
		{
			file: filepath.Join(libDir, "supervisor", "supervisor.conf"),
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

// initInfluxDB 初始化 InfluxDB。
func initInfluxDB(ctx context.Context, step task.Step, libDir, dataDir, password string, progress task.Progress) error {
	influxDir := filepath.Join(libDir, "base", "influxdb")
	influxdExe := filepath.Join(influxDir, "influxd.exe")
	influxExe := filepath.Join(influxDir, "influx.exe")
	influxConf := filepath.Join(influxDir, "influxdb.conf")

	// 检查 influxd 是否存在
	if !fileExists(influxdExe) {
		LogInstall("influxd.exe 不存在: " + influxdExe)
		return fmt.Errorf("influxd.exe 不存在: %s", influxdExe)
	}
	LogInstall("InfluxDB 目录: " + influxDir)

	// 终止现有进程
	LogInstall("终止现有 InfluxDB 进程")
	killProcess("influxd.exe")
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

	// 修复配置文件路径
	if fileExists(influxConf) {
		content, err := os.ReadFile(influxConf)
		if err != nil {
			return fmt.Errorf("读取 influxdb.conf 失败: %w", err)
		}

		confStr := string(content)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/meta"`, `"`+filepath.ToSlash(metaDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/data"`, `"`+filepath.ToSlash(dbDataDir)+`"`)
		confStr = strings.ReplaceAll(confStr, `"/var/lib/influxdb/wal"`, `"`+filepath.ToSlash(walDir)+`"`)

		if err := os.WriteFile(influxConf, []byte(confStr), 0644); err != nil {
			return fmt.Errorf("写入 influxdb.conf 失败: %w", err)
		}
		LogInstall("InfluxDB 配置文件路径已更新")
	}

	progress.OnProgress(ctx, step, i18n.T("sub.init-tsdb"), 0.30)

	// 启动 InfluxDB
	LogInstall("启动 InfluxDB 服务")
	cmd := createHiddenCmd(influxdExe, "-config", influxConf)
	err := cmd.Start()
	if err != nil {
		output, _ := cmd.CombinedOutput()
		outputTxt := transformGBK2UTF8(output)
		LogInstall("启动 InfluxDB 失败: " + outputTxt)
		return fmt.Errorf("启动 InfluxDB 失败: %s", outputTxt)
	}

	// 等待 InfluxDB 就绪
	LogInstall("等待 InfluxDB 就绪...")
	time.Sleep(8 * time.Second)

	progress.OnProgress(ctx, step, i18n.T("sub.init-tsdb"), 0.35)

	// 创建管理员用户
	if fileExists(influxExe) {
		LogInstall("创建 InfluxDB 管理员用户")
		createUserCmd := createHiddenCmd(influxExe, "-execute",
			fmt.Sprintf("CREATE USER admin WITH PASSWORD '%s' WITH ALL PRIVILEGES", password))
		output, err := createUserCmd.CombinedOutput()
		if err != nil {
			outputTxt := transformGBK2UTF8(output)
			// 用户可能已存在，记录警告但不返回错误
			LogInstall("InfluxDB 用户创建警告: " + outputTxt)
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
	killProcess("influxd.exe")
	time.Sleep(2 * time.Second)

	return nil
}

// initPostgreSQL 初始化 PostgreSQL。
func initPostgreSQL(ctx context.Context, step task.Step, libDir, dataDir, password string, progress task.Progress) error {
	pgsqlDir := filepath.Join(libDir, "base", "pgsql")
	pgdata := filepath.Join(dataDir, "db", "postgres", "pgdata")
	initdbExe := filepath.Join(pgsqlDir, "bin", "initdb.exe")

	// 检查 initdb 是否存在
	if !fileExists(initdbExe) {
		LogInstall("initdb.exe 不存在: " + initdbExe)
		return fmt.Errorf("initdb.exe 不存在: %s", initdbExe)
	}
	LogInstall("PostgreSQL 目录: " + pgsqlDir)

	// 终止现有进程
	LogInstall("终止现有 PostgreSQL 进程")
	killProcess("postgres.exe")
	killProcess("pg_ctl.exe")
	time.Sleep(1 * time.Second)

	// 检查是否已初始化
	pgVersionFile := filepath.Join(pgdata, "PG_VERSION")
	if fileExists(pgVersionFile) {
		LogInstall("PostgreSQL 数据目录已存在，跳过初始化")
		return nil
	}

	progress.OnProgress(ctx, step, i18n.T("sub.init-platform-db"), 0.45)

	// 创建密码文件
	pwFile := filepath.Join(os.TempDir(), "pg_pwfile.txt")
	if err := os.WriteFile(pwFile, []byte(password), 0644); err != nil {
		return fmt.Errorf("创建密码文件失败: %w", err)
	}
	defer os.Remove(pwFile)

	// 初始化 PostgreSQL
	LogInstall("初始化 PostgreSQL 数据目录")
	initCmd := createHiddenCmd(initdbExe, "-D", pgdata, "-U", "postgres", "-E", "UTF8", "--locale=C", "-A", "md5", "--pwfile", pwFile)
	output, err := initCmd.CombinedOutput()
	if err != nil {
		outputTxt := transformGBK2UTF8(output)
		LogInstall("initdb 执行失败: " + outputTxt)
		return fmt.Errorf("initdb 失败: %s, %w", outputTxt, err)
	}
	LogInstall("PostgreSQL 数据目录初始化成功")

	progress.OnProgress(ctx, step, i18n.T("sub.init-platform-db"), 0.50)

	return nil
}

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

// killProcess 终止指定名称的进程。
func killProcess(name string) {
	cmd := exec.Command("taskkill", "/F", "/IM", name)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Run()
}

// createHiddenCmd 创建隐藏窗口的命令。
func createHiddenCmd(name string, args ...string) *exec.Cmd {
	// 对于 PowerShell 命令，添加 -WindowStyle Hidden参数
	if name == "powershell" {
		args = append([]string{"-WindowStyle", "Hidden"}, args...)
	}
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// createPgsqlService 创建 PostgreSQL Windows 服务。
// 使用 pg_ctl register 命令将 PostgreSQL 注册为 Windows 服务，服务名为 KesiPgsql。
func createPgsqlService(installPath string) error {
	serviceName := "KesiPgsql"
	pgCtlExe := filepath.Join(installPath, "lib", "base", "pgsql", "bin", "pg_ctl.exe")
	pgdata := filepath.Join(installPath, "data", "db", "postgres", "pgdata")

	// 检查 pg_ctl.exe 是否存在
	if !fileExists(pgCtlExe) {
		LogInstall("pg_ctl.exe 不存在: " + pgCtlExe)
		return fmt.Errorf("pg_ctl.exe 不存在: %s", pgCtlExe)
	}

	// 检查数据目录是否存在
	if !fileExists(pgdata) {
		LogInstall("PostgreSQL 数据目录不存在: " + pgdata)
		return fmt.Errorf("PostgreSQL 数据目录不存在: %s", pgdata)
	}

	// 检查 KesiPgsql 服务是否已存在
	if v, err := utils.CheckServiceExist(serviceName); err != nil {
		LogInstall("检测 " + serviceName + " 服务是否存在失败: " + err.Error())
		return fmt.Errorf("检测服务 %s 是否存在失败, %+v", serviceName, err)
	} else if v {
		LogInstall(serviceName + " 服务已存在，跳过创建")
		return nil
	}

	// 使用 pg_ctl register 注册 Windows 服务
	LogInstall("创建 Windows 服务: " + serviceName)

	registerCmd := createHiddenCmd(pgCtlExe, "register",
		"-N", serviceName,
		"-D", pgdata)

	output, err := registerCmd.CombinedOutput()
	if err != nil {
		outputTxt := transformGBK2UTF8(output)
		LogInstall("创建服务失败: " + outputTxt)
		return fmt.Errorf("创建服务失败: %s, %w", outputTxt, err)
	}
	LogInstall("服务创建成功: " + serviceName)

	// 启动服务
	LogInstall("启动 PostgreSQL 服务: " + serviceName)

	if err := utils.StartService(serviceName); err != nil {
		LogInstall("PostgreSQL 服务已失败: " + err.Error())
		return fmt.Errorf("启动服务 %s 失败: %w", serviceName, err)
	}

	LogInstall("PostgreSQL 服务已启动")

	return nil
}

// findAvailablePort 从指定端口开始递增查找可用端口。
func findAvailablePort(startPort int) int {
	port := startPort
	for i := 0; i < 100; i++ {
		if isPortAvailable(port) {
			return port
		}
		port++
	}
	return startPort
}

// isPortAvailable 检查端口是否可用（使用原生网络连接测试）。
func isPortAvailable(port int) bool {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
	if err != nil {
		// 连接失败说明端口未被占用
		return true
	}
	conn.Close()
	return false
}

// updatePgConfPort 修改 PostgreSQL 数据目录中的 postgresql.conf 端口配置。
func updatePgConfPort(dataDir string, port int) error {
	pgConfPath := filepath.Join(dataDir, "db", "postgres", "pgdata", "postgresql.conf")

	if !fileExists(pgConfPath) {
		LogInstall("postgresql.conf 不存在: " + pgConfPath)
		return fmt.Errorf("postgresql.conf 不存在: %s", pgConfPath)
	}

	content, err := os.ReadFile(pgConfPath)
	if err != nil {
		return fmt.Errorf("读取 postgresql.conf 失败: %w", err)
	}

	// 替换端口配置，处理可能存在的 # 注释
	confStr := string(content)
	confStr = strings.ReplaceAll(confStr, "#port = 5432", fmt.Sprintf("port = %d", port))
	confStr = strings.ReplaceAll(confStr, "port = 5432", fmt.Sprintf("port = %d", port))

	if err := os.WriteFile(pgConfPath, []byte(confStr), 0644); err != nil {
		return fmt.Errorf("写入 postgresql.conf 失败: %w", err)
	}

	LogInstall(fmt.Sprintf("已将 postgresql.conf 端口修改为: %d", port))
	return nil
}

// updatePgPortInConfig 修改 KESI 配置文件中的 PostgreSQL 端口。
func updatePgPortInConfig(installPath string, port int) error {
	configPath := filepath.Join(installPath, "lib", "service", "kesi", "configs", "config.yaml")

	if !fileExists(configPath) {
		return fmt.Errorf("配置文件不存在: %s", configPath)
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 替换 Postgres 配置中的 Port
	// 匹配 "Port: 5432" 格式
	configStr := string(content)
	lines := strings.Split(configStr, "\n")
	inPostgresSection := false
	for i, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		if strings.HasPrefix(trimmedLine, "Postgres:") {
			inPostgresSection = true
		}
		if inPostgresSection && strings.HasPrefix(trimmedLine, "Port:") {
			lines[i] = strings.Replace(line, "Port: 5432", fmt.Sprintf("Port: %d", port), 1)
			break
		}
	}

	newContent := strings.Join(lines, "\n")
	if err := os.WriteFile(configPath, []byte(newContent), 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	return nil
}

// createKesiService 创建 KESI Windows 服务。
// 使用 sc create 命令将 operation.exe 注册为 Windows 服务，服务名为 Kesi。
// 服务依赖 kesi-supervisor 和 KesiPgsql 服务。
func createKesiService(installPath string) error {
	serviceName := "Kesi"
	operationExe := filepath.Join(installPath, "lib", "operation", "operation.exe")

	// 检查 operation.exe 是否存在
	if !fileExists(operationExe) {
		LogInstall("operation.exe 不存在: " + operationExe)
		return fmt.Errorf("operation.exe 不存在: %s", operationExe)
	}

	// 检查 Kesi 服务是否已存在
	if v, err := utils.CheckServiceExist(serviceName); err != nil {
		LogInstall("检测 " + serviceName + " 服务是否存在失败: " + err.Error())
		return fmt.Errorf("检测服务 %s 是否存在失败, %+v", serviceName, err)
	} else if v {
		LogInstall(serviceName + " 服务已存在，跳过创建")
		return nil
	}

	// 使用 sc create 创建服务，设置依赖关系
	// binPath 需要包含 -runEnv supervisor 参数
	LogInstall("创建 Windows 服务: " + serviceName)

	if err := utils.CreateService(serviceName, "Kesi 平台服务", filepath.Clean(operationExe), []string{"kesi-supervisor", "KesiPgsql"}, []string{"-runEnv", "supervisor"}); err != nil {
		return fmt.Errorf("创建 %s 服务失败: %w", serviceName, err)
	}

	LogInstall("服务创建成功: " + serviceName)

	if err := utils.StartService(serviceName); err != nil {
		return fmt.Errorf("启动服务 %s 失败: %w", serviceName, err)
	}

	return nil
}
