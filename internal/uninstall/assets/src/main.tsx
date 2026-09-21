import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../bindings/github.com/wailsapp/wails/v3/internal/eventcreate";
import App from "./App";
import { setupFitWindow } from "./fit-window";
import { initLang } from "./i18n";
import { initTheme } from "./theme";

// 先应用系统主题与系统语言（防首帧闪暗色/闪中文），再初始化窗口自适应
initTheme();
initLang();

// 窗口大小跟随页面内容自适应（未超屏收缩贴合、超屏最大化出滚动条）
setupFitWindow();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
