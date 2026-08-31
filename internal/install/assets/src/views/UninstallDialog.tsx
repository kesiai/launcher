import type { InstallStepStatus } from "../../bindings/kesi/launcher/internal/install";
import { AlertIcon } from "../icons";
import { StepIcon } from "./InstallGuideView";

interface Props {
  running: boolean;
  keepData: boolean;
  onKeepDataChange: (v: boolean) => void;
  steps: InstallStepStatus[];
  percent: number;
  message: string;
  onCancel: () => void;
  onConfirm: () => void;
}

// 卸载确认 / 卸载进度弹窗。
// 确认阶段：勾选"是否同时删除系统数据"；运行阶段：展示步骤与进度。
export default function UninstallDialog({
  running,
  keepData,
  onKeepDataChange,
  steps,
  percent,
  message,
  onCancel,
  onConfirm,
}: Props) {
  return (
    <div className="modal-overlay">
      <div className="modal">
        <h3 className="modal-title">
          <AlertIcon size={18} style={{ color: "var(--error)" }} />
          {running ? "正在卸载系统…" : "卸载系统"}
        </h3>

        {running ? (
          <>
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
            <div className="progress-wrap">
              <div className="progress-meta">
                <span>{message}</span>
                <b>{percent}%</b>
              </div>
              <div className="progress-track">
                <div className="progress-bar" style={{ width: `${percent}%` }} />
              </div>
            </div>
          </>
        ) : (
          <>
            <p className="modal-body">
              确定要卸载系统吗？卸载后需要重新安装才能使用。
            </p>
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={keepData}
                onChange={(e) => onKeepDataChange(e.target.checked)}
              />
              <span>
                同时删除系统数据
                <em className="checkbox-hint">（勾选后用户数据将不可恢复）</em>
              </span>
            </label>
            <div className="modal-actions">
              <button className="btn btn-ghost" onClick={onCancel}>
                取消
              </button>
              <button className="btn btn-danger" onClick={onConfirm}>
                确认卸载
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
