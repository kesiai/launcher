# KESI Launcher

基于 [Wails 3](https://v3.wails.io/)（Go + React + TypeScript + Vite）的桌面启动器，用于管理一个 **基于 Web 的软件系统**：

- **启动后自动检查系统是否已安装**：
  - 已安装 → **直接在启动器窗口内进入系统**（webview 加载系统页面，不跳出浏览器）；
  - 未安装 → 进入**内置安装引导页**，分步骤引导用户完成安装，完成后同样在应用内打开系统。
- 安装逻辑当前为 **Mock 实现**（模拟进度事件 + 本地状态文件），接入真实系统时按下文说明替换即可。
- 系统地址默认 `http://localhost:5173`（见 `config.go` 的 `SystemURL`）。

## 快速开始

```bash
# 开发模式（前端热更新 + Go 热编译）
wails3 dev

# 生产构建（产物在 bin/launcher）
wails3 build
```

## 目录结构

```
launcher/
├── main.go                 # 应用入口：窗口、服务注册、事件注册
├── config.go               # 系统配置（名称 / URL / 版本）← 接入真实系统先改这里
├── launcher_service.go     # 后端服务：检查安装 / 系统信息 / 安装 / 打开系统页 / 退出
├── state.go                # Mock 安装状态持久化（~/.kesi-launcher/state.json）
├── build/                  # 打包配置（图标、Info.plist、Taskfile 等）
└── frontend/               # React + TS 前端（启动器 UI）
    ├── src/App.tsx         # 状态机：loading / installed / guide / done / error
    ├── src/views/          # 已安装落地页、安装向导、结果页
    └── bindings/           # 由 `wails3 generate bindings` 自动生成（勿手改）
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

**窗口与托盘**（`main.go` / `windows.go`）：

- 应用共两个窗口：**启动器窗口**（自身 UI）与**系统窗口**（顶层加载 `SystemURL`，默认隐藏）。
- 系统页面是**顶层加载**而非 iframe —— 顶层属于 first-party 上下文，`localStorage` / cookies /
  IndexedDB 等由 WebKit 持久化数据存储正常保存，重启应用后依然存在
  （跨源 iframe 的存储会被 WebKit 智能防跟踪当作第三方数据清除，所以不用 iframe）。
- 进入系统时启动器窗口隐藏；关闭系统窗口会回到启动器；关闭启动器窗口则隐藏到托盘。
- 系统菜单栏（状态栏）托盘图标提供：`返回启动器` / `刷新系统` / `退出`。

## 前端 ↔ 后端契约

| 后端方法（`LauncherService`） | 说明 |
| --- | --- |
| `CheckInstallation() → InstallationStatus` | 检查系统是否已安装 |
| `GetSystemInfo() → SystemInfo` | 系统名称 / 描述 / URL / 版本 |
| `InstallSystem() → InstallResult` | 执行安装（Mock：分步休眠 + 推送进度） |
| `UninstallSystem(keepData) → UninstallResult` | 卸载（Mock）；`keepData=true` 保留数据，`false` 连数据一起删除 |
| `EnterSystem()` | 打开系统窗口（顶层加载系统页面）并隐藏启动器窗口 |
| `EnterOps()` | 打开运维窗口（顶层加载运维页面，`OpsURL` 端口 13030）并隐藏启动器窗口 |
| `QuitApp()` | 退出启动器 |
| `ResetInstallState()` | 清除 Mock 安装状态（便于演示） |

**事件**：
- `install:progress` → `InstallProgress { percent, current, message, steps[] }`，驱动安装向导 UI
- `uninstall:progress` → 同上，驱动卸载进度（卸载入口在"已安装"页底部，不显眼，点击后有确认弹窗，可勾选是否删除数据）

## 接入真实系统（TODO 清单）

1. **`config.go`** — 修改 `SystemName` / `SystemDescription` / `SystemURL` / `OpsURL` / `SystemVersion`。
2. **`launcher_service.go`** — 替换 `CheckInstallation()` 与 `InstallSystem()` 的 Mock 实现：
   - 探测是否安装：检查系统服务端口 / 健康检查接口 / 安装目录等；
   - 真实安装：环境校验 → 下载/解压安装包 → 部署并启动服务 → 健康检查。
   - 保持 `install:progress` 事件契约不变，前端无需改动。
3. **`state.go`** — 接入真实探测后可以删除或降级为缓存。

## 演示 Mock 安装流程

启动器默认处于"未安装"状态（本地无状态文件）。点击 **开始安装** 即可走完 Mock 安装，完成后状态写入
`~/.kesi-launcher/state.json`，下次启动将直接进入"已安装 → 打开系统页面"分支。

如需重置回"未安装"：

```bash
rm -f ~/.kesi-launcher/state.json
# 或在 UI 中调用 LauncherService.ResetInstallState()
```

环境变量 `LAUNCHER_STATE_FILE` 可覆盖状态文件路径（便于测试）。
