# Monorepo 工程指南

| 项目 | 内容 |
|---|---|
| 版本 | v2.2（2026-12-26：新增发布打包面——descriptor `config/packaging.yml`、按 `apps/` 端分轨出包到 `dist/<track>/`、口径落 `.agents/skills/release-packaging/SKILL.md`。v2.1（2026-12-25：配置只留 `config.yaml`/`config.local.yaml` + `casbin/`；Compose 与 Gradle 版本目录移仓库根；规则成 skill 落 `.agents/skills/`） |
| 根目录 | `guard-care/` |
| 包管理 | Node：npm workspaces；Android：Gradle 多项目 + 版本号权威源 `config/config.yaml` 的 `android.versions`（派生到仓库根 `gradle/libs.versions.toml`）；Go：独立 module |
| 架构图 | `design/守伴-系统架构图.dio` 第 2 页 |

---

## 1. 目录总览

```
guard-care/
├─ apps/                         # 6 个可交付 UI 工程
│  ├─ customer-android/          # Kotlin + Jetpack Compose   委托人客户端（P1）
│  ├─ caregiver-android/         # Kotlin + Jetpack Compose   陪护 / 接单端（P1）
│  ├─ ops-android/               # Kotlin + Jetpack Compose   运营 / 客服端（P1）
│  ├─ admin-web/                 # React 19 + Vite + TS + soforge-design · 运营后台（P1）
│  ├─ website/                   # React 19 + Vite + TS + soforge-design · 官网 / H5 官网（P1）
│  └─ miniapp/                   # Taro 4 + React 18 + TS     微信小程序（P1/P2）
├─ packages/
│  ├─ ts/                        # npm workspaces 共享包
│  │  ├─ contracts/              # @guard-care/contracts
│  │  ├─ domain-rules/           # @guard-care/domain-rules
│  │  └─ api-client/             # @guard-care/api-client
│  └─ android/                   # Gradle 共享模块（对等依赖）
│     ├─ core/                   # com.guardcare.core
│     ├─ designsystem/           # com.guardcare.designsystem
│     └─ data/                   # com.guardcare.data
├─ go.mod / go.sum               # Go module（module guard-care；仓库根即 module 根）
├─ cmd/                          # Go 后端进程入口：cmd/api、cmd/worker、cmd/bootstrap（初始化）、cmd/seed（仅 dev/staging）
├─ internal/                     # Go 后端核心：bootstrap、shared、modules（四层 DDD）
├─ migrations/                   # PostgreSQL SQL 迁移
├─ Dockerfile                    # Go 后端镜像构建（compose 的 server/worker 共用）
├─ config/                       # 项目级配置唯一目录（两份运行 yaml + casbin + 发布打包 descriptor）
│  ├─ config.yaml                # 项目级统一配置：服务端/Web/小程序/Android 全部配置段
│  ├─ config.local.yaml          # 本机覆盖（不入库）
│  ├─ packaging.yml              # 发布打包 descriptor（只描述产物形制，无凭据；入库跟踪）
│  └─ casbin/
│     ├─ model.conf
│     └─ policy.csv
├─ dist/                         # 发布产物（不入库）：按端分轨 dist/server、dist/customer、dist/caregiver、dist/ops、dist/adminweb、dist/website
├─ gradle/
│  └─ libs.versions.toml         # Android 版本目录（Gradle 约定路径；由 config.yaml android.versions 派生）
├─ docker-compose.yml            # 本地依赖编排：PostgreSQL / Redis / RustFS / server / worker
├─ .agents/                      # 代理协作规则（skills：项目管理、后端、Web、Android、小程序）
│  └─ skills/
├─ docs/                         # 文档唯一权威源
├─ design/                       # .dio（源）+ .html（早期预览）
├─ package.json                  # npm workspaces 根
├─ tsconfig.base.json
├─ README.md
└─ .gitignore
```

**三条构建链**：

| 构建链 | 管理工具 | 范围 | 锁/版本文件 |
|---|---|---|---|
| TS / Web / 小程序 | npm workspaces | `apps/admin-web`、`apps/website`、`apps/miniapp`、`packages/ts/*` | 根 `package-lock.json` |
| Android | Gradle（各 App 独立工程 + 共享模块） | `apps/*-android`、`packages/android/*` | `config/config.yaml`（`android.versions`，权威）+ `gradle/libs.versions.toml`（派生） |
| Go 后端 | Go modules | 仓库根（`go.mod`、`cmd/`、`internal/`、`migrations/`、`Dockerfile`） | 根 `go.sum` |

> 项目级运行配置只在 `config/config.yaml` 与 `config/config.local.yaml`：服务端、Web、小程序、Android 的配置都写成这份 yaml 的段（`web.*`、`miniapp`、`clients`、`android`），不再拆 `config/server`、`config/web`、`config/android`、`config/deploy` 子目录；权限模型与策略独立放 `config/casbin/`。`docker-compose.yml` 与 `gradle/libs.versions.toml` 属编排/构建工具链约定文件，放仓库根。
> 唯一例外是 `config/packaging.yml`：它不是运行配置，是发布产物的形制 descriptor（只含 `domain` 与各轨 `from`/`meta`，不含任何端上行为开关与凭据），因此**只落 `config/` 一处**，不并入 `config.yaml`（`internal/bootstrap/config.go` 按文件名只读 `config.yaml`/`config.local.yaml`，多放一份运行段反而会污染配置权威口径）。运行期没有任何一端读它——它只被仓库根的打包脚本在发布时消费。
> 已移除 `apps/caregiver-h5` 与 `@guard-care/design-tokens`：接单端由 Kotlin App 承担；Web UI token 由 `soforge-design` 提供，Android 由 Compose `designsystem` 提供。

---

## 2. Node / TypeScript workspace

### 2.1 包清单与依赖方向

| 包 | 作用 | 依赖 | 使用方 |
|---|---|---|---|
| `@guard-care/contracts` | Zod schema、DTO、枚举（含 `actorType` / 系统岗位码）、错误码、ULID/毫秒校验、Envelope 类型 | `zod` | 所有 TS 包、Web、小程序 |
| `@guard-care/domain-rules` | `calcQuote`、`calcCancelQuote`、`canTransition` 等纯函数 | `contracts` | admin-web、miniapp、website（价格公示/试算） |
| `@guard-care/api-client` | `ApiClient`：Envelope 解析、`ApiError`、Token 注入、幂等键 | `contracts` | admin-web、website、miniapp |
| `soforge-design`（npm 公共包，0.3.1） | 自研 React UI 框架：主题、组件、token、可访问性 | peer `react`/`react-dom` 18–19 | **仅 Web**：admin-web、website（按公共依赖安装，不放进 packages） |

规则：

- 依赖方向：`apps → packages`；禁止 `packages → apps`，禁止 `apps` 之间互相 import。
- 共享包依赖统一写 `"*"`（npm workspaces 链接本地包），不写 `file:../../...`。
- 共享包构建到 `dist/`，`exports` 指向 `dist`；应用只从包名导入。
- TS 包 `"type": "module"`，NodeNext 解析；源码内相对 import 带 `.js` 后缀。
- 新增共享包：`packages/ts/<name>`（`package.json` + `tsconfig.json` 继承根 + `src/index.ts`），根 `build:packages` 追加，消费方写进本文件。
- 只保留 npm（当前环境 npm 10）；如改 pnpm 必须整体迁移并删除 `package-lock.json`，不能混用。

### 2.2 根脚本

```json
{
  "workspaces": ["apps/admin-web", "apps/website", "apps/miniapp", "packages/ts/*"],
  "scripts": {
    "build:packages": "npm run build -w @guard-care/contracts && npm run build -w @guard-care/domain-rules && npm run build -w @guard-care/api-client",
    "build:web": "npm run build -w @guard-care/admin-web && npm run build -w @guard-care/website",
    "build": "npm run build:packages && npm run build:web && npm run build -w @guard-care/miniapp",
    "dev:admin": "npm run dev -w @guard-care/admin-web",
    "dev:website": "npm run dev -w @guard-care/website",
    "dev:miniapp": "npm run dev:weapp -w @guard-care/miniapp",
    "test:rules": "npm run test -w @guard-care/domain-rules",
    "typecheck": "npm run typecheck --workspaces --if-present"
  }
}
```

构建顺序固定：**packages → apps**。修改共享包后在 dev 前需重跑 `npm run build:packages`（或另加 watch）。

### 2.3 Web 应用（React 全家桶 + soforge-design）

- React 19 + Vite + TS；路由用 React Router；数据请求首版用 `fetch` + `api-client`（如需缓存可加 TanStack Query）。
- **路由组织按 Vue 3 / vue-router 风格**（`apps/admin-web`）：集中路由表放 `src/router/routes.tsx`，用嵌套路由（`children`）、`index`、`redirect`、路由 `name` 与 `handle.meta`（`title`、`requiresAuth`、`menu` 等，对应 vue-router 的 `meta`）；`src/router/index.tsx` 用 `createBrowserRouter` 装配并注册全局守卫组件（未登录跳 `/login?redirect=`、首次登录未改密跳 `/change-password`、已登录访问公开页跳 `/overview`、同步页面标题）。`src/layouts/` 放布局壳（`AuthLayout` / `AppLayout` + `<Outlet/>`），页面放 `src/pages/<域>/<Page>.tsx`，页面板块组件放同级 `src/pages/<域>/components/`；页面文件只做数据加载、状态编排与板块组合，**禁止单文件写完整条路由的全部界面**。
- **UI 全部走 `soforge-design`**：`package.json` 写 `"soforge-design": "^0.3.1"`；入口 `import "soforge-design/styles.css"`；根部包 `<ThemeProvider theme="daylight">`、`<MessageProvider>`、`<SoMessageHost />`。
- 组件用 `SoButton` / `SoTable` / `SoCard` / `SoTag` / `SoAlert` / `SoInput` / `SoSpace` 等；业务组件不得绕开自建按钮/表格/弹窗；新增通用件优先贡献 `soforge-design`。
- 主题：首版 `theme="daylight"`（浅色、内容优先）；如需品牌色，用 `createTheme({ name, extends: 'daylight', colors: { primary: '#0E6B5C' } })` 传入 `themes`，不直接改库源码。
- **配置只读 `config/config.yaml`**：`vite.config.ts` 构建期解析 `../../config/config.yaml`（存在 `config.local.yaml` 则深度合并），把 `web.admin.*` / `web.website.*` 映射为 `import.meta.env.VITE_*`（如 `web.admin.apiBaseUrl` → `VITE_API_BASE_URL`）；不再设 `config/web/<app>/.env.example`，也不在应用目录另放 `.env` 配置源（本机临时覆盖写 `config.local.yaml`）。
- 样式允许写布局壳（sidebar、栅格、官网营销版块排版）的 CSS；颜色优先 `--so-*` 变量，不再维护第二套 `design-tokens` 包。
- 应用清单：
  - `admin-web`：运营后台（订单调度、陪护员审核、资质到期、价目表、结算、看板、事故工单）。
  - `website`：官网 / H5 官网（响应式一源双端：品牌、服务、价格公示、合规承诺、下载/下单引导、合作申请）。

### 2.4 小程序

- `apps/miniapp`：Taro 4 + React 18 + TS（Taro peer 约束 React 18；Web 应用可用 React 19，npm workspaces 允许各自版本）。
- **不使用 `soforge-design`**：小程序运行时没有 DOM（`div/button`），`soforge-design` 的 Web 组件不兼容；小程序按微信原生组件规范实现视觉，仅共享 `@guard-care/contracts` 与 `@guard-care/domain-rules`。
- 路由/页面：首页、下单、订单详情、患者、我的；接口走 `/api/v1/mini/*`，权限角色 `role:customer`。

---

## 3. Android Kotlin（三个 App + 共享模块）

### 3.1 三个 App

| App | 路径 | applicationId（待确认） | 用户 | 关键能力 |
|---|---|---|---|---|
| 委托人客户端 | `apps/customer-android` | `com.guardcare.customer` | 在外子女/家属 | 登录、患者、下单/签约/支付、进度、确认、评价 |
| 陪护接单端 | `apps/caregiver-android` | `com.guardcare.caregiver` | 陪诊员、护理员 | 资质、抢单/接单、签到、任务清单、拍照、SOS、收益 |
| 运营/客服端 | `apps/ops-android` | `com.guardcare.ops` | 运营调度、客服 | 待派单、指派/改派、订单时间线、联系客户、事故/投诉工单、到期提醒 |

- 全部 **Kotlin + Jetpack Compose（Material 3）**；minSdk 26、compileSdk/targetSdk 35（待确认）；Android 优先（县城常见 Android 机型）。
- 与 Web/小程序同一 HTTP 契约（`{code,message,body}`、ULID、毫秒、金额分）；接口路径按角色走 `/api/v1/app/*`、`/api/v1/caregiver/*`、`/api/v1/admin/*`。
- `ops-android` 与 `admin-web` 共用 `/api/v1/admin/*` 与同一套 Casbin 后台角色（`dispatcher` / `customer_service` 等），JWT `aud=admin`（或另设 `ops` 通道，实现时评审）。
- 后台定位、厂商推送、离线拍照队列只在 `caregiver-android` 实现；定位仅在服务状态窗口开启。

### 3.2 共享模块

| 模块 | 路径 | 命名空间 | 内容 |
|---|---|---|---|
| `android-core` | `packages/android/core` | `com.guardcare.core` | `ApiEnvelope<T>`、`ApiError`、`ApiResult`、`GuardApiClient`（Retrofit/OkHttp 工厂）、毫秒时间扩展、ULID 校验 |
| `android-designsystem` | `packages/android/designsystem` | `com.guardcare.designsystem` | `GuardCareTheme`（Material3 ColorScheme/Typography）、主按钮、状态标签、卡片、KPI 等 |
| `android-data` | `packages/android/data` | `com.guardcare.data` | DTO（`OrderDto`、`CaregiverTaskDto` 等）、Retrofit `GuardCareApi`、Repository（Remote/Mock） |

### 3.3 共享方式（Gradle 多项目 + 集中版本目录）

每个 App 仍是可独立用 Android Studio 打开的工程，通过相对路径 `include` 共享模块，并从仓库根 `gradle/libs.versions.toml` 取版本：

```kotlin
// apps/caregiver-android/settings.gradle.kts（customer / ops 同理，改 rootProject.name）
pluginManagement {
    repositories { google(); mavenCentral(); gradlePluginPortal() }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories { google(); mavenCentral() }
    versionCatalogs {
        create("libs") { from(files("../../gradle/libs.versions.toml")) }
    }
}
rootProject.name = "guard-care-caregiver-android"
include(":app")
include(":android-core"); project(":android-core").projectDir = file("../../packages/android/core")
include(":android-designsystem"); project(":android-designsystem").projectDir = file("../../packages/android/designsystem")
include(":android-data"); project(":android-data").projectDir = file("../../packages/android/data")
```

App `app/build.gradle.kts` 引用共享模块：

```kotlin
dependencies {
    implementation(project(":android-core"))
    implementation(project(":android-designsystem"))
    implementation(project(":android-data"))
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.ktx)
}
```

插件用版本目录别名（`alias(libs.plugins.android.application)`、`alias(libs.plugins.kotlin.android)`、`alias(libs.plugins.kotlin.compose)` 等）；具体版本号权威源在 `config/config.yaml` 的 `android.versions`（当前：AGP 8.9.0、Kotlin 2.1.0、Compose BOM 2025.02.00、Navigation Compose 2.8.7），仓库根 `gradle/libs.versions.toml` 由其派生并保持同步（Gradle 只能读 toml；改版本先改 `config.yaml` 再同步 toml）；SDK 版本、`applicationId`、`label`、`clients.apiBaseUrl`、`android.demoMode` 由仓库根 `gradle/guardcare-config.gradle` 在构建期解析 `config.yaml`（合并 `config.local.yaml`）注入 `BuildConfig` / `resValue`。共享模块使用 `com.android.library`，不发布独立 Maven；后续跨仓复用再迁私有 Maven/KMP。

> 实施现状（2026-12-26）：`apps/customer-android`、`apps/caregiver-android`、`apps/ops-android` 与 `packages/android/{core,designsystem,data}` 已落码并各自带 Gradle wrapper（8.11.1）；三端默认 `android.demoMode=true` 走内置 Demo Repository 还原 `design/client`、`design/caregiver`、`design/console/ops.html` 视觉与业务闭环；`android.demoMode=false` 时走 `GuardApiClient` + Retrofit 远程仓库：`ops-android` 对接已上线的 `/api/v1/admin/*`（登录图形验证码 + MFA、待派单、指派/改派/强制完成、时间线、陪护员列表、事故上报接口待后端实现），委托人端/接单端仅已定稿接口，其余返回 `50100`。

### 3.4 Android 硬约定

- DTO 字段与后端 JSON 对齐（camelCase）；时间 `Long` 毫秒、ID `String`、金额 `Long` 分。
- 统一解析 Envelope：`code == 0` 取 `body`，否则抛 `ApiException(code, message, httpStatus, requestId)`；`401` 刷新/登出。
- 不在客户端生成实体 ID；定位仅服务窗口采集；敏感信息不落明文本地缓存（离线缓存须加密并限最小字段）。
- Android 配色/组件走 `designsystem`，与 Web `soforge-design` 品牌色保持一致；不引入第二套 UI 框架。
- 演示模式开关 `android.demoMode`（`config/config.yaml`，默认 `true`）：仅首版后端接口未上线期间的过渡开关，后端 `/app/*`、`/caregiver/*` 接口就绪后改为 `false` 并删除 Demo 仓库；Demo 数据口径对齐 `design/client`、`design/caregiver`。

---

## 4. Go 后端（仓库根即 module 根）

- 位置：**仓库根**（`go.mod` 的 module 为 `guard-care`）；`go.mod`/`go.sum`、`cmd/`、`internal/`、`migrations/`、`Dockerfile` 均在仓库根，不设 `services/server/` 中间层（如后续上远端仓库再统一替换 module 路径）。
- **配置从 `config/` 读**：`GC_CONFIG_DIR`（本地从仓库根启动用 `GC_CONFIG_DIR=config`，与默认值一致；容器 `/app/config`），读 `config.yaml`，按需合并 `config.local.yaml`，环境变量 `GC_*` 最高优先；Casbin 的 `modelPath`/`policyPath` 相对于 `config/`（`casbin/model.conf`、`casbin/policy.csv`）。密钥不写 yaml，用 `GC_JWT_SECRET`、`GC_RUSTFS_SECRET_KEY` 等环境变量。
- 本地依赖：`docker compose up -d postgres redis rustfs`（使用仓库根 `docker-compose.yml`）。
- 启动（仓库根）：`GC_CONFIG_DIR=config go run ./cmd/api`。
- 初始化（所有环境，迁移后执行，幂等）：`GC_CONFIG_DIR=config go run ./cmd/bootstrap`；读取 `GC_BOOTSTRAP_ADMIN_USERNAME`（默认 `admin`）与 `GC_BOOTSTRAP_ADMIN_PASSWORD`（仅首次创建超管必填，只走环境变量），写入 `system_actors` 全部系统岗位与首个超管（`is_builtin=true`）并绑定 `role:platform_admin`；已存在则跳过，不重置密码。
- 测试/构建：`go vet ./...`、`go test ./...`、`go build ./...`。
- 与前端契约：字段以 `docs/工程规范与约定.md` 与 `packages/ts/contracts` 为准；Go DTO 变更同步文档/TS contracts（golden JSON 测试）。

### 4.5 发布打包（按 `apps/` 端分轨）

分轨单位＝交付端（2026-12-26 与用户定稿），一轨一份产物目录：

| 轨（＝`dist/<track>/` 与产物名前缀） | 上游工程 | 引擎 | 产物 |
|---|---|---|---|
| `server` | 仓库根 Go module `cmd/api` | go（交叉编译 + 零依赖重打包） | `server_guardcare_<os>_<arch>_setup.zip` × linux/windows × amd64/arm64 |
| `customer` | `apps/customer-android` | collect（Gradle 产物只改名核验） | `customer_guardcare_android_universal_debug.apk` |
| `caregiver` | `apps/caregiver-android` | collect | `caregiver_guardcare_android_universal_debug.apk` |
| `ops` | `apps/ops-android` | collect | `ops_guardcare_android_universal_debug.apk` |
| `adminweb` | `apps/admin-web`（`vite build` → `apps/admin-web/dist`） | collect | 静态包 zip（待 skill 拓展，见 §4.6） |
| `website` | `apps/website`（同上） | collect | 静态包 zip（待 skill 拓展，见 §4.6） |

硬口径（命名骨架、`os/arch/flavor→容器` 闭合表、`RUN.txt`/`SHA256SUMS.txt`、配置不进包）固化在打包脚本与
`.agents/skills/release-packaging/SKILL.md`，**不在各端另写字面量**；descriptor 只填 `domain` 与 `from`/`meta`。
`miniapp` 不属这三条轨的发布面（微信侧由开发者工具上传体验版/提审，无本地容器产物），故不在 `packaging.yml` 登记。

### 4.6 范式的已知缺口（web 静态包无承载位，2026-12-26 实测）

用户级 skill `release-packaging` 的闭合表只覆盖服务端/移动端/桌面安装包，`apps/admin-web`、`apps/website`
这类「架构无关的静态产物」当前**推不出合法档位**，三条拒证（`pack.cjs` 现盘行为）：

| 探针 | 实测读数 | 含义 |
|---|---|---|
| 轨名 `adminweb` + `os: web` | `PACKAGING_FAIL: 轨 adminweb 档位 os 不在范式表内："web"` | `os` 闭集无 `web` |
| 范式轨名 `client` + `os: web` | `PACKAGING_FAIL: 轨 client 档位 os 不在范式表内："web"` | 换轨名不解决，缺的是 `os` 轴 |
| `desktop`/`linux`/`arch: all` | `PACKAGING_FAIL: 轨 desktop 的 linux 档不认 arch=universal（由 all 归一），允许：amd64／arm64` | 静态包没有「与架构无关」的合法取值 |

同因还有第二条：三款安卓 App 无法共用一枚 `client` 轨（`PACKAGING_FAIL: 轨 client 档位重复：android/universal/debug`），
且档位项字段闭集只有 `os/arch/flavor/from/meta`，没有能区分 App 的字段；靠 flavor 拆会让容器推导说谎
（`bundle`→`aab`、`setup`→`apk` 与 `meta.variantName=debug` 的交叉核对相冲）。

处置：`config/packaging.yml` 按**拓展后的目标形制**一次写全六轨（安卓三轨 + web 两轨），并把「要拓展哪几道闸」登记在
`.agents/skills/release-packaging/SKILL.md`；在 skill 侧闭合表补齐之前，这五档推名会红、**不得声称已可出包**，
`--names` 只有 `server` 轨可用。不在仓内私改派生脚本绕开闸（那会变成第二套命名推导）。

---

## 5. 常用命令

```bash
# 根：安装 + 构建共享包 + 构建 Web
npm install
npm run build:packages
npm run build:web
npm run test:rules

# 开发
npm run dev:admin        # http://localhost:5173（/api 代理到 :8080）
npm run dev:website      # http://localhost:5175（H5 响应式）
npm run dev:miniapp      # 或微信开发者工具打开 apps/miniapp

# 后端（仓库根）
go vet ./... && go test ./... && go build ./...
GC_CONFIG_DIR=config go run ./cmd/bootstrap     # 初始化：system_actors + 首个超管 + Casbin 绑定（幂等）
GC_CONFIG_DIR=config go run ./cmd/api

# 依赖
docker compose up -d postgres redis rustfs

# 发布打包（先核名不搬文件，再出包；见 §4.5）
node scripts/release-pack.cjs --names      # 只推名字：与实产文件须逐字同名
node scripts/release-pack.cjs server       # 按轨出包（collect 轨永不重打包）
node scripts/release-pack.cjs --no-build   # 只校验在位，缺档记 MISSING 并非零退出
```

Android：Android Studio 分别打开 `apps/customer-android`、`apps/caregiver-android`、`apps/ops-android`；命令行需 JDK 17 + Android SDK（`local.properties` 的 `sdk.dir` 或 `ANDROID_HOME`）；在对应 App 目录执行 `./gradlew :app:assembleDebug :app:testDebugUnitTest`（Windows 用 `gradlew.bat`）。版本目录与 `config.yaml` 的 `android.versions` 必须一致（先改 `config.yaml`，再同步 `gradle/libs.versions.toml`）。

---

## 6. CI 矩阵

| Job | 触发路径 | 命令 |
|---|---|---|
| `node` | `apps/admin-web/**`、`apps/website/**`、`apps/miniapp/**`、`packages/ts/**`、`config/config.yaml` | `npm ci` → `build:packages` → `test:rules` → `build:web` → `build -w @guard-care/miniapp` |
| `go` | `cmd/**`、`internal/**`、`migrations/**`、`go.mod`、`go.sum`、`Dockerfile`、`config/**`、`docker-compose.yml` | `go vet ./...` → `go test ./...` → `go build ./...`（含 Casbin 策略单测） |
| `android` | `apps/*-android/**`、`packages/android/**`、`gradle/libs.versions.toml`、`config/config.yaml` | 三个 App 分别 `./gradlew :app:assembleDebug testDebugUnitTest`（需 Android SDK runner） |
| `docs` | `docs/**`、`design/**`、`config/README.md`、`.agents/**` | Markdown 链接检查；`.dio` XML 可解析；禁用旧栈残留（NestJS/MySQL/RN/caregiver-h5） |
| `packaging` | `config/packaging.yml`、`scripts/release-pack.cjs` | `node scripts/release-pack.cjs --names` → 与实产逐字同名；`SHA256SUMS.txt` 校验；反向臂按 `.agents/skills/release-packaging/SKILL.md` §7 配方跑（红不到＝闸门是假的）。注：§4.6 的拓展落地前，此 Job 只覆盖 `server` 轨 |

---

## 7. 新增内容检查清单

- **新增 Web 页面/应用**：React 19 + Vite + TS；引入 `soforge-design` 与 `ThemeProvider`/`MessageProvider`；在 `config/config.yaml` 的 `web` 段新增对应 app 配置并由 `vite.config.ts` 注入；根 workspaces/`build:web` 更新。
- **新增 TS 共享包**：`packages/ts/<name>`；仅放框架无关逻辑/契约/客户端；不引入 React 或 DOM 依赖。
- **新增 Android App**：复制现有 App 的 Gradle 配置 → 改 `applicationId`/`namespace`/`rootProject.name`（`applicationId` 在 `config/config.yaml` 的 `android.apps` 登记）→ `settings.gradle.kts` include 共享模块并从 `gradle/libs.versions.toml` 取版本 → 新依赖版本先加 `config.yaml` 的 `android.versions` 再同步 toml → 不复制共享代码。
- **新增 Android 共享模块**：放 `packages/android/<name>`（`com.android.library`），namespace `com.guardcare.<name>`，依赖从 `libs` 取；三个 App 需要时各自 include。
- **新增/调整权限**：改 `config/casbin/policy.csv`（或 model.conf）→ 同步架构文档 §8 + API 契约权限矩阵 → Go Casbin 单测覆盖 allow/deny。
- **新增系统身份岗位**：先改《工程规范与约定》§7.2、`docs/数据库设计.md` 的 `system_actors` 种子与 `@guard-care/contracts` 枚举，再在 `cmd/bootstrap` 补幂等种子与测试；不得新建 `staff_users` 系统账号、不得配置 Casbin 角色。
- **新增配置项**：先加到 `config/`（YAML/env/toml/Compose），再在代码中读取；禁止新增散落的 `.env` 或硬编码常量。
- **新增/改交付端（发布打包面）**：改 `config/packaging.yml` 的轨段（轨名须 `^[a-z][a-z0-9]*$`；collect 轨的 `from` 只能写上游**真产物**路径，猜一条 glob 等于埋一枚在 CI 里静默 MISSING 的档）→ 根 `package.json` 登记 `dist:<track>` → 本文 §4.5 表与 §6 CI 矩阵同步 → 重生成 `.agents/skills/release-packaging/SKILL.md` 的在册档位表。一轨一档只能对应一枚上游产物（§4.6），descriptor 不得进忽略面（`git check-ignore -v config/packaging.yml` 应为空）。

---

## 8. 架构决策（与 `.dio` 第 2 页一致）

- **为什么 App 全 Kotlin**：三端都要原生能力（推送、后台定位、离线队列、SOS、应用市场分发）；Gradle 共享模块 + 集中版本目录实现类似 Node monorepo 的“公用依赖包”；避免 RN/Flutter 的跨端桥接与原生插件维护成本。代价：无 iOS（Kotlin 仅 Android），后续有 iOS 需求再评估 KMP。
- **为什么 Web 全 React + soforge-design**：运营后台与官网/H5 共享 React 生态与自研组件库，统一主题、可访问性与视觉；避免 Ant Design 等外部库与自研体系双轨。代价：`soforge-design` 需持续维护，业务新组件优先回馈组件库。
- **为什么小程序单独**：小程序仍是微信内获客/轻下单渠道，但运行时非 DOM、非 App；Taro + React 18 共享 TS 契约，不复用 `soforge-design` 组件，避免兼容层拖累。
- **Go 与 TS 的契约边界**：Go 不 import TS，TS 不 import Go；靠 `contracts`、OpenAPI、golden JSON 测试与文档保持字段/错误码/时间/ID 一致。
