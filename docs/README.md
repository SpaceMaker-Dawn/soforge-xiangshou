# guard-care 文档索引

> 软件名称：**守伴**（GuardCare） · 项目名称：**乡守 · 县域就医陪护服务平台**
> 本目录是 guard-care 的唯一权威文档源；文档与代码冲突时，以文档为准，先改文档再改代码。
> **当前状态：文档已按最新口径定稿（2026-12-26：补齐 admin 认证端点、`20xxx` 错误码、`refresh_tokens`、操作者身份与 `cmd/bootstrap` 初始化、Web 路由组织约定、订单工作台/人工派单实现口径、认证加固口径）；已获授权实施两批切片：① 认证闭环（`health` + `iam` + `audit` + `analytics` + `admin-web` 后台壳）；② 订单工作台与人工派单（`order` + `caregiver` 资格校验 + `admin-web` 订单/派单页 + `cmd/seed` 演示数据）。均已通过构建/单测/冒烟；③ 安卓 Kotlin 客户端（`apps/customer-android` 委托人端 + `apps/caregiver-android` 接单端 + `packages/android/{core,designsystem,data}`）按 `design/client`、`design/caregiver` 美术样式还原，首版走演示模式（`android.demoMode=true`）跑通完整业务闭环；④ 安卓运营客服端 `apps/ops-android` 按 `design/console/ops.html` 还原（登录+MFA/找回密码/待派调度台+指派弹层/订单时间线/值班消息/事故上报/我的与权限范围），远程仓库对接已上线的 `/api/v1/admin/*`，默认同样走演示模式。2026-12-26 已落码 P0 切片（运营后台邮箱登录、`GET /api/v1/meta/config`、委托人端认证/报价/订单核心、`POST /api/v1/admin/orders/:id/incidents`；已通过 go build/vet/test 与前端构建/单测，真实 PG/Redis 联调未执行）；`/caregiver/*`、miniapp、支付 / 结算 / 事故工单处理 / 价目表管理等待后续迭代。**

## 1. 阅读顺序

| 顺序 | 文档 | 内容 |
|---|---|---|
| 1 | [守伴-项目架构文档.md](./守伴-项目架构文档.md) | **v3.0**：业务、合规、总体架构、6 个 UI 工程、模块边界、Casbin 权限、config 配置、ADR、路线图 |
| 2 | [工程规范与约定.md](./工程规范与约定.md) | 强制约定：ULID、毫秒时间戳、`{code,message,body}`、错误码、金额、软删除、分页、幂等、Casbin、端技术边界、DoD |
| 3 | [后端DDD架构.md](./后端DDD架构.md) | Go（Gin + GORM + Redis + RustFS + PostgreSQL）四层 DDD、模块划分、BaseModel、Casbin 接入、config 加载、Outbox、测试 |
| 4 | [Monorepo工程指南.md](./Monorepo工程指南.md) | **v2.1**：目录、npm workspaces、Gradle 共享模块、`config/` 两份 yaml、命令、CI、新增清单 |
| 5 | [数据库设计.md](./数据库设计.md) | PostgreSQL 表结构、`casbin_rule`、索引、账本、outbox、保留期限、加密字段 |
| 6 | [API契约与接口清单.md](./API契约与接口清单.md) | `/api/v1` 端点、渠道、Casbin 权限矩阵、请求/响应示例、幂等、回调；含 2026-12-26 缺口登记 |
| 6.1 | [接口覆盖与补全计划.md](./接口覆盖与补全计划.md) | 2026-12-26 留档：逐端接口缺口台账、文档漂移、P0–P2 补全计划、支付对接方案（运营端可视化配置 + 微信/支付宝 SDK）与待确认问题 |
| 7 | [竞品与市场格局.md](./竞品与市场格局.md) | **v1.0（2026-12-25 快照）**：需求读数、四层竞品、直接对标、价格锚点、政策与支付方、空位与风险、本地验证动作（支撑定位与定价） |

设计稿与配置样例：

- `design/index.html`：**五端 UI 设计稿总览**（可交互 HTML 原型入口；`design/console` 运营工作台、`design/client` 委托人端、`design/caregiver` 陪护接单端、`design/website` 官网 / H5、`design/miniapp` 微信小程序；说明见 `design/README.md`）
- `design/brand/index.html`：**品牌与动效规范**（品牌标「同轨守夜灯」与四变体、登录页 3D 场景「守夜穹顶」静态示意、加载动效「守夜灯点亮」6 态、守夜屏保全屏预览）；权威口径见 [品牌与动效规范.md](./品牌与动效规范.md)，SVG 资源在 `design/assets/logo/`
- `design/守伴-系统架构图.dio`：draw.io 源文件（3 页：总体架构 / Monorepo 工程结构 / 订单状态机与请求链路）
- `design/守伴-系统架构图.html`：早期 HTML 预览（以 `.dio` 与本目录文档为准）
- `config/README.md`：项目级配置说明（`config.yaml`/`config.local.yaml` + `casbin/`）
- `.agents/skills/`：代理协作规则（项目管理、后端、Web+soforge-design、Android、小程序、发布打包）

## 2. 本次定稿的技术口径（全部已写入文档）

| 主题 | 定稿口径 | 出处 |
|---|---|---|
| 权限框架 | **Casbin**（`sub, dom, obj, act` + `keyMatch2`；角色继承 `g`）；模型/策略种子在 `config/casbin/`，用户绑定在 `casbin_rule`；Go 中间件执行，应用层再校验县区/归属 | 架构 §8、规范 §7、DDD §5.2/§9.3、API §1.4 |
| 操作者身份 | 统一 `actor_type` 四类：`STAFF`（超管/经理/运营/客服/财务，`ops_read` 只读底座）、`CUSTOMER`（用户端/委托人）、`CAREGIVER`（守护端/接单人）、`SYSTEM`（系统岗位 `system_actors`：`sys.init/review/verify/notify/timeout/expire/settle/pay`）；系统身份无登录、无 JWT、不进 Casbin；日志/审计记 `actor_type/actor_id/actor_name` 快照；系统身份与首个超管由 `cmd/bootstrap` 初始化创建（幂等） | 规范 §7.1–§7.3、数据库 §3.5、架构 §8、DDD §4.4/§10 |
| 配置目录 | **项目级配置只落两份 yaml**：`config/config.yaml` + `config/config.local.yaml`（服务端/Web/小程序/Android 各自成段）；权限独立 `config/casbin/`；`docker-compose.yml` 与 `gradle/libs.versions.toml` 在仓库根 | 架构 §9、Monorepo §1/§2.3、DDD §9 |
| Web UI | 全部 Web 端（`admin-web` 运营后台、`website` 官网/H5 官网）使用 **React 全家桶 + 自研 `soforge-design`**（`npm i soforge-design`，0.3.1）；`ThemeProvider`、`SoButton`、`SoTable`、`SoCard`、`SoTag`、`SoAlert`、`SoInput` 等 | 架构 §4/§7、规范 §6、Monorepo §2.3 |
| App 端 | **全部 App 端使用 Kotlin（Android + Jetpack Compose）**：`customer-android`（委托人）、`caregiver-android`（陪护/接单）、`ops-android`（运营/客服）；共享 `packages/android/{core,designsystem,data}`，版本号权威源 `config/config.yaml` 的 `android.versions`（派生仓库根 `gradle/libs.versions.toml`） | 架构 §4/§7、Monorepo §3 |
| 小程序 | 保留独立渠道 `apps/miniapp`（Taro 4 + React 18，不使用 `soforge-design` DOM 组件） | 架构 §0/§7、Monorepo §2.4 |
| 移除项 | `apps/caregiver-h5`（接单改 Kotlin App）、`@guard-care/design-tokens`（Web 用 `soforge-design` token、Android 用 Compose `designsystem`） | 架构 §4.2、Monorepo §1 |
| 后端 | Go + Gin + GORM + Redis + RustFS + PostgreSQL；DDD 四层；模块化单体；Outbox | 架构 §4/§5、后端DDD |
| 数据/接口 | ULID 主键、毫秒时间戳、`{code,message,body}` 统一响应 | 规范 §1–§3、API |
| 竞品与市场 | 2026-12 快照：四层竞品（驻院陪护商 / 全国陪诊平台下沉 / 大厂入口 / 支付方与本地散工）；无全国垄断品牌；单县、机构合规、陪诊+陪护+合规接送+餐点打包是不与 125 元/日免陪照护硬碰的差异化；竞品/价格锚点以本县复验为准 | 竞品与市场格局 §1–§10、架构 §0/§2 |

## 3. 基线默认值（如无异议，落码按此执行）

1. **Go module**：`guard-care`（仓库根即 Go module 根：`go.mod`、`cmd/`、`internal/`、`migrations/`、`Dockerfile` 均在根；如后续上远端仓库再统一替换）。
2. **首版后端范围（两批已实施）**：① `health` + `iam`（Casbin 接入、运营后台认证闭环、账号与角色管理）+ `audit` + `analytics`（经营概览）；② `order`（后台订单列表/详情/时间线、人工指派/改派/强制完成、订单状态机）+ `caregiver`（上岗资格校验）+ `catalog`（已发布价目查询接口，供后续下单复用）+ `cmd/seed`（dev/staging 演示数据）。客户下单、支付/退款、结算、事故、价目表管理、陪护员管理等后续模块按参考实现补齐。
3. **小程序**：Taro 4 + React 18 + TS；`apps/miniapp`。
4. **Android**：`applicationId` 分别为 `com.guardcare.customer`、`com.guardcare.caregiver`、`com.guardcare.ops`；`minSdk 26`、`compileSdk/targetSdk 35`；版本号权威源在 `config/config.yaml` 的 `android.versions`（占位：AGP 8.9.0、Kotlin 2.1.0、Compose BOM 2025.02.00，落码前可按本机 SDK 调整），同步派生到仓库根 `gradle/libs.versions.toml`；SDK 版本与 `applicationId` 同样登记在 `android` 段。
5. **异步**：Outbox → Redis Streams → Worker（不先引 asynq）。
6. **支付/结算**：平台自营收款 + 线下周结/月结（不接分账、不建钱包）。

## 4. 仓库现状与本次落码范围

- **发布打包面（2026-12-26 定稿，出包已实测全绿；落码仍待授权）**：descriptor 落 `config/packaging.yml`（`domain: guardcare`、`versionInPackage: false`），**分轨单位＝交付端**（轨名由本仓自定）——现盘 **8 轨／12 档**：`server`／`worker`／`bootstrap`（Go `cmd/api`、`cmd/worker`、`cmd/bootstrap`）、`customer`／`caregiver`／`ops`（Gradle debug APK，`android/universal/debug`）、`adminweb`／`website`（Vite 静态树，`archive` 引擎 `web/universal/web`），产物分别落 `dist/<track>/`。用户级 skill 的闭合表本轮改按「引擎 × os」取键并新增 `archive` 引擎，前轮登记的两处缺承载位（非 canonical 轨名被闭合表拒、web 静态包无 `os` 轴取值）已闭合；实测 `pack.cjs --out build/rpack-probe` 出 12 件、汇总读数 `entries 12 | 非绿 0`、8 份 `SHA256SUMS.txt` 逐份 `sha256sum -c` 全 OK。`scripts/release-pack.cjs` 与根 `package.json` 的 `dist:*` 入口属未授权面，本轮仍未落码。详见 `docs/Monorepo工程指南.md` §4.5/§4.6 与 `.agents/skills/release-packaging/SKILL.md`。

- 2026-12-26 已获授权实施「认证闭环 + 后台壳」切片并落码：
  - **后端**（仓库根即 Go module 根，`module guard-care`）：`cmd/{api,worker,bootstrap,seed}`、`internal/{bootstrap,shared,modules/{iam,audit,analytics,health}}`、`migrations/000001_init.{up,down}.sql`、根 `Dockerfile`；`go vet ./... && go test ./... && go build ./...` 通过。
  - **前端**：`apps/admin-web`（React 19 + Vite + TS + React Router + `soforge-design@0.4.0`；Vue 3 风格集中路由表 + 全局守卫 + 页面级/页面板块组件拆分）、`packages/ts/{contracts,domain-rules,api-client}`（npm workspaces，共用根 `node_modules` 与 `package-lock.json`）；`npm run build` / `npm run test:rules` 通过。
  - **已实现页面**：员工登录（图形验证码 + MFA 绑定/校验）、找回密码 3 步、首次改密、经营总览、账号与权限（列表 / 新建 / 调整角色 + 权限矩阵摘要）、审计日志（含 `SYSTEM` 身份展示）、订单工作台、派单调度、支付渠道（本地预览）、个人中心（本地预览）；陪护员与资质、合作方与准入、结算对账、事故工单、价目表、合同与模板仍为占位路由视图（方案已定稿，见 §4 末条）。
- **接口覆盖与补全计划（2026-12-26 登记，待实施）**：新增留档 [接口覆盖与补全计划.md](./接口覆盖与补全计划.md) —— 静态核对后端已实现路由、API 清单、五端客户端契约与迁移，登记 admin-web / ops-android / customer-android / caregiver-android / website / miniapp 的缺口与文档漂移，给出 P0–P2 补全排期，并留档**支付对接方案**（运营端可视化配置微信支付/支付宝密钥、加密落库/脱敏/审计、`payment_channel_configs` 等表草案、微信 APIv3 与支付宝 RSA2 适配器、回调验签幂等、退款/对账与待确认问题）。缺失端点已在《API契约与接口清单.md》补登记并标注「未实现」。**未落码、未执行运行时验证**。2026-12-26 已同步运营工作台设计稿 `design/console/index.html#payment`「支付渠道」配置页（渠道卡片、沙箱/生产切换、密钥密码框与已配置掩码、配置自检、保存/清除二次确认与变更记录；后端与 admin-web 仍未落码）；并同步个人中心与顶部账号菜单设计稿 `design/console/index.html#profile`（侧栏账号区移至顶栏右上角头像下拉菜单「个人中心 / 退出登录」；个人中心支持头像、昵称、实名信息、邮箱、手机号修改；后端自助修改接口与 `staff_users` 新字段待定稿）。2026-12-26 已在 `apps/admin-web` 落地支付渠道页（`/payment-channels`，仅 `platform_admin`）、个人中心页（`/profile`）与顶栏头像下拉菜单；因对应后端接口未上线，支付渠道配置与个人资料修改采用 localStorage 本地预览存储（页面有「本地预览」提示，支付仅存已配置标记/尾号，不存密钥明文），真实接口（`/admin/me`、退出登录、修改密码）照常调用。
- **运营后台邮箱登录方案定稿（2026-12-26，待实施）**：运营后台 Web（`admin-web`）员工登录框改为「账号或邮箱」二选一（仍保留图形验证码 + MFA 两步验证）；`staff_users` 增 `email`（小写归一、部分唯一索引），`POST /api/v1/admin/auth/login` 继续用 `username` 字段承载账号或邮箱（含 `@` 按邮箱格式校验并按邮箱查找，否则按账号查找）；找回密码第 1/2 步同步支持账号或邮箱；新建员工必填邮箱、账号列表与 `/admin/me` 返回 `email`；`cmd/bootstrap` 支持可选 `GC_BOOTSTRAP_ADMIN_EMAIL`，`cmd/seed` 为内置超管回填演示邮箱 `admin@example.com`；`design/console/index.html` 登录/找回/账号表格同步设计。
- **website 第一版已实施（2026-12-26）**：`apps/website` 接入 `soforge-design`（入口装配与 admin-web 同构：`createTheme` 品牌色 `#0E6B5C` + `defineLocale` + `ThemeProvider/LocaleProvider/MessageProvider/SoMessageHost`）；页面按 `design/website/index.html` 一源双端（桌面 1280 / H390 响应式，≤760px 断点）实现单页：导航、Hero+值守牌、数字带、服务 tabs、流程、价格公示、服务边界、合规保障、合作申请、FAQ、页脚、下单方式弹窗、合规文书弹窗；路由为单页 + 锚点（`src/router/routes.tsx` 集中路由表预留扩展）；价格/FAQ/服务说明用静态 `src/content/` 模块（口径对齐 config 价目，后端公开接口后续迭代再切换）；合作申请表单第一版为前端校验 + 占位提交（不新增表/迁移/后端接口）；配置读 `__SITE_CONFIG__`（siteName/contactPhone/appDownloadUrl）；设计稿 demo-bar 不进真实站点。**已落码（2026-12-26）**：`apps/website/src/{main.tsx,config.ts,router/,layouts/,components/,stores/,content/,pages/home/,styles/site.css}` 按方案实现，`package.json` 增 `soforge-design@0.4.0` 与 `react-router-dom`（仅根锁文件更新）；旧 Vite 脚手架文件已删除；`npm run typecheck -w @guard-care/website` 与 `npm run build:website` 通过；无头 Chrome 走查 22/22 通过（桌面 1280 / 手机 390 无横向溢出、服务 tab 切换、下单方式弹窗与预选文案、Esc 关闭、合规文书四 tab 切换、合作表单校验与成功/重置、`/#price` 深链滚动、禁用词 0 命中、无外链资源）。静态价格沿用设计稿 `v2026.12` 公示价（与 `cmd/seed` 演示价目 228/260/48/15 存在差异，待后端公开价目接口上线时统一）。
- **尚未实施**：`apps/miniapp`；客户下单 / 支付 / 接单签到 / 事故 / 结算 / 价目表管理等后端业务模块接口（Android 端目前以演示仓库还原 UI 与业务闭环；切 `android.demoMode=false` 后 `ops-android` 走已上线的 `/api/v1/admin/*` 真实接口，`customer-android` 可调用已上线的 `/api/v1/app/auth/email/login`、`/api/v1/app/auth/refresh`、`/api/v1/app/me`，`/app/*` 其余与 `/caregiver/*` 远程接口返回 `50100`；`POST /admin/orders/:id/incidents` 后端已实现最小建单闭环，尚未经真实环境联调）；`cmd/worker` 的 Outbox / Streams 消费任务（仅空转保活）；真实短信网关（dev 环境回显验证码并写日志）；RustFS 业务上传接口。
- 2026-12-26 第二批（订单工作台与人工派单）已落码：
  - **迁移**：`migrations/000002_order_dispatch.{up,down}.sql`（12 张表）。
  - **后端**：`modules/order`（状态机白名单 + 查询 + 派单/改派/强制完成事务）、`modules/caregiver`（上岗资格校验）、`modules/catalog`（已发布价目查询）、`internal/devseed` + `cmd/seed`；新增错误码 `42001/42002/42003/43001/43002`；`GET/POST /admin/orders*` 六个端点全部经 Casbin + 应用层 DataScope。
  - **前端**：`admin-web` 订单工作台 `/orders`、派单调度 `/dispatch` 接入真实接口（筛选、超时筛选、游标分页、详情抽屉、时间线、指派/改派/强制完成），`packages/ts/contracts`、`domain-rules` 同步订单类型与权限/状态纯函数。
  - **认证加固（同批审查修复）**：受保护接口实时回查数据库主体（停用/调角色/改密即时生效）；审计日志与经营概览按县区 DataScope 过滤；`refreshToken` 原子轮换 + 重放吊销会话族；`mfaToken` 一次性消费 + 连续 5 次错误作废 + TOTP 时间步防重放；`resetToken` 一次性；短信验证码连续 5 次错误作废；`cmd/bootstrap` 已有内置超管时不再要求 `GC_BOOTSTRAP_ADMIN_PASSWORD`；账号创建失败补偿 + 唯一冲突映射 `40900`；账号列表分页按 `created_at DESC, id DESC`。
  - **验证**：`go vet/test/build` 通过；后端冒烟 **63/63** 通过（覆盖认证加固、DataScope、订单/指派/改派/强制完成、资格拒绝、审计）；前端 `npm run build` / `typecheck` / 无头浏览器冒烟（见根 README 与 memory）。
- 2026-12-26 同步修改了根 `package.json` / `package-lock.json` / `tsconfig.base.json` 与 `apps/admin-web`、`packages/ts/*`；`cmd/server` 遗留空入口已移除。

- 2026-12-26 第三批（Android 委托人端与接单端）已落码：
  - **共享模块**：`packages/android/core`（`ApiEnvelope` / `ApiException` / `ApiResult` / `safeApiCall` / `GuardApiClient` / 毫秒时间 / 金额分 / ULID / 脱敏 / 错误码映射，9 项单测）；`packages/android/designsystem`（`GuardCareTheme` 对齐 `design/assets/guardcare.css` 色板与圆角：品牌 `#0E6B5C`、深墨 `#12211D`、墙面白 `#EFF2ED`、守夜灯 `#E7A53C`、警示朱 `#B4452F`；`DutyBar`、`GuardActionBar`、`GuardPlate`、`GuardOptionCard`、`GuardStarRow`、`GuardTimelineItem`、`GuardAvatar`、`GuardPhotoTile` 等）；`packages/android/data`（客户/接单 DTO、Retrofit `CustomerApi`/`CaregiverApi`、`DemoCustomerRepository`/`DemoCaregiverRepository`、`RemoteCustomerRepository`/`RemoteCaregiverRepository`、`LocationPolicy`/`DraftPlanner`/`Validators`，6 项单测）。
  - **`apps/customer-android`**（`com.guardcare.customer`，`minSdk 26`、`compileSdk/targetSdk 35`，AGP 8.9.0 / Kotlin 2.1.0 / Compose BOM 2025.02.00 / Navigation 2.8.7）：登录（验证码/密码切换、协议勾选）、注册、找回密码 3 步、首页（位置、值守条、4 类服务、信任说明、家人档案）、我的订单（全部/进行中/已完成）、预约与报价（SKU/就诊人/医院/日期/时段/备注/边界/合计）、告知与签署（3 项勾选 + 文书摘录弹层）、确认支付、订单详情（进度步骤/陪护员/时间线/订单信息/照片）、服务交接单（纸面样式、确认完成/有异议）、评价（星级/标签/文本）、完成、我的、家人档案、消息中心、合同与同意书、发票申请、售后与客服、历史订单详情。
  - **`apps/caregiver-android`**（`com.guardcare.caregiver`）：登录、激活账号、找回密码 3 步、接单大厅（资质卡、统计、进行中任务、可抢单池筛选、邀约弹层 90 秒倒计时/接受/婉拒/刷新）、我的任务、上岗检查（6 项）、前往与签到（示意地图、500m 围栏、超围栏 `43010` 提示与人工复核）、服务任务清单（逐项勾选、拍照占位、备注）、提交交接单（家属知晓方式/签名）、提交成功、异常与 SOS（SOS 二次确认、异常类型/级别、冻结结算提示）、我的收益（待结算/已冻结/已结算）、收益明细、我的、资质与证照（更新资质弹层）、可接单时段（排班/偏好/提醒）。
  - **视觉还原**：以 `design/assets/guardcare.css` 与 `design/client`、`design/caregiver` 为唯一视觉源，保留「值守导视」签名元素（深墨值守条/任务卡、琥珀守夜灯、交接单纸面、导视牌、等宽数字）；页面加载/空/错误/成功态由 designsystem 统一提供。
  - **配置与构建**：`config/config.yaml` 新增 `android.demoMode`（默认 `true`）与 `android.versions.navigationCompose`，同步 `gradle/libs.versions.toml`；`gradle/guardcare-config.gradle` 构建期解析 `config.yaml` + `config.local.yaml` 注入 SDK/applicationId/label/API baseUrl/demoMode；两 App 各自带 Gradle wrapper（8.11.1）并相对路径 include 三个共享模块。
  - **验证**：`customer-android` 与 `caregiver-android` 分别执行 `:app:assembleDebug`、`:app:testDebugUnitTest` 及共享模块单测均通过；已在本机无头模拟器（`Medium_Phone_API_37.0`，Android 17 / API 37）安装运行并截图复核委托人端登录/首页/订单详情/预约/告知签署/支付/支付后订单/交接单/评价/我的/添加家人，以及接单端登录/接单大厅/邀约弹层/我的任务/前往与签到（含 `43010` 超围栏与人工复核）/服务任务清单/拍照弹层/提交交接单/我的收益页面（视觉对齐 `design/client`、`design/caregiver`）；真机与后端真实 `/app/*`、`/caregiver/*` 接口联调未执行（接口尚未上线，当前 `android.demoMode=true`）。
  - **完善（2026-12-26 追加）**：委托人端登录页新增「邮箱登录」入口（邮箱 + 密码，演示仓库与远程 `POST /api/v1/app/auth/email/login` 契约同步，个人页展示脱敏邮箱；后端委托人认证切片见下方第五批）；委托人端新增「添加家人」完整表单与授权说明、预约页支持多就诊人选择并自动选中新增家人；`data` 抽取 `OrderProgress` / `TaskProgress` / `EarningsSummary` 纯函数（订单步骤与状态标签、任务进度摘要与签到判定、收益汇总口径）并补单测；designsystem 修正主按钮禁用态文字色、状态标签圆点色；接单端签到示意地图医院名/院区随订单动态展示。

- 2026-12-26 第五批（后端委托人邮箱认证切片）已落码：
  - **迁移**：`migrations/000003_customer_email_auth.{up,down}.sql`（`users` 增 `email`、`password_hash`、`failed_attempts`、`locked_until`、`last_login_at` 与 `uq_users_email` 部分唯一索引）。
  - **后端**：`modules/iam` 新增委托人账号实体与仓储、`CustomerAuthService`（邮箱 + 密码登录、连续失败 5 次锁 15 分钟、refresh 轮换与重放吊销、登录日志）、`CustomerHandler` 挂载 `POST /api/v1/app/auth/email/login`、`POST /api/v1/app/auth/refresh`（公开）与 `GET /api/v1/app/me`（Auth + Casbin `role:customer`）；`Security` 增加 `aud=app` 访问令牌签发，`Auth` 中间件按路由前缀校验令牌渠道，`sessionResolver` 支持 `CUSTOMER` 实时回查；`devseed` 为 2 名演示委托人写入演示邮箱与密码（`Guard1234`）。Android 端未改动，`android.demoMode=false` 可直接走真实接口。
  - **验证**：`go test ./...`、`go vet ./...`、`go build ./...` 均通过（新增 `iam/domain` 邮箱规则、`iam/application` 登录/锁定/刷新轮换/`Me` 单测与 `transport/http` 渠道校验单测）；真实 PostgreSQL/Redis 迁移执行与 `email/login → me → refresh` 联调未执行（本机 Docker 未启动、5432/6379 无监听）。

- 2026-12-26 第四批（Android 运营客服端 `ops-android`）已落码：
  - **工程**：`apps/ops-android`（`com.guardcare.ops`、label「守伴运营端」、Gradle wrapper 8.11.1、include 三个共享模块、`BuildConfig.API_BASE_URL/DEMO_MODE` 构建期注入）；`packages/android/data` 新增 `OpsModels`、`OpsApi`（`/api/v1/admin/*`：captcha/login/mfa/refresh/logout/forgot/me/overview/orders/assign/reassign/force-complete/incidents/caregivers）、`OpsRepository`、`DemoOpsRepository`、`RemoteOpsRepository`、`OpsPolicy`（`SlaRules` 5 分钟告警/15 分钟改派退款线、`OpsDisplay`、`OpsEligibility` 可派判断、`OpsPermissions` 按 Casbin 角色列出可做/不可做）；`designsystem` 新增 `GuardSwitch` 与底栏 `GuardTab.badge` 红点。
  - **页面（对齐 `design/console/ops.html`）**：员工登录（账号密码 → 6 位动态码 MFA，远程模式附加图形验证码与首次绑定 TOTP 密钥提示）、找回密码 3 步（账号+短信码 → 新密码强度 → 完成）、待派单调度台（深墨头部、待派/超时/未超时筛选、SLA 卡红色竖条+进度条+剩余时间、候选人可派判断与不可派原因、指派/改派弹层与原因）、订单时间线（深墨头部、状态日志时间线、待办节点、联系人与现场、指派记录、强制完成仅负责人/超管可见）、值班消息（未读红点、全部已读、点消息跳订单时间线）、事故上报（关联订单切换、类型/级别、经过、提交建工单并冻结应得、成功态）、我的（值班开关、Casbin 权限范围、值班电话/调度手册/退出登录）。
  - **验证**：`ops-android :app:assembleDebug :app:testDebugUnitTest` 通过；`android-data` 单测增至 13 项（原 8 + `OpsDataTest` 5：SLA/可派判断/权限/登录 MFA 与派单改派强制完成事故/展示口径）；`customer-android`、`caregiver-android` 回归构建与单测通过；已在本机无头模拟器（`Medium_Phone_API_37.0`）安装运行并截图复核运营端登录、MFA、待派台、指派弹层、指派后待派数量变化、订单时间线、值班消息、事故上报与工单成功态、我的页面；真实后端联调（`android.demoMode=false`）与真机未执行。

- **品牌与动效（2026-12-26 落码）**：新增 [品牌与动效规范.md](./品牌与动效规范.md)。① 品牌标「同轨守夜灯」（守夜灯 + 守护轨 + 同行星，2026-12-26 由具象「守护伞灯」修订为抽象方案），SVG 资源 `design/assets/logo/guardcare-{mark,mark-bare,mark-mono,logo}.svg`，React `BrandMark/BrandLockup` 落地 admin-web 登录页 / 侧栏 / 加载器 / 屏保，website `BrandMark` 与两端 favicon 同步，`design/` 五端 10 处旧标全部替换；② admin-web 登录页品牌区接入 three.js 0.188 3D 场景「守夜穹顶」（伞骨穹顶 + 琥珀灯芯 + 轨道微粒 + 护盾弧 + 星尘，指针视差，`import("three")` 独立 chunk 137 kB gzip，不可见暂停、reduced-motion 单帧、无 WebGL 降级 CSS 星空、移动端隐藏）；③ 加载动效 `DutySpinner` / `GuardLoader`（inline/block/overlay/page + 确定进度）/ `RouteProgress`，接入 RouteGuard 启动屏、经营总览首次加载、全站路由切换；④ 闲置休眠「守夜屏保」`IdleGuard` + `ScreensaverOverlay`（默认 180s 进入、900s 自动退出并回登录页提示已安全退出、任意键鼠唤醒、账号菜单「锁定屏保」、全屏遮蔽锁滚动），超时配置 `config/config.yaml` → `web.admin.idleScreensaverSeconds/idleLogoutSeconds` 构建期注入；⑤ 设计稿：新增 `design/brand/index.html`，`design/console/index.html` 登录页换新标 + 场景示意 + 守夜屏保演示（20s 闲置 / 菜单锁定），`design/index.html` 增入口卡。验证：admin-web typecheck / build 通过；CDP 19/19（3D + 屏保 + 自动退出）、加载器 6/6、brand 页 10/10、console 设计稿 7/7 全通过，无 console error；真实 GPU 帧率、Safari/Firefox、reduced-motion 与 WebGL 降级仅代码路径核对未单独断言。

- 2026-12-26 第六批（P0 缺口补齐：运营后台邮箱登录、meta/config、委托人认证/报价/订单、后台事故建单）已落码：
  - **迁移**：`000004_staff_email_login`（`staff_users` 增 `email` 与部分唯一索引）、`000005_customer_order_flow`（`orders` 增患者/医院/院区/备注/同意与合同版本/评价/签到距离字段与 `idx_orders_customer_status_created`；建 `idempotency_keys`）。
  - **后端**：`iam` 员工账号/找回/新建/列表/me 支持邮箱（`POST /admin/auth/login` 的 `username` 可填账号或邮箱）；`GET /api/v1/meta/config` 公开接口（`app.displayName`、`web.website.contactPhone`、`compliance.consentVersion/contractVersion`、ACTIVE 县区，`Cache-Control: public, max-age=300`）；`catalog` 新增 `POST /api/v1/app/quotes`（BASE/HOLIDAY +30%/NIGHT_EMERGENCY +50%/车费代收，无状态 quoteId 15 分钟有效）；`iam` 新增 `/app/auth/sms/send|verify`、`/app/auth/password/login|reset`（手机号归一、Redis 验证码频控/5 次作废、未注册自动建 `users`、密码登录复用锁定、重置吊销会话）；`order` 新增 `/app/orders` 创建/列表/详情/确认/评价（`Idempotency-Key` 24h 幂等、患者归属与版本校验、catalog 重算价、事务发号与快照脱敏、`CustomerOrder` 对齐 Android `Models.kt`）；`POST /api/v1/admin/orders/:id/incidents`（`{type,level,description}` 校验、DataScope、写 `incidents` 与审计 `ORDER_INCIDENT`、`frozenCents=totalCents*3/4` 暂估、不改订单状态）。
  - **前端**：`admin-web` 登录/找回支持账号或邮箱、新建员工必填邮箱、账号表展示邮箱；`packages/ts/contracts` 同步；`design/console/index.html` 同步设计。
  - **文档**：`docs/API契约与接口清单.md`（§2.1 委托人认证、§2.2 费率口径、§2.4 委托人报价/订单与幂等/映射口径、§2.8 meta/config、§2.4 事故建单）、`docs/数据库设计.md`（`orders` 新列、`idempotency_keys`、五批迁移）、`docs/后端DDD架构.md`（config `app.displayName`/`compliance`、委托人下单用例）、`docs/接口覆盖与补全计划.md`（P0 台账状态）、`docs/README.md` 已同步。
  - **验证**：`go build ./...`、`go vet ./...`、`go test ./...` 全通过；`npm run build:packages`、`npm run test:rules`（7/7）、`npm run build:web` 通过。真实 PostgreSQL/Redis 迁移执行与 HTTP 端到端联调未执行（本机 Docker 未启动、5432/6379 无监听）；Android 客户端 `RemoteCustomerRepository` 短信/密码/重置与后续 `/app/*` 远程方法仍为占位，需后续切片联调；未提交、未推送。

- **运营后台六模块 + 支付结算方案定稿（2026-12-26，待授权落码）**：用户裁决六个占位模块（陪护员与资质、合作方与准入、结算对账、事故工单、价目表、合同与模板）一次全做；事故工单先结算后解冻；结算对账「日终对账」tab 与支付模块同批；合同模板首版仅后台模板管理。同批已落文档与设计稿（未改任何代码/迁移/构建）：
  - 《API契约与接口清单》§1.4 权限矩阵、§2.2 价目表端点、§2.7.1–§2.7.7 新端点/状态机/口径（含支付渠道配置、APP 支付、回调、退款、日终对账、结算计提与批次、事故工单流转、合作方与医院主数据、合同模板版本管理）；
  - 《数据库设计》§3.8 新表口径与迁移 `000010_price_book_rules`–`000016_payment_core`、§6 迁移清单（原 `000010_payment_core` 顺延为 `000016`）；
  - 《工程规范与约定》§3.3 错误码正式登记（`43003/43004`、`45001–45007`、`46001–46003`、`47001–47003`）与 §7.4 新审计动作；《后端DDD架构》§9.2 增 `settlement` 配置段；
  - `config/config.yaml` 增 `settlement.{platformFeeBps:2000,holdDays:7}`，`config/casbin/policy.csv` 补新端点策略；`design/console/index.html#pricebook` 夜间急单修正为 `+50%`（对齐已落码报价）；
- **运营后台六模块 + 支付结算实施完成（2026-12-26，已落码）**：按定稿方案落码并验证：
  - **迁移**：`000010_price_book_rules`–`000016_payment_core` 已在本地 PostgreSQL 真实执行（`npm run db:migrate:up`，16/16 已应用，落后 0 份）。
  - **后端**：`catalog` 价目表管理（列表/详情/草稿/编辑/发布 + `surcharge_rules`）；`caregiver` 后台（新建/入驻审核/暂停恢复拉黑/证照登记与人审/到期清单）；`partner` 合作方与医院主数据（列表/新建/编辑/证照登记核验/暂停恢复/车辆驾驶员/医院 CRUD）；`order` 事故工单（列表/详情/受理/结案 + 真实应得冻结/解冻/扣减 + 完成计提钩子）；`settlement` 账本/应得/批次/打款回单/应得列表；`compliance` 合同模板草稿/编辑/发布（禁词校验）；`payment` 支付渠道配置（AES-256-GCM 加密、自检、沙箱联调状态）/APP 支付/回调/退款/日终对账（**内置沙箱/模拟支付提供方，真实微信/支付宝 SDK 与商户联调未接入**）；`bootstrap` 完成全部装配与路由挂载。
  - **前端**：`apps/admin-web` 六个占位页替换为真实页面（`/caregivers`、`/partners`、`/settlements`、`/incidents`、`/pricebook`、`/contracts`），`/payment-channels` 改为真实接口并带「上线就绪清单」；`packages/ts/api-client` 增 `put`；`packages/ts/contracts` 登记新错误码与文案。
  - **验证**：`go build ./...`、`go vet ./...`、`go test ./...` 通过（含新增费用计提与模板校验单测）；`npm run build:packages`、`npm run build:admin`、`npm run test:rules`（7/7）通过；迁移在本地 PostgreSQL 实测执行成功。**未执行**：真实 HTTP 端到端联调（需登录+MFA 与演示数据）、真实支付渠道沙箱/商户联调、Android 端联调。
  - 原未决项（真实微信/支付宝商户号与证书、回调域名、是否启用 JSAPI/WAP/PAGE 产品形态、真实沙箱联调时间）已全部归纳进可视化支付配置界面：`design/console/index.html#payment` 增「上线就绪清单」（商户资质 → 回调地址与域名 → 产品形态勾选 → 密钥与证书 → 配置自检 → 沙箱联调 → 生产启用）、沙箱联调状态与生产启用前置校验；接口契约 §2.7.7 增 `lastValidatedAt/lastValidateOk/sandboxVerifiedAt` 字段与 `PAYMENT_CHANNEL_VALIDATE` 审计动作。

