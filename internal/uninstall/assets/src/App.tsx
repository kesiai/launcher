import { Component, useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Events } from "@wailsio/runtime";
import {
  UninstallService,
  type UninstallStep,
  type UninstallProgress,
} from "./bindings/kesi-uninstaller";

// 错误边界
class ErrorBoundary extends Component<{ children: ReactNode }, { error: string | null }> {
  state = { error: null as string | null };
  static getDerivedStateFromError(err: unknown) {
    return { error: err instanceof Error ? err.message : String(err) };
  }
  render() {
    if (this.state.error) {
      return (
        <div style={{ color: "#f87171", padding: 40, fontFamily: "sans-serif" }}>
          <h2>渲染错误</h2>
          <pre style={{ whiteSpace: "pre-wrap" }}>{this.state.error}</pre>
        </div>
      );
    }
    return this.props.children;
  }
}

// ---- 图标 ----

function base(size: number) {
  return {
    width: size,
    height: size,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 2,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
  };
}

function TrashIcon({ size = 20 }: { size?: number }) {
  return (
    <svg {...base(size)}>
      <path d="M3 6h18" />
      <path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6" />
      <path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2" />
      <line x1="10" y1="11" x2="10" y2="17" />
      <line x1="14" y1="11" x2="14" y2="17" />
    </svg>
  );
}

function CheckIcon({ size = 12 }: { size?: number }) {
  return (
    <svg {...base(size)} strokeWidth={3}>
      <polyline points="20 6 9 17 4 12" />
    </svg>
  );
}

function XIcon({ size = 12 }: { size?: number }) {
  return (
    <svg {...base(size)} strokeWidth={3}>
      <line x1="18" y1="6" x2="6" y2="18" />
      <line x1="6" y1="6" x2="18" y2="18" />
    </svg>
  );
}

function AlertIcon({ size = 30 }: { size?: number }) {
  return (
    <svg {...base(size)}>
      <path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3" />
      <path d="M12 9v4" />
      <path d="M12 17h.01" />
    </svg>
  );
}

// ---- 步骤图标 ----

function StepIcon({ status }: { status: string }) {
  if (status === "done") return <CheckIcon size={12} />;
  if (status === "error") return <XIcon size={12} />;
  if (status === "running") return <span className="spinner" style={{ width: 11, height: 11 }} />;
  return <span style={{ width: 7, height: 7, borderRadius: "50%", background: "currentColor" }} />;
}

// ---- 状态类型 ----

type Phase =
  | { kind: "loading" }
  | { kind: "confirm"; installPath: string }
  | { kind: "uninstalling"; steps: UninstallStep[]; percent: number; message: string }
  | { kind: "done" }
  | { kind: "error"; message: string };

const defaultSteps: UninstallStep[] = [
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

// ---- 主组件 ----

function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const phaseRef = useRef(phase);
  phaseRef.current = phase;

  // 启动时读取安装路径
  useEffect(() => {
    UninstallService.GetInstallPath()
      .then((path) => setPhase({ kind: "confirm", installPath: path }))
      .catch((e) => setPhase({ kind: "error", message: errMsg(e) }));
  }, []);

  // 订阅卸载进度事件
  useEffect(() => {
    try {
      const off = Events.On("uninstall:progress", (e: { data: UninstallProgress }) => {
        const p = e.data;
        setPhase((prev) =>
          prev.kind === "uninstalling"
            ? { ...prev, steps: p.steps ?? prev.steps, percent: p.percent, message: p.message }
            : prev
        );
      });
      return off;
    } catch {
      // 忽略
    }
  }, []);

  // 开始卸载
  const startUninstall = useCallback(async () => {
    setPhase({ kind: "uninstalling", steps: defaultSteps, percent: 0, message: "准备卸载..." });
    try {
      await UninstallService.StartUninstall();
      setPhase({ kind: "done" });
    } catch (e) {
      setPhase({ kind: "error", message: errMsg(e) });
    }
  }, []);

  // 退出
  const quit = useCallback(() => {
    window.close();
  }, []);

  const current =
    phase.kind === "uninstalling" ? phase.steps.find((s) => s.status === "running") : null;

  return (
    <div className="app">
      <div className="card">
        <div className="brand">
          <span className="brand-mark">
            <TrashIcon size={22} />
          </span>
          <div>
            <div className="brand-name">KESI 系统卸载</div>
            <div className="brand-sub">卸载程序</div>
          </div>
        </div>

        {/* 加载中 */}
        {phase.kind === "loading" && (
          <div className="splash">
            <div className="splash-text">
              <span className="spinner" />
              正在读取安装信息...
            </div>
          </div>
        )}

        {/* 确认卸载 */}
        {phase.kind === "confirm" && (
          <>
            <p className="desc">此操作将执行以下步骤，完成后不可恢复：</p>
            <ul className="steps">
              {defaultSteps.map((s) => (
                <li key={s.id} className="step is-pending">
                  <span className="step-icon">
                    <span
                      style={{
                        width: 7,
                        height: 7,
                        borderRadius: "50%",
                        background: "currentColor",
                      }}
                    />
                  </span>
                  <div className="step-body">
                    <div className="step-title">{s.title}</div>
                  </div>
                </li>
              ))}
            </ul>
            <div className="path-display">
              <span className="path-label">安装路径</span>
              <code className="path-value">{phase.installPath}</code>
            </div>
            <div className="actions">
              <button className="btn btn-danger" onClick={() => void startUninstall()}>
                <TrashIcon size={15} />
                确认卸载
              </button>
              <button className="btn btn-ghost" onClick={quit}>
                取消
              </button>
            </div>
          </>
        )}

        {/* 卸载中 */}
        {phase.kind === "uninstalling" && (
          <>
            <ul className="steps">
              {phase.steps.map((s) => (
                <li key={s.id} className={`step is-${s.status}`}>
                  <span className="step-icon">
                    <StepIcon status={s.status} />
                  </span>
                  <div className="step-body">
                    <div className="step-title">{s.title}</div>
                    <div className="step-msg">{s.message}</div>
                  </div>
                </li>
              ))}
            </ul>
            <div className="progress-wrap">
              <div className="progress-meta">
                <span>{current ? current.title : phase.message}</span>
                <b>{phase.percent}%</b>
              </div>
              <div className="progress-track">
                <div className="progress-bar" style={{ width: `${phase.percent}%` }} />
              </div>
            </div>
          </>
        )}

        {/* 卸载完成 */}
        {phase.kind === "done" && (
          <div className="result-panel">
            <div className="result-icon ok">
              <CheckIcon size={30} />
            </div>
            <h2 className="result-title">卸载完成</h2>
            <p className="result-sub">KESI 系统已成功卸载。</p>
            <div className="actions">
              <button className="btn btn-primary" onClick={quit}>
                关闭
              </button>
            </div>
          </div>
        )}

        {/* 错误 */}
        {phase.kind === "error" && (
          <div className="result-panel">
            <div className="result-icon error">
              <AlertIcon size={30} />
            </div>
            <h2 className="result-title">卸载失败</h2>
            <p className="result-sub">{phase.message}</p>
            <div className="actions">
              <button className="btn btn-ghost" onClick={quit}>
                关闭
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

export default function AppWithBoundary() {
  return (
    <ErrorBoundary>
      <App />
    </ErrorBoundary>
  );
}
