import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { setupFitWindow } from './fit-window'

// 窗口大小跟随页面内容自适应（未超屏收缩贴合、超屏最大化出滚动条）
setupFitWindow()

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
