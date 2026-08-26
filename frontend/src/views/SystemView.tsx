import { useEffect, useRef, useState } from "react";
import { ChevronLeftIcon, GlobeIcon, RefreshIcon } from "../icons";

interface Props {
  url: string;
  onBack: () => void;
}

// 系统视图：应用内全屏加载系统页面（无地址栏、无顶栏）。
// "返回启动器 / 刷新系统" 通过 macOS 菜单栏托盘菜单操作（见 main.go setupSystemTray）。
export default function SystemView({ url, onBack }: Props) {
  const [loaded, setLoaded] = useState(false);
  const [timedOut, setTimedOut] = useState(false);
  const [frameKey, setFrameKey] = useState(0);
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const clearTimer = () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = undefined;
  };

  // 若长时间未加载完成，提示"无法连接"，并提供重试 / 返回
  useEffect(() => {
    clearTimer();
    setLoaded(false);
    setTimedOut(false);
    timerRef.current = setTimeout(() => setTimedOut(true), 10000);
    return clearTimer;
  }, [frameKey]);

  const reload = () => setFrameKey((k) => k + 1);

  return (
    <div className="system-view">
      {!loaded && !timedOut && (
        <div className="sys-loading">
          <span className="spinner" />
          正在进入系统…
        </div>
      )}
      {timedOut && (
        <div className="sys-error">
          <div className="result-icon error" style={{ margin: "0 auto 16px" }}>
            <GlobeIcon size={26} />
          </div>
          <h3>无法连接到系统服务</h3>
          <p className="sys-error-sub">
            请确认系统已在 <code>{url}</code> 运行，然后重试。
          </p>
          <div className="actions" style={{ maxWidth: 320, margin: "18px auto 0" }}>
            <button className="btn btn-primary" onClick={reload}>
              <RefreshIcon size={15} />
              重试
            </button>
            <button className="btn btn-ghost" onClick={onBack}>
              <ChevronLeftIcon size={15} />
              返回启动器
            </button>
          </div>
        </div>
      )}
      {/* key 变化时重新加载 iframe */}
      <div className="sys-frame">
        <iframe
          key={frameKey}
          src={url}
          className="sys-iframe"
          title="系统页面"
          onLoad={() => {
            clearTimer();
            setLoaded(true);
            setTimedOut(false);
          }}
        />
      </div>
    </div>
  );
}
