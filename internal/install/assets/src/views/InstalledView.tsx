import type { SystemInfo } from "../../bindings/kesi/launcher/internal/install";
import {
  ExternalLinkIcon,
  GlobeIcon,
  InfoIcon,
  PlayIcon,
  PowerIcon,
  StopIcon,
  TrashIcon,
  WrenchIcon,
} from "../icons";

interface Props {
  info: SystemInfo;
  // 服务运行状态与启停提示（启停由后端按平台顺序执行）
  serviceRunning: boolean;
  // 启停操作进行中（停止可能耗时数分钟），期间禁用按钮防止重复触发
  serviceBusy: boolean;
  serviceHint: string;
  // 便携包（如 darwin .app）没有卸载器，隐藏卸载入口
  disableUninstall: boolean;
  onEnter: () => void;
  onOpenOps: () => void;
  onToggleService: () => void;
  onUninstall: () => void;
  // "退出"按钮与窗口关闭行为一致：弹出确认组件，确认后隐藏到托盘
  // （平台服务保持运行），真正退出走托盘菜单
  onHideToTray: () => void;
}

export default function InstalledView({
  info,
  serviceRunning,
  serviceBusy,
  serviceHint,
  disableUninstall,
  onEnter,
  onOpenOps,
  onToggleService,
  onUninstall,
  onHideToTray,
}: Props) {
  return (
    <>
      <div className="brand-row">
        <div>
          <h2 className="brand-name">{info.name}</h2>
        </div>
        <span className="badge ok">
          <span className="dot" />
          已安装 {info.version}
        </span>
      </div>

      <p className="desc">{info.description}</p>

      {/* 访问地址：均在启动器内独立窗口打开 */}
      <button className="url-pill url-pill-btn" title="点击在应用内打开平台" onClick={onEnter}>
        <GlobeIcon size={14} />
        <span className="url-label">平台地址</span>
        <span className="url-value">{info.url}</span>
        <ExternalLinkIcon size={13} style={{ marginLeft: "auto", opacity: 0.7 }} />
      </button>
      <button className="url-pill url-pill-btn" title="点击在应用内打开运维管理" onClick={onOpenOps}>
        <WrenchIcon size={14} />
        <span className="url-label">运维管理</span>
        <span className="url-value">{info.opsUrl}</span>
        <ExternalLinkIcon size={13} style={{ marginLeft: "auto", opacity: 0.7 }} />
      </button>

      <div className="actions">
        <button className="btn btn-primary" onClick={onEnter}>
          <ExternalLinkIcon size={15} />
          进入平台
        </button>
        <button className="btn btn-ghost" onClick={onOpenOps}>
          <WrenchIcon size={15} />
          运维管理
        </button>
      </div>

      <div className="actions">
        <button className="btn btn-ghost" onClick={onToggleService} disabled={serviceBusy}>
          {serviceRunning ? <StopIcon size={15} /> : <PlayIcon size={15} />}
          {serviceBusy ? "处理中…" : serviceRunning ? "停止服务" : "启动服务"}
        </button>
        <button className="btn btn-ghost" onClick={onHideToTray}>
          <PowerIcon size={15} />
          退出
        </button>
        {!disableUninstall && (
          <button
            className="btn btn-icon-danger"
            title="卸载系统"
            aria-label="卸载系统"
            onClick={onUninstall}
          >
            <TrashIcon size={16} />
          </button>
        )}
      </div>

      {serviceHint && <p className="svc-hint">{serviceHint}</p>}

      <p className="close-hint">
        <InfoIcon size={14} />
        <span>点击窗口右上角关闭按钮仅关闭窗口，不会停止平台服务；可在系统托盘中重新打开。</span>
      </p>
    </>
  );
}
