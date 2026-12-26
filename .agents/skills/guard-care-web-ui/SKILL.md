---
name: guard-care-web-ui
description: >-
  guard-care Web 端（apps/admin-web 运营后台、apps/website 官网/H5 官网）的工程与 UI 细则：
  React 19 + Vite + TS 全家桶、自研 UI 库 soforge-design（npm i soforge-design）的安装、
  入口装配（ThemeProvider / MessageProvider / SoMessageHost / LocaleProvider）、组件选用与禁止事项、
  主题 token、配置只读 config/config.yaml 的 web 段、api-client、金额/时间/文案合规与验收。
  新增页面、改样式或引入依赖前使用；不用于 Android 或小程序。
---

# 守伴 Web 端 · React + soforge-design 工程要求

权威来源：`docs/守伴-项目架构文档.md` §4/§7、`docs/Monorepo工程指南.md` §2.3、`docs/工程规范与约定.md` §6。冲突先改文档。

## 1. 技术栈与边界

- 应用：`apps/admin-web`（运营/客服/财务/管理员）、`apps/website`（官网 + H5 官网，响应式一套代码）。
- React 19 + Vite + TypeScript + React Router；请求走 `@guard-care/api-client`（`fetch` 封装，首版不加重量级状态库，需要缓存再评估 TanStack Query）。
- 共享代码只从 `@guard-care/contracts`、`@guard-care/domain-rules`、`@guard-care/api-client` 导入；禁止 `../../packages/...` 相对路径、禁止跨 app import。
- **路由组织（Vue 3 / vue-router 风格）**：集中路由表 `src/router/routes.tsx`（嵌套 `children`、`index`、`redirect`、`name`、`handle.meta`：`title`/`requiresAuth`/`menu`）；`src/router/index.tsx` 用 `createBrowserRouter` 装配并注册全局守卫组件（未登录→`/login?redirect=`、`mustChangePassword`→`/change-password`、已登录访问公开页→`/overview`、标题同步）；布局壳在 `src/layouts/`（`<Outlet/>`），页面在 `src/pages/<域>/`，页面板块组件在同级 `components/`；页面文件只做数据/状态编排与板块组合，**禁止单文件写完整个路由界面**。
- 不在 Web 端直连模型/引擎/数据库；不经 Web 端保存密钥。

## 2. UI 库：只允许 `soforge-design`

- 安装：`npm i soforge-design`（当前 0.3.x；根 workspace 或 app 依赖）。**不得**引入 Ant Design、MUI、Chakra、shadcn 等第二套组件库；**不得**在 app 内复制通用按钮/表格/弹窗再自养一套。
- 入口（`src/main.tsx`）：
  ```tsx
  import 'soforge-design/styles.css'; // 必要时再加 soforge-design/tokens.css
  import { ThemeProvider, MessageProvider, SoMessageHost, LocaleProvider, zhCN } from 'soforge-design';

  <ThemeProvider theme="daylight" mode="light">
    <LocaleProvider locale={zhCN}>
      <MessageProvider>
        <App />
        <SoMessageHost />
      </MessageProvider>
    </LocaleProvider>
  </ThemeProvider>
  ```
- 组件一律从 `soforge-design` 具名导入：`SoButton`、`SoInput`、`SoTextarea`、`SoSelect`、`SoDatePicker`、`SoCheckbox`、`SoCheckboxGroup`、`SoRadio`、`SoSwitch`、`SoSegmented`、`SoTable`、`SoPagination`、`SoCard`、`SoTag`、`SoBadge`、`SoAlert`、`SoModal`、`SoDrawer`、`SoDropdown`、`SoPopconfirm`、`SoTooltip`、`SoTabs`、`SoSteps`、`SoTimeline`、`SoDescriptions`、`SoProgress`、`SoResult`、`SoEmpty`、`SoSkeleton`、`SoSpin`、`SoSpace`、`SoDivider`、`SoCollapse`、`SoMenu`、`SoBreadcrumb`、`SoAvatar`、`SoMobileNav`、`SoField` 等；图标走 `SoIconProvider`/`setIconRegistry`；提示用 `message`/`useMessage`，不自己写 toast。
- 表单：用 `SoField` + `useSoField` 或受控组件组合；校验优先复用 `@guard-care/contracts` 的 Zod schema；服务端永远再校验。
- 主题：首版 `theme="daylight"`；品牌色用 `createTheme({ name, extends: 'daylight', colors: { primary: '#0E6B5C' } })` 传入 `ThemeProvider` 的 `themes`，或覆写 `--so-*` 变量；不改 `node_modules` 源码，不绕开 `@layer` 顺序硬覆盖组件样式。
- 样式：允许 app 级 CSS 只写布局壳（sidebar、栅格、页面背景、官网营销版块排版）；颜色/字号/圆角优先用 `--so-*` token；不维护第二套 `design-tokens` 包。
- 新增通用组件判断：只在本 app 用且明显是业务组合 → 放 app `src/components`；跨 app 可复用或属于基础交互 → 应提给 `soforge-design`，不在 app 内复制。

## 3. 配置与构建

- 配置唯一来源 `config/config.yaml`：`web.admin.*`（`appName`、`baseUrl`、`apiBaseUrl`、`defaultCountyId`）与 `web.website.*`（`siteName`、`baseUrl`、`apiBaseUrl`、`contactPhone`、`appDownloadUrl`），本机覆盖写 `config/config.local.yaml`。
- `vite.config.ts` 在构建期读取 `../../config/config.yaml`（合并 `config.local.yaml`）并把对应段映射为 `import.meta.env.VITE_*`（如 `VITE_API_BASE_URL`）；不新建 `config/web/` 目录，不在 app 内另放 `.env` 作为配置源。
- 开发端口：admin `5173`、website `5175`；`/api` 代理到 `http://localhost:8080`；`allowedOrigins` 已在 `config.yaml` 的 `web.allowedOrigins` 登记。
- 命令：根 `npm install` → `npm run build:packages` → `npm run build:web` → `npm run test:rules`；dev：`npm run dev:admin` / `npm run dev:website`。

## 4. 数据与交互约定

- 响应统一 `{code,message,body}`：`code===0` 取 `body`；错误用错误码映射中文文案，不直接展示后端原始报错；`401` 刷新/登出。
- 时间：只接受毫秒数字，展示层统一按 `Asia/Shanghai` 格式化；禁止 `new Date(字符串)` 猜时区；稀缺场景用 `domain-rules` 的格式化工具。
- 金额：整数分，展示转元保留两位；输入转分用整数运算，禁用浮点。
- 状态与文案：订单状态、错误码文案集中在一处映射；医疗合规禁词（治疗、疗效、包好、包挂号、专家号保底、替代医生）不出现在页面与官网营销文案；官网价格与服务说明从服务端配置/价目表读取，不硬编码承诺。
- 敏感信息：患者姓名/手机号/证件号按需脱敏展示；导出/打印需二次确认；不在 `localStorage` 存 token 以外敏感信息。
- 操作者身份展示：订单时间线、审计日志、敏感访问日志按 `actorType`/`actorId`/`actorName` 展示；`SYSTEM` 显示为「系统 · {actorName}」（如「系统 · 系统超时」），不得显示为员工/账号；`actorName` 是写入时快照，不按当前账号名重算；审计日志支持按 `actorType` 过滤。

## 5. 验收（DoD）

- [ ] 无第二套 UI 库；组件来自 `soforge-design`；入口已挂 `ThemeProvider`/`MessageProvider`/`SoMessageHost`
- [ ] 配置只从 `config.yaml`/`config.local.yaml` 注入；无硬编码 API 地址/县区 ID
- [ ] 类型与构建通过：`npm run build:web`（或 `npm -w apps/<app> run build`）；`tsc --noEmit` 无错
- [ ] 关键页面走查：键盘可达、焦点可见、空态/加载/错误态齐全、窄屏 H5 不溢出（官网）
- [ ] 路由按集中路由表 + 嵌套布局 + 全局守卫组织；页面级与页面板块组件分离，无单文件整路由实现
- [ ] 合规文案与金额/时间格式抽检通过；变更同步 `docs/`
