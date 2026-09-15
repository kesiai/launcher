import type { SystemInfo } from "../../bindings/kesi/launcher/internal/install";
import { AlertIcon, CheckIcon, ExternalLinkIcon } from "../icons";

interface Props {
  tone: "success" | "error";
  title: string;
  sub: string;
  info: SystemInfo | null;
  version?: string;
  actions: { label: string; icon?: React.ReactNode; onClick: () => void; primary?: boolean }[];
}

export default function ResultView({ tone, title, sub, info, version, actions }: Props) {
  return (
    <div className="result-panel">
      {/* 已安装版本号放在右上角 */}
      {tone === "success" && version && (
        <div className="result-top-row">
          <span className="version-chip">v{version}</span>
        </div>
      )}

      <div className={`result-icon ${tone}`}>
        {tone === "success" ? <CheckIcon size={30} /> : <AlertIcon size={30} />}
      </div>

      <h2 className="result-title">{title}</h2>
      <p className="result-sub">{sub}</p>

      {tone === "success" && info && (
        <div className="url-pill" style={{ textAlign: "left", justifyContent: "flex-start" }} title={info.url}>
          <ExternalLinkIcon size={14} />
          <span>{info.url}</span>
        </div>
      )}

      <div className="actions">
        {actions.map((a, i) =>
          a.primary ? (
            <button key={i} className="btn btn-primary" onClick={a.onClick}>
              {a.icon}
              {a.label}
            </button>
          ) : (
            <button key={i} className="btn btn-ghost" onClick={a.onClick}>
              {a.icon}
              {a.label}
            </button>
          )
        )}
      </div>
    </div>
  );
}
