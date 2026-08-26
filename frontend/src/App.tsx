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
import SystemView from "./views/SystemView";

// 视图状态机
type Phase =
  | { kind: "loading" }
  | { kind: "installed" }
  | { kind: "system"; url: string; ts: number }
  | { kind: "guide"; installing: boolean; steps: InstallStep[]; percent: number; message: string }
  | { kind: "done"; result: InstallResult }
  | { kind: "error"; title: string; message: string; retry: () => void };

const defaultSteps: InstallStep[] = [
  { id: "env-check", title: "环境检查", status: "pending", message: "等待开始" },
  { id: "download", title: "下载安装包", status: "pending", message: "等待开始" },
  { id: "deploy", title: "安装部署", status: "pending", message: "等待开始" },
];

function errMsg(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return "发生未知错误";
}

function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [info, setInfo] = useState<SystemInfo | null>(null);

  // 启动检查：安装状态 + 系统信息。
  // autoEnter=true（启动时）：已安装则直接进入系统视图；否则进入"已安装"落地页。
  const boot = useCallback(async (autoEnter = false) => {
    setPhase({ kind: "loading" });
    try {
      const [status, sysInfo] = await Promise.all([
        LauncherService.CheckInstallation(),
        LauncherService.GetSystemInfo(),
      ]);
      setInfo(sysInfo);
      if (status.installed) {
        if (autoEnter) {
          setPhase({ kind: "system", url: sysInfo.url, ts: Date.now() });
        } else {
          setPhase({ kind: "installed" });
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

  // 订阅托盘菜单事件（菜单栏图标，见 main.go setupSystemTray）：
  //   launcher:home → 返回启动器界面
  //   system:reload → 重新加载系统页面（通过更新 ts 重挂载 SystemView）
  useEffect(() => {
    const offs = [
      Events.On("launcher:home", () => void boot(false)),
      Events.On("system:reload", () =>
        setPhase((prev) => (prev.kind === "system" ? { ...prev, ts: Date.now() } : prev))
      ),
    ];
    return () => offs.forEach((off) => off());
  }, [boot]);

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

  // 应用内进入系统视图（iframe 加载系统页面，不跳出浏览器）
  const enterSystem = useCallback(() => {
    if (info) setPhase({ kind: "system", url: info.url, ts: Date.now() });
  }, [info]);

  const quit = useCallback(() => {
    void LauncherService.QuitApp().catch(console.error);
  }, []);

  // 全屏系统视图：启动器 UI 不渲染；返回/刷新通过托盘菜单
  if (phase.kind === "system") {
    return <SystemView key={phase.ts} url={phase.url} onBack={() => void boot(false)} />;
  }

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
            onRecheck={() => void boot(false)}
            onQuit={quit}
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
    </div>
  );
}

export default App;
