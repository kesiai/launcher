package install

import (
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// InstallLogger 安装日志记录器。
type InstallLogger struct {
	mu      sync.Mutex
	file    *os.File
	logPath string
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
		OperationAPIKey: generateRandomString(24),
	}
}

// emitInitProgress 发送初始化进度事件。
func emitInitProgress(step, message string, percent int) {
	application.Get().Event.Emit("init:progress", InitServicesProgress{
		Step:    step,
		Message: message,
		Percent: percent,
	})
}

// InitServices 执行服务初始化流程。
// 在文件解压完成后调用，替换配置文件中的占位符并初始化数据库。
func InitServices(installPath string, progressFn func(step, message string, percent int) error) (Credentials, error) {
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

	// 步骤 1: 替换配置文件 (0% - 25%)
	LogInstall("步骤 1: 替换配置文件中的凭证")
	if progressFn != nil {
		if err := progressFn("config", "正在替换配置文件中的凭证...", 3); err != nil {
			return creds, err
		}
	}

	err := replaceConfigFiles(libDir, creds)
	if err != nil {
		LogInstall("替换配置文件失败: " + err.Error())
		return creds, fmt.Errorf("替换配置文件失败: %w", err)
	}
	LogInstall("配置文件更新完成")

	if progressFn != nil {
		if err := progressFn("config", "配置文件更新完成", 25); err != nil {
			return creds, err
		}
	}

	// 步骤 2: 安装 PM2 服务 (25% - 40%)
	LogInstall("步骤 2: 安装 PM2 服务")
	if progressFn != nil {
		if err := progressFn("pm2", "正在安装 PM2 服务...", 28); err != nil {
			return creds, err
		}
	}

	err = installPM2Service(installPath, progressFn)
	if err != nil {
		LogInstall("安装 PM2 服务失败: " + err.Error())
		return creds, fmt.Errorf("安装 PM2 服务失败: %w", err)
	}
	LogInstall("PM2 服务安装完成")

	if progressFn != nil {
		if err := progressFn("pm2", "PM2 服务安装完成", 40); err != nil {
			return creds, err
		}
	}

	// 步骤 3: 初始化数据库 (40% - 75%)
	LogInstall("步骤 3: 初始化数据库")
	if progressFn != nil {
		if err := progressFn("database", "正在初始化 InfluxDB...", 42); err != nil {
			return creds, err
		}
	}

	err = initInfluxDB(libDir, dataDir, creds.Password, progressFn)
	if err != nil {
		LogInstall("初始化 InfluxDB 失败: " + err.Error())
		return creds, fmt.Errorf("初始化 InfluxDB 失败: %w", err)
	}
	LogInstall("InfluxDB 初始化完成")

	if progressFn != nil {
		if err := progressFn("database", "正在初始化 PostgreSQL...", 60); err != nil {
			return creds, err
		}
	}

	err = initPostgreSQL(libDir, dataDir, creds.Password, progressFn)
	if err != nil {
		LogInstall("初始化 PostgreSQL 失败: " + err.Error())
		return creds, fmt.Errorf("初始化 PostgreSQL 失败: %w", err)
	}
	LogInstall("PostgreSQL 初始化完成")

	// 检查并配置 PostgreSQL 端口
	LogInstall("检查 PostgreSQL 端口配置")
	pgPort := 5432
	existingPgServices := findExistingPgServices()
	if len(existingPgServices) > 0 {
		LogInstall("检测到系统已有 PostgreSQL 服务: " + strings.Join(existingPgServices, ", "))
		pgPort = findAvailablePort(5432)
		LogInstall(fmt.Sprintf("为 KESI PostgreSQL 分配新端口: %d", pgPort))
	} else {
		LogInstall("系统未检测到现有 PostgreSQL 服务，使用默认端口 5432")
	}

	// 修改 PostgreSQL 配置文件中的端口
	err = updatePgConfPort(dataDir, pgPort)
	if err != nil {
		LogInstall("修改 PostgreSQL 配置文件端口失败: " + err.Error())
		return creds, fmt.Errorf("修改 PostgreSQL 配置文件端口失败: %w", err)
	}

	// 修改 KESI 配置文件中的 PG 端口
	if pgPort != 5432 {
		err = updatePgPortInConfig(installPath, pgPort)
		if err != nil {
			LogInstall("修改 KESI 配置文件端口失败: " + err.Error())
			return creds, fmt.Errorf("修改 KESI 配置文件端口失败: %w", err)
		}
		LogInstall("已更新 KESI 配置文件中的 PG 端口")
	}

	if progressFn != nil {
		if err := progressFn("database", "数据库初始化完成", 75); err != nil {
			return creds, err
		}
	}

	// 步骤 4: 创建 PostgreSQL Windows 服务 (75% - 90%)
	LogInstall("步骤 4: 创建 PostgreSQL Windows 服务")
	if progressFn != nil {
		if err := progressFn("pgsql", "正在创建 PostgreSQL 服务...", 77); err != nil {
			return creds, err
		}
	}

	err = createPgsqlService(installPath)
	if err != nil {
		LogInstall("创建 PostgreSQL 服务失败: " + err.Error())
		return creds, fmt.Errorf("创建 PostgreSQL 服务失败: %w", err)
	}
	LogInstall("PostgreSQL 服务创建完成")

	if progressFn != nil {
		if err := progressFn("pgsql", "PostgreSQL 服务创建完成", 75); err != nil {
			return creds, err
		}
	}

	// 步骤 5: 创建 KESI 服务 (75% - 90%)
	LogInstall("步骤 5: 创建 KESI 服务")
	if progressFn != nil {
		if err := progressFn("kesi", "正在创建 KESI 服务...", 77); err != nil {
			return creds, err
		}
	}

	err = createKesiService(installPath)
	if err != nil {
		LogInstall("创建 KESI 服务失败: " + err.Error())
		return creds, fmt.Errorf("创建 KESI 服务失败: %w", err)
	}
	LogInstall("KESI 服务创建完成")

	if progressFn != nil {
		if err := progressFn("kesi", "KESI 服务创建完成", 90); err != nil {
			return creds, err
		}
	}

	// 步骤 6: 保存凭证到文件 (90% - 100%)
	LogInstall("步骤 6: 保存凭证到文件")
	if progressFn != nil {
		if err := progressFn("save", "正在保存凭证...", 93); err != nil {
			return creds, err
		}
	}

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

	if progressFn != nil {
		if err := progressFn("done", "服务初始化完成", 100); err != nil {
			return creds, err
		}
	}

	return creds, nil
}

// installPM2Service 安装 PM2 Windows 服务。
// PM2 脚本会基于工作目录自动查找 lib/node。
// 需要管理员权限来设置系统环境变量和创建服务。
func installPM2Service(installPath string, progressFn func(step, message string, percent int) error) error {
	pm2InstallerDir := filepath.Join(installPath, "lib", "pm2", "pm2-installer")

	// 检查 pm2-installer 目录是否存在
	if !fileExists(pm2InstallerDir) {
		LogInstall("pm2-installer 目录不存在: " + pm2InstallerDir)
		return fmt.Errorf("pm2-installer 目录不存在: %s", pm2InstallerDir)
	}
	LogInstall("pm2-installer 目录: " + pm2InstallerDir)

	if progressFn != nil {
		if err := progressFn("pm2", "正在安装 PM2 npm 包...", 30); err != nil {
			return err
		}
	}

	// 执行 setup-packages.ps1 安装 npm 包
	setupPackagesScript := filepath.Join(pm2InstallerDir, "src", "windows", "setup-packages.ps1")
	if fileExists(setupPackagesScript) {
		LogInstall("执行 setup-packages.ps1")
		cmd := createHiddenCmd("powershell", "-ExecutionPolicy", "Bypass", "-File", setupPackagesScript)
		cmd.Dir = pm2InstallerDir
		output, err := cmd.CombinedOutput()
		if err != nil {
			LogInstall("setup-packages.ps1 执行失败: " + string(output))
			return fmt.Errorf("执行 setup-packages.ps1 失败: %s, %w", string(output), err)
		}
		LogInstall("setup-packages.ps1 执行完成")
	}

	if progressFn != nil {
		if err := progressFn("pm2", "正在创建 PM2 服务...", 38); err != nil {
			return err
		}
	}

	// 执行 setup-service.ps1 创建 Windows 服务
	setupServiceScript := filepath.Join(pm2InstallerDir, "src", "windows", "setup-service.ps1")
	if fileExists(setupServiceScript) {
		LogInstall("执行 setup-service.ps1")
		cmd := createHiddenCmd("powershell", "-ExecutionPolicy", "Bypass", "-File", setupServiceScript)
		cmd.Dir = pm2InstallerDir
		output, err := cmd.CombinedOutput()
		if err != nil {
			LogInstall("setup-service.ps1 执行失败: " + string(output))
			return fmt.Errorf("执行 setup-service.ps1 失败: %s, %w", string(output), err)
		}
		LogInstall("setup-service.ps1 执行完成")
	}

	if progressFn != nil {
		if err := progressFn("pm2", "PM2 服务安装完成", 45); err != nil {
			return err
		}
	}

	return nil
}

// replaceConfigFiles 替换配置文件中的占位符。
func replaceConfigFiles(libDir string, creds Credentials) error {
	replacements := []struct {
		file     string
		replaces map[string]string
	}{
		{
			file: filepath.Join(libDir, "service", "kesi", "configs", "config.yaml"),
			replaces: map[string]string{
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
func initInfluxDB(libDir, dataDir, password string, progressFn func(step, message string, percent int) error) error {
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

	if progressFn != nil {
		if err := progressFn("influxdb", "正在启动 InfluxDB 服务...", 40); err != nil {
			return err
		}
	}

	// 启动 InfluxDB
	LogInstall("启动 InfluxDB 服务")
	cmd := createHiddenCmd(influxdExe, "-config", influxConf)
	if err := cmd.Start(); err != nil {
		LogInstall("启动 InfluxDB 失败: " + err.Error())
		return fmt.Errorf("启动 InfluxDB 失败: %w", err)
	}

	// 等待 InfluxDB 就绪
	LogInstall("等待 InfluxDB 就绪...")
	time.Sleep(8 * time.Second)

	if progressFn != nil {
		if err := progressFn("influxdb", "正在创建 InfluxDB 管理员用户...", 50); err != nil {
			return err
		}
	}

	// 创建管理员用户
	if fileExists(influxExe) {
		LogInstall("创建 InfluxDB 管理员用户")
		createUserCmd := createHiddenCmd(influxExe, "-execute",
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
	killProcess("influxd.exe")
	time.Sleep(2 * time.Second)

	return nil
}

// initPostgreSQL 初始化 PostgreSQL。
func initPostgreSQL(libDir, dataDir, password string, progressFn func(step, message string, percent int) error) error {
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

	if progressFn != nil {
		if err := progressFn("postgresql", "正在初始化 PostgreSQL 数据目录...", 70); err != nil {
			return err
		}
	}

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
		LogInstall("initdb 执行失败: " + string(output))
		return fmt.Errorf("initdb 失败: %s, %w", string(output), err)
	}
	LogInstall("PostgreSQL 数据目录初始化成功")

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
	if isServiceExists(serviceName) {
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
		LogInstall("创建服务失败: " + string(output))
		return fmt.Errorf("创建服务失败: %s, %w", string(output), err)
	}
	LogInstall("服务创建成功: " + serviceName)

	// 启动服务
	LogInstall("启动 PostgreSQL 服务: " + serviceName)
	startCmd := createHiddenCmd("sc", "start", serviceName)
	startOutput, startErr := startCmd.CombinedOutput()
	if startErr != nil {
		LogInstall("启动服务警告: " + string(startOutput))
		// 启动失败不返回错误，可能是服务已在运行
	} else {
		LogInstall("PostgreSQL 服务已启动")
	}

	return nil
}

// findExistingPgServices 查找系统中已存在的 postgres.exe 相关 Windows 服务。
func findExistingPgServices() []string {
	var services []string

	// 使用 sc query 查询所有服务，然后过滤包含 postgres 的
	cmd := createHiddenCmd("sc", "query", "state=", "all", " bufsize=", "65536")
	output, err := cmd.Output()
	if err != nil {
		return services
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SERVICE_NAME:") {
			serviceName := strings.TrimPrefix(line, "SERVICE_NAME:")
			serviceName = strings.TrimSpace(serviceName)
			if strings.Contains(strings.ToLower(serviceName), "postgres") || strings.Contains(strings.ToLower(serviceName), "pgsql") {
				services = append(services, serviceName)
			}
		}
	}

	return services
}

// isServiceExists 检查指定名称的 Windows 服务是否存在。
func isServiceExists(serviceName string) bool {
	cmd := createHiddenCmd("sc", "query", serviceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	// 如果输出包含 SERVICE_NAME 则表示服务存在
	return strings.Contains(string(output), "SERVICE_NAME")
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
// 服务依赖 PM2 和 KesiPgsql 服务。
func createKesiService(installPath string) error {
	serviceName := "Kesi"
	operationExe := filepath.Join(installPath, "lib", "operation", "operation.exe")

	// 检查 operation.exe 是否存在
	if !fileExists(operationExe) {
		LogInstall("operation.exe 不存在: " + operationExe)
		return fmt.Errorf("operation.exe 不存在: %s", operationExe)
	}

	// 检查 Kesi 服务是否已存在
	if isServiceExists(serviceName) {
		LogInstall(serviceName + " 服务已存在，跳过创建")
		return nil
	}

	// 使用 sc create 创建服务，设置依赖关系
	// binPath 需要包含 -runEnv pm2 参数
	LogInstall("创建 Windows 服务: " + serviceName)

	// sc 命令的参数格式：key= value（等号后有空格）
	// binPath 值中的路径需要用引号包围，以支持带空格的路径
	binPathValue := fmt.Sprintf("\"%s\" -runEnv pm2", operationExe)
	LogInstall("binPath: " + binPathValue)

	// 直接使用 exec.Command 执行 sc 命令
	// 参数格式：key= 和 value 分开为两个参数
	args := []string{"create", serviceName,
		"binPath=", binPathValue,
		"start=", "auto",
		"DisplayName=", "KESI System Service",
		"depend=", "pm2.exe/KesiPgsql"}
	LogInstall("执行命令: sc " + strings.Join(args, " "))

	createCmd := exec.Command("sc", args...)
	createCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	output, err := createCmd.CombinedOutput()
	LogInstall("命令输出: " + string(output))
	if err != nil {
		LogInstall("创建服务失败: " + err.Error())
		return fmt.Errorf("创建服务失败: %s, %w", string(output), err)
	}
	LogInstall("服务创建成功: " + serviceName)

	// 设置服务描述
	descCmd := createHiddenCmd("sc", "description", serviceName, "KESI 系统核心服务")
	descCmd.Run()

	// 启动服务
	LogInstall("启动 KESI 服务: " + serviceName)
	startCmd := createHiddenCmd("sc", "start", serviceName)
	startOutput, startErr := startCmd.CombinedOutput()
	if startErr != nil {
		LogInstall("启动服务警告: " + string(startOutput))
	} else {
		LogInstall("KESI 服务已启动")
	}

	return nil
}

// UninstallKesi 执行 KESI 系统卸载。
// 卸载顺序：1. 删除 KesiPgsql 服务 2. 卸载 PM2 服务 3. 删除安装目录 4. 删除 pm2 数据目录
func UninstallKesi(installPath string, progressFn func(step, message string, percent int) error) error {
	// 初始化日志
	if err := InitInstallLogger(installPath); err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	defer installLogger.Close()

	LogInstall("==========================================")
	LogInstall("开始卸载 KESI 系统")
	LogInstall("==========================================")

	// 步骤 1: 删除 Kesi 服务 (0% - 20%)
	if progressFn != nil {
		if err := progressFn("kesi", "正在删除 KESI 服务...", 5); err != nil {
			return err
		}
	}
	LogInstall("步骤 1: 删除 Kesi 服务")

	// 停止服务
	stopKesiCmd := createHiddenCmd("sc", "stop", "Kesi")
	stopKesiCmd.Run()
	time.Sleep(2 * time.Second)

	// 删除服务
	deleteKesiCmd := createHiddenCmd("sc", "delete", "Kesi")
	output, err := deleteKesiCmd.CombinedOutput()
	if err != nil {
		LogInstall("删除 Kesi 服务警告: " + string(output))
	} else {
		LogInstall("Kesi 服务已删除")
	}

	if progressFn != nil {
		if err := progressFn("kesi", "KESI 服务已删除", 20); err != nil {
			return err
		}
	}

	// 步骤 2: 删除 KesiPgsql 服务 (20% - 40%)
	if progressFn != nil {
		if err := progressFn("pgsql", "正在删除 PostgreSQL 服务...", 25); err != nil {
			return err
		}
	}
	LogInstall("步骤 2: 删除 KesiPgsql 服务")

	// 停止服务
	stopCmd := createHiddenCmd("sc", "stop", "KesiPgsql")
	stopCmd.Run()
	time.Sleep(2 * time.Second)

	// 删除服务
	deleteCmd := createHiddenCmd("sc", "delete", "KesiPgsql")
	output, err = deleteCmd.CombinedOutput()
	if err != nil {
		LogInstall("删除 KesiPgsql 服务警告: " + string(output))
	} else {
		LogInstall("KesiPgsql 服务已删除")
	}

	if progressFn != nil {
		if err := progressFn("pgsql", "PostgreSQL 服务已删除", 40); err != nil {
			return err
		}
	}

	// 步骤 3: 卸载 PM2 服务 (40% - 60%)
	if progressFn != nil {
		if err := progressFn("pm2", "正在卸载 PM2 服务...", 45); err != nil {
			return err
		}
	}
	LogInstall("步骤 3: 卸载 PM2 服务")

	pm2InstallerDir := filepath.Join(installPath, "lib", "pm2", "pm2-installer")
	uninstallScript := filepath.Join(pm2InstallerDir, "src", "windows", "uninstall-service.ps1")
	if fileExists(uninstallScript) {
		LogInstall("执行 PM2 卸载脚本: " + uninstallScript)
		uninstallCmd := createHiddenCmd("powershell", "-ExecutionPolicy", "Bypass", "-File", uninstallScript)
		uninstallCmd.Dir = pm2InstallerDir
		output, err := uninstallCmd.CombinedOutput()
		if err != nil {
			LogInstall("PM2 卸载警告: " + string(output))
		} else {
			LogInstall("PM2 服务已卸载")
		}
	} else {
		LogInstall("PM2 卸载脚本不存在，跳过")
	}

	if progressFn != nil {
		if err := progressFn("pm2", "PM2 服务已卸载", 60); err != nil {
			return err
		}
	}

	// 步骤 4: 删除 pm2 数据目录 (60% - 80%)
	if progressFn != nil {
		if err := progressFn("cleanup", "正在清理 PM2 数据目录...", 65); err != nil {
			return err
		}
	}
	LogInstall("步骤 4: 删除 C:\\ProgramData\\pm2 目录")

	pm2DataDir := `C:\ProgramData\pm2`
	if fileExists(pm2DataDir) {
		LogInstall("删除目录: " + pm2DataDir)
		err := os.RemoveAll(pm2DataDir)
		if err != nil {
			LogInstall("删除 pm2 数据目录警告: " + err.Error())
		} else {
			LogInstall("pm2 数据目录已删除")
		}
	} else {
		LogInstall("pm2 数据目录不存在，跳过")
	}

	if progressFn != nil {
		if err := progressFn("cleanup", "PM2 数据目录已清理", 80); err != nil {
			return err
		}
	}

	// 步骤 5: 删除安装目录 (80% - 100%)
	if progressFn != nil {
		if err := progressFn("cleanup", "正在删除安装目录...", 85); err != nil {
			return err
		}
	}
	LogInstall("步骤 5: 删除安装目录: " + installPath)

	if fileExists(installPath) {
		err := os.RemoveAll(installPath)
		if err != nil {
			LogInstall("删除安装目录失败: " + err.Error())
			return fmt.Errorf("删除安装目录失败: %w", err)
		}
		LogInstall("安装目录已删除")
	}

	if progressFn != nil {
		if err := progressFn("done", "卸载完成", 100); err != nil {
			return err
		}
	}

	LogInstall("")
	LogInstall("==========================================")
	LogInstall("KESI 系统卸载完成")
	LogInstall("==========================================")

	return nil
}
