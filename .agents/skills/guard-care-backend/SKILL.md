---
name: guard-care-backend
description: >-
  guard-care 后端（Go + Gin + GORM + Casbin + Redis + RustFS + PostgreSQL，DDD 四层、模块化单体）
  的实现细则：目录结构、模块清单与依赖规则、BaseModel（ULID + 毫秒时间戳）、Unified Envelope
  {code,message,body}、错误码、Casbin 中间件与权限矩阵、Outbox + Redis Streams、RustFS、
  数据库迁移与测试。新增/修改仓库根 Go 后端（`go.mod`、`cmd/`、`internal/`、`migrations/`）或 config/casbin 时使用；不用于纯前端或通用 Go 问答。
---

# 守伴后端 · Go DDD 实现细则

权威来源：`docs/后端DDD架构.md`、`docs/数据库设计.md`、`docs/API契约与接口清单.md`、`docs/工程规范与约定.md`。本技能给执行口径，冲突时先改文档。

## 1. 工程与依赖规则

- 位置：**仓库根即 Go module 根**（module `guard-care`）：`go.mod`/`go.sum`、`cmd/`、`internal/`、`migrations/`、`Dockerfile` 均在仓库根，不设 `services/server/` 中间层；入口 `cmd/api`、`cmd/worker`、`cmd/bootstrap`（系统初始化，所有环境幂等）、`cmd/seed`（仅 dev/staging）。
- 分层：`interfaces → application → domain ← infrastructure`；`domain` 不 import GORM/Gin/Redis；`application` 不 import `interfaces`。
- 模块清单（14）：`iam`、`customer`、`catalog`、`order`、`dispatch`、`fulfillment`、`caregiver`、`partner`、`payment`、`settlement`、`compliance`、`content`、`audit`、`health`。首版完整实现 `health` + `iam` + `order`，其余先 `doc.go` 占位。
- 模块间只经应用服务/领域事件交互，禁止跨模块直接查表；共享内核只放 `shared/kernel`（ID、时钟、错误、分页、金额）与 `shared/integration`。
- 每个模块提供 `Register(router, deps)` 或 `Module` 构造，由 `cmd/api` 统一装配；不建第二套装配根。

## 2. 数据与命名硬约定

- **主键**：ULID 26 位，数据库 `char(26)`；由 `shared/kernel/id` 在 `BeforeCreate` 生成（不在客户端生成）；业务单号另设（如 `OD`+日期+序列）。
- **时间戳**：所有 `createdAt`、`updatedAt`、`deletedAt` 及业务时间字段为 `bigint` Unix 毫秒；`deletedAt=0` 表示未删除；不用 GORM 内置 `gorm.DeletedAt`，查询统一带 `deleted_at = 0`（`ScopeActive`）；服务端只经 `shared/kernel/clock` 取时间。
- **金额**：整数分（`bigint`）；禁止浮点。
- **枚举**：字符串常量 + 白名单校验，只增不改义。
- **表名**：蛇形复数（`orders`、`order_status_logs`）；Go 结构体小驼峰字段 + `json` camelCase + `gorm` column 蛇形。
- **软删除**：仅业务表；`audit_logs`、`order_status_logs`、`payment_transactions` 只追加不删。
- **索引**：列表查询字段、外键、`(county_id, status, created_at)` 类组合索引必须建；`casbin_rule` 由 gorm-adapter 维护，不套 ULID/毫秒规范。
- **迁移**：SQL 文件在 `migrations/`（仓库根，`000001_init.up.sql` / `.down.sql`）；生产禁止 AutoMigrate；expand → migrate → contract。

## 3. 统一响应与错误码

- 所有接口返回 `{ "code": 0, "message": "ok", "body": ... }`；`code=0` 成功；失败时 `HTTP 状态` 保留语义（400/401/403/404/409/422/429/500），`body` 为 `null` 或校验详情。
- 错误码段：`0` 成功；`10xxx` 通用/参数；`20xxx` 认证授权（含 CASBIN 拒绝）；`30xxx` 用户/患者；`40xxx` 订单/派单/履约/资质；`50xxx` 支付/退款/结算；`60xxx` 存储/第三方；`70xxx` 合规/审计；`9xxxx` 系统。新错误码必须在 `docs/工程规范与约定.md` 表登记后再写常量。
- 领域错误走 `shared/kernel/errs`（`Code + HTTPStatus + Message + Details`），handler 只做映射；禁止把 DB 错误原文透给客户端。
- 金额、手机号、身份证等在日志与响应中脱敏；RequestId（ULID）写响应头 `X-Request-Id` 与日志。

## 4. 中间件与 Casbin

顺序固定：`RequestId → Logger → Recovery → CORS → RateLimit → Auth(JWT) → Casbin → DataScope → Idempotency(写接口) → Handler → ErrorHandler`。

- Auth：JWT `aud` 区分 `mini / app / caregiver / admin`；access 15 分钟、refresh 7–30 天且可吊销；`ops-android` 复 `/api/v1/admin/*`。
- **Casbin**：`config/casbin/model.conf`（`r = sub, dom, obj, act`、`p = sub, dom, obj, act`、`g = _, _`、`m = g(r.sub, p.sub) && (r.dom == p.dom || p.dom == "*") && keyMatch2(r.obj, p.obj) && (r.act == p.act || p.act == "*")`）；策略种子 `config/casbin/policy.csv` 启动时幂等导入 `casbin_rule`（gorm-adapter）。
- 角色：`role:platform_admin`、`role:county_manager`、`role:dispatcher`、`role:finance`、`role:customer_service`、`role:ops_read`、`role:caregiver`、`role:customer`；继承用 `g` 行；`policy.csv` 只放角色策略，不放具体用户。
- 公开白名单：`/healthz`、`/readyz`、`/api/v1/admin/auth/{captcha,login,mfa/verify,refresh,password/forgot/send,password/forgot/verify,password/forgot/reset}`（其他渠道仅限同类登录/验证码/刷新/找回密码公开端点）、`/api/v1/meta/config`、`/api/v1/webhooks/*`；`auth/logout`、`auth/password/change`、`/me` 受保护并过 Casbin。
- **两层校验**：Casbin 判「角色能否调该路由」；应用层再判县区/资源归属/订单归属（`DataScope` + repo 条件）。不把对象级权限塞进 Casbin。
- 改 `model.conf`/`policy.csv` 必须同步 `docs/工程规范与约定.md`、`docs/API契约与接口清单.md` 权限矩阵，并补 allow/deny 单测；policy.csv 必须 UTF-8 无 BOM（首行带 BOM 会导致首条策略失效）。

### 4.1 操作者身份与系统身份（`shared/kernel/actor`）

- `actor_type` 四类：`STAFF`（管理身份：超管 `platform_admin` / 经理 `county_manager` / 运营 `dispatcher` / 客服 `customer_service` / 财务 `finance`；`ops_read` 仅只读底座）、`CUSTOMER`（用户端/委托人，`users`）、`CAREGIVER`（守护端/接单人，`caregiver_accounts`）、`SYSTEM`（系统身份，`system_actors`）。口径见《工程规范与约定》§7.1–§7.3。
- `shared/kernel/actor` 提供统一 `Actor{Type, ID, Name, RoleCode, CountyID, Channel}` 与 `actor.System(SystemCode)`；各模块写日志/审计/事件统一用它映射 `actor_type/actor_id/actor_name`（订单表为 `operator_*`），`actor_name` 写入即快照。
- `actor_id` 记认证主体账号 ID（`staff_users.id` / `users.id` / `caregiver_accounts.id` / `system_actors.code`）；不与 `customers.id`、`caregivers.id` 混用。
- `SYSTEM` 岗位码（只增不改义）：`sys.init` 系统初始化、`sys.review` 系统审核、`sys.verify` 系统验证、`sys.notify` 系统通知、`sys.timeout` 系统超时、`sys.expire` 系统到期、`sys.settle` 系统结算、`sys.pay` 系统支付。
- `SYSTEM` 红线：不发 JWT、不登录、不写 `staff_users`、不写 `casbin_rule`、不配 `role:system`；只能服务端内部构造 `actor.System(...)`；`Auth` 中间件拒绝声明 `SYSTEM` 的 token；操作者只能从 JWT 推导，禁止从请求头/请求体/query 接受身份；自动动作需 `reason`、幂等可重放；强制完成、人工审核通过、退款审批、发布价目表/合同、角色调整等人工决策不得用 `SYSTEM` 代替。

## 5. 配置加载

- 仅 `internal/bootstrap/config` 读配置：`GC_CONFIG_DIR`（默认 `config`）→ `config.yaml` → 合并 `config.local.yaml`（存在时）→ `GC_*` 环境变量覆盖 → 校验必填，失败 fail fast 退出。
- 配置结构体：`App/Server/Database/Redis/RustFS/Auth/Casbin/Storage/Log`；其它包只接收结构体，不读环境变量。
- 密钥不写 yaml：`GC_JWT_SECRET`（≥32 字节）、`GC_RUSTFS_SECRET_KEY`、生产 DSN 等由环境注入；`config.yaml` 中 `auth.jwtSecret` 保持占位且启动拒绝默认值；仅 dev 环境允许 `config.local.yaml` 覆盖 `auth.jwtSecret` 作为本地开发值，`GC_JWT_SECRET` 始终最高优先，非 dev 环境忽略 yaml 值。
- 初始化密钥（仅 `cmd/bootstrap` 首次创建超管读取）：`GC_BOOTSTRAP_ADMIN_USERNAME`（默认 `admin`）与 `GC_BOOTSTRAP_ADMIN_PASSWORD`（必填、仅首次）；不写入 yaml、不打印日志、不入库明文；已存在超管时忽略。
- 新增配置键：先改 `config/config.yaml` 与 `config/config.local.yaml` 样例、`config/README.md`、本文档对应节。

## 6. 外部适配与异步

- **PostgreSQL**：GORM v2 + pgx；连接池参数读配置；慢查询阈值记录；事务只放在 Application 服务。
- **Redis**：缓存、短锁、限流、幂等键（`Idempotency-Key` + 用户 + 路由 → Redis SETNX + DB 记录）、派单邀约 TTL。
- **RustFS**：`internal/infrastructure/storage/rustfs` 用 minio-go 连 S3 兼容接口；私有桶；上传/下载只用预签名 URL（TTL 读配置 `storage.*`）；桶不存在时启动告警；对象键按 `env/module/yyyyMM/ulid` 组织，不暴露原始路径。
- **Outbox**：业务事务内写 `outbox_events`（ULID、毫秒、payload JSONB）；`cmd/worker` 用 `SELECT ... FOR UPDATE SKIP LOCKED` 拉取投递 Redis Streams，消费者幂等（事件 ID 去重），重试有上限 + 死信表；不先引 asynq/Kafka。
- 第三方（微信支付/电子签/保险/短信/地图）：每类一个适配器接口 + 实现，回调统一「验签 → 落库唯一流水 → 立即 ACK → 异步处理」，重复回调幂等。

## 7. 测试与命令

- domain：纯单测（表驱动，无 DB）；application：fake repo；handler：`httptest` + 内存仓储；Casbin：加载真实 `config/casbin/*` 断言角色 allow/deny；SQL 仓储可用 Testcontainers PG 或 docker-compose 依赖。
- 必须覆盖：订单状态机、取消/退款金额、资质门禁、权限矩阵、幂等键、Outbox 重投、`cmd/bootstrap` 幂等（重复执行不重建/不重置超管）、`SYSTEM` 身份落库字段（岗位码 + 中文名快照）。
- 命令（在仓库根执行）：`go vet ./...`、`go test ./...`、`go build ./...`；初始化（迁移后、幂等）`GC_CONFIG_DIR=config go run ./cmd/bootstrap`；本地启动 `GC_CONFIG_DIR=config go run ./cmd/api`（`GC_CONFIG_DIR` 默认 `config`，与仓库根同相对路径）；依赖 `docker compose up -d postgres redis rustfs`（仓库根）。

## 8. 禁止

- 禁止跨模块直连表、在 handler 写业务规则、在 domain import GORM/Gin。
- 禁止 `time.Now()`、`ulid.Make()` 散落调用（统一 kernel）；禁止返回时间字符串、自增 ID、float 金额。
- 禁止无迁移改表、生产 AutoMigrate、把密钥写进 yaml/代码/日志、把内部路径或 DB 报错原样返回。
- 禁止给 `SYSTEM` 发 token / 建员工账号 / 配 Casbin 策略；禁止从请求参数构造操作者身份；禁止在 SQL 迁移中写死超管账号或密码哈希；禁止用 `SYSTEM` 代替人工审批类高危操作。
