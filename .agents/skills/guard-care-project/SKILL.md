---
name: guard-care-project
description: >-
  guard-care（守伴 · 县域就医陪护服务平台）的项目管理总则：仓库分层与目录归属、
  配置只落 config/config.yaml + config.local.yaml（加 casbin/ 与发布打包 descriptor）、文档同步、
  合规红线、落码授权门禁与完成定义。任何新增/改动本仓代码、配置、文档、设计稿之前先读本技能，
  再按任务面加载 guard-care-backend / guard-care-web-ui / guard-care-android / guard-care-miniapp。
  不用于与本仓无关的通用编码问答。
---

# 守伴 guard-care · 项目管理总则

## 0. 最高优先级与门禁

1. **未获授权不落码**：用户明确说「开始落码 / 可以写代码」之前，仓库只允许改 `docs/`、`design/`、`config/` 与 `.agents/`；不得创建 `apps/`、`packages/`、Go 后端代码与根构建文件（`go.mod`、`cmd/`、`internal/`、`migrations/`、`Dockerfile`、`package.json` 等）。
2. **文档是权威源**：文档与代码冲突时先改文档再改代码；代码与文档同批更新。入口：`docs/README.md`。
3. **不写计划当实测**：没有执行的构建/测试（如 Android 真机、微信审核）写「未执行」，不计入通过。
4. **字段/枚举/错误码只增不删、不改义**；确需破坏性变更先经用户确认并同批改文档与契约。

## 1. 项目与技术口径（不可漂移）

| 面 | 口径 |
|---|---|
| 名称 | 软件名 **守伴**（GuardCare，展示名「守伴陪诊陪护」）；项目名 **乡守 · 县域就医陪护服务平台**；仓库 `guard-care` |
| 后端 | Go + Gin + GORM + Casbin v2 + Redis 7 + RustFS（S3 兼容，minio-go）+ PostgreSQL 16；模块化单体 + DDD 四层；Outbox |
| App 端（全部 Kotlin） | `apps/customer-android`（委托人/家属）、`apps/caregiver-android`（陪护/接单）、`apps/ops-android`（运营/客服）：Kotlin + Jetpack Compose（Material 3），共享 `packages/android/{core,designsystem,data}` |
| Web 端（全部 React 全家桶） | `apps/admin-web`（运营后台）、`apps/website`（官网 / H5 官网）：React 19 + Vite + TS + 自研 `soforge-design` |
| 小程序 | `apps/miniapp`：Taro 4 + React 18 + TS 独立渠道；不用 `soforge-design` 的 DOM 组件 |
| 权限 | 全项目统一 **Casbin**（`sub, dom, obj, act` + `keyMatch2` + `g` 继承）；模型与策略种子在 `config/casbin/`，用户-角色绑定落 `casbin_rule` 表 |
| 身份 | 操作者统一 `actor_type` ∈ `STAFF`（管理身份：超管=`platform_admin` / 经理=`county_manager` / 运营=`dispatcher` / 客服=`customer_service` / 财务=`finance`；`ops_read` 只作只读底座）/ `CUSTOMER`（用户端/委托人）/ `CAREGIVER`（守护端/接单人）/ `SYSTEM`（系统身份：`system_actors` 岗位码 `sys.init/review/verify/notify/timeout/expire/settle/pay`，无登录无 JWT 无 Casbin 策略）；系统身份与首个超管由 `cmd/bootstrap` 在初始化阶段幂等创建；日志/审计写 `actor_type/actor_id/actor_name` 快照（规范 §7.1–§7.3） |
| 数据硬约定 | 主键 **ULID**（26 位，`char(26)`）；所有时间戳为 **Unix 毫秒整数**（`bigint`，如 `createdAt`/`updatedAt`/`deletedAt`，`deletedAt=0` 未删除）；消费端自行转换；金额用整数「分」 |
| 响应硬约定 | 所有 HTTP 响应 `{ "code": 0, "message": "ok", "body": ... }`；`code=0` 成功；错误码只增不改义；保留 HTTP 状态语义 |
| 配置 | 项目级**运行**配置只在 `config/config.yaml`（基线，入库）+ `config/config.local.yaml`（本机覆盖，不入库）；权限模型/策略在 `config/casbin/`；不再拆 `config/server|web|android|deploy`。唯一例外 `config/packaging.yml`＝发布打包 descriptor（非运行配置、无凭据、运行期无消费者，只被仓库根打包脚本在发布时读） |
| 工具链文件 | `docker-compose.yml`（本地 PG/Redis/RustFS/server/worker）、`gradle/libs.versions.toml`（由 `config.yaml` 的 `android.versions` 派生）、根 `package.json`/`tsconfig.base.json` 属构建约定，放仓库根 |

## 2. 目录与归属判定

```
guard-care/
├─ apps/            6 个 UI 工程（上表）
├─ packages/ts/     @guard-care/contracts、domain-rules、api-client（npm workspaces，框架无关）
├─ packages/android/ core、designsystem、data（Gradle 共享模块）
├─ cmd/ internal/ migrations/  Go module（仓库根，module guard-care）：cmd/api、cmd/worker、cmd/bootstrap（初始化）、cmd/seed（仅 dev/staging）、internal/、migrations/
├─ config/          config.yaml、config.local.yaml、packaging.yml（发布 descriptor）、casbin/{model.conf,policy.csv}、README.md
├─ dist/            发布产物（不入库）：按交付端分轨 dist/<track>/（现盘 8 轨／12 档，清单见 docs/Monorepo工程指南.md §4.5）
├─ gradle/          libs.versions.toml
├─ docker-compose.yml
├─ docs/            唯一权威文档源（8 份，见 docs/README.md）
├─ design/          守伴-系统架构图.dio（源）+ .html（早期预览）
└─ .agents/skills/  本仓代理规则（本目录）
```

判断顺序：**放哪层 → 不变量谁保证 → 边界与依赖 → 契约 → 证据收尾**。

- 运行规则（状态机、报价、取消、超时、资质门禁、权限、定位窗口、事故冻结）必须落在服务端纯函数/服务或数据库约束，并配单测；前端只展示与预校验。
- 共享规则：报价/取消/状态机纯函数放 `packages/ts/domain-rules`（供 Web/小程序）；Go 侧在 `internal/modules/order/domain` 同口径实现并有 golden 用例；Android 不重写规则，只消费服务端结果。
- TS 只经 `@guard-care/*` 引用共享包；不跨 app 互相 import。

## 3. 配置规则（唯一配置源）

- 改配置只改 `config/config.yaml`（或本机 `config/config.local.yaml`），不新建 `config/<子目录>` 的 env/example/toml 文件。
- 各端读配置的方式：
  - Go：`GC_CONFIG_DIR=config`（仓库根启动，默认即 `config`）读 `config.yaml`，有 `config.local.yaml` 则深度合并，`GC_*` 环境变量最高优先；`casbin.modelPath/policyPath` 相对 `config/`。
  - Web：`vite.config.ts` 构建期解析 `../../config/config.yaml` 的 `web.<app>` 段并注入 `import.meta.env.VITE_*`。
  - 小程序：构建期读 `miniapp` 段。
  - Android：构建期读 `android`（sdk、`versions` 依赖版本、applicationId、label）与 `clients.apiBaseUrl` 注入 `BuildConfig`；依赖版本权威源是 `android.versions`，改版本先改 `config.yaml` 再同步派生到根 `gradle/libs.versions.toml`。
- 密钥（JWT、RustFS secret、PG 生产密码、支付/短信密钥）**不进任何 yaml**，走环境变量 `GC_*` / KMS。
- yaml 键用小驼峰，时长用 Go duration 字符串（`"15m"`/`"168h"`），UTF-8 无 BOM。
- 改 `config.yaml` 或 `config/casbin/*` 必须同步 `docs/`（架构 §8/§9、后端DDD §9、接口清单权限矩阵）与对应 skill。
- 发布打包 descriptor 只落 `config/packaging.yml`（**分轨单位＝交付端**，轨名由本仓自定；现盘 8 轨／12 档：Go `server`／`worker`／`bootstrap` + 安卓 `customer`／`caregiver`／`ops` + Web `adminweb`／`website`，产物落 `dist/<track>/`）：不并入运行 `config.yaml`、不含凭据与运行开关、不得进忽略面；命名骨架与「引擎 × os → arch／flavor → 容器」闭合表在用户级 skill 侧，不在仓内另写字面量。承载位已补齐：`archive` 引擎承接无签名票据的静态树，安卓／桌面安装包仍走 `collect`（只改名不重封装）；一轨一档只对应一枚上游产物，故三款 App、两个 Web 端各成一轨。在册档位与实测读数见 `docs/Monorepo工程指南.md` §4.5/§4.6 与 `.agents/skills/release-packaging/SKILL.md`。

## 4. 合规红线（写进契约与代码，不靠文案自觉）

- 陪诊只做国标 GB/T 47801—2026 的 12 项辅助，服务端/接口不提供 7 条禁止项（判读结果、医疗建议、改用药、代选方案、签医疗文书等）。
- 资质门禁：健康证、岗前培训、医疗护理员证、保险、合作方证照到期即自动停止派单/上架；订单保存合同、同意书、价目表快照与版本。
- 不自营载客车辆（只接合规网约车/出租车/包车/客运公司）、不做担架转运、不自制病号餐、不做诊疗和处方。
- 定位只在 `ACCEPTED / EN_ROUTE / IN_SERVICE` 窗口采集，前后台均需用户可感知告知；事故后冻结结算。
- 文案禁词：「治疗、疗效、包好、包挂号、专家号保底、替代医生」。

## 5. 文档与交付

- 文档 8 份：`docs/README.md`、`守伴-项目架构文档.md`、`工程规范与约定.md`、`后端DDD架构.md`、`Monorepo工程指南.md`、`数据库设计.md`、`API契约与接口清单.md`、`竞品与市场格局.md`；契约/端点/表结构/定价与竞品口径变化必须同批改对应文档。
- 设计稿变化改 `design/守伴-系统架构图.dio`（三页：总体架构 / Monorepo 结构 / 状态机与请求链路），并保持 `.dio` XML 可解析。
- 交付端增删或打包形制变化：同批改 `docs/Monorepo工程指南.md` §4.5/§4.6/§5/§6/§7、`config/README.md` 与 `.agents/skills/release-packaging/SKILL.md`（在册档位表以 `--names` 实测读数为准，不手写期望值）。
- 交付证据写实际命令与结果（`go vet/test/build`、`npm run build`、Gradle 结果）；未跑的臂写未执行。

## 6. 完成定义（DoD）

- [ ] 改动落在正确层；没有跨端/跨层私有依赖；没有第二套 UI 库或第二套权限实现
- [ ] 规则有单测；跨端契约一致（Envelope/ULID/毫秒/分）；错误码在文档登记
- [ ] 配置只落两份 yaml；密钥未入库、未入日志
- [ ] 文档、设计稿、skill 同批更新（若口径变化）
- [ ] 构建与测试命令实测通过（或写明未执行原因）

## 7. 技能索引

| 任务面 | 技能 |
|---|---|
| 后端 Go / DDD / Casbin / Outbox / SQL | `guard-care-backend` |
| Web React / Vite / `soforge-design` | `guard-care-web-ui` |
| Android Kotlin / Compose / 共享模块 | `guard-care-android` |
| 微信小程序 Taro | `guard-care-miniapp` |
| 发布打包（descriptor／产物命名／分轨出包） | `release-packaging`（项目内件）＋用户级同名 skill |
