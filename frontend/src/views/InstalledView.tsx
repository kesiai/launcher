import type { SystemInfo } from "../../bindings/kesi/launcher";
import { ExternalLinkIcon, GlobeIcon, PowerIcon, RefreshIcon } from "../icons";

interface Props {
  info: SystemInfo;
  opened: boolean;
  onOpen: () => void;
  onRecheck: () => void;
  onQuit: () => void;
}

export default function InstalledView({ info, opened, onOpen, onRecheck, onQuit }: Props) {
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

      <div className="url-pill" title={info.url}>
        <GlobeIcon size={14} />
        <span>{info.url}</span>
      </div>

      <p className="message-line">
        <ExternalLinkIcon size={15} />
        <span>
          {opened
            ? "系统已在默认浏览器中打开，如有需要可再次打开。"
            : "正在打开系统页面…"}
        </span>
      </p>

      <div className="actions">
        <button className="btn btn-primary" onClick={onOpen} disabled={!opened}>
          <ExternalLinkIcon size={15} />
          打开系统
        </button>
        <button className="btn btn-ghost" onClick={onRecheck}>
          <RefreshIcon size={15} />
          重新检查
        </button>
        <button className="btn btn-ghost" onClick={onQuit}>
          <PowerIcon size={15} />
          退出
        </button>
      </div>
    </>
  );
}
