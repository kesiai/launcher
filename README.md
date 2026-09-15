# KESI Launcher

基于 [Wails 3](https://v3.wails.io/)（Go + React + TypeScript + Vite）的桌面启动器，用于管理一个 **基于 Web 的软件系统**：

- **启动后自动检查系统是否已安装**：
  - 已安装 → **直接在启动器窗口内进入系统**（webview 加载系统页面，不跳出浏览器）；
  - 未安装 → 进入**内置安装引导页**，分步骤引导用户完成安装，完成后同样在应用内打开系统。
- 系统地址默认 `http://localhost:3030`（见 `pkg/config/config.go` 的 `SystemURL`）。

项目为**多二进制**布局：`cmd/` 下每种安装方式（variant）一个目录，内含 `install/`（安装器入口）与
`uninstall/`（卸载器入口）两个 main 包。安装器在打包阶段会把**同 variant 的卸载器**内嵌进 exe，
安装时释放到安装目录作为 `Uninstall.exe`（见 `task embed:uninstaller`）。

## 快速开始

```bash
# 开发模式（在线安装器，vite 9245 端口）
task dev:install

# 开发模式（卸载器，vite 9246 端口）
task dev:uninstall

# 生产构建 —— 默认构建在线安装器（产物在 bin/windows_lite_online.exe）
task windows

# 构建离线安装器（内嵌 Package.zip，产物在 bin/windows_lite_offline.exe）
task windows BINARY=windows_lite_offline/install

# 构建 supervisor 离线安装器（内嵌 Package.zip + pm2，产物在 bin/windows_lite_supervisor_offline.exe）
task windows BINARY=windows_lite_supervisor_offline/install

# 构建 lite 在线版卸载器（产物在 bin/windows_lite_online.exe）
task uninstall:windows

# 构建其他安装方式的卸载器
task uninstall:windows BINARY=windows_lite_supervisor_offline/uninstall
```

## 目录结构

```
launcher/
├── cmd/                                        # 每种安装方式（variant）一个目录
│   ├── windows_lite_online/
│   │   ├── install/main.go                     # 在线安装器入口
│   │   └── uninstall/main.go                   # 对应的卸载器入口（内嵌进安装器）
│   ├── windows_lite_offline/
│   │   ├── install/main.go                     # 离线安装器入口（内嵌 Package.zip）
│   │   └── uninstall/main.go
│   └── windows_lite_supervisor_offline/
│       ├── install/main.go                     # supervisor 离线安装器（内嵌 Package.zip + pm2）
│       └── uninstall/main.go
├── internal/
│   ├── install/                           # 安装逻辑（服务注册、步骤、状态）
│   │   ├── assets/                        # 安装器前端 (React + Vite, port 9245)
│   │   ├── common/                        # 安装步骤：下载 / 解压 / 提取
│   │   └── windows/                       # Windows 平台实现
│   │       ├── lite/                      # lite 安装步骤（内嵌 Uninstall.exe + Package.zip）
│   │       └── lite_supervisor/           # supervisor 版安装步骤（内嵌 Uninstall.exe + Package.zip）
│   └── uninstall/                         # 卸载逻辑
│       ├── assets/                        # 卸载器前端 (React + Vite, port 9246)
│       ├── windows/                       # Windows 平台实现（lite 在线/离线共用）
│       └── windows_supervisor/            # Windows 平台实现（supervisor 版）
├── pkg/
│   ├── config/config.go                   # 系统配置（名称 / URL / 版本）← 接入真实系统先改这里
│   ├── task/                              # 步骤执行器（task.Executor / task.Step）
│   └── utils/                             # 端口检测、注册表、进度 writer 等工具
├── build/                                 # Wails 打包配置（Taskfile、图标、NSIS 等）
└── Taskfile.yml                           # 根任务入口（dev / build / package / run）
```

## 工作流程

```
启动器启动
   │
   ├─ CheckInstallation() ── 已安装 ──► 打开【系统窗口】直接进入系统
   │                                      （独立窗口顶层加载系统页面，无地址栏/顶栏）
   │
   └─ CheckInstallation() ── 未安装 ──► 内置安装引导页
                                            │
                                            └─ InstallSystem()（Mock）
                                                 │  install:progress 事件（步骤 + 进度）
                                                 ▼
                                            安装完成 → 打开系统 / 退出
```

**窗口与托盘**（`cmd/windows_lite_online/install/main.go` / `internal/install/`）：

- 应用共两个窗口：**启动器窗口**（自身 UI）与**系统窗口**（顶层加载 `SystemURL`，默认隐藏）。
- 系统页面是**顶层加载**而非 iframe —— 顶层属于 first-party 上下文，`localStorage` / cookies /
  IndexedDB 等由 WebKit 持久化数据存储正常保存，重启应用后依然存在
  （跨源 iframe 的存储会被 WebKit 智能防跟踪当作第三方数据清除，所以不用 iframe）。
- 进入系统时启动器窗口隐藏；关闭系统窗口会回到启动器；关闭启动器窗口则隐藏到托盘。
- 系统菜单栏（状态栏）托盘图标提供：`返回启动器` / `刷新系统` / `退出`。

## 前端 ↔ 后端契约

安装器（`internal/install.LauncherService`）：

| 后端方法 | 说明 |
| --- | --- |
| `CheckInstallation() → InstallationStatus` | 检查系统是否已安装（读取注册表） |
| `GetSystemInfo() → SystemInfo` | 系统名称 / 描述 / URL / 版本 |
| `GetSteps() → []InstallStepStatus` | 获取安装步骤列表 |
| `InstallSystem(installPath) → InstallResult` | 执行安装（下载/解压 + 初始化服务 + 写注册表） |
| `EnterSystem()` | 打开系统窗口（顶层加载系统页面）并隐藏启动器窗口 |
| `QuitApp()` | 退出启动器 |

卸载器（`internal/uninstall.LauncherService`）：

| 后端方法 | 说明 |
| --- | --- |
| `GetSteps() → []UninstallStepStatus` | 获取卸载步骤列表 |
| `GetInstallPath() → string` | 从注册表读取安装路径 |
| `UninstallSystem() → UninstallResult` | 执行卸载（停服务 → 删文件 → 清注册表） |
| `QuitApp()` | 退出卸载程序 |

**事件**：`install:progress` / `uninstall:progress` → `{ percent, current, message, steps[] }`，由前端 `Events.On` 订阅驱动向导 UI。

## 接入真实系统（TODO 清单）

1. **`pkg/config/config.go`** — 修改 `SystemName` / `SystemDescription` / `SystemURL` / `SystemVersion`。
2. **`internal/install/common/download.go`** — 在线安装器的下载地址当前硬编码为
   `http://192.168.124.35:3030/.../Package.zip`，接入真实文件服务器后修改此处。
3. **`internal/install/windows/lite/steps.go`** — 安装步骤（环境检查 / 初始化服务 / 写注册表）按需调整。
4. 保持 `install:progress` 事件契约不变，前端无需改动。

## 构建说明

构建系统按 `BINARY` 参数选择入口（`cmd/<variant>/<install|uninstall>`，默认 `windows_lite_online/install`），按 `FRONTEND` 选择前端目录（`internal/<FRONTEND>/assets`）：

```bash
task build:all                                                 # 一键构建全部平台各安装方式
task windows                                                    # 在线安装器 → bin/windows_lite_online.exe
task windows BINARY=windows_lite_offline/install                # 离线安装器 → bin/windows_lite_offline.exe
task windows BINARY=windows_lite_supervisor_offline/install     # supervisor 离线安装器 → bin/windows_lite_supervisor_offline.exe
task linux ARCH=arm64 BINARY=linux_arm64_lite_supervisor_offline/install   # Linux arm64 安装器（跨平台需 docker + wails-cross）
task uninstall:windows                                          # 卸载器（等价 BINARY=windows_lite_online/uninstall FRONTEND=uninstall）
task uninstall:windows BINARY=windows_lite_supervisor_offline/uninstall  # supervisor 版卸载器
task package                                                    # NSIS 安装包（默认 machine 级）
task run                                                        # 运行当前 BINARY 的产物
```

`task build:all` 依次以独立子进程构建各变体（windows 三变体 + linux arm64），顺序为 windows 在前、linux 在后 —— 本机缺 docker 或 linux 代码未移植完成时，windows 产物已先生成、linux 步按 `build/linux` 的 precondition 报错中止。

Windows 构建产物命名规则：`bin/<variant>.exe`（variant 即 BINARY 的第一段）。安装器构建时会自动先编译同 variant 的卸载器并内嵌（`embed:uninstaller`，supervisor 版放到 `internal/install/windows/lite_supervisor/`，其余放到 `internal/install/windows/lite/`；linux arm64 卸载器拷到 `internal/install/linux/arm64/Uninstall`）。`wails3 dev` 仍可用于默认二进制的热重载（`build/config.yml`），其他二进制请使用 `task dev:install` / `task dev:uninstall`。

### Linux arm64 构建（WSL2 + Docker）

Linux arm64 GUI 安装器需要 CGO + arm64 的 webkit 库，Windows 侧无法直接交叉编译；标准做法是 **WSL2 内装 Docker（免 Docker Desktop）→ 建 wails-cross 交叉镜像 → 在 WSL 里跑 task**。

> **必须在 WSL 里跑**，不要在 Windows powershell 里跑：`build/linux` 的 docker 步骤要把仓库挂进容器（`-v "$ROOT_DIR:/app"`），`ROOT_DIR` 须是 WSL 能识别的 Linux 路径（如 `/mnt/f/...`）。WSL 内目标 `ARCH=arm64` ≠ WSL 的 amd64，会自动走 docker 交叉分支。

```bash
# 0) WSL 里先装基础工具
sudo apt-get update
sudo apt-get install -y docker.io  # WSL2 内 Docker（非 Docker Desktop）
sudo service docker start          # 每次进入 WSL 需启动守护进程
# Go / Node（WSL/amd64）：https://go.dev/dl 、https://nodejs.org
go install github.com/wailsapp/wails/v3/cmd/wails3@latest   # wails3 CLI

# 1) 进到仓库的 Linux 挂载路径（勿用 F:\ 这种 Windows 路径）
cd /mnt/f/GTSIOT_Worksapce/launcher

# 2) 一键交叉编译（首次会建 wails-cross 镜像、在 Linux 侧 npm install）
bash scripts/build_linux_wsl.sh

# 或手动分步：
wails3 task setup:docker                                 # 建 wails-cross 镜像（~800MB，一次性）
wails3 task linux:build ARCH=arm64 BINARY=linux_arm64_lite_supervisor_offline/install
```

产物：`bin/linux_arm64_lite_supervisor_offline`（无扩展名，Linux ELF）。**前提**：linux 端 Go 代码已完成移植可编译（见下文「移植待办」）。

#### 移植待办（当前 linux 代码仍为 Windows 拷贝，尚不可编译）

- 拆分 `pkg/utils` 的 Windows-only 文件（`windows_env.go`/`windows_service.go`/`windows_registry.go` 引用 `golang.org/x/sys/windows/*` 却无 build tag）→ 加 `//go:build windows` 并提供 Linux 实现
- linux 安装 steps / `init_services.go` 去掉 `.exe`/`taskkill`/注册表，落到 systemd/服务真实逻辑
- `internal/uninstall/linux` 目前是空壳，需实现 Linux 卸载服务
- `cmd/linux_lite_supervisor_offline` 引用了 `windows_supervisor`，需改为 Linux 卸载服务
