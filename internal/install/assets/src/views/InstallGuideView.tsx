import {type InstallStepStatus, type SystemInfo} from "../../bindings/kesi/launcher/internal/install";
import {CheckIcon, FolderIcon, InfoIcon, PowerIcon, RocketIcon, XIcon} from "../icons";
import {useMemo} from "react";

interface Props {
  info: SystemInfo;
  steps: InstallStepStatus[];
  percent: number;
  message: string;
  installing: boolean;
  installPath: string;
  // 是否禁用手动选择安装路径（路径仍显示，仅不可改）
  disableSelectPath?: boolean;
  onSelectPath: () => void;
  onStart: () => void;
  onQuit: () => void;
}

export function StepIcon({ status }: { status: string }) {
  if (status === "done") return <CheckIcon size={12} />;
  if (status === "error") return <XIcon size={12} />;
  if (status === "running") return <span className="spinner" style={{ width: 11, height: 11 }} />;
  return <span style={{ width: 7, height: 7, borderRadius: "50%", background: "currentColor" }} />;
}

export default function InstallGuideView({ info, steps, percent, message, installing, installPath, disableSelectPath = false, onSelectPath, onStart, onQuit }: Props) {
    const current = useMemo(() => steps.find((s) => s.status === "running"), [steps]);

  return (
    <>
      <div className="brand-row">
        <div>
          <h2 className="brand-name">{info.name}</h2>
        </div>
        <span className="badge warn">
          <span className="dot" />
          未安装
        </span>
      </div>

      <p className="desc">{info.description}</p>
      <p className="message-line">
        <InfoIcon size={15} />
        <span>检测到系统尚未安装，点击下方按钮开始安装。</span>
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

      <div className="path-selector">
        <label className="path-label">安装路径</label>
        <div className="path-input-group">
          <input
            type="text"
            className="path-input"
            value={installPath}
            placeholder="请选择安装目录..."
            readOnly
          />
          <button
            className="btn btn-outline"
            onClick={onSelectPath}
            disabled={installing || disableSelectPath}
            title={disableSelectPath ? "当前安装方式使用默认路径，不可修改" : undefined}
          >
            <FolderIcon size={15} />
            选择
          </button>
        </div>
      </div>

      {installing && (
        <div className="progress-wrap">
          <div className="progress-meta">
            <span>{current ? current.title : message}</span>
            <b>{percent}%</b>
          </div>
          <div className="progress-track">
            <div className="progress-bar" style={{ width: `${percent}%` }} />
          </div>
        </div>
      )}

      <div className="actions">
        <button className="btn btn-primary" onClick={onStart} disabled={installing}>
          {installing ? (
            <>
              <span className="spinner" style={{ width: 13, height: 13 }} />
              安装中…
            </>
          ) : (
            <>
              <RocketIcon size={15} />
              开始安装
            </>
          )}
        </button>
        <button className="btn btn-ghost" onClick={onQuit} disabled={installing}>
          <PowerIcon size={15} />
          退出
        </button>
      </div>
    </>
  );
}
