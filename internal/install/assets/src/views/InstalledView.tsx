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
import { t } from "../i18n";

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
      {/* 访问地址：均在启动器内独立窗口打开 */}
      <button className="url-pill url-pill-btn" title={t("installed.openPlatformTip")} onClick={onEnter}>
        <GlobeIcon size={14} />
        <span className="url-label">{t("installed.platformUrl")}</span>
        <span className="url-value">{info.url}</span>
        <ExternalLinkIcon size={13} style={{ marginLeft: "auto", opacity: 0.7 }} />
      </button>
      <button className="url-pill url-pill-btn" title={t("installed.openOpsTip")} onClick={onOpenOps}>
        <WrenchIcon size={14} />
        <span className="url-label">{t("installed.ops")}</span>
        <span className="url-value">{info.opsUrl}</span>
        <ExternalLinkIcon size={13} style={{ marginLeft: "auto", opacity: 0.7 }} />
      </button>

      <div className="actions">
        <button className="btn btn-primary" onClick={onEnter}>
          <ExternalLinkIcon size={15} />
          {t("installed.enter")}
        </button>
        <button className="btn btn-ghost" onClick={onOpenOps}>
          <WrenchIcon size={15} />
          {t("installed.ops")}
        </button>
      </div>

      <div className="actions">
        <button className="btn btn-ghost" onClick={onToggleService} disabled={serviceBusy}>
          {serviceRunning ? <StopIcon size={15} /> : <PlayIcon size={15} />}
          {serviceBusy ? t("installed.busy") : serviceRunning ? t("installed.stopService") : t("installed.startService")}
        </button>
        <button className="btn btn-ghost" onClick={onHideToTray}>
          <PowerIcon size={15} />
          {t("action.quit")}
        </button>
        {!disableUninstall && (
          <button
            className="btn btn-icon-danger"
            title={t("installed.uninstall")}
            aria-label={t("installed.uninstall")}
            onClick={onUninstall}
          >
            <TrashIcon size={16} />
          </button>
        )}
      </div>

      {serviceHint && <p className="svc-hint">{serviceHint}</p>}

      <p className="close-hint">
        <InfoIcon size={14} />
        <span>{t("installed.closeHint")}</span>
      </p>
    </>
  );
}
