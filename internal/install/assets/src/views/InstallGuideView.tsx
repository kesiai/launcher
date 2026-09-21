import {type InstallStepStatus} from "../../bindings/kesi/launcher/internal/install";
import {CheckIcon, FolderIcon, InfoIcon, PowerIcon, RocketIcon, XIcon} from "../icons";
import {t} from "../i18n";
import {useMemo} from "react";

interface Props {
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

export default function InstallGuideView({ steps, percent, message, installing, installPath, disableSelectPath = false, onSelectPath, onStart, onQuit }: Props) {
    const current = useMemo(() => steps.find((s) => s.status === "running"), [steps]);

  return (
    <>
      <p className="message-line">
        <InfoIcon size={15} />
        <span>{t("guide.hint")}</span>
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
        <label className="path-label">{t("guide.pathLabel")}</label>
        <div className="path-input-group">
          <input
            type="text"
            className="path-input"
            value={installPath}
            placeholder={t("guide.pathPlaceholder")}
            readOnly
          />
          <button
            className="btn btn-outline"
            onClick={onSelectPath}
            disabled={installing || disableSelectPath}
            title={disableSelectPath ? t("guide.pathLocked") : undefined}
          >
            <FolderIcon size={15} />
            {t("guide.select")}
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
              {t("guide.installing")}
            </>
          ) : (
            <>
              <RocketIcon size={15} />
              {t("guide.start")}
            </>
          )}
        </button>
        <button className="btn btn-ghost" onClick={onQuit} disabled={installing}>
          <PowerIcon size={15} />
          {t("action.quit")}
        </button>
      </div>
    </>
  );
}
