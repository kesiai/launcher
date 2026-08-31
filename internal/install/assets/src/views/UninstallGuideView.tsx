import type { InstallStepStatus, SystemInfo } from "../../bindings/kesi/launcher/internal/install";
import { AlertIcon, CheckIcon, PowerIcon, TrashIcon, XIcon } from "../icons";

interface Props {
  info: SystemInfo;
  steps: InstallStepStatus[];
  percent: number;
  message: string;
  uninstalling: boolean;
  onConfirm: () => void;
  onQuit: () => void;
}

function StepIcon({ status }: { status: string }) {
  if (status === "done") return <CheckIcon size={12} />;
  if (status === "error") return <XIcon size={12} />;
  if (status === "running") return <span className="spinner" style={{ width: 11, height: 11 }} />;
  return <span style={{ width: 7, height: 7, borderRadius: "50%", background: "currentColor" }} />;
}

export default function UninstallGuideView({ info, steps, percent, message, uninstalling, onConfirm, onQuit }: Props) {
  const current = steps.find((s) => s.status === "running");

  return (
    <>
      <div className="brand-row">
        <div>
          <h2 className="brand-name">{info.name}</h2>
        </div>
        <span className="badge warn">
          <span className="dot" />
          卸载
        </span>
      </div>

      <p className="desc">此操作将停止所有服务并删除安装目录，完成后不可恢复。</p>

      <p className="message-line">
        <AlertIcon size={15} />
        <span>请确认您已备份重要数据，卸载后数据将无法恢复。</span>
      </p>

      <ul className="steps">
        {steps.map((s) => (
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

      {uninstalling && (
        <div className="progress-wrap">
          <div className="progress-meta">
            <span>{current ? current.title : message}</span>
            <b>{percent}%</b>
          </div>
          <div className="progress-track">
            <div className="progress-bar progress-bar-danger" style={{ width: `${percent}%` }} />
          </div>
        </div>
      )}

      <div className="actions">
        <button className="btn btn-danger" onClick={onConfirm} disabled={uninstalling}>
          {uninstalling ? (
            <>
              <span className="spinner" style={{ width: 13, height: 13 }} />
              卸载中…
            </>
          ) : (
            <>
              <TrashIcon size={15} />
              确认卸载
            </>
          )}
        </button>
        <button className="btn btn-ghost" onClick={onQuit} disabled={uninstalling}>
          <PowerIcon size={15} />
          {uninstalling ? "请等待" : "取消"}
        </button>
      </div>
    </>
  );
}
