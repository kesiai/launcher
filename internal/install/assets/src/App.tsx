import { useCallback, useEffect, useState } from "react";
import { Dialogs, Events } from "@wailsio/runtime";
import {
  LauncherService,
  type InstallConfig,
  type InstallResult,
  type InstallProgress,
  type InstallStepStatus,
  type SystemInfo,
} from "../bindings/kesi/launcher/internal/install";
import { PowerIcon, RefreshIcon, RocketIcon, ExternalLinkIcon } from "./icons";
import { MonitorIcon, MoonIcon, SunIcon } from "./icons";
import { getThemeMode, setThemeMode, type ThemeMode } from "./theme";
import InstalledView from "./views/InstalledView";
import InstallGuideView from "./views/InstallGuideView";
import UninstallGuideView from "./views/UninstallGuideView";
import ResultView from "./views/ResultView";

// 视图状态机
type Phase =
  | { kind: "loading" }
  | { kind: "installed" }
  | { kind: "guide"; installing: boolean; steps: InstallStepStatus[]; percent: number; message: string }
  | { kind: "uninstall-guide"; uninstalling: boolean; steps: InstallStepStatus[]; percent: number; message: string }
  | { kind: "done"; result: InstallResult; title: string }
  | { kind: "error"; title: string; message: string; retry: () => void };

const defaultSteps: InstallStepStatus[] = [
  { id: "env-check", title: "环境检查", status: "pending", message: "等待开始" },
  { id: "prepare", title: "准备安装", status: "pending", message: "等待开始" },
  { id: "deploy", title: "解压文件", status: "pending", message: "等待开始" },
  { id: "init", title: "初始化服务", status: "pending", message: "等待开始" },
];

const defaultUninstallSteps: InstallStepStatus[] = [
  { id: "stop-kesi", title: "停止 Kesi 服务", status: "pending", message: "等待开始" },
  { id: "stop-pgsql", title: "停止 KesiPgsql 服务", status: "pending", message: "等待开始" },
  { id: "stop-pm2", title: "停止 pm2 服务", status: "pending", message: "等待开始" },
  { id: "delete-files", title: "删除安装文件", status: "pending", message: "等待开始" },
  { id: "delete-pm2-data", title: "清理 PM2 数据", status: "pending", message: "等待开始" },
  { id: "delete-state", title: "删除安装配置", status: "pending", message: "等待开始" },
];

function errMsg(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return "发生未知错误";
}

function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [info, setInfo] = useState<SystemInfo | null>(null);
  const [installPath, setInstallPath] = useState<string>("C:\\kesi");

  // 主题：亮色 / 暗色 / 跟随系统（默认跟随系统），选择持久化到 localStorage，
  // 由 src/theme.ts 应用到 <html data-theme>；"跟随系统"下系统切换时即时生效。
  const [themeMode, setThemeModeState] = useState<ThemeMode>(() => getThemeMode());
  const changeTheme = useCallback((mode: ThemeMode) => {
    setThemeMode(mode);
    setThemeModeState(mode);
  }, []);
  // 安装配置：默认安装路径 + 是否允许手动选择安装路径（由后端 GetConfig 下发）。
  const [installConfig, setInstallConfig] = useState<InstallConfig | null>(null);

  // 服务运行状态与启停（已安装界面）：running 来自 CheckInstallation（所有服务
  // 都在运行才为 true）；busy 在启停操作期间禁用按钮（停止可能耗时数分钟）。
  const [serviceRunning, setServiceRunning] = useState(false);
  const [serviceBusy, setServiceBusy] = useState(false);
  const [serviceHint, setServiceHint] = useState("");

  // 启动检查：安装状态 + 系统信息 + 安装步骤 + 安装配置。
  const boot = useCallback(async () => {
    setPhase({ kind: "loading" });
    try {
      const [status, sysInfo, steps, config] = await Promise.all([
        LauncherService.CheckInstallation(),
        LauncherService.GetSystemInfo(),
        LauncherService.GetSteps(),
        LauncherService.GetConfig(),
      ]);
      setInfo(sysInfo);
      // 用后端默认安装路径作为初始值
      if (config?.defaultInstallPath) {
        setInstallPath(config.defaultInstallPath);
      }
      setInstallConfig(config);
      if (status.installed) {
        setServiceRunning(status.running);
        setPhase({ kind: "installed" });
      } else {
        setPhase({
          kind: "guide",
          installing: false,
          steps: steps ?? defaultSteps,
          percent: 0,
          message: status.message,
        });
      }
    } catch (e) {
      setPhase({
        kind: "error",
        title: "检查失败",
        message: errMsg(e),
        retry: () => void boot(),
      });
    }
  }, []);

  // 启动时执行检查
  useEffect(() => {
    void boot();
  }, [boot]);

  // 订阅安装/卸载进度事件
  useEffect(() => {
    const off = Events.On("install:progress", (e: { data: InstallProgress }) => {
      const p = e.data;
      setPhase((prev) => {
        if (prev.kind === "guide") {
          return { ...prev, steps: p.steps ?? prev.steps, percent: p.percent, message: p.message };
        }
        if (prev.kind === "uninstall-guide") {
          return { ...prev, steps: p.steps ?? prev.steps, percent: p.percent, message: p.message };
        }
        return prev;
      });
    });
    return off;
  }, []);

  // 选择安装路径（禁用手动选择时后端锁定默认路径，前端不弹选择框）。
  const selectInstallPath = useCallback(async () => {
    if (installConfig?.disableSelectInstallPath) return;
    try {
      const result = await Dialogs.OpenFile({
        Title: "选择安装路径",
        CanChooseDirectories: true,
        CanChooseFiles: false,
        CanCreateDirectories: true,
      });
      if (result) {
        // 去除末尾的分隔符
        let path = result.replace(/[\\/]+$/, "");
        // 获取最后一级目录名
        const lastSegment = path.split(/[\\/]/).pop() || "";
        // 如果最后一级不是 kesi（不区分大小写），则添加 kesi
        if (lastSegment.toLowerCase() !== "kesi") {
          path = path + "\\kesi";
        }
        setInstallPath(path);
      }
    } catch (e) {
      console.error("选择路径失败:", e);
    }
  }, [installConfig?.disableSelectInstallPath]);

  const startInstall = useCallback(async () => {
    // 路径验证：未选择则使用默认路径，选择后检查是否包含空格
    const finalPath = installPath || installConfig?.defaultInstallPath || "C:\\kesi";
    if (finalPath.includes(" ")) {
      await Dialogs.Error({
        Title: "路径错误",
        Message: "安装路径不能包含空格，请重新选择。",
      });
      return;
    }

    setPhase((prev) => (prev.kind === "guide" ? { ...prev, installing: true } : prev));
    try {
      await LauncherService.InstallSystem(finalPath);
      // 安装成功后直接进入「已安装」界面（与启动时检测到已安装平台的界面一致）。
      // 安装器刚拉起全部服务，刷新运行状态让按钮文案与真实状态一致。
      try {
        const status = await LauncherService.CheckInstallation();
        setServiceRunning(status.running);
      } catch (refreshErr) {
        console.error("刷新服务运行状态失败:", refreshErr);
        setServiceRunning(true);
      }
      setPhase({ kind: "installed" });
    } catch (e) {
      setPhase((prev) =>
        prev.kind === "guide"
          ? {
              kind: "error",
              title: "安装失败",
              message: errMsg(e),
              retry: () => setPhase({ ...prev, installing: false }),
            }
          : { kind: "error", title: "安装失败", message: errMsg(e), retry: () => void boot() }
      );
    }
  }, [boot, installPath, installConfig?.defaultInstallPath]);

  // 进入卸载引导
  const goToUninstall = useCallback(() => {
    setPhase({
      kind: "uninstall-guide",
      uninstalling: false,
      steps: defaultUninstallSteps,
      percent: 0,
      message: "准备卸载",
    });
  }, []);

  // 执行卸载
  const startUninstall = useCallback(async () => {
    setPhase((prev) =>
      prev.kind === "uninstall-guide" ? { ...prev, uninstalling: true } : prev
    );
    try {
      const result = await LauncherService.UninstallSystem();
      setPhase({ kind: "done", result, title: "卸载完成" });
    } catch (e) {
      setPhase((prev) =>
        prev.kind === "uninstall-guide"
          ? {
              kind: "error",
              title: "卸载失败",
              message: errMsg(e),
              retry: () => setPhase({ ...prev, uninstalling: false }),
            }
          : { kind: "error", title: "卸载失败", message: errMsg(e), retry: () => void boot() }
      );
    }
  }, [boot]);

  // 打开系统：后端打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器），
  // 启动器窗口随之隐藏，通过系统菜单栏托盘可随时返回。
  const enterSystem = useCallback(() => {
    void LauncherService.EnterSystem().catch(console.error);
  }, []);

  // 打开运维管理：后端打开运维窗口（顶层加载运维页面，应用内展示），
  // 启动器窗口随之隐藏，通过系统菜单栏托盘可随时返回。
  const openOps = useCallback(() => {
    void LauncherService.OpenOpsConsole().catch(console.error);
  }, []);

  // 服务启停：按钮文案随运行状态切换（启动服务 / 停止服务）。
  // 启停由后端按平台顺序执行（lite_supervisor 启动 kesi-supervisor → KesiPgsql
  // → Kesi，停止反序），已运行/已停止的服务自动跳过；停止可能耗时数分钟，
  // busy 期间禁用按钮防止重复触发。
  const refreshServiceState = useCallback(async () => {
    const status = await LauncherService.CheckInstallation();
    setServiceRunning(status.running);
  }, []);

  const toggleService = useCallback(async () => {
    if (serviceBusy) return;
    const stopping = serviceRunning;
    setServiceBusy(true);
    setServiceHint(stopping ? "正在停止服务，可能需要数分钟…" : "正在启动服务，请稍候…");
    try {
      if (stopping) {
        await LauncherService.StopServices();
      } else {
        await LauncherService.StartServices();
      }
      await refreshServiceState();
      setServiceHint(stopping ? "服务已停止" : "服务已启动");
    } catch (e) {
      setServiceHint(`操作失败: ${errMsg(e)}`);
      // 失败时也刷新一次，按钮文案以真实运行状态为准
      void refreshServiceState().catch(console.error);
    } finally {
      setServiceBusy(false);
    }
  }, [serviceBusy, serviceRunning, refreshServiceState]);

  // 关闭确认：点击原生关闭按钮时（Go 侧已 Cancel 并发事件），弹出 web 确认组件。
  const [closeConfirm, setCloseConfirm] = useState(false);
  useEffect(() => {
    const off = Events.On("launcher:close-confirm", () => setCloseConfirm(true));
    return off;
  }, []);

  // 托盘"退出"确认：托盘菜单触发（Go 侧已显示启动器窗口），弹出 web 确认组件；
  // 确认后调用 QuitFromTray —— darwin 先停止平台服务再退出，其它平台直接退出。
  const [quitConfirm, setQuitConfirm] = useState(false);
  useEffect(() => {
    const off = Events.On("launcher:quit-confirm", () => setQuitConfirm(true));
    return off;
  }, []);

  // 退出说明随平台不同：darwin 便携模式平台服务随启动器退出而停止；
  // 其它平台服务独立运行不受影响。platform-mac 类由 main.tsx 按 UA 标记
  // （同时用于 CSS 顶部让位），渲染时类已就位。
  const quitNotice = document.documentElement.classList.contains("platform-mac")
    ? "退出后平台服务将停止工作, 平台无法使用"
    : "退出后平台继续运行, 平台可正常使用";

  const confirmQuit = useCallback(() => {
    setQuitConfirm(false);
    void LauncherService.QuitFromTray().catch(console.error);
  }, []);

  // 确认关闭 → 隐藏到系统托盘（应用与平台服务保持运行）
  const confirmClose = useCallback(() => {
    setCloseConfirm(false);
    void LauncherService.HideToTray().catch(console.error);
  }, []);

  const quit = useCallback(() => {
    void LauncherService.QuitApp().catch(console.error);
  }, []);

  return (
    <div className="app">
      <div className="card">
        {/* has-corner-status：右上角有安装状态角标时，头部行让出右侧空间避免重叠 */}
        <div className="brand">
          <span className="brand-mark">
            <RocketIcon size={32} />
          </span>
          <div className="brand-info">
            <div className="brand-name">KESI</div>
            <div className="brand-sub">企业级 IoT AI 综合管理平台</div>
          </div>
          <div className="theme-switch" role="group" aria-label="界面主题">
            <button
              type="button"
              title="跟随系统"
              aria-label="主题：跟随系统"
              className={themeMode === "system" ? "active" : ""}
              onClick={() => changeTheme("system")}
            >
              <MonitorIcon size={14} />
            </button>
            <button
              type="button"
              title="亮色主题"
              aria-label="主题：亮色"
              className={themeMode === "light" ? "active" : ""}
              onClick={() => changeTheme("light")}
            >
              <SunIcon size={14} />
            </button>
            <button
              type="button"
              title="暗色主题"
              aria-label="主题：暗色"
              className={themeMode === "dark" ? "active" : ""}
              onClick={() => changeTheme("dark")}
            >
              <MoonIcon size={14} />
            </button>
          </div>
        </div>

        {/* 安装状态徽标：已安装（含版本号）/ 未安装 —— 独立成行、右对齐，不与标题同行 */}
        {phase.kind === "installed" && info && (
          <div className="status-row">
            <span className="badge ok">
              <span className="dot" />
              已安装 {info.version}
            </span>
          </div>
        )}
        {phase.kind === "guide" && (
          <div className="status-row">
            <span className="badge warn">
              <span className="dot" />
              未安装
            </span>
          </div>
        )}

        {phase.kind === "loading" && (
          <div className="splash">
            <span className="splash-mark">
              <RocketIcon size={30} />
            </span>
            <div className="splash-text">
              <span className="spinner" />
              正在检查系统安装状态…
            </div>
          </div>
        )}

        {phase.kind === "installed" && info && (
          <InstalledView
            info={info}
            serviceRunning={serviceRunning}
            serviceBusy={serviceBusy}
            serviceHint={serviceHint}
            disableUninstall={installConfig?.disableUninstall ?? false}
            onEnter={enterSystem}
            onOpenOps={openOps}
            onToggleService={toggleService}
            onUninstall={goToUninstall}
            onHideToTray={() => setCloseConfirm(true)}
          />
        )}

        {phase.kind === "guide" && (
          <InstallGuideView
            steps={phase.steps}
            percent={phase.percent}
            message={phase.message}
            installing={phase.installing}
            installPath={installPath}
            disableSelectPath={installConfig?.disableSelectInstallPath ?? false}
            onSelectPath={() => void selectInstallPath()}
            onStart={() => void startInstall()}
            onQuit={quit}
          />
        )}

        {phase.kind === "uninstall-guide" && info && (
          <UninstallGuideView
            info={info}
            steps={phase.steps}
            percent={phase.percent}
            message={phase.message}
            uninstalling={phase.uninstalling}
            onConfirm={() => void startUninstall()}
            onQuit={quit}
          />
        )}

        {phase.kind === "done" && info && (
          <ResultView
            tone="success"
            title={phase.title}
            sub={phase.result.message || "操作完成"}
            version={phase.result.version}
            info={info}
            actions={[
              { label: "打开系统", icon: <ExternalLinkIcon size={15} />, onClick: enterSystem, primary: true },
              { label: "退出", icon: <PowerIcon size={15} />, onClick: quit },
            ]}
          />
        )}

        {phase.kind === "error" && (
          <ResultView
            tone="error"
            title={phase.title}
            sub={phase.message}
            info={info}
            actions={[
              { label: "重试", icon: <RefreshIcon size={15} />, onClick: phase.retry, primary: true },
              { label: "退出", icon: <PowerIcon size={15} />, onClick: quit },
            ]}
          />
        )}

        {closeConfirm && (
          <div className="modal-overlay">
            <div className="modal-card" role="dialog" aria-modal="true">
              <h3 className="modal-title">隐藏到托盘</h3>
              <p className="modal-message">退出后将最小化到系统托盘, 不会停止平台服务</p>
              <div className="modal-actions">
                <button className="btn btn-primary" onClick={confirmClose}>
                  确认
                </button>
                <button className="btn btn-ghost" onClick={() => setCloseConfirm(false)}>
                  取消
                </button>
              </div>
            </div>
          </div>
        )}

        {quitConfirm && (
          <div className="modal-overlay">
            <div className="modal-card" role="dialog" aria-modal="true">
              <h3 className="modal-title">确认要退出 Kesi 控制面板?</h3>
              <p className="modal-message">{quitNotice}</p>
              <div className="modal-actions">
                <button className="btn btn-primary" onClick={confirmQuit}>
                  确认
                </button>
                <button className="btn btn-ghost" onClick={() => setQuitConfirm(false)}>
                  取消
                </button>
              </div>
            </div>
          </div>
        )}

      </div>
    </div>
  );
}

export default App;
