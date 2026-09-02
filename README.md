# KESI Launcher

基于 [Wails 3](https://v3.wails.io/)（Go + React + TypeScript + Vite）的桌面启动器，用于管理一个 **基于 Web 的软件系统**：

- **启动后自动检查系统是否已安装**：
  - 已安装 → **直接在启动器窗口内进入系统**（webview 加载系统页面，不跳出浏览器）；
  - 未安装 → 进入**内置安装引导页**，分步骤引导用户完成安装，完成后同样在应用内打开系统。
- 系统地址默认 `http://localhost:3030`（见 `pkg/config/config.go` 的 `SystemURL`）。

项目为**多二进制**布局：一个在线安装器、一个离线安装器、一个卸载器，各自拥有独立前端。

## 快速开始

```bash
# 开发模式（在线安装器，vite 9245 端口）
task dev:install

# 开发模式（卸载器，vite 9246 端口）
task dev:uninstall

# 生产构建 —— 默认构建在线安装器（产物在 bin/windows_lite_online.exe）
task windows

# 构建离线安装器（内嵌 Package.zip，产物在 bin/windows_lite_offline.exe）
task windows BINARY=install/windows_lite_offline

# 构建卸载器（产物在 bin/windows.exe）
task uninstall:windows
```

## 目录结构

```
launcher/
├── cmd/
│   ├── install/
│   │   ├── windows_lite_online/main.go    # 在线安装器入口
│   │   └── windows_lite_offline/main.go   # 离线安装器入口（内嵌 Package.zip）
│   └── uninstall/windows/main.go          # 卸载器入口
├── internal/
│   ├── install/                           # 安装逻辑（服务注册、步骤、状态）
│   │   ├── assets/                        # 安装器前端 (React + Vite, port 9245)
│   │   ├── common/                        # 安装步骤：下载 / 解压 / 提取
│   │   └── windows/                       # Windows 平台实现（服务初始化、lite 步骤）
│   └── uninstall/                         # 卸载逻辑
│       ├── assets/                        # 卸载器前端 (React + Vite, port 9246)
│       └── windows/                       # Windows 平台实现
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

**窗口与托盘**（`cmd/install/windows_lite_online/main.go` / `internal/install/`）：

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

构建系统按 `BINARY` 参数选择入口（默认 `install/windows_lite_online`），按 `FRONTEND` 选择前端目录（`internal/<FRONTEND>/assets`）：

```bash
task windows                                              # 在线安装器 → bin/windows_lite_online.exe
task windows BINARY=install/windows_lite_offline          # 离线安装器 → bin/windows_lite_offline.exe
task uninstall:windows                                    # 卸载器（等价 BINARY=uninstall/windows FRONTEND=uninstall）
task package                                              # NSIS 安装包（默认 machine 级）
task run                                                  # 运行当前 BINARY 的产物
```

Windows 构建产物命名规则：`bin/<BINARY 末段>.exe`。`wails3 dev` 仍可用于默认二进制的热重载（`build/config.yml`），其他二进制请使用 `task dev:install` / `task dev:uninstall`。
