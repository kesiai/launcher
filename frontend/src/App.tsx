import { useCallback, useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import {
  LauncherService,
  type InstallResult,
  type InstallStep,
  type InstallProgress,
  type SystemInfo,
} from "../bindings/kesi/launcher";
import { CheckIcon, PowerIcon, RefreshIcon, RocketIcon, ExternalLinkIcon } from "./icons";
import InstalledView from "./views/InstalledView";
import InstallGuideView from "./views/InstallGuideView";
import ResultView from "./views/ResultView";
import UninstallDialog from "./views/UninstallDialog";

// 视图状态机
type Phase =
  | { kind: "loading" }
  | { kind: "installed" }
  | { kind: "guide"; installing: boolean; steps: InstallStep[]; percent: number; message: string }
  | { kind: "done"; result: InstallResult }
  | { kind: "error"; title: string; message: string; retry: () => void };

// 卸载弹窗状态
type UninstallState = {
  open: boolean;
  running: boolean;
  keepData: boolean;
  steps: InstallStep[];
  percent: number;
  message: string;
};

const defaultSteps: InstallStep[] = [
  { id: "env-check", title: "环境检查", status: "pending", message: "等待开始" },
  { id: "download", title: "下载安装包", status: "pending", message: "等待开始" },
  { id: "deploy", title: "安装部署", status: "pending", message: "等待开始" },
];

const defaultUninstallSteps: InstallStep[] = [
  { id: "stop", title: "停止系统服务", status: "pending", message: "等待开始" },
  { id: "remove", title: "卸载程序文件", status: "pending", message: "等待开始" },
];

function errMsg(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return "发生未知错误";
}

function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [info, setInfo] = useState<SystemInfo | null>(null);
  const [uninstall, setUninstall] = useState<UninstallState>({
    open: false,
    running: false,
    keepData: true,
    steps: defaultUninstallSteps,
    percent: 0,
    message: "",
  });

  // 启动检查：安装状态 + 系统信息。
  // autoEnter=true（启动时）：已安装则直接进入系统（打开系统窗口）；否则进入"已安装"落地页。
  const boot = useCallback(async (autoEnter = false) => {
    setPhase({ kind: "loading" });
    try {
      const [status, sysInfo] = await Promise.all([
        LauncherService.CheckInstallation(),
        LauncherService.GetSystemInfo(),
      ]);
      setInfo(sysInfo);
      if (status.installed) {
        setPhase({ kind: "installed" });
        if (autoEnter) {
          // 打开系统窗口（顶层加载系统页面，localStorage 等可持久化），启动器窗口隐藏
          void LauncherService.EnterSystem().catch(console.error);
        }
      } else {
        setPhase({
          kind: "guide",
          installing: false,
          steps: defaultSteps,
          percent: 0,
          message: status.message,
        });
      }
    } catch (e) {
      setPhase({
        kind: "error",
        title: "检查失败",
        message: errMsg(e),
        retry: () => void boot(autoEnter),
      });
    }
  }, []);

  // 启动时执行检查（已安装 → 直接进入系统）
  useEffect(() => {
    void boot(true);
  }, [boot]);

  // 订阅安装进度事件
  useEffect(() => {
    const off = Events.On("install:progress", (e: { data: InstallProgress }) => {
      const p = e.data;
      setPhase((prev) =>
        prev.kind === "guide"
          ? { ...prev, steps: p.steps ?? prev.steps, percent: p.percent, message: p.message }
          : prev
      );
    });
    return off;
  }, []);

  // 订阅卸载进度事件（仅卸载弹窗打开时更新）
  useEffect(() => {
    const off = Events.On("uninstall:progress", (e: { data: InstallProgress }) => {
      const p = e.data;
      setUninstall((prev) =>
        prev.open || prev.running
          ? { ...prev, steps: p.steps ?? prev.steps, percent: p.percent, message: p.message }
          : prev
      );
    });
    return off;
  }, []);

  const startInstall = useCallback(async () => {
    setPhase((prev) => (prev.kind === "guide" ? { ...prev, installing: true } : prev));
    try {
      const result = await LauncherService.InstallSystem();
      setPhase({ kind: "done", result });
    } catch (e) {
      setPhase((prev) =>
        prev.kind === "guide"
          ? {
              kind: "error",
              title: "安装失败",
              message: errMsg(e),
              retry: () => setPhase({ ...prev, installing: false }),
            }
          : { kind: "error", title: "安装失败", message: errMsg(e), retry: () => void boot(true) }
      );
    }
  }, [boot]);

  // 打开系统：后端打开系统窗口（顶层加载系统页面，应用内展示，不跳出浏览器），
  // 启动器窗口随之隐藏，通过系统菜单栏托盘可随时返回。
  const enterSystem = useCallback(() => {
    void LauncherService.EnterSystem().catch(console.error);
  }, []);

  // 打开运维：后端打开运维窗口（顶层加载运维页面，端口 13030）
  const enterOps = useCallback(() => {
    void LauncherService.EnterOps().catch(console.error);
  }, []);

  // ---- 卸载流程 ----
  const requestUninstall = useCallback(() => {
    setUninstall((prev) => ({
      ...prev,
      open: true,
      running: false,
      steps: defaultUninstallSteps,
      percent: 0,
      message: "",
    }));
  }, []);

  const cancelUninstall = useCallback(() => {
    if (uninstall.running) return;
    setUninstall((prev) => ({ ...prev, open: false }));
  }, [uninstall.running]);

  const confirmUninstall = useCallback(async () => {
    setUninstall((prev) => ({ ...prev, running: true }));
    try {
      await LauncherService.UninstallSystem(uninstall.keepData);
      setUninstall((prev) => ({ ...prev, open: false, running: false }));
      // 卸载完成 → 重新检查（此时为未安装，进入安装引导页）
      void boot(false);
    } catch (e) {
      setUninstall((prev) => ({ ...prev, open: false, running: false }));
      setPhase({
        kind: "error",
        title: "卸载失败",
        message: errMsg(e),
        retry: () => void boot(false),
      });
    }
  }, [uninstall.keepData, boot]);

  const quit = useCallback(() => {
    void LauncherService.QuitApp().catch(console.error);
  }, []);

  return (
    <div className="app">
      <div className="card">
        <div className="brand">
          <span className="brand-mark">
            <RocketIcon size={24} />
          </span>
          <div>
            <div className="brand-name">KESI Launcher</div>
            <div className="brand-sub">系统启动器</div>
          </div>
        </div>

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
            onEnter={enterSystem}
            onEnterOps={enterOps}
            onUninstall={requestUninstall}
          />
        )}

        {phase.kind === "guide" && info && (
          <InstallGuideView
            info={info}
            steps={phase.steps}
            percent={phase.percent}
            message={phase.message}
            installing={phase.installing}
            onStart={() => void startInstall()}
            onQuit={quit}
          />
        )}

        {phase.kind === "done" && info && (
          <ResultView
            tone="success"
            title="安装成功"
            sub={phase.result.message || "系统安装完成"}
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

        <div className="footer-note">
          <CheckIcon size={12} />
          安装逻辑当前为 <code>Mock</code> 实现，接入真实系统后自动替换
        </div>
      </div>

      {(uninstall.open || uninstall.running) && (
        <UninstallDialog
          running={uninstall.running}
          keepData={uninstall.keepData}
          onKeepDataChange={(v) => setUninstall((prev) => ({ ...prev, keepData: v }))}
          steps={uninstall.steps}
          percent={uninstall.percent}
          message={uninstall.message}
          onCancel={cancelUninstall}
          onConfirm={() => void confirmUninstall()}
        />
      )}
    </div>
  );
}

export default App;
