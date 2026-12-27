# AGENTS.md · 守伴 GuardCare Agent 工作规范

> 本文件约束在本仓库工作的所有编码 Agent（Claude Code / Codex / Cursor / WorkBuddy 等）。
> 内容只定「怎么干活」；业务口径、字段、接口、表结构以 `docs/` 为唯一权威源，两者冲突时以 `docs/` 为准并先修本文件。

## 0. 每次开工先做的事

1. 读 `docs/README.md`：文档索引 + 当前仓库状态（是否已授权落码）。
2. 读 `.agents/skills/guard-care-project/SKILL.md`（项目管理总则，所有任务必读）。
3. 按任务面加载专项 skill，不凭记忆写：
   - 后端 Go/DDD/Casbin/Outbox/SQL → `guard-care-backend`
   - Web React/Vite/`soforge-design` → `guard-care-web-ui`
   - Android Kotlin/Compose → `guard-care-android`
   - 小程序 Taro → `guard-care-miniapp`
4. 涉及具体规则（状态机、报价、权限、错误码、表结构）时，先查 `docs/` 对应章节与 `config/`，再动手。

## 1. 新需求流程：先讨论定方案 → 落文档与设计 → 业务闭环 → 才能提醒实施

任何**新需求或口径变更**，Agent 必须按以下顺序推进，不得跳步、不得倒置：

1. **先讨论，不急着写**：收到需求先复述目标与范围，列出影响面（端 / 模块 / 文档 / 设计 / 接口 / 表 / 权限 / 合规 / 价格结算），提出方案选项与取舍，与用户讨论到**方案明确**为止。方案未确认前，不修改任何文件、不写代码。
2. **方案明确后先落文档**：把定稿方案写进 `docs/` 对应文档（业务规则、状态机、价格、接口、表结构、权限矩阵；按需同批更新 `config/`、`config/casbin/`、`.agents/skills/`）。文档是权威源，一律先文档后实现。
3. **同步落设计稿**：涉及界面、流程或交互变化，同批落 `design/` 中受影响端的设计稿（`console` / `client` / `caregiver` / `website` / `miniapp`），保持纯静态可交互、无外链可离线、hash 深链、沿用 `design/assets/guardcare.css` 基座；设计稿口径必须与 `docs/` 一致。
4. **业务闭环自检（必须通过）**：落库前逐项核对，确保需求不把业务闭环打破：
   - 主流程每一环（下单 → 支付 → 派单 → 接单 → 履约/签到 → 完成 → 结算 → 售后/退款）在文档、状态机、接口、表、权限、设计页上都有对应且首尾相接；
   - 涉及的端与角色（委托人 / 陪护 / 运营 / 客服 / 财务 / 平台）入口与权限矩阵同步；
   - 异常路径（取消、超时、拒单、改派、越权、资质失效、围栏外签到、事故冻结）有明确处理口径；
   - 价格 / 结算 / 账本 / 分账口径一致，不出现只改一端的情况；
   - 新增字段 / 枚举 / 错误码已登记，旧数据与旧接口兼容；合规与禁用词自检通过。
   发现缺口就先补进文档与设计，不把断头留给实施。
5. **此时才可提醒实施**：只有方案定稿、文档与设计稿均已落库、业务闭环自检通过后，Agent 才可明确告知用户「需求与方案已定稿，可以安排实施」。在此之前不得催实施、不得以「先搭骨架」为由提前落码；用户明确下达「开始落码 / 开始实施」授权后，才可创建或修改代码文件（见 §2）。

> 唯一例外：纯措辞修订、错别字、失效链接修复等不改变业务口径的小改，可跳过第 3 步，但仍需自检业务闭环并在回复中说明「不影响口径与闭环」。

## 2. 硬门禁（任何情况不可绕过）

1. **未获授权不落码**：用户明确说出「开始落码 / 可以写代码 / 开始实施」之前，只允许改 `docs/`、`design/`、`config/`、`.agents/`、`AGENTS.md`、`.workbuddy/`；不得在 `apps/`、`packages/`、`cmd/`、`internal/`、`scripts/` 或仓库根创建/写入任何代码或构建文件（空目录存在不代表可写）。
2. **文档是权威源**：口径变化必须同批更新 `docs/` 对应文档（端点/表结构 → API 清单/数据库设计；权限 → 架构 §8 + `config/casbin/` + 权限矩阵；配置 → `config.yaml` 与 `docs/`）；代码与文档冲突时先改文档。
3. **不虚构执行**：没有实际运行的构建、测试、真机/审核验证，一律写「未执行」并说明原因；禁止编造命令输出、版本号、接口返回、依赖可用性。计划不能写成实测。
4. **破坏性操作先确认**：枚举/错误码/字段只增不删、不改义；确需改义、改路径、删表、重命名/删除文件、调整权限模型或 `config.yaml` 结构，先说明影响面并取得用户确认。
5. **合规红线写进代码**：资质门禁、合同/同意书快照、医疗边界、定位采集窗口、事故冻结必须由服务端硬校验；文案禁用「治疗、疗效、包好、包挂号、专家号保底、替代医生」，不输出医疗建议或疗效表述。
6. **密钥不入库**：JWT、数据库密码、RustFS/支付/短信密钥不得出现在 yaml、代码、日志、提交或回复中，走 `GC_*` 环境变量。
7. **`.dio` 不顺手改**：`design/守伴-系统架构图.dio` 仅在任务明确要求调整架构图时修改，并保持 XML 可解析。

## 3. 工程组织红线（明文）

### 3.1 后端 Go：遵循 Go 官方标准布局（仓库根即 Go module 根，`cmd/` 启动 + `internal/` 核心）

- **仓库根即 Go module 根**：`go.mod`（module `guard-care`）、`go.sum`、`cmd/`、`internal/`、`migrations/`、`Dockerfile` 均在仓库根，不设 `services/server/` 中间层。
- **启动项命令只放 `cmd/`**：`cmd/api`（HTTP API 进程）、`cmd/worker`（Outbox/异步 Worker）、`cmd/bootstrap`（系统初始化：`system_actors` + 首个超管 + Casbin 绑定，所有环境幂等可重跑）、`cmd/seed`（开发/测试演示种子，仅 dev/staging）；每个 `cmd/<name>/main.go` 只做配置加载、依赖装配与进程启动，不写业务逻辑；新增可执行进程同样落 `cmd/<name>/`。
- **核心代码只放 `internal/`**：按 `docs/后端DDD架构.md` 组织四层（`interfaces` → `application` → `domain` ← `infrastructure`）、`modules/<模块>`、`shared/kernel`、`shared/integration`、`bootstrap`；模块由 `cmd/api` 统一调用 `Register(router, deps)` 装配。
- 数据库迁移只放 `migrations/`（`000001_init.up.sql` / `.down.sql`）。
- 不在仓库根另起第二套 `internal/`、`pkg/`、`src/` 代码目录（`internal/` 是唯一核心落点，`cmd/` 是唯一入口落点）；确需新增顶层目录，先改 `docs/` 并取得用户确认。
- 依赖方向不可破坏：`domain` 不 import Gin/GORM/Redis，`application` 不 import `interfaces`；外部调用接收 `context.Context`；时间与 ID 只经 `shared/kernel/clock`、`shared/kernel/id`。

### 3.2 Web / 小程序：monorepo 共用根 `node_modules`

- 所有 TS 端（`apps/admin-web`、`apps/website`、`apps/miniapp`、`packages/ts/*`）统一由仓库根 `package.json` 的 npm workspaces 管理，**共用仓库根唯一一份 `node_modules` 与唯一一份 `package-lock.json`**；只允许用 npm，不混入 pnpm/yarn。
- 不在 `apps/<app>` 或 `packages/ts/<pkg>` 下另建 `node_modules`、独立锁文件、独立 `tsconfig` 基线或第二套构建配置；`tsconfig.base.json` 与公共脚本在根统一维护。
- 依赖版本统一在根或各 workspace 声明一次即可，不出现同一依赖多份副本、各 App 各自升级版本；新增依赖先判断归属（根通用依赖 / 某 workspace 专属），安装只在根执行。
- 跨端共享的契约、枚举、错误码、领域纯函数、API 客户端一律进 `packages/ts/{contracts,domain-rules,api-client}`，经 `@guard-care/*` 包名引用；app 之间不互相 import，不复制粘贴共享代码。
- 配置只来自根 `config/config.yaml`（+ 本机 `config/config.local.yaml`），Web 由 `vite.config.ts` 构建期读取注入；不在各 App 另放 `.env*` 作为配置源。
- Web 与小程序构建/类型检查统一走根脚本（`npm run build:packages`、`build:web`、`test:rules` 等），不各写一套等效脚本另起炉灶。

### 3.3 Android：多端 Kotlin 共用一套 Gradle 共享模块与版本目录

- 三款 App（`apps/customer-android`、`apps/caregiver-android`、`apps/ops-android`）各自可被 Android Studio 独立打开，但**共用** `packages/android/{core,designsystem,data}` 共享模块与仓库根唯一一份 `gradle/libs.versions.toml` 版本目录：各 App 的 `settings.gradle.kts` 通过相对路径 `include` 共享模块，并从 `../../gradle/libs.versions.toml` 读取版本（不复制版本目录、不各自维护一份版本清单）。
- 依赖版本的唯一权威源是 `config/config.yaml` 的 `android.versions`；改动顺序固定：先改 `config.yaml` → 再同步派生 `gradle/libs.versions.toml`。各 App 的 `build.gradle.kts` 只引用 `libs.*`，不硬编码版本号。
- 公共能力只进共享模块：网络与 Envelope（`packages/android/core`）、主题与基础组件（`packages/android/designsystem`，`GuardCareTheme`）、DTO 与 Repository（`packages/android/data`）；三端不各自复制一份客户端、DTO、主题或组件，不引入第二套 UI/网络库。
- 三端差异只体现在 `applicationId`（`com.guardcare.customer` / `com.guardcare.caregiver` / `com.guardcare.ops`）、应用名与业务页面；Android 与 Web / 小程序共用同一 HTTP 契约。
- 不在仓库根再建一个「总 Gradle 工程」或在 App 内再嵌一套独立共享模块副本；新增共享模块先改 `docs/Monorepo工程指南.md`。

## 4. 工作方式

- **先理解再动手**：读相关文件与调用点（Grep/Glob 定位），确认边界与权威出处，再改。不盲改，不凭训练记忆补全本仓口径。
- **最小改动**：只碰与任务相关的文件。不顺手重构、不批量格式化、不删除看似无用的注释/代码、不改无关配置；发现旁支问题记下并报告，不擅自扩大范围。
- **不造第二套**：不新建第二套 UI 组件库（Web 只用 `soforge-design`，Android 只用 `designsystem`）、第二套权限实现（只用 Casbin）、第二份配置文件（只落 `config/config.yaml` + `config.local.yaml` + `casbin/`）、第二套状态机/规则实现（规则在服务端与共享包，前端只展示与预校验）、第二份依赖树/版本目录（见 §3）。
- **一次一个可验证目标**：多步任务先简要列出改动面再执行；每步改完即验证，不攒到最后。
- **不确定先查再问**：实现细节、仓库现状能通过读文件/文档/运行验证解决的，自行查证不打扰用户；但新需求与口径方案一律先按 §1 与用户讨论确认。需要用户取舍时给选项与后果，一次问清。
- **失败诊断后再重试**：同一方法失败两次即停下换路径或上报，不靠重复执行碰运气，不隐藏报错。遇到权限/沙箱拒绝视为最终结果，不换工具绕过。
- **读取有节制**：按需定位而非整库通读；跳过 `node_modules/`、构建产物与锁文件细节；已读过的内容不重复读。
- **记录长期结论**：完成实质改动后，将结论、口径决策、用户约定追加到 `.workbuddy/memory/YYYY-MM-DD.md`（只追加不覆盖）；跨会话的项目约定写入 `.workbuddy/memory/MEMORY.md`。
- **临时文件统一落盘，禁止随处散落**：
  - 所有临时产物（调试脚本、日志、测试输出、截图/录屏、`.miora` 截图画布、临时可执行文件、临时构建产物、SQL 探针等）一律写入 **`.workbuddy/tmp/`** 或**系统临时目录**；用完即删，不长期堆积。
  - **禁止**在仓库根目录或 `apps/`、`packages/`、`cmd/`、`internal/`、`docs/`、`design/`、`migrations/`、`config/`、`scripts/` 等源码/文档目录下创建任何临时文件或临时目录；误落的临时文件必须立即迁出并恢复现场。
  - 明确禁落仓库根的典型产物：`*.miora` / `miora-canvas/`（截图式画布）、`bootstrap.exe`、`qscratch/`、`scratch/`、`tmp/`、`build/`（非 Go/前端/Android 标准构建目录之外的临时构建产物）等。
  - 构建产物只允许落各自标准输出目录（`apps/admin-web/dist`、`apps/website/dist`、`packages/ts/*/dist`、Go `go build` 默认缓存或 `-o .workbuddy/tmp/`、Android `build/` 等），已被 `.gitignore` 忽略；`go build -o`、`go test -c` 等生成可执行/测试二进制时必须指定输出到 `.workbuddy/tmp/` 或系统临时目录，不得在仓库根留下 `*.exe` / `*.test`。
  - `.gitignore` 已忽略 `*.miora`、`miora-canvas/`、`qscratch/`、`scratch/`、`**/.miora/`、`/tmp/`、`*.exe`、`build/`、`.workbuddy/` 等；忽略只是兜底，不能替代落盘约定。
  - 收尾前自查：`git status --porcelain` 中仓库根不得出现未跟踪的临时文件/目录、不得出现未被忽略的大体积二进制或画布文件；发现即清理或迁入 `.workbuddy/tmp/` 后再交付。

## 5. 各类落点的执行口径

| 任务面                                         | 权威文档                                                   | 关键约束                                                                                                                                                        |
| ------------------------------------------- | ------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 后端 Go（仓库根）                            | `docs/后端DDD架构.md`、`docs/API契约与接口清单.md`、`docs/数据库设计.md` | 仓库根即 Go module 根（module `guard-care`）；启动入口只在 `cmd/`、核心代码只在 `internal/`；四层 DDD，`domain` 不 import Gin/GORM；`Register` 由 `cmd/api` 统一装配；迁移放 `migrations/` |
| Web `apps/admin-web`、`apps/website`         | `docs/Monorepo工程指南.md`、`docs/工程规范与约定.md`               | React 19 + Vite + TS + `soforge-design`；共用根 `node_modules` 与根锁文件；配置由 `vite.config.ts` 构建期读 `config/config.yaml`                                                |
| Android `apps/*-android`、`packages/android` | 同上 + `guard-care-android`                              | Kotlin + Compose；共用 `packages/android/*` 与根 `gradle/libs.versions.toml`；版本权威源是 `config.yaml` 的 `android.versions`，先改 yaml 再同步派生                                              |
| 小程序 `apps/miniapp`                          | 同上 + `guard-care-miniapp`                              | Taro 4 + React 18；共用根 `node_modules`；不用 `soforge-design` 的 DOM 组件                                                                                             |
| 共享 TS 包 `packages/ts`                       | `docs/Monorepo工程指南.md`                                 | 只经 `@guard-care/*` 引用；不跨 app import；不各自装依赖                                                                                                                     |
| 设计稿 `design/`                               | `design/README.md`                                     | 纯静态可交互 HTML、无外链可离线、支持 hash 深链；五端共享 `design/assets/guardcare.css`，品牌主色 `#0E6B5C`                                                                             |
| 配置 `config/`、`config/casbin/`               | `config/README.md`、`docs/守伴-项目架构文档.md` §8/§9           | 改动必须同步 `docs/` 与对应 skill                                                                                                                                    |

## 6. 不可漂移的数据与接口口径

- 主键 ULID（26 位，`char(26)`，服务端生成）；业务单号独立，不作主键。
- 所有时间戳为 Unix 毫秒整数（Go `int64` / DB `BIGINT` / TS `number` / Kotlin `Long`）；`deletedAt = 0` 表示未删除；区间左闭右开；服务端只经 `shared/kernel/clock` 取时间。
- 金额一律整数「分」（`*Cents`），不用浮点。
- 所有 HTTP 响应（含错误）为 `{ code, message, body }`，`code=0` 成功；保留 HTTP 状态语义；错误码只增不改义，新码先在 `docs/工程规范与约定.md` 登记。
- 列表用游标分页 `{ items, nextCursor, hasMore }`；写接口按规范带 `Idempotency-Key`。
- 权限统一 Casbin（`sub, dom, obj, act` + `keyMatch2`），中间件链 `Auth → Casbin → DataScope`，禁止 `if role == "admin"` 式硬编码。
- 数据查询一律带 `deleted_at = 0`；追加型表不软删。
- 操作者身份统一 `actor_type` ∈ `STAFF`（管理身份）/ `CUSTOMER`（用户端/委托人）/ `CAREGIVER`（守护端/接单人）/ `SYSTEM`（系统身份）；日志/审计写 `actor_type` + `actor_id` + `actor_name`（写入时快照）；系统身份无 JWT、无登录、无 Casbin 策略（不设 `role:system`），只能服务端内部经 `shared/kernel/actor` 构造，岗位码见《工程规范与约定》§7.2；`SYSTEM` 不得用于需人工决策的高危操作；系统身份与首个超管由 `cmd/bootstrap` 幂等初始化创建（`system_actors` + `staff_users.is_builtin=true` + `role:platform_admin`）。

## 7. 验证与交付

- **完成定义（DoD）**：改动在正确层、无跨端/跨层私有依赖；目录与依赖组织符合 §3；规则有单测；契约一致；配置与密钥合规；文档/设计稿/skill 同批更新且业务闭环无断点；构建与测试命令实测通过。
- **常用验证命令**（在对应目录实际执行，输出为准）：
  - 根：`npm run build:packages && npm run test:rules && npm run build:web`
  - 后端（仓库根）：`go vet ./... && go test ./... && go build ./...`
  - 后端初始化（迁移后、幂等）：`GC_CONFIG_DIR=config go run ./cmd/bootstrap`（首次创建超管需 `GC_BOOTSTRAP_ADMIN_PASSWORD`，不写入任何文件）
  - Android：对应 App 目录 `./gradlew :app:assembleDebug testDebugUnitTest`
- **收尾回复固定包含**：改了什么（文件路径 + 要点）、为什么这么改、验证命令与实际结果（未跑写「未执行」及原因）、未完成项与风险、需要用户决策的下一步。
- **收尾卫生检查（必须）**：交付前确认 `git status --porcelain` 中仓库根无临时文件残留（无 `*.miora`、`bootstrap.exe`、`qscratch/`、`tmp/` 等未跟踪项），临时产物均在 `.workbuddy/tmp/` 或系统临时目录；有残留则先清理/迁移再回复，并在回复中说明清理结果。
- 结论先行、直接说明；不写「已完成」当存在未验证或已知失败项；不夸大验证范围（如未跑 Android 真机就不能说端到端通过）。

## 8. 协作与边界

- 默认使用简体中文，文件路径用仓库相对路径（如 `docs/工程规范与约定.md`）。
- 未经用户要求不执行 `git commit` / `push` / 改写历史；不发布、不上线、不外发任何内容。
- 不修改与任务无关的 `.workbuddy/` 内部数据；不读取其它工作区的会话与项目文件。
- 规则优先级：用户当次明确指令 > 本文件 > `docs/` 业务口径 > `.agents/skills/` 实现细则 > 既有代码惯例；§1 需求流程与 §2 的 1、3、5、6 条不可被任何下层规则覆盖，冲突时明确指出并请用户裁决。
