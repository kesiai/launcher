import type { SystemInfo } from "../../bindings/kesi/launcher";
import { ExternalLinkIcon, GlobeIcon, TrashIcon, WrenchIcon } from "../icons";

interface Props {
  info: SystemInfo;
  onEnter: () => void;
  onEnterOps: () => void;
  onUninstall: () => void;
}

export default function InstalledView({ info, onEnter, onEnterOps, onUninstall }: Props) {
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

      <button className="url-pill url-pill-btn" title="点击在应用内打开系统" onClick={onEnter}>
        <GlobeIcon size={14} />
        <span>{info.url}</span>
        <ExternalLinkIcon size={13} style={{ marginLeft: "auto", opacity: 0.7 }} />
      </button>

      <p className="message-line">
        <ExternalLinkIcon size={15} />
        <span>系统将直接在启动器内打开，无需跳出到浏览器。</span>
      </p>

      <div className="actions">
        <button className="btn btn-primary" onClick={onEnter}>
          <ExternalLinkIcon size={15} />
          打开系统
        </button>
        <button className="btn btn-primary" onClick={onEnterOps} title="进入运维页面">
          <WrenchIcon size={15} />
          打开运维
        </button>
        <button className="btn btn-uninstall" onClick={onUninstall} title="卸载系统" aria-label="卸载系统">
          <TrashIcon size={15} />
        </button>
      </div>
    </>
  );
}
