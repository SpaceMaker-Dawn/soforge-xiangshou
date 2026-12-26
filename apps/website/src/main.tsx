import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'

// 站点配置由 vite.config.ts 构建期从 config/config.yaml 的 web.website 段注入
const site = __SITE_CONFIG__;
document.title = site.siteName;
import App from './App'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
