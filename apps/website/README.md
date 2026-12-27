# @guard-care/website（官网 / H5 官网）

守伴官网 / H5 官网第一版：React 19 + Vite + TS + React Router + `soforge-design`，一源双端（桌面 1280 / 手机 H5 390），页面按 `design/website/index.html` 还原，设计稿顶部的预览 demo-bar 与手机外框不进真实站点。

## 运行与构建

- 开发：`npm run dev:website`（:5175，`/api` 代理到 `:8080`；被占用可 `npm run dev -w @guard-care/website -- --port 5176`）
- 构建：`npm run build:website`；类型检查：`npm run typecheck -w @guard-care/website`
- 依赖与版本统一由仓库根管理（共用根 `node_modules` 与 `package-lock.json`），本目录不建独立 `node_modules`/锁文件/tsconfig 基线。

## 配置

构建期由 `vite.config.ts` 读取仓库根 `config/config.yaml` 的 `web.website` 段（存在 `config.local.yaml` 则深度合并），注入 `__SITE_CONFIG__`：

| 字段 | 用途 |
|---|---|
| `siteName` | 文档标题后缀（`src/router/RouteGuard.tsx`） |
| `contactPhone` | 导航 / 页脚 / 合作申请 / 下单方式弹窗 / 合规文书正文中的客服电话与 `tel:` 链接 |
| `appDownloadUrl` | 下单方式弹窗「下载 App」跳转地址（为空时提示即将开放） |
| `apiBaseUrl` / `env` | 预留（首版页面不请求后端接口；dev 下走同源 `/api` 代理） |

## 路由与页面结构

- `src/router/routes.tsx`：集中路由表（`RouteGuard` 全局守卫 + `SiteLayout` 嵌套布局 + 首页 index），第一版为单页 + 锚点（`#services` `#flow` `#price` `#boundary` `#trust` `#partner` `#faq`），`*` 重定向回首页；后续子页在同一路由表扩展。
- `src/router/RouteGuard.tsx`：同步 `document.title` 与 `meta description`；锚点深链（如 `/#price`）平滑滚动到版块。
- `src/layouts/SiteLayout.tsx`：内联 SVG 图标雪碧图 + 吸顶导航 + `<Outlet/>` + 页脚 + 全局弹窗（下单方式 / 合规文书），浮层状态在 `src/stores/siteUi.tsx`。
- `src/pages/home/HomePage.tsx`：按设计稿版块顺序组合 `components/` 下各版块（Hero+值守牌、数字带、服务 tabs、四站流程、价格公示、边界、合规保障、合作申请、FAQ）；`ServicePanel`、`SignBoard`、`PartnerForm` 为板块子组件。
- `src/content/`：静态内容模块（`site.ts` 文案/统计/流程/边界/保障/合作/页脚，`services.ts` 四项服务与价格公示/加价退款规则，`faq.ts`，`legal.ts` 四份合规文书）。
- `src/styles/site.css`：设计稿版式与 `--teal/--ink/--amber/...` 设计变量；交互控件使用 `soforge-design`（`SoButton`、`SoInput`、`SoSelect`、`SoTextarea`、`SoField`、`SoModal`、`SoTag`、`message`），入口装配 `ThemeProvider(createTheme 品牌色 #0E6B5C) + LocaleProvider + MessageProvider + SoMessageHost` 与 admin-web 同构。

## 3D 交互场景（three.js r188）

按 `design/website/index.html` 与 `docs/品牌与动效规范.md` §8 落地三处深墨 3D 视窗，依赖 `three@^0.188.0`（`@types/three` 为 devDependency，版本与 admin-web 一致，根锁文件统一维护）：

| 场景 | 挂载组件 | 场景模块 | 交互 |
|---|---|---|---|
| 首屏值守牌灯窗「守夜灯 · 同轨」 | `components/scenes/LampStage3D.tsx`（由 `SignBoard` 嵌入） | `lampScene.ts` | 指针视差；横向拖拽旋转（`touch-action: pan-y`）；点击 / 回车「点亮」→ 灯芯增亮 + 三层脉冲环 + 同行星加速，3.2s 后自动复原并切换提示文案 |
| 四站流程「同轨导视」 | `components/scenes/FlowBoard3D.tsx`（由 `FlowSection` 嵌入） | `flowScene.ts` | 滚动进度把灯车从第 1 站推到第 4 站；悬停 / 聚焦 / 点按流程卡片或直接点按 3D 站点灯标固定站点（再点取消）；`←/→` 切站；横向拖拽旋转视角、双击回正；编号牌按三维投影跟随，HUD 读数与卡片高亮由 `FlowSection` 统一维护 |
| 边界板块「守夜穹顶 · 边界窗」 | `components/scenes/DomeWindow3D.tsx`（由 `BoundarySection` 嵌入） | `domeScene.ts` | 悬停 / 聚焦「我们做的」→ 护盾弧与穹顶提亮；悬停 / 聚焦「我们不做的」→ 穹顶收紧变暗、红色边界虚线环亮起；读数与三维状态同步；拖拽旋转 + 指针视差 |

- 公共工具在 `components/scenes/sceneKit.ts`（色板、光晕纹理、伞骨穹顶、轨道 / 星尘粒子、指针绑定、rAF 循环、尺寸同步、资源释放）与 `sceneEnv.ts`（WebGL / reduced-motion 探测）；`three` 只被三个场景模块引用，经 `import("./lampScene" | "./flowScene" | "./domeScene")` 动态加载，构建产物拆为共享 `sceneKit` chunk（约 572 kB / gzip 141 kB）与三个 3–5 kB 的场景 chunk，不进首屏入口包。
- 工程口径：每个场景独立 rAF，`IntersectionObserver` 不可见或 `visibilitychange` 隐藏即停；`devicePixelRatio ≤ 2`、`powerPreference: "low-power"`；`ResizeObserver` 同步尺寸与相机纵横比（桌面 ↔ H5 390 断点自动重排）；无 WebGL / 初始化失败 → `.gl-off` 显示 CSS 静态灯晕并隐藏不可用操作提示（不加载 three chunk）；`prefers-reduced-motion: reduce` → 只渲染一帧静态画面（边界窗状态切换仍即时生效）；组件卸载时释放渲染器、几何体、材质、纹理与事件监听。
- 无障碍：三块视窗 `tabindex="0"` + `role="img"` + `aria-label` 说明交互方式；画布 `aria-hidden` 且不接收指针事件，指针事件绑在视窗容器；流程卡片可聚焦、`Enter/Space` 固定站点。

## 第一版边界

- 页面不请求后端接口：价格 / FAQ / 服务说明为 `src/content/` 静态模块（公示价沿用 `design/website/index.html` 的 `v2026.12` 口径；与 `cmd/seed` 演示价目存在差异，后端公开价目接口上线后再切换统一）。
- 合作申请表单为前端校验 + 占位提交（成功态仅展示确认信息，不落库、不新增表/迁移/后端接口）。
- 官网不直接收款下单：所有下单入口引导到委托人 App / 微信小程序 / 县站客服（电话来自配置）。
- 页脚未放「员工入口」（站点配置未暴露 admin-web 地址，避免硬编码）。
- 合规文书正文中的客服电话来自 `__SITE_CONFIG__.contactPhone`；文案禁用词（治疗、疗效、包好、包挂号、专家号保底、替代医生）0 命中。
