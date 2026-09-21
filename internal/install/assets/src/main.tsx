import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { setupFitWindow } from './fit-window'
import { initLang } from './i18n'
import { initTheme } from './theme'

// macOS：标记平台类。窗口用隐藏式标题栏（内容铺满窗口、交通灯悬浮在内容上），
// style.css 据此给顶部让出不可见标题栏的空间；Windows/Linux 有原生标题栏外框，不受影响。
if (/Macintosh|Mac OS X/i.test(navigator.userAgent)) {
  document.documentElement.classList.add('platform-mac')
}

// 先应用主题（持久化）与语言（每次跟随系统，防首帧闪色/闪语言），再初始化窗口自适应
initTheme()
initLang()

// 窗口大小跟随页面内容自适应（未超屏收缩贴合、超屏最大化出滚动条）
setupFitWindow()

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
