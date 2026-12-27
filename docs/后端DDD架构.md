# 后端 DDD 架构（Go：Gin + GORM + Redis + RustFS + PostgreSQL）

| 项目 | 内容 |
|---|---|
| 版本 | v1.0（2026-12-25） |
| 代码位置 | 仓库根（Go module `guard-care`）：`go.mod`、`cmd/`、`internal/`、`migrations/`、`Dockerfile` 均在根，不设 `services/server/` 中间层，也不另设独立的后端 README（说明见根 `README.md` 与本文档） |
| 进程入口 | `cmd/api`（HTTP）、`cmd/worker`（**2026-12-27 已落码（B7 治理批）**：30s 轮询执行邀约过期、24h 自动确认、Outbox 中继与 30 天 PUBLISHED 清理；Redis Streams 投递与通知/日终对账消费者仍未落码，见 §7 与 §10） |
| 强制前置 | [工程规范与约定](./工程规范与约定.md)（ULID、毫秒、Envelope、错误码） |

---

## 1. 目标与约束

- **模块化单体**：一个可部署单元、一个 PostgreSQL 库；模块按业务边界分，不按技术层分。
- **DDD 四层**：`interfaces → application → domain ← infrastructure`。领域层是纯 Go，不依赖 Gin/GORM/Redis。
- **一个模块一个事务边界**；跨模块一致性用 **事务性 Outbox + Worker 幂等消费**，不跨模块写表。
- **服务端是唯一权威**：报价、取消退款、状态机、资质门禁、幂等全部服务端执行；客户端只展示预估。
- **先能跑通，再谈扩容**：不引入消息中间件/K8s/服务网格；Redis 只做缓存、短锁、限流、队列与幂等，不存权威状态。

---

## 2. 目录结构

```
guard-care/                      # 仓库根即 Go module 根（module: guard-care）
├─ go.mod
├─ go.sum
├─ Dockerfile
├─ cmd/
│  ├─ api/main.go                 # HTTP API 进程
│  ├─ worker/main.go              # 异步任务进程
│  ├─ bootstrap/main.go           # 系统初始化：system_actors + 首个超管 + Casbin 绑定（幂等，所有环境）
│  └─ seed/main.go                # dev/staging 演示数据（本迭代占位，未写入演示数据）
├─ migrations/
│  ├─ 000001_init.up.sql
│  └─ 000001_init.down.sql
├─ internal/
│  ├─ bootstrap/
│  │  ├─ config.go                # 读 config/config.yaml + config.local.yaml + GC_* 覆盖（fail fast）
│  │  ├─ app.go                   # 依赖装配、Gin Engine、优雅退出
│  │  ├─ database.go              # PostgreSQL / GORM
│  │  ├─ redis.go
│  │  ├─ storage.go               # RustFS 适配器装配
│  │  └─ authz.go                 # Casbin Enforcer（model.conf + policy.csv + casbin_rule）
│  ├─ shared/
│  │  ├─ kernel/
│  │  │  ├─ base_model.go         # ULID + 毫秒时间戳 + 软删除
│  │  │  ├─ actor/actor.go        # Actor 四类身份（STAFF/CUSTOMER/CAREGIVER/SYSTEM）+ 系统岗位码 + actor.System()
│  │  │  ├─ clock/clock.go        # NowMillis 可注入时钟
│  │  │  ├─ id/ulid.go            # ULID 生成器
│  │  │  └─ pagination/cursor.go  # 游标分页
│  │  ├─ apperr/errors.go         # 错误类型 + 业务错误码
│  │  ├─ transport/http/
│  │  │  ├─ envelope.go           # {code,message,body} 统一响应
│  │  │  ├─ middleware.go         # 实测只有 RequestID / Recovery / CORS（无 RateLimit、无 Logger 中间件）
│  │  │  ├─ authz.go              # Casbin 鉴权中间件（Enforce(sub, dom, obj, act)）
│  │  │  └─ binder.go             # 参数绑定与校验错误转换
│  │  ├─ authz/casbin.go          # Enforcer 工厂、gorm-adapter、policy 种子导入、Reload
│  │  ├─ database/scope.go        # ScopeActive（deleted_at=0）等
│  │  ├─ cache/redis.go           # 通用缓存/锁/幂等
│  │  ├─ integration/rustfs/      # 对象存储适配层（2026-12-26 C 段实测落点，非 storage/rustfs/）
│  │  │  └─ client.go             # minio-go 封装：PresignPut/StatObject（Config 结构同文件，无独立 config.go）
│  │  └─ integration/outbox/      # 2026-12-27 已落码（B9）：事务性 Outbox（outbox.go / store_gorm.go / relay.go）
│  │     ├─ outbox.go             # Event / Store / EnqueueTx（业务事务内写 PENDING）
│  │     ├─ store_gorm.go         # GormStore.Relay（FOR UPDATE SKIP LOCKED）/ PurgePublished
│  │     └─ relay.go              # RelayService.RunOnce / RunLoopLogging（worker 接入）
│  └─ modules/
│     ├─ order/                   # 参考实现（完整四层）
│     │  ├─ domain/
│     │  │  ├─ entity.go          # Order 聚合、状态迁移
│     │  │  ├─ status.go          # OrderStatus 枚举 + 迁移白名单
│     │  │  ├─ pricing.go         # 报价/取消/超时纯规则
│     │  │  ├─ errors.go          # 领域错误
│     │  │  └─ repository.go      # OrderRepository 接口 + 查询条件
│     │  ├─ application/
│     │  │  ├─ dto.go             # 用例入参/出参
│     │  │  ├─ create_order.go
│     │  │  ├─ get_order.go
│     │  │  └─ list_orders.go
│     │  ├─ interfaces/
│     │  │  ├─ http_handler.go    # Gin Handler：绑定 → 用例 → Envelope
│     │  │  └─ presenter.go       # 实体 → 响应 DTO
│     │  └─ infrastructure/
│     │     ├─ model.go           # GORM 模型（orders、order_status_logs...）
│     │     ├─ mapper.go
│     │     └─ repository.go      # GORM 实现 OrderRepository
│     ├─ catalog/doc.go           # 占位模块（接口与表见文档）
│     ├─ dispatch/doc.go
│     ├─ fulfillment/doc.go
│     ├─ caregiver/               # 资格校验 + 资质提交面（2026-12-26 C 段）：application/interfaces/infrastructure 已落码
│     ├─ partner/doc.go
│     ├─ payment/doc.go
│     ├─ settlement/doc.go
│     ├─ compliance/doc.go
│     ├─ content/doc.go
│     ├─ notification/doc.go
│     ├─ analytics/doc.go
│     ├─ platform/                # 文件域（2026-12-26 C 段）：presign → complete 两段式私有桶上传
│     │  ├─ application/file_service.go
│     │  ├─ infrastructure/file_repo.go
│     │  └─ interfaces/handler.go
│     ├─ iam/doc.go
│           └─ customer/doc.go
```

> 上图是首版规划（只有 `order` 做成完整参考实现，其余模块先建目录与 `doc.go`）。2026-12-26 现盘校正：已有 Go 实现的模块是 `iam`、`order`、`caregiver`、`catalog`、`audit`、`analytics`、`health`、`platform`（C 段文件域）。**2026-12-27 治理批校正**：`compliance`、`partner`、`payment`、`settlement` 已落码（三层，无独立 `domain/`）；新增 `patient` 模块为**四层完整示范**（`domain/application/infrastructure/interfaces`，14 端点）；`order`、`iam`、`partner`、`patient` 含 `domain/`；`content` / `customer` / `dispatch` / `fulfillment` / `notification` 仍为空占位目录。

---

## 3. 依赖规则

```
interfaces/http (Gin Handler, DTO)
        │ 只调用 application 的公开接口
        ▼
application (UseCase / Command / Query)
        │ 依赖 domain 的实体、领域服务、Repository 接口
        ▼
domain (Entity / ValueObject / DomainService / Repository 接口 / Domain Error)
        ▲
        │ 实现 domain 定义的 Repository / Port 接口
infrastructure (GORM Repo / Redis / RustFS / 外部服务 ACL)
```

硬性规则（CI/Review 检查）：

1. `domain` 不得 import `gin-gonic`、`gorm.io`、`redis`、`minio-go`、`interfaces`、`infrastructure`。
2. `application` 不得 import `gin-gonic`、`gorm.io`；不得感知 HTTP 请求/响应对象；不得直接操作 Redis/OSS（通过 domain/application 定义的 Port 接口，infra 实现）。
3. `interfaces` 不得直接 import 其他模块的 `infrastructure` 或 `domain` 仓储实现；只调用本模块/其他模块 `application` 的公开用例接口。
4. `infrastructure` 可以 import 本模块 domain/application 与 shared；**禁止被 domain/application 反向 import**（依赖倒置由 bootstrap 注入）。
5. 跨模块：只允许 import 对方的 `application` 公开接口/DTO；禁止跨模块 import `infrastructure`、`domain` 内部实体、GORM model；禁止跨模块 join 表。
6. 共享内核 `shared/kernel` 只放语言级/领域无关原语（ID、时钟、分页、错误基类）；业务规则放各自 `domain`。
7. 所有模块通过 `bootstrap` 显式装配；模块自己注册 HTTP 路由（`RegisterRoutes(group)`），由 `bootstrap` 传入对应渠道的 `gin.RouterGroup`。

---

## 4. 共享内核

### 4.1 BaseModel（ULID + 毫秒 + 软删除）

```go
package kernel

import (
    "gorm.io/gorm"

    "guard-care/internal/shared/kernel/clock"
    "guard-care/internal/shared/kernel/id"
)

// BaseModel 所有业务表的公共字段。
// ID: ULID(26)；CreatedAt/UpdatedAt/DeletedAt: Unix 毫秒（0 表示未删除）。
type BaseModel struct {
    ID        string `gorm:"column:id;type:char(26);primaryKey" json:"id"`
    CreatedAt int64  `gorm:"column:created_at;type:bigint;not null;default:0" json:"createdAt"`
    UpdatedAt int64  `gorm:"column:updated_at;type:bigint;not null;default:0" json:"updatedAt"`
    DeletedAt int64  `gorm:"column:deleted_at;type:bigint;not null;default:0;index" json:"deletedAt"`
}

func (m *BaseModel) BeforeCreate(_ *gorm.DB) error {
    now := clock.NowMillis()
    if m.ID == "" {
        m.ID = id.New()
    }
    if m.CreatedAt == 0 {
        m.CreatedAt = now
    }
    m.UpdatedAt = now
    m.DeletedAt = 0
    return nil
}

func (m *BaseModel) BeforeUpdate(_ *gorm.DB) error {
    m.UpdatedAt = clock.NowMillis()
    return nil
}

// 软删除：显式调用，不使用 GORM 内置软删除（其存 timestamp，不是毫秒整数）。
func (m *BaseModel) MarkDeleted(nowMs int64) {
    m.DeletedAt = nowMs
    m.UpdatedAt = nowMs
}
```

配套约定：

- **不使用** `gorm.DeletedAt` 或 `time.Time` 自动时间字段；GORM 模型一律嵌 `BaseModel`。
- 查询统一加 `Scopes(database.Active)`（即 `WHERE deleted_at = 0`）；仓储层负责，不依赖调用方记得加。
- 软删除用 `UPDATE ... SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0`；不物理删除业务数据。
- 追加型表（`ledger_entries`、`order_status_logs`、`outbox_events`、`audit_logs`）不嵌 `BaseModel`，只保留 `id` + `created_at`。

### 4.2 时钟 / ID 生成器

```go
package clock

import "time"

var nowFn = func() time.Time { return time.Now() }

func NowMillis() int64       { return nowFn().UnixMilli() }
func SetForTest(fn func() time.Time) { nowFn = fn }
```

`id.New()` 用 `oklog/ulid/v2` 的 `Monotonic` + 互斥锁（见《工程规范与约定》§1.2）。测试可在 `application` 层注入固定时钟与固定 ID 生成器（接口而非全局）。

### 4.3 游标分页

- 查询参数：`cursor`（上一页最后一条的 `id` 或排序键）+ `limit`（默认 20，最大 100）。
- 查询：`WHERE (created_at, id) < (cursorCreatedAt, cursorId) ORDER BY created_at DESC, id DESC LIMIT limit+1`，多取一条判断 `hasMore`；返回 `nextCursor` 为最后一条的游标（TS/Android 只透传，不解析）。
- 订单列表默认按 `created_at DESC, id DESC`；如按 `id` 排序（ULID 时间有序）可简化为 `id < cursor`。

### 4.4 操作者身份（`shared/kernel/actor`）

- 统一 `Actor`，各模块写日志 / 审计 / 事件都用它，禁止手拼身份字符串：

```go
package actor

type Type string

const (
    TypeStaff     Type = "STAFF"
    TypeCustomer  Type = "CUSTOMER"
    TypeCaregiver Type = "CAREGIVER"
    TypeSystem    Type = "SYSTEM"
)

// 系统岗位码，与 system_actors.code 一致（只增不改义）
type SystemCode string

const (
    SysInit    SystemCode = "sys.init"    // 系统初始化：系统初始化
    SysReview  SystemCode = "sys.review"  // 系统审核
    SysVerify  SystemCode = "sys.verify"  // 系统验证
    SysNotify  SystemCode = "sys.notify"  // 系统通知
    SysTimeout SystemCode = "sys.timeout" // 系统超时
    SysExpire  SystemCode = "sys.expire"  // 系统到期
    SysSettle  SystemCode = "sys.settle"  // 系统结算
    SysPay     SystemCode = "sys.pay"     // 系统支付
)

type Actor struct {
    Type     Type   // STAFF / CUSTOMER / CAREGIVER / SYSTEM
    ID       string // 认证主体账号 ULID；SYSTEM 为 system_actors.code
    Name     string // 展示名快照：员工姓名 / 脱敏称呼 / 系统岗位中文名
    RoleCode string // STAFF 为 Casbin 角色（可选）；SYSTEM 为空
    CountyID string // 数据范围县区（平台为 ""，按 dom=* 处理）
    Channel  string // web / ops / mini / app / caregiver；SYSTEM 为 worker / bootstrap / internal
}

// System 只能由服务端内部调用（bootstrap、worker、应用层自动规则）；HTTP 层禁止构造 SYSTEM。
func System(code SystemCode) Actor
```

- `actor_type` 枚举：`STAFF` / `CUSTOMER` / `CAREGIVER` / `SYSTEM`；账号载体分别为 `staff_users`、`users`、`caregiver_accounts`、`system_actors`；口径见《工程规范与约定》§7.1–§7.3。
- HTTP 请求的 `Actor` 只能由 `Auth` 中间件从 JWT 构造（`aud` 映射身份）；不得从请求头 / 请求体 / 查询参数构造或覆盖；`SYSTEM` 永不作为 HTTP 主体。
- 写 `order_status_logs` / `audit_logs` / `data_access_logs` 时统一映射：`actor_type/actor_id/actor_name`（订单表列名为 `operator_*`），`actor_name` 写入即为快照，不随后续改名变化。
- `SYSTEM` 不写 `staff_users`、不写 `casbin_rule`、不配 `role:system`；自动状态变更必须带 `reason`，由规则明确、幂等、可重放；需人工决策的高危操作不得用 `SYSTEM` 代替（见《工程规范与约定》§7.2）。

---

## 5. 统一响应与中间件

### 5.1 Envelope

```go
package httptransport

type Envelope struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Body    any    `json:"body"`
}

func OK(c *gin.Context, body any) {
    c.JSON(http.StatusOK, Envelope{Code: 0, Message: "ok", Body: body})
}

func Fail(c *gin.Context, status int, code int, message string, body any) {
    c.JSON(status, Envelope{Code: code, Message: message, Body: body})
}
```

- 参数绑定/校验失败 → `422` + `42200`（`body` 含字段错误列表）或 `400` + `40000`（JSON 格式错误）。
- 未登录 → `401` + `40100`；越权 → `403` + `40300`；不存在 → `404` + `40400`；业务拒绝 → `422` + 业务码。
- `Recovery` 捕获 panic → `500` + `50000`，日志记录 stack 与 `requestId`，响应不带内部细节。
- Handler 不直接写 `gin.H` 或裸 JSON；一律通过 `OK` / `Fail` / `FailAppError`。

### 5.2 中间件顺序（`cmd/api` 装配）

```
【实测装配，`internal/bootstrap/app.go` 于 `dd2a056`】
全局 engine.Use（`:296`）：  RequestID → Recovery → CORS(allowedOrigins)
分组 Use（`app :311` / `caregiver :320` / `admin :329`）：Auth(JWT, aud 校验) → Casbin(Enforce)
随后直接进 Handler（无 Logger / RateLimit / DataScope / Idempotency / ErrorHandler 中间件）
〔原句（本块此前写的目标态）：RequestId → 结构化日志 → Recovery → CORS → RateLimit → Auth(JWT) → Casbin(Enforce) → DataScope → Idempotency(按需) → Handler → ErrorHandler〕
```

- `RequestID`（已落码 `middleware.go:21`）：读取 `X-Request-Id`，缺失**或长度 > 64** 则生成 ULID；写入 context 与响应头。结构化日志中间件与 `ErrorHandler` 中间件未落码——`Recovery`（`middleware.go:42`）自己兜 `500`+`50000`，panic 栈只进 `log.Printf`，无独立 logger。
- `Auth`（已落码 `auth.go:57`）：解析 Bearer JWT，校验 `aud`（mini/app/caregiver/admin）与过期；注入 `Principal{UserID, ActorType, Role, CountyID, Channel}`（`aud` → `CUSTOMER`/`CUSTOMER`/`CAREGIVER`/`STAFF`）；任何声明 `actorType=SYSTEM` 或 `aud=system` 的 token 一律拒绝（`401` + `40100`），操作者身份不得取自请求头 / 参数。
- `Casbin`（已落码 `authz.go:16`，仅挂在 `app`/`caregiver`/`admin` 三个组）：对受保护路由执行 `enforcer.Enforce(principal.UserID, principal.CountyIDOrStar, c.FullPath(), c.Request.Method)`；返回 false → `403` + `40300`；公开白名单（health、auth、meta/config、webhooks）跳过；路径对象用 Gin 路由模板（`c.FullPath()`，如 `/api/v1/admin/orders/:id/assign`）以便与 `policy.csv` 的 `:id` 对齐。`sub` 也可接收角色（`role:xxx`），Enforcer 通过 `casbin_rule` 的 `g` 规则解析用户→角色→角色继承。`SYSTEM` 不进入 Casbin（无 `role:system` 策略），内部自动流程不经过 HTTP 中间件，也不得以任何方式绕过已鉴权的 HTTP 用例权限。
- **DataScope 不是中间件**（HEAD 无 `func DataScope`，`internal/shared/transport/http/` 只有 `auth.go`/`authz.go`/`envelope.go`/`middleware.go`/`scope.go`）：县站运营只能访问自身 `county_id` 范围内的数据，实现方式是各用例显式调用 `httptransport.ResolveCountyScope(p, requestedCountyId)`（`scope.go:13`，非 `STAFF` 一律 `403`+`40300`，`platform_admin` 可传空串取全量、可指定县区收窄，其余身份指定他县即拒），随后把 scope 带进 SQL。**Casbin 只管路由权限，不替代数据归属校验**（如客户只能读写自己的订单 → application 层归属断言）。代价是「漏调一次 = 漏一道闸」：本批 `payment` 两个端点就漏过（评审 M3，已随 `dd2a056` 补上并加单测）。
- **Idempotency 同样不是中间件**（HEAD 无 `func Idempotency`）：现落点是应用层显式调用 `shared/kernel/idem.Run`（`idem.go:61`），按 `actor_type` + `actor_id` + `route` + `Idempotency-Key` 查 `idempotency_keys` 表（`000005` 建表，唯一索引 + 24h TTL），同键同体回放首响应、同键不同体 `409`+`40900`；缺键的写接口由各 handler 自己拒 `422`+`42200`。Redis SETNX 只做频控（登录/验证码），不承担幂等回放。目标态若要改成中间件，须先补齐`Route` 归一与响应回放，属未落码项。

### 5.3 路由分组

```
/api/v1
  /mini      # 微信小程序：目录、下单、支付、订单查询、确认、评价
  /app       # 委托人 Android App（customer-android）：同 mini 能力 + App 专属
  /caregiver # 陪护接单 Android（caregiver-android）：抢单、签到、任务、上传、完成、SOS、定位
  /admin     # 运营后台 Web（admin-web）+ 运营/客服 Android（ops-android）：调度、审核、退款、结算、看板
  /webhooks  # 微信支付、退款、电子签、保险回调（验签，不走 JWT）
/healthz     # 存活；/readyz 检查 PG/Redis/RustFS
```

权限对象（Casbin `obj`）就是上表路由模式；角色与权限种子在 `config/casbin/policy.csv`，用户绑定在 `casbin_rule`。运营后台 Web 与运营/客服 App 共用 `/admin` 路由与后台角色（`dispatcher`/`customer_service`/`finance`/`county_manager`/`platform_admin`）。

---

## 6. 参考模块：`order`

### 6.1 领域层（纯 Go）

- **聚合根 `Order`**：`ID, OrderNo, CustomerID, CountyID, SKUCode, Category, Status, PaymentStatus, TotalCents, PaidCents, RefundedCents, PatientSnapshot, PriceSnapshot, ScheduledStartAt, ScheduledEndAt, ActualCheckinAt, ActualCheckoutAt, Version, CreatedAt, UpdatedAt, DeletedAt`。
- **值对象**：`OrderStatus`、`PaymentStatus`、`Money`（分）、`OrderSnapshot`（患者/价格/合同版本）。
- **状态机**：`CanTransition(from, to) bool`、`Transition(to, operator, reason) error`（白名单 + 记录日志事件）；主路径与分支见架构文档 §5.2 和 `.dio` 第 3 页。
- **纯规则**：`Quote`（服务价 + 节假日 + 夜间急诊 + 超时 + 车费代收）、`CalcCancelQuote`（陪诊 4h/2h，陪护 24h/当天，已开始不退）；Go 版与 `packages/ts/domain-rules` 测试用例逐条对齐。
- **Repository 接口**（domain 定义，infra 实现）：

```go
type OrderRepository interface {
    Create(ctx context.Context, order *Order) error
    UpdateWithVersion(ctx context.Context, order *Order) error // WHERE id=? AND version=?
    GetByID(ctx context.Context, id string) (*Order, error)
    GetByOrderNo(ctx context.Context, orderNo string) (*Order, error)
    List(ctx context.Context, q ListQuery) ([]*Order, error)
}

type StatusLogRepository interface {
    Append(ctx context.Context, log *StatusLog) error
    ListByOrderID(ctx context.Context, orderID string) ([]*StatusLog, error)
}
```

- 领域错误：`ErrOrderNotFound`、`ErrInvalidTransition`、`ErrOrderNotPayable`、`ErrQuoteExpired` 等；不包含 HTTP 概念。

### 6.2 应用层

- `CreateOrder` 用例：加载价目表（`catalog` 公开接口）→ 校验同意书/合同版本（当前以 `config.compliance` 版本比对，`compliance` 模块落地后切换公开接口）→ 计算报价 → 生成快照 → 建单（`DRAFT` 或直接 `PENDING_PAY`）→ 写 `order_status_logs` → 返回 DTO。委托人端实现见 `order/application/customer_service.go`：读当前用户对应 `customers` 档案与患者归属 → 以 `catalog` 已发布价目重算总价 → 事务内发号（`pg_advisory_xact_lock`）并写 orders/order_items/快照/状态日志 → 返回 `CustomerOrder`；创建与确认带 `Idempotency-Key`（`idempotency_keys` 表，24h 重放，请求哈希不一致 `40900`）；`catalog` 与 `order` 之间通过 `PriceProvider` 端口 + `internal/bootstrap/adapters.go` 的 `priceProviderAdapter` 转换。
- `GetOrder` / `ListOrders` 查询用例：按 `DataScope`（县区/委托人）过滤，返回 DTO，不返回 GORM model。
- `CancelOrder`、`ConfirmOrder` 等按迭代补齐。
- 应用层定义 `UnitOfWork` 端口以包裹事务：`uow.WithinTx(ctx, func(tx Tx) error { ... })`；具体实现在 `infrastructure`，通过构造函数注入。
- 外部依赖以**端口接口**声明在 `application/ports.go`（或 domain）：`CatalogReader`、`ComplianceReader`、`Clock`、`IDGenerator`、`OutboxWriter`；由 bootstrap 注入实现。

### 6.3 接口层

- Handler 只做：绑定请求（`ShouldBindJSON`/query）→ 转换到用例入参 → 调用例 → `OK(c, presenter)` / `FailAppError(c, err)`。
- 请求/响应 DTO 与 `@guard-care/contracts` 的字段命名一致（camelCase；时间为毫秒数字；ID 为 ULID 字符串）。
- 错误映射集中在一个 `mapError(err) (status, code, message, body)`；新增错误码先改文档与 `contracts`。
- 路由：`POST /api/v1/mini/orders`、`GET /api/v1/mini/orders/:id`、`GET /api/v1/mini/orders`（后台用 `/admin/orders` 等）。

### 6.4 基础设施层

- GORM model 与 domain entity 分离，`mapper.go` 负责互转；不把 GORM model 暴露到上层。
- `repository.go`：所有查询 `Scopes(database.Active)`；更新带 `version` 乐观锁；软删除显式；`Create` 在同一事务写 `order_status_logs`（同模块表）与 `outbox_events`。
- 列表查询避免 N+1；必要字段 select 显式列出；分页使用游标。
- 事务由 `UnitOfWork` 提供 `*gorm.DB`；repository 从 ctx 或构造参数取 tx。

---

## 7. 事务与 Outbox

> **落码状态（2026-12-27）**：本节 1–2 步（事务边界、业务表 + 状态日志同事务写）与第 3 步的 **Outbox 落库 + 中继**已落码（B9）：`outbox_events` 表已随 `000001_init.up.sql` 合并建出；`internal/shared/integration/outbox/`（`Event/Store/EnqueueTx` 事务内写、`GormStore.Relay` 用 `FOR UPDATE SKIP LOCKED` 取 PENDING、成功标 `PUBLISHED`、失败指数退避 30s×2^n、第 5 次 `FAILED`、`PurgePublished` 清 30 天前 PUBLISHED）；`cmd/worker` 30s 轮询中继（`RelayService.RunLoopLogging`）。**第 4 步的 Streams 投递与消费者未落码**：当前无下游消费者，handler 为 no-op（以「标记已发布」落地），`processed_events` 未建表，失败最多 5 次后 `FAILED` 留待人工；Redis Streams 投递、通知/日终对账订阅者订阅者接入时替换 handler，登记 PRE-32。

1. 用例开启事务（`UnitOfWork.WithinTx`）。
2. 同事务内：业务表写 + 状态日志 + `outbox_events`（`event_id`=ULID，`aggregate_type`、`aggregate_id`、`event_type`、`payload` JSONB、`status=PENDING`、`available_at`、`attempts`）。
3. 提交后由 `cmd/worker` 的 relay 轮询（`SELECT ... WHERE status='PENDING' AND available_at <= nowMs ORDER BY id LIMIT n FOR UPDATE SKIP LOCKED`），投递到 Redis Streams，标记 `PUBLISHED`。
4. 消费者读取 Streams，按 `event_id` 去重/幂等（`processed_events` 或业务幂等键），失败重试（指数退避，最多 3 次）→ 死信 + 告警。
5. 事件命名：过去式 `OrderPaid`、`ServiceSubmitted`、`CredentialExpired`；payload 只带 ID 与必要字段，不带敏感信息。

> 首版如果暂不引入 Streams，也必须在业务表中保留 `outbox_events` 并在应用内同步/异步处理；后续切 Worker 不改业务表。

---

## 8. 基础设施适配器

### 8.1 PostgreSQL / GORM

- DSN 取 `config.yaml` 的 `database.dsn`（可被环境变量 `GC_DATABASE_DSN` 覆盖）；连接池 `maxOpenConns=25`、`maxIdleConns=10`、`connMaxLifetime=30m`（按部署调整）。
- GORM 配置：`NowFunc` 不使用（时间全部显式毫秒）；`SkipDefaultTransaction: false`；日志级别按环境；慢查询阈值 200ms。
- 迁移：`migrations/` 下 SQL，CI 中用 `golang-migrate` 执行；`AutoMigrate` 仅限本地/测试。
- 健康检查：`/readyz` 执行 `SELECT 1` 与 Redis `PING`、RustFS bucket 检查。

### 8.2 Redis

- `go-redis/v9`；用途：缓存（cache-aside，必须设 TTL）、分布式短锁（`SET NX PX` + 校验 token 后删）、限流（滑动窗口/令牌桶）、验证码、幂等键、派单邀约、Redis Streams。
- 键命名：`gc:{env}:{domain}:{purpose}:{key}`，例如 `gc:dev:order:quote:{orderId}`；TTL 必须设置。
- Redis 不可用时：读可降级（缓存 miss 回源），幂等/限流/邀约等强依赖要明确失败策略（通常 fail closed 或返回 503，不允许静默放过）。

### 8.3 RustFS（S3 兼容对象存储）

- 使用 `github.com/minio/minio-go/v7` 连接 RustFS 的 S3 endpoint（RustFS 兼容 S3 API）。
- 配置来自 `config/config.yaml` 的 `rustfs.*`（`endpoint`、`accessKey`、`secretKey`、`bucket`、`region`、`useSSL`），密钥可用 `GC_RUSTFS_*` 覆盖。
- 启动时 `BucketExists`，没有则按环境初始化创建（生产允许运维预建）；**桶必须私有**，禁止公共读。
- 对象 key：`{env}/{countyId}/{yyyy}/{mm}/{ulid}.{ext}`；服务照片/合同/交接单分前缀。
- 客户端上传：服务端 `PresignedPutObject`（TTL 取 `storage.presignPutTTL`，配置默认 5 分钟）→ 客户端直传 → 服务端 `StatObject` 校验大小/类型 → 落 `files`（`migrations/000009_caregiver_files`；表名以《数据库设计》§3.7 为准。〔原句「其余文档仍写旧名 `file_objects`，已按台账 PRE-21 登记」〕该债已于 2026-12-27 闭合：《守伴-项目架构文档》§5.1 `platform` 行改为 `files` 并加目标态注记，全 `docs/` 再无一处以该旧名描述现态表名（剩余命中都是「原草案名」溯源字面与本台账登记行，见 PRE-21）。
- C 段（2026-12-26）已落码范围：`internal/shared/integration/rustfs/client.go` 只暴露 `PresignPut` / `StatObject`（消费方 `platform/application/file_service.go`）；本节描述的 `BucketExists`+建桶、`PresignedGetObject` 下载签名、删除与生命周期规则**尚未落码**，需要时按本节口径补。
- 下载：`PresignedGetObject`（≤ 10 分钟）；后台导出走服务端生成后签名。
- 照片水印/压缩在客户端或上传后 Worker 处理；服务端校验 MIME 与大小上限。
- 桶策略默认 deny；生命周期规则按保留期（照片 180 天等）后续配置。

### 8.4 外部服务 ACL

- 微信支付、支付宝、电子签、保险、短信、地图各一个适配器，定义在 `internal/shared/integration/<provider>` 或对应模块 `infrastructure`；对外暴露接口，内部转换 DTO 与错误。
- 支付适配器（2026-12-26 方案；**本条的「待实施」只指前半句的 SDK 适配层**——2026-12-27 现读 HEAD：`internal/shared/integration/` 下只有 `rustfs/client.go`，无 `wechatpay`、`alipay` 目录，支付链路现走本地沙箱假渠道；后半句已入库：`payment_channel_configs` 建表与渠道配置后端端点随 `96337ad`（`000016_payment_core`），主密钥缺失即拒启动的加固随 `dd2a056`（评审 M1），费率单一真相随 `6781d85`；admin-web 侧配置页仍未入库＝PRE-33）：`internal/shared/integration/wechatpay`（APIv3：商户私钥签名、平台证书验签、AES-GCM 回调解密，统一下单/查单/关单/退款/退款查询/账单下载）与 `internal/shared/integration/alipay`（RSA2 签名/验签，APP/WAP/PAGE 下单、查单、关单、退款、退款查询、账单下载）；`internal/modules/payment` 的 `domain` 不引入 SDK，渠道配置由运营端可视化维护并加密落库（`payment_channel_configs`，主密钥来自 `GC_PAYMENT_ENC_KEY` 环境变量，不入 yaml/日志/响应）。详见《接口覆盖与补全计划.md》§4 与《数据库设计.md》§2.5。
- 回调统一：验签 → 落库（唯一流水号）→ 立即 ACK → 异步处理；重复回调幂等。支付回调 `POST /api/v1/webhooks/wechat-pay`、`POST /api/v1/webhooks/alipay` 属公开白名单，强制验签，不信任回调金额与状态，事务内联动订单状态机并写 `SYSTEM`（`sys.pay`）日志/审计（**Outbox 异步链路**：表与中继已具备，当前支付回调事务内**未**写 `outbox_events`，见 §7）。
- 超时/重试/熔断用简单包装器（后续可换 `go-resilience`）；密钥走环境变量/KMS（支付渠道密钥加密落库），不进日志。

---

## 9. 配置（统一 `config/`，YAML + 环境变量覆盖）

> 项目级配置只有 `config/config.yaml`（公共基线）与 `config/config.local.yaml`（本机覆盖）；Casbin 模型/策略在 `config/casbin/`（详见 `config/README.md`）。不再拆 `config/server`、`config/web`、`config/android`、`config/deploy`；Go 服务端不把配置散落在代码或另设 `configs/` 目录。

### 9.1 加载顺序

1. `GC_CONFIG_DIR` 指定配置根（本地从仓库根启动：`GC_CONFIG_DIR=config`，与默认值一致；容器：`/app/config`）。
2. 读 `config.yaml`（`GC_CONFIG_FILE` 可改文件名）。
3. 若存在 `config.local.yaml`（或 `GC_CONFIG_LOCAL` 指定文件）则深度合并覆盖。
4. 环境变量 `GC_*` 最高优先（`GC_DATABASE_DSN`、`GC_JWT_SECRET`、`GC_RUSTFS_SECRET_KEY`、`GC_SMTP_PASSWORD` 等）。
5. 启动时校验必填项（`auth.jwtSecret` 不能为默认 `change-me-in-env` 且长度 ≥32 字节、`database.dsn` 非空等），失败直接退出（fail fast）。`GC_JWT_SECRET` 未设置时仅 dev 环境允许取 yaml（`config.local.yaml`）的 `auth.jwtSecret`；非 dev 环境清空该值，强制走环境变量。
6. `cmd/bootstrap` 首次创建超管时读取 `GC_BOOTSTRAP_ADMIN_USERNAME`（默认 `admin`）、`GC_BOOTSTRAP_ADMIN_PHONE`（默认 `13800000000`）与 `GC_BOOTSTRAP_ADMIN_PASSWORD`（必填、仅首次需要）；只走环境变量，不写 yaml、不打印日志；已存在超管时忽略。

### 9.2 `config/config.yaml` 结构

```yaml
app: { name: guard-care, env: dev, displayName: 守伴 }
compliance: { consentVersion: "consent-2026-12", contractVersion: "contract-2026-12" }   # 当前生效的告知同意书/服务合同版本；/meta/config 公开返回，下单须与之相等
settlement: { platformFeeBps: 2000, holdDays: 7 }   # 结算计提口径：平台服务费率（基点，2000=20%）与 T+N 可结算天数；费率自 2026-12-26 起只是「缺省 / cmd/bootstrap 首次 seed」——`platform_fee_settings` 有活行后改这里不再影响生效值（已随 `6781d85` 入库；`config.yaml` 无法表达 0%：`internal/bootstrap/config.go:315-316` 把 `<=0` 或 `>=10000` 归一为 `2000`，免抽成只能走运营工作台 `PUT /admin/settlements/fee-config`，见 API 契约 §2.7.5 与《数据库设计》§3.8.8）
server: { httpAddr: ":8080", readTimeout: 10s, writeTimeout: 15s, shutdownTimeout: 10s }
database:
  dsn: "postgres://guard_care:guard_care@localhost:5432/guard_care?sslmode=disable"
  maxOpenConns: 25
  maxIdleConns: 10
  connMaxLifetime: 30m
  slowThreshold: 200ms
redis: { addr: "localhost:6379", password: "", db: 0 }
rustfs:
  endpoint: "http://localhost:9000"
  accessKey: ""            # 凭据不入库：走 GC_RUSTFS_ACCESS_KEY（dev 可由 config.local.yaml 本机覆盖）
  secretKey: ""            # 凭据不入库：走 GC_RUSTFS_SECRET_KEY
  bucket: "guard-care"
  region: "us-east-1"
  useSSL: false
auth: { jwtSecret: "change-me-in-env", accessTTL: 15m, refreshTTL: 168h, issuer: guard-care }
smtp: { host: "smtp.exmail.qq.com", port: 465, username: "", password: "", from: "" }   # password 走 GC_SMTP_PASSWORD；host/port/username/from 可由 GC_SMTP_* 覆盖
casbin:
  modelPath: "casbin/model.conf"       # 相对 config/
  policyPath: "casbin/policy.csv"      # 相对 config/
  tableName: "casbin_rule"
  autoLoadPolicy: true
storage: { presignPutTTL: 5m, presignGetTTL: 10m, maxImageBytes: 20971520, maxVideoBytes: 52428800 }
log: { level: info, format: json }
web:
  allowedOrigins: ["http://localhost:5173", "http://localhost:5175"]
  admin:   { appName: "守伴运营后台", baseUrl: "http://localhost:5173", apiBaseUrl: "http://localhost:8080/api/v1", defaultCountyId: "..." }
  website: { siteName: "守伴 GuardCare", baseUrl: "http://localhost:5175", apiBaseUrl: "http://localhost:8080/api/v1", contactPhone: "...", appDownloadUrl: "..." }
miniapp: { appId: "", apiBaseUrl: "http://localhost:8080/api/v1" }
clients: { apiBaseUrl: "http://localhost:8080/api/v1" }   # 三款 Android App 构建期注入
android:
  sdk: { min: 26, compile: 35, target: 35 }
  apps:
    customer:  { applicationId: "com.guardcare.customer",  label: "守伴" }
    caregiver: { applicationId: "com.guardcare.caregiver", label: "守伴陪护端" }
    ops:       { applicationId: "com.guardcare.ops",       label: "守伴运营端" }
```

- `config.local.yaml` 用于本机覆盖（不入库，见 `.gitignore`），只写与基线不同的键；生产密钥（`GC_JWT_SECRET`、`GC_RUSTFS_SECRET_KEY`、`GC_SMTP_PASSWORD` 等）不经 yaml，由 `GC_*` 环境变量注入；仅 dev 环境允许在 `config.local.yaml` 写本地开发用 `auth.jwtSecret` / `smtp.password`（环境变量仍最高优先，非 dev 环境忽略 yaml 中的 smtp.password）。`smtp` 段当前为发信配置预留（host/port/username/password/from），`Config.SMTPConfigured()` 判断 host/username/from 是否齐备，发信服务后续接入。
- 上表仅列服务端读取的段；`web`、`miniapp`、`clients`、`android` 段由对应客户端工程在构建期读取，Go 启动时不要求它们存在。

### 9.3 Casbin 配置（`config/casbin/`）

| 文件/项 | 作用 |
|---|---|
| `config/casbin/model.conf` | `r/p = sub, dom, obj, act`；`g = _, _`；`keyMatch2(r.obj,p.obj)`；`p.dom='*'` 通配所有县区 |
| `config/casbin/policy.csv` | 角色权限与角色继承种子（`p` 行 + `g` 行），启动时幂等写入 `casbin_rule` |
| `casbin.tableName` | **必须** `casbin_rule`（GORM adapter 表名） |
| `casbin.autoLoadPolicy` | **2026-12-27 生效**：`true` 时 `authz.New` 启动 30s 定时 `LoadPolicy`（多副本一致）；`false` 时 `iam` 改角色后调 `ReloadPolicy()`。Casbin `dom` 固定 `*`（方案 A，县区不进 Casbin）；开发重置 `GC_RESET_DEV=1 ./cmd/bootstrap`（`ResetPolicies`）|

**Go 接入（示意）**：

```go
import (
    casbin "github.com/casbin/casbin/v2"
    gormadapter "github.com/casbin/gorm-adapter/v3"
    "github.com/casbin/casbin/v2/util"
)

func NewEnforcer(db *gorm.DB, cfg config.Casbin, configDir string) (*casbin.SyncedEnforcer, error) {
    a, err := gormadapter.NewAdapterByDBWithCustomTable(db, nil, cfg.TableName)
    if err != nil { return nil, err }
    e, err := casbin.NewSyncedEnforcer(filepath.Join(configDir, cfg.ModelPath), a)
    if err != nil { return nil, err }
    // 启动种子：把 policy.csv 中尚不存在的 p/g 规则幂等写入 adapter（不删除已有用户绑定）
    if err := seedPoliciesIfMissing(e, filepath.Join(configDir, cfg.PolicyPath)); err != nil { return nil, err }
    if err := e.LoadPolicy(); err != nil { return nil, err }
    return e, nil
}
```

- 中间件：`ok, err := enforcer.Enforce(principal.UserID, dom, c.FullPath(), c.Request.Method)`；`dom` 取 `principal.CountyID`（平台角色用 `*` 或对应县区）；未授权返回 `403` + `40300`。
- 用户-角色绑定：`enforcer.AddGroupingPolicy(userID, "role:dispatcher")` 等，写库后 `audit_logs`；角色继承种子在 `policy.csv`（如 `g, role:county_manager, role:dispatcher`）。
- 修改 `policy.csv` / `model.conf` 属于权限变更，必须走评审 + Casbin 单测；禁止在代码里硬编码角色权限判断（`if role == "admin"` 之类）绕过 Casbin；对象归属与县区范围除外（应用层 `DataScope` 必做）。
- 测试：用 `config/casbin/model.conf` + 临时 adapter 或文件 adapter 构造 Enforcer，表驱动覆盖每个角色 × 关键端点（allow/deny）与 `casbin_rule` 动态绑定。

---

## 10. `cmd/api`、`cmd/worker` 与 `cmd/bootstrap`

**api**：加载 config（`config/`）→ 初始化 logger → 连接 PG（失败即退出）→ Redis（失败即退出或按环境降级，明确日志）→ RustFS（校验桶）→ 构造 Casbin Enforcer（model/policy/`casbin_rule`，导入种子；**2026-12-27 B11**：`casbin.autoLoadPolicy=true` 时启用 30s 定时 `LoadPolicy` 热加载；`dom` 固定 `*`）→ 构造各模块依赖（OrderUsecase 等）→ 注册中间件（含 Casbin；**2026-12-27 B1**：`BodyLimit(2MB)`、`RateLimit`（全局 300/分/IP、认证 60/分/IP）、`CountyQueryGuard`；`SetTrustedProxies(nil)`；`ReadHeaderTimeout=10s`、`MaxHeaderBytes=1MB`）与路由（**175 条**，含 `/api/v1/mini/*` 31 条别名）→ `http.Server` 启动 → 监听 SIGINT/SIGTERM → `Shutdown(ctx)` 优雅退出（超时 10s）→ 关闭 PG/Redis。

**worker**（**2026-12-27 已落码（B7 + 治理批）**：`cmd/worker/main.go` 30s 轮询（启动即跑一轮）：① 邀约过期（OFFERED→EXPIRED）；② 24h 自动确认（PENDING_CONFIRM→COMPLETED，SYSTEM `sys.timeout` 写状态日志，完成后触发结算 `Accrue` 钩子）；③ Outbox 中继（`internal/shared/integration/outbox`：`FOR UPDATE SKIP LOCKED` 取 PENDING，成功标 PUBLISHED、失败指数退避、5 次 FAILED，并清理 30 天前 PUBLISHED；当前无下游消费者，以「标记已发布」落地，订阅者接入时替换 handler）；Redis Streams 投递与通知/日终对账消费者仍未落码）。启动：加载同一 config → 连接 PG/Redis → 循环：定时任务（证照到期扫描、日终对账）。每个任务必须有幂等键与重试上限；收到 SIGTERM 后停止拉取、等待当前任务结束。worker 不启动 HTTP，也不需要 Casbin Enforcer。自动状态变更以 `actor.System(岗位码)` 写入日志 / 审计（`sys.timeout`、`sys.expire`、`sys.settle`、`sys.notify`、`sys.pay` 等）。

**bootstrap**（所有环境，迁移之后执行，幂等可重跑；`cmd/seed` 仅 dev/staging 演示数据）：加载 config → 连接 PG → 构造 Casbin Enforcer → ① 幂等写入 `system_actors` 全部岗位记录；② 不存在 `is_builtin=true` 超管时创建首个超管（`staff_users`：`GC_BOOTSTRAP_ADMIN_USERNAME` 默认 `admin`、可选 `GC_BOOTSTRAP_ADMIN_EMAIL`（不写默认值，合法则小写归一）、密码哈希来自 `GC_BOOTSTRAP_ADMIN_PASSWORD`、`county_id=NULL`、`ACTIVE`、`is_builtin=true`、`must_change_password=true`、`mfa_enabled=false`）；③ 幂等绑定 `g, <staff_id>, role:platform_admin`（写 `casbin_rule`）；④ 以 `actor.System(SysInit)` 写 `audit_logs`（`SYSTEM_ACTORS_SEED` / `BOOTSTRAP_ADMIN_CREATE` / `BOOTSTRAP_ROLE_BIND`）。已存在则跳过，不重置密码、不重复绑定、不删除已有用户绑定；输出仅账号 ID 与用户名。**不在 SQL 迁移里写死账号或密码哈希。** **2026-12-27 B11 开发重置**：仅当环境变量 `GC_RESET_DEV=1` 时，启动先 `ResetPolicies()`（清空 `casbin_rule` + 按 `config/casbin/policy.csv` 重种 + 重绑内置超管）；**生产严禁设置该变量**（步骤见《变更说明-后端治理与Casbin收口-2026-12-27》§8）。

---

## 11. 测试策略

| 层 | 方式 | 重点 |
|---|---|---|
| domain | 纯单测（无 DB/HTTP） | 状态机白名单、报价/取消/超时、领域不变量、与 TS `domain-rules` 用例对齐 |
| application | fake repository + fake clock/id/outbox | 用例编排、事务、权限、幂等、错误码 |
| infrastructure | Testcontainers 或 docker-compose 的 PostgreSQL/Redis | GORM 映射、软删除、游标分页、乐观锁、Outbox 写入 |
| interfaces | `httptest` + mock 用例 | Envelope、HTTP 状态、错误映射、鉴权/数据范围 |
| 端到端 | staging 环境脚本 | 下单 → 支付回调（mock）→ 派单 → 签到 → 提交 → 确认 → 结算 |

命令约定（在仓库根执行）：

```bash
go vet ./...
go test ./...
go build ./...
```

---

## 12. 禁止事项（反模式）

- ❌ Handler 里写 SQL / 业务规则；❌ application import gin/gorm；❌ domain import 框架。
- ❌ 跨模块直接查表/join；❌ 在事务外写跨模块状态。
- ❌ 使用 `time.Time` 作为 API 字段或数据库时间列；❌ 用 `gorm.DeletedAt` 替代毫秒软删除。
- ❌ 自增主键；❌ 客户端生成实体 ID；❌ 返回裸 JSON 或 `gin.H`。
- ❌ 在日志打印手机号/身份证/病历/支付密钥；❌ 公共读的 RustFS 桶。
- ❌ 用 `AutoMigrate` 改生产库；❌ 手工改生产账本数据。
- ❌ 给 `SYSTEM` 发 JWT / 写 `staff_users` / 写 `casbin_rule` / 配 `role:system` 策略；❌ 从请求头、请求体、查询参数接受或覆盖操作者身份；❌ 用 `SYSTEM` 代替人工审批类高危操作（强制完成、人工审核通过、退款审批、发布价目表/合同、角色调整）。
- ❌ 在 SQL 迁移中写死超管账号或密码哈希；❌ 在日志输出 `GC_BOOTSTRAP_ADMIN_PASSWORD` 或任何密码明文。
