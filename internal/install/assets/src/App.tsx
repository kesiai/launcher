import { useCallback, useEffect, useRef, useState } from "react";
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
import { getLang, setLang, t, type Lang } from "./i18n";
import { getThemeMode, setThemeMode, type ThemeMode } from "./theme";
import InstalledView from "./views/InstalledView";
import InstallGuideView from "./views/InstallGuideView";
import ResultView from "./views/ResultView";

// 视图状态机
type Phase =
  | { kind: "loading" }
  | { kind: "installed" }
  | { kind: "guide"; installing: boolean; steps: InstallStepStatus[]; percent: number; message: string }
  | { kind: "done"; result: InstallResult; title: string }
  | { kind: "error"; title: string; message: string; retry: () => void };

const defaultSteps: InstallStepStatus[] = [
  { id: "env-check", title: t("step.envCheck"), status: "pending", message: t("step.pending") },
  { id: "prepare", title: t("step.prepare"), status: "pending", message: t("step.pending") },
  { id: "deploy", title: t("step.deploy"), status: "pending", message: t("step.pending") },
  { id: "init", title: t("step.init"), status: "pending", message: t("step.pending") },
];

function errMsg(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return t("app.errUnknown");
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

  // 语言：中文 / 英文，每次启动跟随系统（不持久化，手动切换仅本次会话生效），
  // 由 src/i18n.ts 维护模块态 + 本 state 镜像触发重渲染；切换同时调 SetLocale
  // 同步后端下发文案与原生界面（窗口标题 / 托盘菜单）。
  const [lang, setLangState] = useState<Lang>(() => getLang());
  const changeLang = useCallback((next: Lang) => {
    setLang(next);
    setLangState(next);
    void LauncherService.SetLocale(next)
      .then(() => LauncherService.GetSteps())
      .then((steps) => {
        // 重新拉取步骤列表（启动时加载的标题还是旧语言）。仅安装未开始时
        // 更新：安装中的步骤状态/进度由事件流维护，等下个事件自然跟随新语言。
        setPhase((prev) =>
          prev.kind === "guide" && !prev.installing && steps ? { ...prev, steps } : prev
        );
      })
      .catch(console.error);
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
    // 先同步语言再发其它请求：后端下发的文案（步骤标题/进度/状态消息）
    // 由 Go 侧 pkg/i18n 按当前语言输出。失败不阻断（后端保持默认中文）。
    try {
      await LauncherService.SetLocale(getLang());
    } catch {
      // 忽略：仅影响后端文案语言
    }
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
        title: t("app.checkFailed"),
        message: errMsg(e),
        retry: () => void boot(),
      });
    }
  }, []);

  // 启动时执行检查
  useEffect(() => {
    void boot();
  }, [boot]);

  // 订阅安装进度事件
  useEffect(() => {
    const off = Events.On("install:progress", (e: { data: InstallProgress }) => {
      const p = e.data;
      setPhase((prev) => {
        if (prev.kind === "guide") {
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
        Title: t("app.selectInstallPath"),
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
        Title: t("app.pathError"),
        Message: t("app.pathNoSpaces"),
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
              title: t("app.installFailed"),
              message: errMsg(e),
              retry: () => setPhase({ ...prev, installing: false }),
            }
          : { kind: "error", title: t("app.installFailed"), message: errMsg(e), retry: () => void boot() }
      );
    }
  }, [boot, installPath, installConfig?.defaultInstallPath]);

  // 卸载：直接启动独立卸载程序（卸载流程以其自身界面为准，不再进入应用内
  // 卸载引导）；后端读取注册表启动 Uninstall.exe 后退出启动器。
  const uninstall = useCallback(async () => {
    try {
      await LauncherService.UninstallSystem();
    } catch (e) {
      await Dialogs.Error({ Title: t("app.uninstallFailed"), Message: errMsg(e) });
    }
  }, []);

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
    setServiceHint(stopping ? t("svc.stopping") : t("svc.starting"));
    try {
      if (stopping) {
        await LauncherService.StopServices();
      } else {
        await LauncherService.StartServices();
      }
      await refreshServiceState();
      setServiceHint(stopping ? t("svc.stopped") : t("svc.started"));
    } catch (e) {
      setServiceHint(t("svc.failed", { message: errMsg(e) }));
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

  // 托盘"退出"确认：托盘菜单触发（Go 侧已显示启动器窗口，事件附带确认前
  // 窗口是否可见的标记 —— 不可见 = 托盘态唤起，取消时需退回托盘），
  // 弹出 web 确认组件；确认后的执行流程见 confirmQuit（darwin 先等平台
  // 服务停止，其它平台直接退出）。
  const [quitConfirm, setQuitConfirm] = useState(false);
  const quitWasVisible = useRef(true);
  useEffect(() => {
    const off = Events.On("launcher:quit-confirm", (e: { data?: boolean }) => {
      // 事件未携带标记时默认原本可见（取消不隐藏，维持旧行为）
      quitWasVisible.current = e.data !== false;
      setQuitConfirm(true);
    });
    return off;
  }, []);

  // 退出说明随平台不同：darwin 便携模式平台服务随启动器退出而停止；
  // 其它平台服务独立运行不受影响。platform-mac 类由 main.tsx 按 UA 标记
  // （同时用于 CSS 顶部让位），渲染时类已就位。
  const isMacPlatform = document.documentElement.classList.contains("platform-mac");
  const quitNotice = isMacPlatform ? t("app.quitNoticeMac") : t("app.quitNoticeOther");

  // 托盘退出确认后的执行状态：darwin 确认后要先等平台服务停止完成
  // （可能耗时数十秒），期间确认组件保持打开（按钮禁用、确认键转"退出中"）。
  const [quitting, setQuitting] = useState(false);

  const confirmQuit = useCallback(async () => {
    if (quitting) return;
    // 其它平台服务独立于启动器运行，确认后直接退出。
    if (!isMacPlatform) {
      setQuitConfirm(false);
      void LauncherService.QuitFromTray().catch(console.error);
      return;
    }
    // darwin：平台服务随启动器退出而停止，且 QuitApp 会同步销毁 webview
    //（单个 QuitFromTray 调用的 Promise 无法在销毁后 resolve），故拆两步：
    // 先等 StopServices 停止完成（QuitFromTray 内部的停止幂等、会跳过
    // 已停服务），完成后才关闭确认组件并退出应用（安装完成窗口随应用关闭）。
    // 停止失败不阻断退出（与 QuitFromTray 语义一致，OnShutdown 兜底）。
    setQuitting(true);
    try {
      await LauncherService.StopServices();
    } catch (e) {
      console.error("退出前停止平台服务失败:", e);
    }
    setQuitting(false);
    setQuitConfirm(false);
    void LauncherService.QuitFromTray().catch(console.error);
  }, [quitting, isMacPlatform]);

  // 取消退出：关闭确认组件；若确认是从托盘态唤起的（确认前窗口不可见），
  // 隐藏启动器窗口直接退回托盘，而不是停留在已安装界面。
  const cancelQuit = useCallback(() => {
    setQuitConfirm(false);
    if (!quitWasVisible.current) {
      void LauncherService.HideToTray().catch(console.error);
    }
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
            <div className="brand-sub">{t("app.title")}</div>
          </div>
          <div className="theme-switch" role="group" aria-label={t("theme.groupAria")}>
            <button
              type="button"
              title={t("theme.system")}
              aria-label={t("theme.systemAria")}
              className={themeMode === "system" ? "active" : ""}
              onClick={() => changeTheme("system")}
            >
              <MonitorIcon size={14} />
            </button>
            <button
              type="button"
              title={t("theme.light")}
              aria-label={t("theme.lightAria")}
              className={themeMode === "light" ? "active" : ""}
              onClick={() => changeTheme("light")}
            >
              <SunIcon size={14} />
            </button>
            <button
              type="button"
              title={t("theme.dark")}
              aria-label={t("theme.darkAria")}
              className={themeMode === "dark" ? "active" : ""}
              onClick={() => changeTheme("dark")}
            >
              <MoonIcon size={14} />
            </button>
          </div>
          {/* 语言切换：与主题切换并排（中文 / EN），切换即时生效并持久化 */}
          <div className="lang-switch" role="group" aria-label={t("lang.groupAria")}>
            <button
              type="button"
              aria-label={t("lang.groupAria")}
              className={lang === "zh" ? "active" : ""}
              onClick={() => changeLang("zh")}
            >
              {t("lang.zh")}
            </button>
            <button
              type="button"
              aria-label={t("lang.groupAria")}
              className={lang === "en" ? "active" : ""}
              onClick={() => changeLang("en")}
            >
              {t("lang.en")}
            </button>
          </div>
        </div>

        {/* 安装状态徽标：已安装（含版本号）/ 未安装 —— 独立成行、右对齐，不与标题同行 */}
        {phase.kind === "installed" && info && (
          <div className="status-row">
            <span className="badge ok">
              <span className="dot" />
              {t("app.installedBadge", { version: info.version })}
            </span>
          </div>
        )}
        {phase.kind === "guide" && (
          <div className="status-row">
            <span className="badge warn">
              <span className="dot" />
              {t("app.notInstalled")}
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
              {t("app.loading")}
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
            onUninstall={() => void uninstall()}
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

        {phase.kind === "done" && info && (
          <ResultView
            tone="success"
            title={phase.title}
            sub={phase.result.message || t("app.doneFallback")}
            version={phase.result.version}
            info={info}
            actions={[
              { label: t("action.openSystem"), icon: <ExternalLinkIcon size={15} />, onClick: enterSystem, primary: true },
              { label: t("action.quit"), icon: <PowerIcon size={15} />, onClick: quit },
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
              { label: t("action.retry"), icon: <RefreshIcon size={15} />, onClick: phase.retry, primary: true },
              { label: t("action.quit"), icon: <PowerIcon size={15} />, onClick: quit },
            ]}
          />
        )}

        {closeConfirm && (
          <div className="modal-overlay">
            <div className="modal-card" role="dialog" aria-modal="true">
              <h3 className="modal-title">{t("modal.hideTitle")}</h3>
              <p className="modal-message">{t("modal.hideMessage")}</p>
              <div className="modal-actions">
                <button className="btn btn-primary" onClick={confirmClose}>
                  {t("action.confirm")}
                </button>
                <button className="btn btn-ghost" onClick={() => setCloseConfirm(false)}>
                  {t("action.cancel")}
                </button>
              </div>
            </div>
          </div>
        )}

        {quitConfirm && (
          <div className="modal-overlay">
            <div className="modal-card" role="dialog" aria-modal="true">
              <h3 className="modal-title">{t("modal.quitTitle")}</h3>
              <p className="modal-message">{quitNotice}</p>
              <div className="modal-actions">
                {/* 停止服务期间保持组件打开：按钮禁用，确认键转"退出中"（spinner 尺寸与安装按钮一致） */}
                <button className="btn btn-primary" onClick={confirmQuit} disabled={quitting}>
                  {quitting ? (
                    <>
                      <span className="spinner" style={{ width: 13, height: 13 }} />
                      {t("modal.quitting")}
                    </>
                  ) : (
                    t("action.confirm")
                  )}
                </button>
                <button className="btn btn-ghost" onClick={cancelQuit} disabled={quitting}>
                  {t("action.cancel")}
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
