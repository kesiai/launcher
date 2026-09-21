import { Component, useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Events } from "@wailsio/runtime";
import {
  LauncherService,
  type UninstallStepStatus,
  type UninstallProgress,
  type UninstallResult,
} from "../bindings/kesi/launcher/internal/uninstall";
import { getLang, setLang, t, type Lang } from "./i18n";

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
          <h2>{t("app.renderError")}</h2>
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
  | { kind: "confirm"; installPath: string; steps: UninstallStepStatus[] }
  | { kind: "uninstalling"; steps: UninstallStepStatus[]; percent: number; message: string }
  | { kind: "done"; result: UninstallResult }
  | { kind: "error"; message: string };

function errMsg(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return t("app.errUnknown");
}

// ---- 主组件 ----

function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const phaseRef = useRef(phase);
  phaseRef.current = phase;

  // 语言：中文 / 英文，默认跟随系统，选择持久化到 localStorage（kesi.lang），
  // 由 src/i18n.ts 维护模块态 + 本 state 镜像触发重渲染；切换同时调 SetLocale
  // 同步后端下发文案（步骤标题/进度/结果消息）与窗口标题。
  const [lang, setLangState] = useState<Lang>(() => getLang());
  const changeLang = useCallback((next: Lang) => {
    setLang(next);
    setLangState(next);
    void LauncherService.SetLocale(next)
      .then(() => LauncherService.GetSteps())
      .then((steps) => {
        // 重新拉取步骤列表（启动时加载的标题还是旧语言）。仅确认页更新：
        // 卸载进行中的步骤状态/进度由事件流维护（服务层每次事件都按当前
        // 语言重译标题），下一个事件自然跟随新语言。
        setPhase((prev) => (prev.kind === "confirm" && steps ? { ...prev, steps } : prev));
      })
      .catch(console.error);
  }, []);

  // 启动时读取安装路径 + 步骤列表。
  // 先同步语言再发其它请求：后端下发的文案（步骤标题/进度/结果消息）
  // 由 Go 侧 pkg/i18n 按当前语言输出。失败不阻断（后端保持默认中文）。
  useEffect(() => {
    LauncherService.SetLocale(getLang())
      .catch(() => {
        // 忽略：仅影响后端文案语言
      })
      .then(() => Promise.all([LauncherService.GetInstallPath(), LauncherService.GetSteps()]))
      .then(([path, steps]) =>
        setPhase({
          kind: "confirm",
          installPath: path,
          steps: steps ?? [],
        })
      )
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
    setPhase((prev) =>
      prev.kind === "confirm"
        ? {
            kind: "uninstalling",
            steps: prev.steps,
            percent: 0,
            message: t("app.preparing"),
          }
        : prev
    );
    try {
      const result = await LauncherService.UninstallSystem();
      setPhase({ kind: "done", result });
    } catch (e) {
      setPhase({ kind: "error", message: errMsg(e) });
    }
  }, []);

  // 退出
  const quit = useCallback(() => {
    void LauncherService.QuitApp();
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
            <div className="brand-name">{t("app.brandName")}</div>
            <div className="brand-sub">{t("app.brandSub")}</div>
          </div>
          {/* 语言切换（中文 / EN）：切换即时生效并持久化，同时同步后端下发文案 */}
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

        {/* 加载中 */}
        {phase.kind === "loading" && (
          <div className="splash">
            <div className="splash-text">
              <span className="spinner" />
              {t("app.loading")}
            </div>
          </div>
        )}

        {/* 确认卸载 */}
        {phase.kind === "confirm" && (
          <>
            <p className="desc">{t("confirm.desc")}</p>
            <ul className="steps">
              {phase.steps.map((s) => (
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
              <span className="path-label">{t("confirm.pathLabel")}</span>
              <code className="path-value">{phase.installPath}</code>
            </div>
            <div className="actions">
              <button className="btn btn-danger" onClick={() => void startUninstall()}>
                <TrashIcon size={15} />
                {t("confirm.start")}
              </button>
              <button className="btn btn-ghost" onClick={quit}>
                {t("confirm.cancel")}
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
            <h2 className="result-title">{t("done.title")}</h2>
            <p className="result-sub">{phase.result.message || t("done.fallback")}</p>
            <div className="actions">
              <button className="btn btn-primary" onClick={quit}>
                {t("done.close")}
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
            <h2 className="result-title">{t("error.title")}</h2>
            <p className="result-sub">{phase.message}</p>
            <div className="actions">
              <button className="btn btn-ghost" onClick={quit}>
                {t("error.close")}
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
