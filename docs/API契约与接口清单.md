# API 契约与接口清单（/api/v1）

| 项目 | 内容 |
|---|---|
| 版本 | v1.0（2026-12-25） |
| Base URL | `https://api.<domain>/api/v1`（本地 `http://localhost:8080/api/v1`） |
| 格式 | JSON（UTF-8）；响应统一 `{ code, message, body }` |
| 时间/ID | 时间戳为 Unix 毫秒整数；ID 为 26 位 ULID；金额为整数分 |
| 权威 | 字段与错误码以 [工程规范与约定](./工程规范与约定.md) 与 `packages/ts/contracts` 为准；本文档随接口同批更新 |

---

## 1. 通用约定

### 1.1 请求头

| Header | 必填 | 说明 |
|---|---|---|
| `Authorization` | 除登录/回调外 | `Bearer <access_token>` |
| `Content-Type` | POST/PUT/PATCH | `application/json` |
| `X-Request-Id` | 否 | 客户端可传；服务端无则生成并回写响应头 |
| `Idempotency-Key` | 写接口必填 | 创建订单、支付、退款、确认完成等；建议 UUID/ULID；24h 去重 |
| `X-Client-Version` | 否 | 客户端版本号，便于排障 |

### 1.2 响应与错误

```json
{ "code": 0, "message": "ok", "body": {} }
```

```json
{ "code": 42001, "message": "订单当前状态不允许支付", "body": { "currentStatus": "COMPLETED" } }
```

- HTTP 状态语义：200 成功；400/401/403/404/409/422/429/500 见规范。
- 错误 `body` 可为 `null` 或明细（字段校验错误列表、当前状态、允许值等）。
- 字段校验错误示例：`{ "code": 42200, "message": "参数校验失败", "body": { "fields": [{ "field": "scheduledStartAt", "reason": "must be unix milliseconds" }] } }`。

### 1.3 分页

请求：`?cursor=<opaque>&limit=20`（limit ∈ [1,100]，默认 20）。
响应 `body`：`{ "items": [...], "nextCursor": "…" | null, "hasMore": true }`。

### 1.4 鉴权与渠道

| 渠道前缀 | 身份 `actor_type` | 用户 / 端 | Token `aud` | 说明 |
|---|---|---|---|---|
| `/mini` | `CUSTOMER` | 微信小程序（在外子女 / 家属，用户端 / 委托人） | `mini` | 微信登录 + 手机号绑定；Casbin 角色 `role:customer` |
| `/app` | `CUSTOMER` | 委托人 Android App（`customer-android`，Kotlin） | `app` | 短信验证码 / 密码 / 邮箱 + 密码 + refresh；`role:customer`；响应与 `/mini` 对齐 |
| `/caregiver` | `CAREGIVER` | 陪护接单 Android App（`caregiver-android`，Kotlin，守护端 / 接单人） | `caregiver` | 账号载体 `caregiver_accounts`（激活制）；`role:caregiver`；不复存在 H5 接单端 |
| `/admin` | `STAFF` | 运营后台 Web（`admin-web`，React+soforge-design）与运营 / 客服 Android App（`ops-android`，Kotlin） | `admin` | 后台 MFA；管理身份：超管=`platform_admin` / 经理=`county_manager` / 运营=`dispatcher` / 客服=`customer_service` / 财务=`finance`（`ops_read` 只作只读底座）+ 县区数据范围 |
| `/webhooks` | 无（不走 JWT） | 第三方回调 | 无 JWT | 验签 + 幂等 + 立即 ACK；入账与状态变更以系统身份 `sys.pay` / `sys.verify` 记 `SYSTEM` |

- Access Token 15 分钟；Refresh 7–30 天，服务端可吊销；刷新接口 `POST /api/v1/{channel}/auth/refresh`。每次刷新即轮换（旧 token 吊销并记 `replaced_by_id`）；已轮换的旧 token 再次出现视为重放，吊销该主体全部 refresh token。受保护接口鉴权时以数据库实时账号状态、Casbin 当前角色绑定与 `must_change_password` 为准（停用 / 调角色 / 改密即时生效，不依赖 JWT 旧声明）。
- 县区数据范围：`/admin` 账号默认只能访问所属 `countyId` 的数据；`platform_admin` 策略 `dom=*` 可跨县区；具体过滤由应用层 `DataScope` 执行（订单列表/详情、指派/改派/强制完成、经营概览、审计日志均按此过滤，越县区请求返回 `403` + `40300`）。
- **权限（Casbin）**：除公开白名单外，每个受保护接口都必须经 Casbin Enforcer 判定；模型与策略见 `config/casbin/model.conf`、`config/casbin/policy.csv`，用户-角色绑定存 `casbin_rule`。下表是策略摘要（以 CSV 为准）：

| 角色 | 典型权限（obj / act） | 说明 |
|---|---|---|
| `role:platform_admin` | `/api/v1/admin/*` · `*`（含 `staff-users` 管理） | 平台管理员/超管；继承 `county_manager`；`staff-users` 仅超管可管理；**平台抽成费率 `PUT /admin/settlements/fee-config` 的唯一可写角色** |
| `role:county_manager` | 继承 `dispatcher`/`finance`/`customer_service` + 陪护员审核/暂停/证照登记与人审、价目表创建/编辑草稿/发布、合作方创建/编辑/证照登记与核验/暂停恢复、医院主数据录入、事故结案、合同模板创建/编辑/发布、强制完成 | 县站负责人 |
| `role:dispatcher` | `GET /api/v1/admin/orders`、`/orders/:id`；`POST /orders/:id/assign`、`/reassign`、`/incidents`；`POST /incidents/:id/investigate`；`GET /caregivers`、`/caregivers/:id`、`/compliance/expiring`、`/incidents`、`/incidents/:id`、`/dashboard/overview` | 运营调度（运营后台 / ops-android） |
| `role:finance` | `GET /settlements`、`/settlements/batches/:id`、`/settlements/earnings`、`/settlements/fee-config`（只读）、`/payments/reconciliation*`、`/payment-channels*`（只读）、`/refunds*`、`/orders*`（只读）；`POST /orders/:id/refund`、`/settlements/batches`、`/settlements/batches/:id/confirm-paid`、`/payments/reconciliation/run` | 财务 |
| `role:customer_service` | 继承 `ops_read` + `POST /orders/:id/incidents`、`POST /incidents/:id/investigate` | 客服（运营后台 / ops-android） |
| `role:ops_read` | 各 `/api/v1/admin/*` 列表/详情 `GET`（含 `caregivers/:id`、`price-books/:id`、`partners/:id`、`hospitals`、`incidents*`、`settlements*`、`contracts/templates*`、`refunds*`、`payments/reconciliation*`）+ `GET /api/v1/admin/me` + `POST /api/v1/admin/auth/logout`、`POST /api/v1/admin/auth/password/change` | 只读底座角色（不单列为登录身份） |
| `role:caregiver` | `/api/v1/caregiver/*` · `*` | 陪诊员/护理员；对象归属由应用层校验 |
| `role:customer` | `/api/v1/app/*`、`/api/v1/mini/*` · `*` | 委托人/家属；只能操作本人及授权患者数据（应用层校验） |

- 公开白名单：`/healthz`、`/readyz`、`/api/v1/admin/auth/{captcha,login,mfa/verify,refresh,password/forgot/send,password/forgot/verify,password/forgot/reset}`（其他渠道仅限登录/验证码/刷新/找回密码类公开端点）、`/api/v1/meta/config`、`/api/v1/webhooks/*`；`/api/v1/admin/auth/logout`、`/api/v1/admin/auth/password/change`、`/api/v1/admin/me` 需 Bearer access 并通过 Casbin；其余默认拒绝。
- 拒绝语义：未登录 `401` + `40100`；Casbin 拒绝（含跨县区/角色不足）`403` + `40300`；对象不属于当前用户/县区时由 application 返回 `40400` 或 `40300`（防枚举场景用 `404`，接口另行说明）。
- **操作者身份（`actor_type`）**：统一四类 `STAFF` / `CUSTOMER` / `CAREGIVER` / `SYSTEM`，与 Casbin 角色分离；超管（`platform_admin`）、经理（`county_manager`）、运营（`dispatcher`）、客服（`customer_service`）、财务（`finance`）为管理身份，`ops_read` 只作只读底座；首个超管与系统岗位（`system_actors`）由初始化命令 `cmd/bootstrap` 创建。`SYSTEM` 不发 JWT、不登录、不进 Casbin，仅由服务端内部构造；自动状态变更的日志 / 审计以 `actorType=SYSTEM`、`actorId=system_actors.code`（如 `sys.timeout`）、`actorName=中文名`（如「系统超时」）落库（口径见《工程规范与约定》§7.1–§7.3）。

### 1.5 操作者身份字段（时间线 / 审计 / 敏感访问）

- 订单时间线（`GET /api/v1/admin/orders/:id/status-logs`、订单详情时间线）、审计日志（`GET /api/v1/admin/audit-logs`）、敏感数据访问日志条目统一带操作者快照字段：

```json
{ "actorType": "SYSTEM", "actorId": "sys.timeout", "actorName": "系统超时" }
```

- `actorType` ∈ `STAFF` / `CUSTOMER` / `CAREGIVER` / `SYSTEM`；`actorId` 为认证主体账号 ULID（`STAFF` / `CUSTOMER` / `CAREGIVER`）或系统岗位码（`SYSTEM`，`system_actors.code`）；`actorName` 为写入时展示名快照（员工姓名 / 脱敏称呼 / 系统岗位中文名）。
- `GET /api/v1/admin/audit-logs` 支持可选查询参数 `actorType=`（四类之一，缺省不限）；`GET /api/v1/admin/orders/:id/status-logs` 条目同样返回上述字段。
- 展示口径：`STAFF` 显示姓名 + 角色；`CUSTOMER` 显示「委托人 · 脱敏称呼」；`CAREGIVER` 显示「接单人 · 脱敏称呼」；`SYSTEM` 显示「系统 · {actorName}」（如「系统 · 系统超时」），不得展示为员工 / 账号。
- `actorType` / `actorId` / `actorName` 由服务端在写日志时确定并随记录返回，客户端不提交、不可覆盖；日志只追加，不回填历史。

---

## 2. 接口清单（MVP）

### 2.1 认证与账户

| 方法 | 路径 | 说明 | 阶段 |
|---|---|---|---|
| POST | `/api/v1/mini/auth/wechat` | `wx.login` code 换会话；返回 `accessToken` / `refreshToken` / `user` | P1 |
| POST | `/api/v1/mini/auth/phone` | 绑定手机号（微信手机号快速验证或短信验证码） | P1 |
| POST | `/api/v1/{mini\|app\|caregiver\|admin}/auth/sms/send` | 发送验证码（频控 + 图形验证） | P1 |
| POST | `/api/v1/{mini\|app\|caregiver\|admin}/auth/sms/verify` | 验证码登录/绑定 | P1 |
| POST | `/api/v1/app/auth/email/login` | 委托人邮箱登录：`{ email, password }` → `{ accessToken, refreshToken, accessExpiresAt, refreshExpiresAt }`（随后 `GET /app/me` 取用户）；邮箱或密码错误返回 `20001`（HTTP 401），邮箱格式错误 / 密码为空 `42200`（HTTP 422），账号停用 `20004`、连续失败 5 次锁定 15 分钟 `20003`（均 HTTP 403）；JWT `aud=app`、绑定 `role:customer`，同时写 `login_logs`；Android 客户端登录页提供「邮箱登录」入口 | P1 |
| POST | `/api/v1/app/auth/sms/send` | 委托人发送短信验证码：`{ phone }`（手机号归一：去非数字、去 `+86`/`86` 前缀并取后 11 位，校验 `^1[3-9]\d{9}$`，非法 `42200`）→ `{ sent:true, retryAfterSeconds:60, devCode? }`（`devCode` 仅 `env=dev` 返回）；验证码 Redis 命名空间 `app`、subject 为手机号哈希，TTL 5 分钟、60 秒频控（`20009`）；连续 5 次验证失败作废（`20008`，HTTP 400）；已实现（2026-12-26） | P0 |
| POST | `/api/v1/app/auth/sms/verify` | 委托人短信验证码登录/注册：`{ phone, code }` → 同邮箱登录的会话响应（`{ accessToken, refreshToken, accessExpiresAt, refreshExpiresAt }`）；未注册手机号自动创建 `users`（不自动建 `customers`/`patients`，需完善患者档案后下单），绑定 `role:customer`，写 `login_logs`；验证码错误 `20008`（HTTP 400）；账号停用 `20004`；已实现（2026-12-26） | P0 |
| POST | `/api/v1/app/auth/password/login` | 委托人手机号 + 密码登录：`{ phone, password }` → 同邮箱登录的会话响应；校验与锁定口径复用邮箱登录（凭证错 `20001`、连续失败 5 次锁 15 分钟 `20003`、停用 `20004`）；已实现（2026-12-26） | P0 |
| POST | `/api/v1/app/auth/password/reset` | 委托人找回密码：`{ phone, code, newPassword }` → `{ reset:true }`；先校验密码策略（`20010`，HTTP 422），再校验并消费短信验证码（错误 `20008`，HTTP 400），用户不存在 `40400`；成功后清除锁定与失败计数并吊销该委托人全部 refresh token；已实现（2026-12-26） | P0 |
| POST | `/api/v1/admin/auth/refresh`、`/api/v1/app/auth/refresh` 等 | 刷新 access token（body `{ refreshToken }`）→ 新 access + **轮换后的 refresh**；`/app/auth/refresh` 仅接受 `subject_type=CUSTOMER` 的会话，重放吊销该委托人全部 refresh token（`20007`） | P1 |
| POST | `/api/v1/app/auth/logout`（受保护） | 委托人登出：`{ refreshToken?, revokeAll? }`；撤销所提供 refresh token（或 `revokeAll=true` 时吊销该用户全部会话家族），幂等；已实现（2026-12-27 治理批） |
| POST | `/api/v1/admin/auth/logout` | 吊销 refresh token（body `{ refreshToken }`，需 Bearer access） | P1 |
| GET | `/api/v1/{mini\|app}/me` | 当前用户信息、默认县区；`/app/me` 需 Bearer access（`aud=app`、Casbin `role:customer`），当前返回 `{ id, name, phoneMasked, emailMasked, relationLabel, cityLine, countyId, countyName, defaultHospitalName, avatarText }` | P1 |
| GET | `/api/v1/caregiver/me/eligibility` | 是否可接单、缺哪些资质、保险是否有效 | P1 |
| GET | `/api/v1/caregiver/me` | 接单端真实档案：`{ id, name, phoneMasked, countyId, countyName, status, rating, completedOrders, title, avatarText, skills[], joinedAt }`（ISS-07，去掉客户端演示常量） | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/caregiver/auth/password/login` | 已实现：`{ phone, password }` → 会话（5 次错锁 15 分钟；PENDING_ACTIVATION 先激活） |

**客户端已调用/已定义但后端尚未实现（2026-12-26 登记，待补全；现状与排期见《接口覆盖与补全计划.md》。2026-12-26 接单端 A/B 段后，下表三行 `caregiver/auth/{sms/send,sms/verify,refresh}` 已落码、状态列已按现盘改写，其余行仍未实现或路径待定稿；2026-12-27 治理批后 `/caregiver/auth/{logout,password/login,activate,password/reset}` 已落码）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| POST | `/api/v1/caregiver/auth/sms/send` | 接单端发送短信验证码（`CaregiverApi.sendSmsCode` 已调用） | **已实现**（2026-12-26 接单端 A 段落码，口径见 §2.6） |
| POST | `/api/v1/caregiver/auth/sms/verify` | 接单端短信验证码登录（`CaregiverApi.verifySms` 已调用） | **已实现**（同上；无接单档案走 `20001`/401） |
| POST | `/api/v1/caregiver/auth/refresh` | 接单端刷新 token（`CaregiverApi.refresh` 已调用；本端会话口径已随 A 段落码定为陪护员主体，见 §2.6「A 段已落码端点」） | **已实现**（2026-12-26 接单端 A 段落码） |
| POST | `/api/v1/caregiver/auth/logout`（受保护） | 接单端登出：`{ refreshToken?, revokeAll? }`；撤销 refresh token / 全部会话家族，幂等 | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/caregiver/auth/password/login` | 接单端密码登录 | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/caregiver/auth/activate` | 接单端激活账号 | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/caregiver/auth/password/reset` | 接单端找回密码 | 已实现（2026-12-27 治理批） |

**运营后台（`/api/v1/admin/auth/*`，管理身份 `STAFF`，本迭代完整实现）**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/auth/captcha` | 获取图形验证码：`{ captchaId, imageDataUrl, expiresAt }`（Redis TTL 2 分钟，一次性消费） |
| POST | `/api/v1/admin/auth/login` | 账号或邮箱登录：`{ username, password, captchaId, captchaCode }`（`username` 字段可填后台账号或员工邮箱，二选一）→ `200`：`{ mfaRequired:true, mfaBindRequired, mfaToken, expiresAt, mfaSecret?, otpauthUri? }`（未绑 MFA 时返回绑定密钥；失败返回 `20001`/`20002`/`20003`/`20004`）。入参 trim 后转小写：含 `@` 按邮箱格式校验（格式错 `42200`，最长 128）并按 `staff_users.email` 查找；否则按 `username` 查找；账号不存在或密码错误统一 `20001`（不暴露账号是否存在）；锁定、停用、图形验证码与 MFA 口径不变 |
| POST | `/api/v1/admin/auth/mfa/verify` | 两步验证：`{ mfaToken, code }` → `{ accessToken, refreshToken, accessExpiresAt, refreshExpiresAt, mustChangePassword, user }`；`mfaBindRequired=true` 时首验即绑定 TOTP；`mfaToken` 一次性消费，同一动态码（时间步）不可重放；同一 `mfaToken` 连续 5 次动态码错误即作废（`20005`/`20006`） |
| POST | `/api/v1/admin/auth/password/change` | 已登录修改密码：`{ oldPassword, newPassword }`（Bearer access；`mustChangePassword=true` 时仅允许本接口 / `me` / `logout` / `refresh`）→ 清除 `must_change_password` 并吊销其他 refresh token（`20010`/`20001`） |
| POST | `/api/v1/admin/auth/password/forgot/send` | 找回密码第 1 步：`{ username }`（可填后台账号或员工邮箱）→ `{ maskedPhone, sent:true, devCode? }`（向绑定手机发短信验证码；`devCode` 仅 `env=dev` 返回，生产不返回；`20009` 频控；**防枚举（2026-12-27 治理批）**：未知/停用账号或未绑手机一律返回 `200` + `{ maskedPhone: "", sent: true }` 且不发码，与成功响应同形，不暴露账号是否存在） |
| POST | `/api/v1/admin/auth/password/forgot/verify` | 第 2 步：`{ username, code }`（`username` 同第 1 步填账号或邮箱，须与第 1 步解析到同一员工）→ `{ resetToken, expiresAt }`（`20008` 验证码错误；同一短信验证码连续 5 次错误即作废，需重新发送） |
| POST | `/api/v1/admin/auth/password/forgot/reset` | 第 3 步：`{ resetToken, newPassword }` → `{ reset:true }`；`resetToken` 10 分钟有效且一次性消费；重置密码、清除锁定与失败计数、吊销全部 refresh token（`20012`/`20010`） |
| GET | `/api/v1/admin/me` | 当前员工：`id`、`username`、`email`、`name`、`actorType=STAFF`、`roleCode`、管理身份名、`countyId`、`mfaEnabled`、`mustChangePassword` |

> 个人资料自助维护（2026-12-26 设计稿登记，接口待定稿）：设计稿 `design/console/index.html#profile` 已包含顶栏右上角头像下拉菜单（个人中心 / 退出登录）与个人中心（头像、昵称、实名信息、邮箱、手机号修改），并已在 `apps/admin-web` 落地 `/profile` 页面（个人资料修改为本地预览存储，未调用后端新接口）；后端目前仅有 `GET /api/v1/admin/me` 与 `POST /api/v1/admin/auth/password/change`，自助修改端点、请求/响应契约、`staff_users` 新字段（头像、昵称、实名证件脱敏/加密存储等）与错误码尚未定稿，未登记前不落码。详见《接口覆盖与补全计划.md》§2.1。

- 认证流程：员工先用「账号或邮箱 + 密码 + 图形验证码」换取 5 分钟有效、一次性消费的 MFA 挑战令牌（`mfaToken`，`aud=admin-mfa`，不可访问业务接口）；首次登录或未绑定时返回 TOTP 绑定密钥（Base32）与 `otpauth://` URI，登录页同时提供「扫码添加」（二维码内容即 `otpauth://` URI）与「手动输入密钥」两种方式，用户输入 6 位动态码完成绑定并登录；已绑定直接输入 6 位动态码登录。同一 `mfaToken` 连续 5 次动态码错误即作废，需重新输入密码登录；每个 TOTP 时间步成功使用后即在 90 秒内拒绝重复提交。
- 连续 5 次密码错误锁定 15 分钟（`20003`）；`must_change_password=true`（如初始化创建的首个超管）登录后访问业务接口返回 `403` + `20011`。
- `refreshToken` 仅存哈希（`refresh_tokens` 表），刷新即轮换（旧 token 原子吊销、记录 `replacedById`；轮换竞争失败或已轮换 token 被重放时吊销该主体全部 refresh token）；登出、改密、重置密码吊销相应会话。
- 缺口登记：接单端认证（`/caregiver/auth/*`）、委托人短信/密码认证与业务端点、支付渠道配置等**已登记但后端未实现**的端点，逐项在《接口覆盖与补全计划.md》§2 台账与 §3 文档漂移清单中列明；未登记状态前不落码。
- 验证码与密钥：图形验证码 Redis TTL 2 分钟、一次性消费；短信验证码 TTL 5 分钟、60 秒重发间隔、连续 5 次错误作废；MFA 为 TOTP（SHA-1、30 秒步长、±1 窗口，成功后按时间步防重放）；`mfa_token` / `reset_token` 为一次性短期凭证（分别 5 / 10 分钟，Redis 记录 `jti` 消费状态）；`mfa_secret_enc` 用 AES-256-GCM 加密（开发期密钥由 `GC_JWT_SECRET` 域分离派生，生产可注入 `GC_MFA_ENC_KEY`）；密码用 bcrypt 哈希；`staff_users.phone_enc`/`mfa_secret_enc` 解密密钥同源。

### 2.2 目录与报价（小程序 / 后台）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/mini/catalog/counties` | 已实现（2026-12-27 治理批：/app/catalog 同实现别名） |
| GET | `/api/v1/mini/catalog/hospitals?countyId=` | 已实现（2026-12-27 治理批：/app/catalog 同实现别名） |
| GET | `/api/v1/mini/catalog/skus?countyId=` | 已实现（2026-12-27 治理批：/app/catalog 同实现别名） |
| GET | `/api/v1/app/catalog/counties` | 已开通县区（复用 `meta/config` 的 ACTIVE 县区，`{ items }`） | 已实现（2026-12-27 治理批） |
| GET | `/api/v1/app/catalog/hospitals?countyId=` | 县区医院目录（`id/countyId/name/level/address/locationLat/lng/fenceReady/status/accessStatus/serviceItems`） | 已实现（2026-12-27 治理批） |
| GET | `/api/v1/app/catalog/skus?countyId=` | 县区已发布 SKU（挂牌价/包含/不含/需护理员等级/合规提示） | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/mini/quotes` | 已实现（2026-12-27 治理批：与 POST /app/quotes 同实现别名） |
| GET | `/api/v1/admin/price-books?countyId=&status=&cursor=&limit=` | 价目表版本列表（**已实现（2026-12-26 `96337ad`）**：`internal/modules/catalog/interfaces/pricebook_handler.go:23-27` 五条路由、`application/pricebook.go:58-60` 出 `itemCount/effectiveFrom/publishedAt`；〔原句〕「2026-12-26 方案定稿，待落码」；非 `platform_admin` 仅本县区）：`items[]` 含 `id/countyId/version/status/effectiveFrom/publishedAt/itemCount`，按 `created_at DESC, id DESC` 游标分页 |
| GET | `/api/v1/admin/price-books/:id` | 价目表详情：版本信息 + `items[]`（`skuCode/skuName/priceCents/included[]/excluded[]`）+ `surchargeRules[]`（`type/valueBps/flatCents/config`） |
| POST | `/api/v1/admin/price-books` | 新建草稿版本（`county_manager`）：`{ countyId, version, effectiveFrom, items[], surchargeRules[] }`；`version` 形如 `v2026.12` 且同县区唯一（冲突 `40900`）；`items` 必须覆盖全部上架 SKU（`service_skus.status='ACTIVE'`），价格为正整数分；`surchargeRules.type ∈ NIGHT_EMERGENCY/HOLIDAY/OVERTIME/CROSS_COUNTY`；落 `DRAFT` + 审计 `PRICE_BOOK_CREATE` |
| PUT | `/api/v1/admin/price-books/:id` | 编辑草稿（`county_manager`）：仅 `DRAFT` 可改（否则 `409` + `46001`）；整单替换 `items`/`surchargeRules`；审计 `PRICE_BOOK_UPDATE` |
| POST | `/api/v1/admin/price-books/:id/publish` | 发布（`county_manager`，高敏：二次确认 + 审计 `PRICE_BOOK_PUBLISH`）：仅 `DRAFT` 可发布（否则 `46001`）；`effectiveFrom <= now` 否则 `42200`；同事务把同县区旧 `PUBLISHED` 转 `ARCHIVED`，本版本置 `PUBLISHED`、`publishedAt=now`；发布后新报价/新订单锁新版本，历史订单沿用 `order_price_snapshots` |

**报价响应示例**

```json
{
  "code": 0, "message": "ok",
  "body": {
    "quoteId": "01J9Z5X8K3M2N7P4Q6R8S0T3A1",
    "countyId": "01J9Z5X8K3M2N7P4Q6R8S0T2W5",
    "skuCode": "ESCORT_HALF",
    "lines": [
      { "code": "BASE", "label": "基础半天陪诊 × 1次", "amountCents": 12800 },
      { "code": "HOLIDAY", "label": "法定节假日服务费（+30%）", "amountCents": 3840 }
    ],
    "totalCents": 16640,
    "expiresAt": 1766635200000
  }
}
```

- 报价口径（`POST /api/v1/app/quotes` 与 `/mini/quotes` 共用）：SKU code trim 后大写归一；`quantity` 默认 1、范围 1–10；`scheduledStartAt` 必填 >0；价目未发布 `40400`。`lines` 构成：`BASE`（`{SkuName} × {quantity}{unit}`，单位缺省「次」，金额 = 单价 × 数量）、`HOLIDAY`（`isHoliday=true`，基础价 +30%，按 `(base*bps+5000)/10000` 分位取整，如 12800→3840）、`NIGHT_EMERGENCY`（`isNightEmergency=true`，基础价 +50%，费率已由用户于 2026-12-26 认可为正式口径，与 HOLIDAY 可叠加）、`TRANSPORT`（`transportFeeCents>0`，标签「车费代收」，原额计入）；`quoteId` 为无状态 ULID，`expiresAt = 报价时刻 + 15 分钟`；响应含 `countyId`、`skuCode`、`lines`、`totalCents`、`quoteId`、`expiresAt`。已实现（2026-12-26）。

### 2.3 患者与同意（小程序 / App）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/mini/patients` | 我的被服务人档案列表（脱敏；含共享加入的，口径同 §2.3.1） | 已实现（2026-12-27 治理批：/app/patients 同实现别名） |
| POST | `/api/v1/mini/patients` | 新增被服务人（姓名、性别、出生年、县区、关系；口径同 §2.3.1）；敏感信息单独加密 | 已实现（2026-12-27 治理批：/app/patients 同实现别名） |
| PATCH | `/api/v1/mini/patients/:id` | 修改基础信息（仅创建者）；敏感字段修改需短信复核（2026-12-27 定稿口径） | 已实现（2026-12-27 治理批：/app/patients 同实现别名） |
| POST | `/api/v1/mini/patients/:id/authorize` | 原「档案级授权」草案已废弃：按 2026-12-27 定稿改为**每单随下单签署《代办授权书（本单）》**；小程序落码时按 §2.3.1 同口径改为订单签名，不保留档案级长期授权 | 未实现 |
| GET | `/api/v1/mini/compliance/consents/current` | 已实现（2026-12-27 治理批：/app/compliance 同实现别名） |
| GET | `/api/v1/app/compliance/consents/current` | 当前生效版本（consentVersion/contractVersion/authorizationVersion）与已发布文书模板 `{ templates[] }` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/compliance/consents` | 记录同意：`{ templateCode, templateVersion, channel?, evidence? }` → `{ consentId, templateCode, templateVersion, signedAt }` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/mini/compliance/consents` | 已实现（2026-12-27 治理批：/app/compliance 同实现别名） |
| GET | `/api/v1/mini/contracts/preview?skuCode=` | 已实现（2026-12-27 治理批：/app/contracts 同实现别名） |
| GET | `/api/v1/app/contracts/preview?skuCode=` | 合同模板预览（按 SKU 选 CONTRACT_ESCORT/CONTRACT_CARE，回退任一已发布 CONTRACT_*） | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/contracts/sign` | 记录签署合同实例 `{ templateCode, templateVersion?, orderId }`（按 order+模板幂等） | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/mini/contracts/sign` | 签署合同（电子签或手写签名 + 短信存证） | 已实现（2026-12-27 治理批：/app/contracts 同实现别名） |

#### 2.3.1 被服务人档案与共享（委托人端 `/app/patients*`，2026-12-27 定稿，2026-12-27 已实现）

> 口径来源：《数据库设计》§3.9。全部端点需 Bearer access `aud=app` + Casbin `role:customer`；对象归属与成员角色由应用层校验。非成员/档案不存在统一 `40400`；非创建者做管理动作 `403` + `40300`；共享订单写操作 `403` + `48006`。列表与下单不返回真实姓名（`nameMasked` = 首字 + `**`，如 `李**`）。
> 关系枚举 `relationCode`：`FATHER` 父亲、`MOTHER` 母亲、`SPOUSE_FATHER` 配偶父亲、`SPOUSE_MOTHER` 配偶母亲、`SPOUSE` 配偶、`CHILD` 子女、`OTHER_RELATIVE` 其他亲属；`relationText = relationLabel || 枚举中文名`（如「岳父」「公公」）。

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| GET | `/api/v1/app/patients` | 我的被服务人列表（我创建的 + 我作为 `ACTIVE` 成员的）：`{ items: PatientCard[] }`；`PatientCard = { id, nameMasked, relationCode, relationLabel, relationText, gender, age, countyName, isDefault, myRole(OWNER/MEMBER), ownerNameMasked?, sharedMemberCount, lastUsedAt }`；排序 `isDefault DESC, lastUsedAt DESC, createdAt DESC`；不含敏感字段 | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients` | 新建被服务人：`{ name, gender, birthYear, relationCode, relationLabel?, countyId, defaultHospitalId?, careNote? }` → `{ patient }`（创建者详情口径）；创建者写 `patients.customer_id` 并建 `patient_relations(role=OWNER,status=ACTIVE)`；首位自动 `isDefault=true`；创建数达 10 位返 `422`+`48001` | 已实现（2026-12-27 治理批） |
| GET | `/api/v1/app/patients/:id` | 档案详情：`{ patient, relation, sensitiveMasked, permissions }`；`OWNER` 的 `patient` 含真实姓名（仅编辑用）；`MEMBER` 只返回 `nameMasked`；`sensitiveMasked = { idCardMasked, hasMedicalSummary, hasAllergyHistory, hasInfectiousDisease, hasCognitiveImpairment, hasFallRisk, hasEmergencyContact }`；`permissions = { canEdit, canManageSharing, canDelete, canRevealSensitive, canUpdateSensitive }` | 已实现（2026-12-27 治理批） |
| PATCH | `/api/v1/app/patients/:id` | 修改基础信息（仅 `OWNER`）：`{ name?, gender?, birthYear?, countyId?, defaultHospitalId?, careNote?, relationCode?, relationLabel? }`；改 `relation*` 写当前操作者的关系行；非创建者 `403`+`40300` | 已实现（2026-12-27 治理批） |
| DELETE | `/api/v1/app/patients/:id` | 删除档案（仅 `OWNER`，软删）：任意生效成员名下有进行中订单（`PAID/DISPATCHING/ASSIGNED/ACCEPTED/EN_ROUTE/IN_SERVICE/PENDING_CONFIRM/AFTER_SALES`）→ `409`+`48004`；同步使该档案全部成员关系失效；历史订单快照保留 | 已实现（2026-12-27 治理批） |
| PUT | `/api/v1/app/patients/:id/default` | 设当前用户的默认被服务人（`ACTIVE` 成员均可；同事务清掉自己其它档案的 `is_default`）→ `{ patientId, isDefault: true }` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients/:id/sensitive/sms` | 敏感操作短信码（查看：`ACTIVE` 成员均可；修改：仅 `OWNER`）：`{ scene: "REVEAL" | "UPDATE" }` → `{ sent:true, retryAfterSeconds:60, devCode? }`；发送到当前账号绑定手机号；5 分钟有效、60 秒频控（`20009`）、连续 5 次错作废（`20008`）；与登录短信码命名空间隔离 | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients/:id/sensitive/reveal` | 查看敏感明文（`ACTIVE` 成员均可）：`{ code }` → `{ idCardNo, medicalSummary, allergyHistory, infectiousDisease, cognitiveImpairment, fallRisk, emergencyContactName, emergencyContactPhone }`；校验并消费 `REVEAL` 短信码（错 `20008`）；每次写 `data_access_logs`（`resource='patient_sensitive'`、`purpose='REVEAL'`、`fields` 只记字段名） | 已实现（2026-12-27 治理批） |
| PUT | `/api/v1/app/patients/:id/sensitive` | 写入/修改敏感包（仅 `OWNER`）：`{ code, ...敏感字段 }`；消费 `UPDATE` 短信码；AES-256-GCM 加密落 `patient_sensitive`；写 `audit_logs`（`PATIENT_SENSITIVE_UPDATE`，只记字段名）与 `data_access_logs`；非创建者 `403`+`40300` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients/:id/invitations` | 生成共享邀请（仅 `OWNER`）：同档案旧 `PENDING` 置 `REVOKED`，新建 24 小时一次性邀请；生效成员已满 6 位 `422`+`48002`；响应 `{ code, expiresAt }`（明文仅返回一次，服务端只存 `code_hash`）；邀请链接 `guardcare://patient-invite?code=...` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients/invitations/:code/accept` | 接受邀请：`{ relationCode, relationLabel? }` → `{ patientId, myRole: "MEMBER" }`；当前登录委托人成为 `ACTIVE` 成员，`joined_at=now`；已是成员 `40900`；满员 `422`+`48002`；无效/过期/已用 `404`+`48003` | 已实现（2026-12-27 治理批） |
| GET | `/api/v1/app/patients/:id/members` | 共享成员列表（`ACTIVE` 成员均可）：`{ items: [{ memberId, nameMasked, relationCode, relationLabel, relationText, role, joinedAt }] }`，按 `joined_at ASC`；`memberId` = `patient_relations.id` | 已实现（2026-12-27 治理批） |
| DELETE | `/api/v1/app/patients/:id/members/:memberId` | 移除共享成员（仅 `OWNER`；移除 `OWNER` 行 `42200`）：`status=REMOVED, left_at=now`；被移除者立即失去该档案及他人订单可见性（自己下的订单仍可见） | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/app/patients/:id/leave` | 退出共享（仅 `MEMBER`；`OWNER` 调用 `42200`「创建者不能退出共享，请删除档案」）：`status=EXITED, left_at=now` | 已实现（2026-12-27 治理批） |

- 列表/详情/订单/授权等所有响应只下发 `nameMasked`、`idCardMasked` 等脱敏值；敏感日志只记字段名不记值；敏感包明文仅在 `sensitive/reveal` 的成功响应出现。
- 共享邀请只允许发给已登录的委托人账号（接受时若尚未建档 `customers`，先按现有登录流程建档）；邀请码不可枚举、仅存 `code_hash`。

### 2.4 订单（小程序 / App / 后台）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/mini/orders` | 已实现（2026-12-27 治理批：/app/orders 同实现别名） |
| GET | `/api/v1/mini/orders?status=&cursor=&limit=` | 已实现（2026-12-27 治理批：/app/orders 同实现别名） |
| GET | `/api/v1/mini/orders/:id` | 已实现（2026-12-27 治理批：/app/orders 同实现别名） |
| POST | `/api/v1/mini/orders/:id/cancel` | 已实现（2026-12-27 治理批：/app/orders/:id/cancel 同实现别名） |
| POST | `/api/v1/mini/orders/:id/confirm` | 已实现（2026-12-27 治理批：/app/orders/:id/confirm 同实现别名） |
| POST | `/api/v1/mini/orders/:id/reviews` | 已实现（2026-12-27 治理批：/app/orders/:id/reviews 同实现别名） |
| POST | `/api/v1/mini/orders/:id/reschedule` | 已实现（2026-12-27 治理批：与 /app/orders/:id/reschedule 同实现别名；仅 PAID/DISPATCHING/ASSIGNED/ACCEPTED 且未签到可改期，重签授权书、取消活动邀约，金额不变） |

**委托人端（`/api/v1/app/*`，2026-12-26 实现报价与订单核心切片，需 Bearer access `aud=app` + Casbin `role:customer`）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| POST | `/api/v1/app/quotes` | 委托人端服务端报价：`{ countyId, skuCode, quantity?, scheduledStartAt, isHoliday?, isNightEmergency?, transportFeeCents? }` → `{ quoteId, countyId, skuCode, lines[], totalCents, expiresAt }`（与 `/mini/quotes` 同口径，费率见 §2.2；校验失败 `42200`，未发布价目 `40400`） | 已实现（2026-12-26） |
| POST | `/api/v1/app/orders` | 创建订单：**必须带 `Idempotency-Key`**（缺失/超 128 字符 `42200`）；body `{ skuCode, patientId, hospitalName, scheduledStartAt, scheduledEndAt, remark?, consentVersion, contractVersion, authorizationVersion }`；须已建客户档案（无档案 `40300`「请先完善患者档案后再下单」）；患者须为当前委托人 `ACTIVE` 关系成员（自己创建或共享加入；非成员统一 `40400`「就诊人不存在」）；`hospitalName` 必填 ≤128 字、`scheduledEndAt > scheduledStartAt`、`remark` ≤255 字、`consentVersion`/`contractVersion` 必须等于当前配置版本、`authorizationVersion` 必须等于当前生效《代办授权书》版本（不符/缺失 `422`+`48005`；**2026-12-27 B4 已落码**）；服务端按已发布价目重算 `totalCents`（数量 1），初始状态 `PENDING_PAY` / 支付 `UNPAID`；`orderNo = GC + yyMMdd(CST) + 4 位当日序号`；事务内写 `orders`、`order_items`、`order_patient_snapshots`（姓名脱敏如 `李**`；含当前下单人与被服务人关系称谓快照）、`order_price_snapshots`、`order_status_logs`（`DRAFT→PENDING_PAY`，`CUSTOMER`，渠道 `app`，reason「提交订单」）与 `authorizations`（每单一份：`scope` 按本单 SKU 服务项、`expires_at` = 服务日 00:00 CST 至 `scheduledEndAt + 24h`、`evidence` 记电子签名 + 短信存证，**2026-12-27 B4 已落码**）；返回 `{ order: CustomerOrder }` | 已实现（2026-12-26）；**随单授权已落码（2026-12-27 B4）**；**2026-12-27 县区口径（§3.9.8）**：`hospitalId` 可选（新客户端必填）——选择 `GET /app/catalog/hospitals?countyId=` 返回的医院，服务端据 `hospitals.county_id` 写 `orders.hospital_id` / `orders.hospital_county_id` / `hospital_name`（医院县区由委托人指定，接单者不可改）；`orders.county_id` 恒等于 `patients.county_id`（患者县区，订单归属）；`hospitalId` 未知/停用 `42200` |
| GET | `/api/v1/app/orders?status=&cursor=&limit=&scope=` | 我的订单列表：`{ items, nextCursor, hasMore }`；`status` 非法 `42200`；`limit` 默认 20、最大 100；`scope ∈ all|mine|shared`（默认 `all` = 我下单的 + 共享可见；**2026-12-27 B4 已落码**）；未建客户档案返回空列表；`items` 为 `CustomerOrder`（与客户端 `Models.kt` 对齐） | 已实现（2026-12-26）；**共享可见已落码（2026-12-27 B4）** |
| GET | `/api/v1/app/orders/:id` | 订单详情（`CustomerOrder`：脱敏就诊人快照、排班日期/时段标签、陪护员信息与统计/脱敏电话、签到时间与距离、时间线、评价等）；本人订单或同被服务人 `ACTIVE` 成员且 `order.created_at >= joined_at` 的共享订单可见，其余与不存在统一 `40400`；共享订单只读（见下） | 已实现（2026-12-26）；**共享可见已落码（2026-12-27 B4）** |
| POST | `/api/v1/app/orders/:id/confirm` | 家属确认完成：**必须带 `Idempotency-Key`**；仅下单人（非下单人 `403`+`48006`）；仅 `PENDING_CONFIRM → COMPLETED`（其他状态 `42001`，HTTP 422，`body` 含 `{ currentStatus, allowedStatus }`）；写 `checkout_at`（为空则 now）、`CUSTOMER` 状态日志（reason「家属确认完成」）、乐观锁 version；返回 `{ order: CustomerOrder }`；24h 自动确认由 Worker 后续执行 | 已实现（2026-12-26）；共享只读门禁待实现（2026-12-27） |
| POST | `/api/v1/app/orders/:id/reviews` | 评价：仅下单人（非下单人 `403`+`48006`）；仅 `COMPLETED` 订单（否则 `42001`）；body `{ stars, tags?, text? }`，`stars` 1–5、标签去空 trim 后单个 ≤16 字、`text` ≤500 字（非法 `42200`）；每单仅一次（重复 `40900`「该订单已评价」）；写 `orders.review_stars/review_text/review_tags` 并 bump version；返回 `{ order: CustomerOrder }`；敏感词审核后续接入 | 已实现（2026-12-26）；共享只读门禁待实现（2026-12-27） |
| POST | `/api/v1/app/orders/:id/cancel` | 取消并试算退款（`reason`；`Idempotency-Key`）；仅下单人（非下单人 `403`+`48006`） | 已实现（2026-12-27 治理批；下单人可取消 DRAFT/PENDING_PAY→CANCELLED、PAID…ACCEPTED→REFUNDING，同事务作废授权书并取消邀约） |
| POST | `/api/v1/app/orders/:id/reschedule` | 改期（`Idempotency-Key` 必需）：`{ scheduledStartAt, scheduledEndAt, reason? }`；仅下单人（非下单人 `403`+`48006`）；仅 `PAID/DISPATCHING/ASSIGNED/ACCEPTED` 且未签到；新开始时间须晚于当前时间、结束晚于开始；同事务更新排期、取消活动邀约、原授权书作废并按新窗口重签（expiresAt = 新结束 + 24h）、写同状态时间线；金额不变 | 已实现（2026-12-27 治理批） ；**可同时改医院**（可选 `hospitalId`）：未进入服务前（同上状态）下单人可改医院，同步 `hospital_id/hospital_county_id/hospital_name`（`orders.county_id` 不变），并取消活动邀约；`hospitalId` 未知/停用 `42200` |
| POST | `/api/v1/app/orders/:id/payments` | 委托人端 APP 支付参数（见 §2.5）；本行的「仅下单人（非下单人 `403`+`48006`）」是 §3.9 共享订单新口径、**未实现** | **已实现（2026-12-26 支付切片，随 `96337ad` 入库）**：`internal/modules/payment/interfaces/handler.go:229` 的 `POST /orders/:id/payments` 经 `internal/bootstrap/app.go:317` 挂在 `app` 受保护组，同 §2.5 的同端点行与 §2.7.7 节首注。〔原句「（拟）……未实现」自 `96337ad` 起失真，2026-12-27 按 HEAD=`011af57` 现读更正；同一矛盾另见《后端对接问题与改进清单》ISS-18〕 |

- `Idempotency-Key` 语义（创建/确认共用）：同用户 + 同路由 + 同 key 24 小时内重放首次成功响应的 JSON（**值**与首次全等）；`idempotency_keys.response_body` 是 JSONB，重放体不保证与首次响应逐字节一致（2026-12-26 兄弟库实测：同键同体重放值全等、键序不同），客户端须按 JSON 值比对、不得按字节缓存比对；请求体哈希不同 `40900`；首次请求仍在处理时重试 `40900`；业务失败释放预留记录允许重试；过期记录清理后重建。幂等记录落 `idempotency_keys` 表（见《数据库设计.md》）。
- `CustomerOrder` 字段映射（对齐 `packages/android/data/.../Models.kt`）：`patientName` 为脱敏快照姓名（如 `李**`）、`patientGender` 中文化（女/男）、`patientAge` = CST 当前年 − 出生年、`patientRelation` 缺省「家属」；`scheduledDateLabel` 为 CST `MM-DD`，`scheduledSlotLabel` 为 `上午|下午 HH:mm–HH:mm`；`category` 缺省 `ESCORT`，`campus` 缺省「门诊楼」，`contractVersion` 缺省 `v2026-12`；有有效邀约/指派（`OFFERED`/`ACCEPTED`）时输出 `caregiverId/caregiverName/caregiverTitle`（`CARE`→护理员，否则陪诊员）、`caregiverStats`（`服务 N 单 · 评分 X.X`，评分为 `rating/10`）、`caregiverPhoneMasked`（解密后脱敏）；`checkinAt/checkinDistanceM` 仅实际签到后输出；`reviewStars/reviewText` 有值才输出；`timeline` 由 `order_status_logs` 映射（CST `HH:mm`、中文状态标题、`desc=reason`，最后一条未终态时 `current=true`）；`caregiverTags/timeline/photos/reviewTags` 保持数组（缺省空数组）；交接单/照片/任务明细暂不输出。
- 共享订单可见性（2026-12-27 新口径，**B4 已落码**）：可见条件见《数据库设计》§3.9.7；`CustomerOrder` 增 `isOwnOrder`、`readOnly`、`orderedBy`（`{ nameMasked, relationLabel }`：下单人脱敏姓名 + 当前查看者与下单人关系称谓，本人单为「我」）、`patientMaskedName`。非下单人（`readOnly=true`）只读可见进度/时间线（金额与签约类条目按 `isOwnOrder` 过滤）/服务记录与照片/陪护员脱敏信息/医院与排班/被服务人脱敏信息；不可见支付金额与流水、发票、合同/同意书/授权书原件、评价；`confirm/reviews/cancel/reschedule/payments` 返回 `403`+`48006`。成员移除/退出后立即不可见他人订单（自己下的单仍可见）；仅可见 `order.created_at >= joined_at` 的订单。
- 按单代办授权（2026-12-27 新口径，**B4 已落码**）：每单一份、由下单人本人签署，不再有档案级长期授权；`authorizationVersion` 须等于 `config.compliance.authorizationVersion`（`Config.ComplianceConfig.AuthorizationVersion` 默认 `auth-2026-12`）；缺授权或版本不符 `422`+`48005`；同事务写 `authorizations` 行，取消/全额退款/改期同事务作废旧授权。
- 委托人端被服务人档案相关端点（`/app/patients*`）见 §2.3.1；新错误码 `48001–48006` 见《工程规范与约定》§3.3。
- 委托人端其余能力缺口（被服务人档案共享与按单授权、同意/合同、通知、异议、发票、售后、取消、支付等）见《接口覆盖与补全计划.md》§2.3；`/app/*` 下未登记端点一律以该台账为准补齐文档后再落码。

**创建订单请求**

```json
{
  "countyId": "01J9Z5X8K3M2N7P4Q6R8S0T2W5",
  "skuCode": "ESCORT_HALF",
  "patientId": "01J9Z5X8K3M2N7P4Q6R8S0T3B1",
  "scheduledStartAt": 1766632800000,
  "scheduledEndAt": 1766647200000,
  "consentVersion": "consent-2026-12",
  "contractVersion": "contract-2026-12",
  "authorizationVersion": "auth-2026-12",
  "remark": "老人耳背，请说方言"
}
```

**创建订单响应（节选）**

```json
{
  "code": 0, "message": "ok",
  "body": {
    "order": {
      "id": "01J9Z5X8K3M2N7P4Q6R8S0T2X1",
      "orderNo": "GC2612250001",
      "customerId": "01J9Z5X8K3M2N7P4Q6R8S0T2V4",
      "countyId": "01J9Z5X8K3M2N7P4Q6R8S0T2W5",
      "skuCode": "ESCORT_HALF",
      "category": "ESCORT",
      "status": "DRAFT",
      "paymentStatus": "UNPAID",
      "totalCents": 12800,
      "paidCents": 0,
      "scheduledStartAt": 1766632800000,
      "scheduledEndAt": 1766647200000,
      "createdAt": 1766631600000,
      "updatedAt": 1766631600000,
      "deletedAt": 0
    }
  }
}
```

**后台订单接口**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/orders?countyId=&status=&cursor=&limit=` | 调度工作台列表（支持 `DISPATCHING`、超时筛选） |
| GET | `/api/v1/admin/orders/:id` | 全时间线、状态日志、指派记录、支付、审计 |
| POST | `/api/v1/admin/orders/:id/assign` | 人工指派（`caregiverId`, `reason`）；服务端跑资格校验 |
| POST | `/api/v1/admin/orders/:id/reassign` | 改派（`reason` 必填；审计） |
| POST | `/api/v1/admin/orders/:id/force-complete` | 强制完成（仅 `county_manager`/`platform_admin` + 二次确认 + 原因） |
| POST | `/api/v1/admin/orders/:id/refund` | 发起退款（金额、原因；不可超过已付） |
| POST | `/api/v1/admin/orders/:id/incidents` | 建事故工单/冻结结算 |
| GET | `/api/v1/admin/orders/:id/status-logs` | 状态流转日志 |

**订单工作台与人工派单（本迭代实现口径）**

- 订单列表：`status` 可选（订单状态枚举，非法值 `422` + `42200`）；`overdue=1|true` 仅返回 `PAID` / `DISPATCHING` 且 `created_at <= now - 5 分钟` 的未指派超时单（5 分钟告警阈值）；排序固定 `created_at DESC, id DESC`，`cursor` 取上一页最后一条 `id`。响应 `{ items:[{ id, orderNo, countyId, countyName, skuCode, skuName, category, status, paymentStatus, totalCents, paidCents, refundedCents, scheduledStartAt, scheduledEndAt, actualCheckinAt, actualCheckoutAt, createdAt, updatedAt, caregiverId, caregiverName, assignmentStatus, assignmentExpiresAt }], nextCursor, hasMore }`。非 `platform_admin` 只能查本县区（`countyId=` 越权返回 `403` + `40300`）。
- 订单详情：在列表字段基础上返回 `customerId`、`version`、`items[]`（`skuCode/name/quantity/unitPriceCents/amountCents`）、`patientSnapshot`（脱敏快照 JSON）、`priceSnapshot{ priceBookId, priceBookVersion, snapshot, createdAt }`、`assignments[]`（`id/caregiverId/caregiverName/status/offeredAt/expiresAt/acceptedAt/createdAt`）与 `statusLogs[]`（`id/fromStatus/toStatus/operatorType/operatorId/operatorName/channel/reason/requestId/createdAt`）。`GET /api/v1/admin/orders/:id/status-logs` 返回 `{ items: statusLogs[] }`。越县区访问返回 `403` + `40300`。
- 人工指派 `POST /api/v1/admin/orders/:id/assign`：`{ caregiverId, reason? }`。仅 `PAID` / `DISPATCHING` 状态可指派（其他状态 `422` + `42001`，`body` 带 `{ currentStatus, allowedStatus }`）；`PAID` 单在同一事务内先记 `PAID → DISPATCHING`（「支付完成进入派单」）再记 `DISPATCHING → ASSIGNED`；指派前执行上岗资格校验（失败 `422` + `43001`，`body` 带 `{ caregiverId, reasons: [...] }`）；写入 `order_assignments`（`OFFERED`，邀约 90 秒过期，`expiresAt = now + 90000`）、`order_status_logs`（`operator_type=STAFF`、`operator_name` 为操作员工姓名）与 `audit_logs`（`ORDER_ASSIGN`）。成功返回最新订单详情。
- 改派 `POST /api/v1/admin/orders/:id/reassign`：`{ caregiverId?, reason }`，`reason` 必填。仅 `ASSIGNED` / `ACCEPTED` 可改派；先把订单退回 `DISPATCHING` 并取消活跃邀约（`CANCELLED`）；若提供 `caregiverId`（不可与当前指派相同）则重新执行资格校验，并在同一事务内再次 `DISPATCHING → ASSIGNED` 创建新 `OFFERED` 邀约。写 `audit_logs`（`ORDER_REASSIGN`）。成功返回最新订单详情。
- 强制完成 `POST /api/v1/admin/orders/:id/force-complete`：仅 `county_manager` / `platform_admin`（Casbin）；仅 `IN_SERVICE` / `PENDING_CONFIRM` 可强制完成（其他状态 `42001`）；body `{ reason, confirm: true }`，`confirm` 必须为 `true`（否则 `422` + `42200`）；`COMPLETED`、`actual_checkout_at` 为空时写当前毫秒，写 `order_status_logs`（`STAFF`）与 `audit_logs`（`ORDER_FORCE_COMPLETE`）。成功返回最新订单详情。
- 事故建单 `POST /api/v1/admin/orders/:id/incidents`（本迭代最小实现）：body `{ type, level, description }`（Android 传中文标签，如 `type="身体不适"`、`level="较大 · 值班负责人牵头"`）；`type` 必填、trim 后最多 32 字，`level` 必填、trim 后最多 16 字，`description` trim 后至少 5 字、最多 1000 字（不合法 `422` + `42200`，`body.fields` 指出字段）；须对该订单有县区 DataScope（不存在 `404` + `40400`，越权 `403` + `40300`）。写 `incidents`（`reporter_id=当前员工`、`severity=level`、`status=OPEN`）与审计（action `ORDER_INCIDENT`、resource `order`）；返回 `{ id, orderId, orderNo, type, level, description, frozenCents, createdAt }`，其中 `frozenCents` 现取 `caregiver_earnings` 的未结算应得：`settlement/application/service.go:234-244` 的 `FreezeForIncident` 返回 `net_cents - deducted_cents`（负数归零）〔本行原写 `:225-236`，2026-12-27 按 HEAD=`de5095d` 重取〕，经 `internal/bootstrap/adapters.go:116-117` 注入（`app.go:161` 的 `orderIncidentSvc.SetFreezer`）。〔原句 `frozenCents = totalCents * 3 / 4` 是 P0 批次的暂估口径，自 `96337ad` 起只在 freezer 未注入时成立；上一版续句（摘述，全文见本行改前工作树态）称「`FreezeForIncident` 报错时只 `log.Printf` 并把 `frozenCents` 落 `0`（`incident_service.go:133-139`）、建单照常成功……修复代码批在飞、尚未入库，故本句现态描述仍成立」〕**现态（`de5095d`，2026-12-27 用户裁决＝「建单即失败」）**：`IncidentService.report`（`incident_service.go:136-189`）先冻结后建单，冻结报错即整单失败并返回 `500`+`50000`「结算账本冻结失败，事故工单未提交，请稍后重试」（`incident_service.go:159`）——**复用既有 `50000`，未新增错误码**，故《工程规范与约定》§3.3 无需新行；不再可能出现「工单已建、`frozen_cents` 落 0」的孤儿工单。工单落库失败经 `compensateFreeze()`（`incident_service.go:205-224`）反向解冻：走 `ReleaseForIncident(orderID, "UNFREEZE", 0, incidentID)`，因 `insertLedgerTx` 对 `Amount <= 0` 的分录逐条跳过（`settlement/infrastructure/repo.go:202`）⇒ **不写 `ledger_entries`**；但同单仍有其他未结案工单（谓词 `HasOtherOpenIncident`＝`deleted_at = 0 AND status <> 'CLOSED' AND id <> ?`，`order/infrastructure/repo.go:115-124`，后台与接单端共用一处定义）或该判定自身报错时**保留冻结**（宁可留可见的 `FROZEN` 待人工解冻，不静默放钱）。**账本无行仍是合法态**：`FreezeEarning` 命中 0 行返回 `(nil, nil)`（`settlement/infrastructure/repo.go:142-144`）⇒ 金额 0、照常建单，故服务中报障与 SOS 报障不受本改动影响。`incidentFrozenCents`（`incident_service.go:98-103`，算式仍是 `totalCents * 3 / 4`）只在 freezer 未注入时落到工单上。本接口不改订单状态。工单列表/详情/处理/结案解冻四条已随 `96337ad` 入库，见 §2.7.4。**应得已 `SETTLED` 的订单报障同样合法建单**：`FreezeEarning` 的谓词 `status IN ('ACCRUED','FROZEN')`（`settlement/infrastructure/repo.go:138`）对已结算行命中 0 行并返回 `(nil, nil)`（`:142-144`）⇒ 仍以 `frozen_cents=0` 建单留痕。2026-12-27 用户裁决定档（PRE-49）＝该路径**建单放行、扣减改指退款／线下追偿**，结案侧的拒单形状与文案更正见 §2.7.4 已结算边界条（复用既有 `422`+`42200`，**不新增数字错误码**；口径定稿、代码未落）。
- 上岗资格硬校验（本迭代已实现）：陪护员存在、未删除、`status=ACTIVE`，**（2026-12-27 起跨区接单：不再要求与订单同县区，`COUNTY_MISMATCH` 不再是拒绝理由；§3.9.8）**且 `caregiver_credentials` 中 `verified=true` 且未过期的 `HEALTH_CERT`、`TRAINING_PASS`、`INSURANCE`（SKU `requires_care_aide=true` 时追加 `CARE_AIDE_LEVEL`）；暂停/拉黑按非 `ACTIVE` 处理。`24h 班后休息 ≥ 8h` 校验仍依赖排班/班次表：`caregiver_availability` 在 HEAD 无建表（2026-12-27 现读 `git grep -c caregiver_availability HEAD -- migrations internal` 无命中），见《接口覆盖与补全计划》PRE-3。医院准入协议校验的前提已变——`hospitals`（`000008_hospital_service_locations`）与 `hospital_access_agreements`（`000013_partner_access.up.sql:38`）**两张表都已建出**，〔原句「依赖排班/医院表，尚未建表」自 `96337ad` 起对后半句失真〕，但后者在 `internal/` 全仓无读写命中、无数据源（同面债登记 PRE-34）。两项校验因此均未实现；落地后在 `caregiver` 模块补齐（未通过同样返回 `43001`）。

### 2.5 支付与退款（小程序 / 后台 / 回调）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/mini/orders/:id/payments` | 已实现（2026-12-27 治理批：/app/orders/:id/payments 同实现别名） |
| GET | `/api/v1/mini/orders/:id/payments` | 已实现（2026-12-27 治理批：/app/orders/:id/payments 同实现别名） |
| POST | `/api/v1/mini/orders/:id/invoices` | 申请开票（P2） |
| POST | `/api/v1/app/orders/:id/payments` | 委托人 Android 端发起 APP 支付：`Idempotency-Key` 必填，`{channel: WECHAT\|ALIPAY, tradeType: APP}` → 返回 `{paymentOrderId, outTradeNo, channel, tradeType, env, amountCents, paymentParams}`（`paymentParams.provider=sandbox-mock`，支付结果由渠道回调写入）；**已实现（2026-12-26 支付切片）**，Android `RemoteCustomerRepository.payOrder` 已接线（2026-12-26） |
| GET | `/api/v1/app/orders/:id/payments` | 委托人端支付状态查询；**已实现（2026-12-27 治理批）**：返回订单最近一笔支付单（`paymentOrderId/outTradeNo/channel/tradeType/env/status/amountCents/transactionId/paidAt/createdAt`） |
| POST | `/api/v1/webhooks/wechat-pay` | 微信支付回调：验签 → 落库 → 幂等 → 返回成功；订单状态变更异步/事务内完成 ；**2026-12-27 治理批**：验签后校验报文 `timestamp`（毫秒）与服务器时钟差 ≤ 5 分钟（`WebhookMaxSkewMs`），缺失或超窗 `45007`+`400`（时间戳在签名报文内不可伪造；`event_key` 幂等兜底重复投递） |
| POST | `/api/v1/webhooks/alipay`（2026-12-26 补登记） | 支付宝异步通知（`notify_url`）：form 参数 RSA2 验签 → 落库 → 幂等 → 返回 `success`/`failure`；支付与退款通知处理口径实施前定稿 ；**2026-12-27 治理批**：验签后校验报文 `timestamp`（毫秒）与服务器时钟差 ≤ 5 分钟（`WebhookMaxSkewMs`），缺失或超窗 `45007`+`400`（时间戳在签名报文内不可伪造；`event_key` 幂等兜底重复投递） |
| POST | `/api/v1/webhooks/refund` | 退款回调（如与支付回调分开） |
| GET | `/api/v1/admin/payments/reconciliation?date=` | 日终对账结果（只读） |
| GET | `/api/v1/admin/refunds?status=&orderId=&cursor=&limit=` | 退款单列表（后台退款记录/状态查询）：**已实现（随 `96337ad` 入库）**，`payment/interfaces/handler.go:29`（`handler.go:143-144` 实读 `status`/`orderId`/`cursor`/`limit`，`limit` 缺省 50），权限 `ops_read`、按会话县区范围过滤；完整口径见 §2.7.7。〔原句写作 `?cursor=&limit=` 且标「（拟）」：路径查询串已按代码补齐、状态自 `96337ad` 起失真，2026-12-27 现读更正〕 |
| GET | `/api/v1/admin/refunds/:id` | 退款单详情（关联订单、渠道退款单号、回调流水）：**已实现（随 `96337ad` 入库）**，`payment/interfaces/handler.go:30`，权限 `ops_read`，跨县与不存在同为 `404`+`40400`；完整口径见 §2.7.7。〔原句标「（拟）」自 `96337ad` 起失真，2026-12-27 现读更正〕 |

**运营端支付渠道可视化配置（2026-12-26 补登记；已实现：`internal/modules/payment` + 迁移 `000016_payment_core` + `apps/admin-web` `/payment-channels` 真实接口；设计稿 `design/console/index.html#payment`；详见《接口覆盖与补全计划.md》§4）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| GET | `/api/v1/admin/payment-channels` | 支付渠道配置列表（微信支付/支付宝；按 `channel`、`env` 展示启用状态、商户号、AppID、回调地址、密钥已配置标记与最近修改人；**不返回密钥明文/密文**） | 已实现（2026-12-26） |
| GET | `/api/v1/admin/payment-channels/:channel?env=` | 渠道配置详情（密钥字段仅返回 `configured` 与掩码） | 已实现（2026-12-26） |
| PUT | `/api/v1/admin/payment-channels/:channel` | 保存渠道配置（`env`、`enabled`、`merchantId`、`appId`、`certSerialNo`、`notifyUrl` 及密钥字段；密钥加密落库，空值表示保持原值；写审计且 `detail` 不记密钥；`Idempotency-Key`） | 已实现（2026-12-26） |
| POST | `/api/v1/admin/payment-channels/:channel/validate` | 配置自检（证书/密钥匹配或沙箱探测；只返回检查项结果） | 已实现（2026-12-26） |

> 支付 key 由运营端可视化配置、加密落库（AES-256-GCM，主密钥来自 `GC_PAYMENT_ENC_KEY` 环境变量），不写 `config/config.yaml`、不入代码/日志/响应；权限、表结构、适配器与回调设计见《接口覆盖与补全计划.md》§4。2026-12-26 后台批已落码 `payment` 模块四端点（`internal/modules/payment/interfaces/handler.go:22-25`，主密钥 `GC_PAYMENT_ENC_KEY`，2026-12-27 评审 M1 起不再由 `GC_JWT_SECRET` 派生：非 dev 缺变量即拒启动，dev 用与 JWT 无关的占位域并告警）与 `apps/admin-web` `/payment-channels` 真实接口页面；内置 `sandbox-mock` 提供方，真实微信/支付宝 SDK 与商户联调未接入。

> 回调响应：微信要求成功返回其约定格式时，以微信官方文档为准；支付宝返回 `success`/`failure`；内部处理保证先落库、幂等、可重放。

### 2.6 接单端（陪护接单 Android App：`caregiver-android`，Kotlin）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/caregiver/auth/sms/send`、`/api/v1/caregiver/auth/sms/verify`、`/api/v1/caregiver/auth/refresh` | 接单端认证基础端点（客户端 `CaregiverApi` 已调用；**已实现**，2026-12-26 接单端 A 段落码，口径见下方「A 段已落码端点」） |
| GET | `/api/v1/caregiver/me/eligibility` | 我的接单资格（客户端 `CaregiverApi.eligibility` 已调用；**已实现**，2026-12-26，字段可用性见下方表格） |
| GET | `/api/v1/caregiver/offers` | 可抢单池（按县区、资质、距离过滤） |
| POST | `/api/v1/caregiver/offers/:id/accept` | 接单/接受指派（乐观锁；失败返回 `409` / `43002`） |
| POST | `/api/v1/caregiver/offers/:id/reject` | 拒单（`reason`） |
| GET | `/api/v1/caregiver/orders?status=` | 我的任务（进行中/历史） |
| GET | `/api/v1/caregiver/orders/:id` | 任务详情（接单后才返回完整地址/联系人） |
| POST | `/api/v1/caregiver/orders/:id/checkin` | 到达签到（`lat`, `lng`, `accuracyM`, `photoFileId?`）；服务端校验 500m 围栏 + 状态（**已实现**，2026-12-26 B 段，口径见下方「B 段已落码端点」） |
| POST | `/api/v1/caregiver/orders/:id/tasks/:taskId` | 更新任务清单项（完成/备注/照片）（**已实现**，2026-12-26 B 段；服务备注并入本端点，照片待 C 段 `files`） |
| POST | `/api/v1/caregiver/orders/:id/records` | 提交服务记录与交接单（**已实现**，2026-12-26 B 段；`Idempotency-Key` 必填，复用委托人端同一幂等实现） |
| POST | `/api/v1/caregiver/orders/:id/records/note` | 整单服务备注独立写口（ISS-15）：`{ note }`（≤200 字）→ 任务详情 DTO；签到后可用，写 `service_records.note` | 已实现（2026-12-27 治理批） |
| POST | `/api/v1/caregiver/orders/:id/incidents` | 异常上报/SOS（类型、描述、照片）（**已实现**，2026-12-26 B 段；复用后台 `ORDER_INCIDENT` 同一生产者，照片待 C 段） |
| POST | `/api/v1/caregiver/orders/:id/locations` | 批量位置点（`points:[{lat,lng,atMs,accuracyM}]`）（**已实现**，2026-12-26 B 段；采集窗口与保留期由服务端硬校验） |
| POST | `/api/v1/caregiver/files/presign` | 申请 RustFS 预签名上传（`purpose`, `contentType`, `sizeBytes`）→ `uploadUrl`, `fileId`, `objectKey`（**已实现**，2026-12-26 C 段；口径见下方「C 段已落码端点」） |
| POST | `/api/v1/caregiver/files/complete` | 确认上传完成（`fileId`, `sizeBytes`）（**已实现**，2026-12-26 C 段） |
| GET | `/api/v1/caregiver/earnings?period=` | 收益与结算单（ACCRUED/FROZEN/SETTLED）（**已实现三态**：2026-12-26 C 段落码、2026-12-27 PRE-28 切源——接单端收益直读 `caregiver_earnings` 账本行，不再按当前费率试算，`SETTLED` 随打款确认自然出现；见下方「C 段已落码端点」）〔原句「已实现 ACCRUED/FROZEN 两态……`SETTLED` 属结算切片，服务端不产出」自 `011af57` 起失真〕 |
| GET | `/api/v1/caregiver/credentials` | 我的资质与到期提醒（**已实现**，2026-12-26 C 段） |
| POST | `/api/v1/caregiver/credentials` | 上传/更新资质（进入人工审核）（**已实现**，2026-12-26 C 段；照片走 presign→complete 得到的 `fileId`） |

**A 段已落码端点（2026-12-26 实施：认证 + 资格 + 邀约 + 任务读取，共 9 个）**

> 范围＝下表 9 行，与 `packages/android/data/src/main/kotlin/com/guardcare/data/remote/RemoteApis.kt:147-204` 的 `CaregiverApi` 声明逐一对应。履约写面 5 个端点（`checkin` / `tasks/:taskId` / `records` / `incidents` / `locations`）已于同日 B 段落码，口径见下方「B 段已落码端点」；`files/*`（presign/complete）、`earnings`、`credentials` 已于同日 C 段落码，口径见下方「C 段已落码端点」；仍待实施的只剩密码面 3 条（`auth/activate` / `auth/password/login` / `auth/password/reset`，路径仍为「拟用·待定稿」）与排班口径（PRE-3），见《接口覆盖与补全计划.md》§5.0 PRE-3/PRE-5。

| 方法 | 路径 | 请求 | 成功响应 `body` | 失败码（HTTP） |
|---|---|---|---|---|
| POST | `/api/v1/caregiver/auth/sms/send` | `{phone}` | `{sent:true, retryAfterSeconds:60, devCode?}`（仅 dev 环境回显 `devCode`） | `42200`(422) 手机号格式；`20009`(429) 60 秒内重复发送 |
| POST | `/api/v1/caregiver/auth/sms/verify` | `{phone, code}` | `AuthSession`：`{accessToken, refreshToken, accessExpiresAt, refreshExpiresAt}` | `42200`(422) 参数；`20008`(400) 验证码错误/过期；`20001`(401) 该手机号未开通接单账号；`20004`(403) 账号未激活或已停用 |
| POST | `/api/v1/caregiver/auth/refresh` | `{refreshToken}` | 同 `AuthSession` | `20007`(401) 刷新令牌失效/重放（重放即吊销该主体全部会话） |
| GET | `/api/v1/caregiver/me/eligibility` | — | `Eligibility`（字段可用性见下表） | `40100`(401) 未登录 |
| GET | `/api/v1/caregiver/offers?cursor=&limit=` | 游标可选；`limit` 默认 50、上限 100 | `Offer[]`（**裸数组**，与客户端 `ApiEnvelope<List<Offer>>` 一致，不套 `{items,…}`） | `40100`(401) |
| POST | `/api/v1/caregiver/offers/:id/accept` | 无请求体 | `CaregiverTask`（接单后的任务详情） | `40400`(404) 邀约不存在或不属于当前陪护员；`43002`(409) 邀约已过期/已被处理；`43001`(422) 资格门禁不通过（`body`＝`{caregiverId, reasons}`，与后台派单同一 `notEligible` 生产者，实测见 2026-12-26 联调） |
| POST | `/api/v1/caregiver/offers/:id/reject` | `{reason}`（必填，≤200 字） | `{message}` | `42200`(422) 未填原因/超长；`40400`(404)；`43002`(409) 邀约已非待接受态 |
| GET | `/api/v1/caregiver/orders?status=&cursor=&limit=` | `status` ∈ 订单状态白名单（同客户端 `OrderStatus`），缺省＝进行中集合 `ASSIGNED/ACCEPTED/EN_ROUTE/IN_SERVICE/PENDING_CONFIRM` | `CaregiverTaskPage`：`{items: CaregiverTask[], nextCursor, hasMore}` | `42200`(422) `status` 非法；`40100`(401) |
| GET | `/api/v1/caregiver/orders/:id` | — | `CaregiverTask` | `40400`(404) 订单不存在或不属于当前陪护员 |

**认证口径（复用 IAM 既有实现，不建第二套）**

- 短信验证码复用 `internal/modules/iam/infrastructure/sms.go` 的通用实现，命名空间独立为 `caregiver`（Redis 键 `gc:{env}:sms:caregiver:{phone_hash}`，见 `sms.go:28-36`），与委托人端 `gc:{env}:sms:app:{phone_hash}` 互不覆盖；主体键＝`caregiver_accounts.phone_hash`（HMAC-SHA-256）。一次验证码 5 分钟有效、连续错 5 次作废、同手机号 60 秒限流，与 `/app/auth/sms/*` 同源。
- 接单端**不开放自助注册**（§1.4）：`sms/verify` 只登录后台已入驻的 `caregiver_accounts`；无账号即 `20001`。`sms/send` 不校验账号是否存在（避免手机号枚举），未知手机号同样返回 `sent:true`。
- access token：`aud=caregiver`、`actor_type=CAREGIVER`、`sub`＝`caregiver_accounts.id`（`actor_id` 口径见《工程规范与约定》§7.1）、`role=caregiver`。`caregivers.id` 不进 token：服务端每请求经会话解析（`internal/bootstrap/session.go`）按账号读取陪护员档案，账号 ACTIVE 且档案未软删才放行。
- refresh token 复用 `refresh_tokens` 表（`subject_type='CAREGIVER'`，`000001_init` 的 CHECK 已允许，无需迁移）；轮换、重放吊销、失效即 401 的语义与 `/app/auth/refresh` 完全一致。
- `login_logs` 记 `subject_type=CAREGIVER`、`channel=caregiver`（含失败尝试）；登录成功更新 `caregiver_accounts.last_login_at`。`password_hash` 列仍留给入驻激活流程（B 段拟 `POST /caregiver/auth/password/login`），A 段不校验密码。

**数据隔离与门禁**

- 中间件链与 `/app` 相同：`Auth(JWT aud=caregiver) → Casbin`；`config/casbin/policy.csv` 的 `p, role:caregiver, *, /api/v1/caregiver/*, *`（`:32`）已覆盖本切片全部路由，无需新增策略。`DataScope` 只服务后台县区维度（对非 STAFF 一律 403），接单端路由不挂该中间件；隔离条件写在 SQL：邀约与任务一律从 `order_assignments oa WHERE oa.caregiver_id = :me` 出发关联 `orders`。
- 越权统一 404（`40400`，文案与委托人端一致），不用 403，避免泄露资源是否存在。
- `accept` 服务端硬门禁（顺序即口径）：① 按 `:id` 取邀约并校验 `caregiver_id=me`，否则 404；② 事务内 `SELECT … FOR UPDATE` 锁 `orders` 行；③ 邀约须 `status='OFFERED'` 且 `expires_at>now`，否则 `409/`43002``；④ 订单须 `status='ASSIGNED'`（状态机白名单 `ASSIGNED→ACCEPTED`）；⑤ 复用后台派单的同一资格闸 `caregiverapp.EligibilityService.CheckAssignable(caregiverId, order.countyId, skuRequiresCareAide, now)`，不通过即 `422/`43001`` + `body.reasons`；⑥ 条件更新 `UPDATE order_assignments SET status='ACCEPTED', accepted_at=? WHERE id=? AND status='OFFERED'`，影响行数 0 → `409/`43002``；⑦ `UPDATE orders … WHERE version=?` 乐观锁，失败 → `409/`43002``；⑧ 写 `order_status_logs`（`operator_type=CAREGIVER`、`operator_id=caregiver_accounts.id`、`channel=caregiver`、`reason=陪护员接受指派`）。
- 并发结论：同一订单的并发 accept 由 ② 行锁串行化，⑥/⑦ 条件更新保证只有一次成功，其余一律 `409/`43002``（两个并发 accept 只有一个成功为实测项）。
- `accept`/`reject` **不要求 `Idempotency-Key`**（客户端 `RemoteApis.kt:163-167` 未发该头）：重复调用被 ⑥ 的 `status='OFFERED'` 条件更新收敛为「一次成功 + 后续 409」，不引入第二套幂等机制；`records` 类写端点仍按原口径要求幂等键（B 段）。
- `reject` 后链路：邀约置 `REJECTED`（记 `rejected_at`/`reject_reason`，迁移 `000006_caregiver_offer_flow`）→ 订单 `ASSIGNED → DISPATCHING`（白名单已允许）→ 回到后台待派单列表，由运营改派（`POST /api/v1/admin/orders/:id/assign`，既有实现）；同单其他陪护员的有效邀约不受影响（`uq_order_assignments_active` 按 `(order_id, caregiver_id)` 独占，允许多条并行邀约）。
- 资格集合与后台派单一致：`HEALTH_CERT`、`TRAINING_PASS`、`INSURANCE` 必须 `verified=TRUE AND expires_at>now`；`CARE_AIDE_LEVEL` 仅当 SKU 要求护理员等级时校验。

**`GET /caregiver/me/eligibility` 字段可用性（无数据源即不返回）**

| 字段 | 服务端返回 | 依据 |
|---|---|---|
| `canAccept` | 是 | 账号 ACTIVE、`caregivers.status='ACTIVE'`、必备证照齐全未过期（与 `43001` 同源判定） |
| `missingReasons` | 是 | `CAREGIVER_NOT_ACTIVE` / `MISSING_OR_EXPIRED_<TYPE>`，与派单资格闸同一词表 |
| `insuranceEffective` | 是 | `INSURANCE` 证照是否 `verified` 且未过期 |
| `healthCertExpiresOn` | 是 | `HEALTH_CERT.expires_at` 按东八区格式化 `YYYY-MM-DD`；无记录则 `""` |
| `checks[]` | 是 | 四类证照逐项 `code/title/detail/statusLabel/passed`（`HEALTH_CERT`/`TRAINING_PASS`/`CARE_AIDE_LEVEL`/`INSURANCE`） |
| `insurancePolicyTail` | **否** | 保单号存 `number_enc`，跨模块解密需 IAM 密码学组件，A 段未接；客户端默认 `"7726"` 属演示占位 |
| `restHoursSinceLast24hShift` / `restHoursRequired` | **否** | 依赖排班/班次时长，`caregiver_availability` 在 HEAD 无建表（《接口覆盖与补全计划》PRE-3；本文 §2.4「上岗资格硬校验」条同一结论。〔原写「§5.0 PRE-3；本文 §2.5:276」：`§5.0` 未点文档名、`§2.5:276` 小节号错且行锚已随本批编辑漂移，2026-12-27 撤行锚改指条目） |
| `hospitalAdmissionValid` / `hospitalName` | **否** | 依赖 `hospital_access_agreements`——**表已由 `000013_partner_access.up.sql:38` 建出（本行此前写「已设计、未建表」，自 `96337ad` 起失真），但该表在 `internal/` 全仓无读写命中，故该字段仍无数据源、仍回落客户端默认值**；同面债登记 PRE-34 |

> 未返回字段在 `GuardJson { ignoreUnknownKeys = true }`（`packages/android/core/.../GuardApiClient.kt:21-23`）下取 Kotlin 默认值，即客户端会显示占位真值。接单端真实联调切片（B 段「Android 去占位」）必须删除这些默认值或接上真实数据源，否则界面会假报「医院准入有效」「已休息 16 小时」。

**`Offer` / `CaregiverTask` 字段口径**

- `Offer.id` ＝ `order_assignments.id`（邀约 ID，非订单 ID）；`expiresAtMs` ＝ `order_assignments.expires_at`（后台派单写入，TTL 90 秒）；`orderPaidCents` ＝ `orders.paid_cents`。
- `payCents` ＝ 服务金额快照（`order_items.amount_cents` 合计，无明细行时回退 `orders.total_cents`）。**平台分成比例无权威源**（`config/config.yaml` 无对应键，「平台抽成 10%–50%」仅见《竞品与市场格局.md:30》），故 `platformFeeCents` **长期恒为 `0`**（2026-12-26 用户裁决）、`payNote` 固定「以结算单为准」：接单端不声称到手金额，到手口径属结算模块，待结算切片定稿后一并改写本节，不在派单/履约切片自行取比例。
- `distanceKm` ＝ `0`（邀约列表仍无距离数据源）；`CaregiverTask.distanceM` 自 B 段起为签到时服务端算得的米数，**围栏不可校验时返回 `0`**。约定 **0＝服务端未计算**，客户端须按 0 隐藏距离文案（不得渲染成「0.0km／就在附近」）。`hospitals.lat/lng` 已随 000008 建列，但录入面（后台/迁移脚本）未建，现网坐标为空。
- `categoryFilter` ＝ `orders.category` 原值（供客户端筛选）；`categoryLabel`/`timeLabel`/`statusLabel` 为服务端中文文案，复用委托人端同一格式化实现（东八区）。
- `durationHours` ＝ `(scheduled_end_at - scheduled_start_at)` 换算小时（不足 1 小时向上取整）；`requiresCareAide` ＝ `service_skus.requires_care_aide`。
- `CaregiverTask.timeline` ＝ 该订单 `order_status_logs`（与 `/app` 详情同源）；`tasks[]`/`photos[]`/`handoverNote`/`signedAtLabel`/`handoverSubmitted`/`checkinAt` 属履约面（B 段），A 段返回空值与 `false`；`settlementStatus` 返回 `""`（结算表未建，客户端默认 `"ACCRUED"` 属占位）；`notifyWay` 返回 `""`（客户端默认「已电话汇报」属占位，服务端不代为断言）。
- 原口径「接单后才返回完整地址/联系人」在 A 段落地为：邀约列表不含家庭住址与家属明文号码（`patientLine` 仅年龄段+性别、`familyLine` 仅称呼、`patientName` 用脱敏快照名）；任务详情返回 `hospitalName`/`campus`/`addressLine`（`addressLine` = `hospitalName · campus`，迁移中无门牌地址列）与 `familyPhoneMasked`（复用 `Cipher.MaskPhone`），不外泄完整号码。
- `Offer.location`、`CaregiverTask.addressLine`、`CaregiverTask.locationLine` 三处同值：都是 `hospital_name · campus` 组合串（客户端三个字段名对应服务端同一来源），迁移中无门牌地址列，B 段接 `hospitals` 后再考虑把 `addressLine` 扩为完整地址。
- `Offer.tags` 恒为 `[]`（空数组而非 null）；`urgentTag` 无数据源即不返回该键（`orders` 无加急/标签列，仓内无标签体系，不为其建第二套）。客户端 `Offer` 模型默认值已是 `emptyList()` / `null`（`packages/android/data/src/main/kotlin/com/guardcare/data/model/Models.kt:338-339`），故不返回即为「无标签」，不存在假报。
- `CaregiverTask.history` ＝ 订单已进入终态的只读归档标记，取值口径复用委托人端同一判定 `isTerminalStatus`（`COMPLETED`/`CANCELLED`/`REFUNDED`，`internal/modules/order/application/customer_service.go`），接单端不另立词表。
- 「可执行邀约」的过滤只有一处生效点：`Repo.ListOffers` 的 SQL WHERE（`oa.caregiver_id = :me AND oa.status = 'OFFERED' AND oa.expires_at > now AND o.status = 'ASSIGNED'`，见 `internal/modules/order/infrastructure/repo.go`）；服务层不再重复判断状态/过期，避免同一谓词出现第二份、且第二份不可测。

**B 段已落码端点（2026-12-26 实施：履约写面，共 5 个）**

> 落点：路由注册 `internal/modules/order/interfaces/caregiver_handler.go:116-120`（`RegisterFulfillment`），挂载点 `internal/bootstrap/app.go:209`（与 A 段同一 `/api/v1/caregiver` 分组、同一 `Auth(aud=caregiver) → Casbin` 链）；服务层 `internal/modules/order/application/caregiver_fulfillment.go`；存储层 `internal/modules/order/infrastructure/{repo,tx}.go`；表结构见《数据库设计》§3.6（迁移 `000007_caregiver_fulfillment`、`000008_hospital_service_locations`）。五个端点都先过同一归属校验（`mustOwnOrder`：`GetCaregiverOrder` 读面 + `order_assignments.status='ACCEPTED'`），不通过一律 `40400`(404)。

| 方法 | 路径 | 请求 | 成功响应 `body` | 失败码（HTTP） |
|---|---|---|---|---|
| POST | `/api/v1/caregiver/orders/:id/checkin` | `{lat, lng, accuracyM?, distanceM?, photoFileId?}`（`distanceM` 只登记不判定） | 签到后的 `CaregiverTask`（含服务端写入的 `tasks[]` 快照） | `42200`(422) 无坐标/坐标非法（`0/0` 视为无坐标）；`40400`(404) 订单不属于你；`42001`(422) 状态不允许签到或已签到；`43010`(422) 超出 500m 围栏 |
| POST | `/api/v1/caregiver/orders/:id/tasks/:taskId` | `{done, note?, photoFileId?}` | 刷新后的 `CaregiverTask` | `42200`(422) `taskId` 不存在／备注超 500 字／带照片；`40400`(404)；`42001`(422) 未签到或已离开 `IN_SERVICE` |
| POST | `/api/v1/caregiver/orders/:id/records` | `{note, notifyWay?}` + 必填 `Idempotency-Key` | 交接后的 `CaregiverTask`（`handoverSubmitted=true`） | `42200`(422) 缺幂等键／备注少于 5 字／汇报方式超 32 字；`40400`(404)；`40900`(409) 同键不同内容或请求处理中；`42001`(422) 未签到／订单不在 `IN_SERVICE`／交接单已提交 |
| POST | `/api/v1/caregiver/orders/:id/incidents` | `{type, level, description, sos?}` | `IncidentTicket`（`{id, orderId, orderNo, type, level, description, frozenCents, createdAt}`） | `42200`(422) 类型/级别必填、描述 5–1000 字（同后台 `incidents` 校验）；`40400`(404) 订单不属于你；`500`+`50000`「结算账本冻结失败，事故工单未提交，请稍后重试」＝冻结失败即整单被拒（`de5095d`，同后台口径，详见 §2.4 事故建单条） |
| POST | `/api/v1/caregiver/orders/:id/locations` | `{points:[{lat, lng, atMs, accuracyM?}]}`（1–200 点） | `{message:"已记录 N 个定位点"}` | `42200`(422) 空批次／超 200 点／坐标非法／点位不在采集窗口；`40400`(404)；`42001`(422) 尚未签到（无窗口） |

**签到围栏（服务端计算，不信客户端上报值）**

- 圆心＝`hospitals` 中 `county_id` 与订单 `hospital_name` 同县同名、`status='ACTIVE' AND deleted_at=0` 的那条记录的坐标；无匹配行或坐标为 `0/0`（未录入）时判为「围栏不可校验」，**不再降级放行**（用户 2026-12-26 接单端 C 段工单 §3 第 1 条）。
- 距离＝haversine 大圆距离（`internal/shared/kernel/geo/geo.go`，取 IUGG 平均半径 `MeanEarthRadiusMeters = 6371008.8`，四舍五入到整米）。`distanceM > 500` 即 `43010`，边界 500m 内算通过；阈值是文档常量 `domain.CheckinRadiusMeters`，不新增配置键。
- `CheckinInput.distanceM` 只写入审计的 `clientDistanceM` 用于事后发现设备偏差，绝不参与判定；`service_records.checkin_distance_m` 存服务端算得的值。
- 围栏不可校验时**不再**写 `fence_checked=false` 放行：该分支自 C 段起返回 `43011 CHECKIN_GEOFENCE_UNAVAILABLE`（HTTP 422），文案「该服务地点尚未录入定位基准，暂时无法核验到院位置，请联系运营」，`body={reason:"fence-centre-missing", hospitalName, canManualReview:true}`——合规上不得对陪护员声称「你不在医院」，故与真围栏外 `43010`（文案「签到位置距离服务地点超过 500 米，请到院后重试或联系运营」）分码分文案。`service_records.fence_checked` 与 `checkin_distance_m` 两列仍保留，但现网只有 `true`/服务端实算距离一种组合会落库；`0` 恒表示「服务端未计算」，不得渲染成「0 米／就在附近」。医院坐标的正式录入面归后台核心业务棒（《接口覆盖与补全计划.md》PRE-16），dev/staging 由 `cmd/seed` 补两种子（C 段工单 §3 第 2 条）——**坐标未录入的环境里签到链是走不通的，这是有意的阻塞**。
- 状态路径：`ACCEPTED → EN_ROUTE → IN_SERVICE` 在同一事务内走完（接单端无独立「出发」端点，`design/caregiver/index.html:648` 允许从「已接单」直接签到），每跳写一条 `order_status_logs`（`operator_type=CAREGIVER`、`channel=caregiver`）；`EN_ROUTE` 状态签到只写一跳。迁移只走《守伴-项目架构文档》§5.2 既有白名单边，状态机本身未加宽。
- 拒绝路径不落任何写：`43010`/`43011`/`42001`/`40400` 一律不产生 `service_records`、不写时间线；审计例外只有一处——`43011` 留一条 `ORDER_CHECKIN`（`detail.result="refused"`、`detail.reason="fence-centre-missing"`）作为「基准缺失导致无法核验」的可查证据，成功则为 `detail.result="accepted"`；`43010`（真围栏外）零审计写入，B 段单测 `TestCaregiverCheckinOutsideFenceIs43010` 把 record / status-log / audit 三项都锁为 0（见《工程规范与约定》§7.4）。审计 `ORDER_CHECKIN` 记 `distanceM`、`clientDistanceM`、`limitM`、`fenceChecked`、`fenceCentre`、`accuracyM`、`result`，**不记经纬度**。

**任务清单与服务备注（PRE-4 定稿）**

- `service_records.tasks` 是 JSONB 数组，元素 `{id,title,hint,done,doneAt}`；`id` 由服务端按模板顺序生成为 `t1..tN`，签到时从 `service_skus.task_template` 实例化（兼容字符串数组与 `{title,hint}` 对象数组两种既有目录形制）。
- `doneAt` 只由服务端写（`shared/kernel/clock`），重复勾选保留首次时间，取消勾选清空；未知 `taskId` 返回 `42200` 且不写快照。仅 `IN_SERVICE` 可写，交接单提交后即只读。
- 「任务备注」不再有独立端点：`note` 并入本端点（客户端 `TaskItemUpdateRequest` 只有 `done/note/photoFileId` 三字段），非空 `note` 覆盖服务备注，缺省不覆盖。
- `photoFileId` 非空一律 `42200`，服务端现文案「照片上传将在文件切片开放，请先用文字说明」（`caregiver_fulfillment.go:104`）：`files` 表与 presign/complete 已于 C 段建好，但 `service_records` / `incidents` 没有 `photos` 列可承接（需新迁移，本轮 §4 未列），静默丢弃会让客户端以为已上传。**该文案已与现态不符，属下一棒的去占位项**（同批要连改 `RemoteCaregiverRepository.kt:163` 的引用注释）。**资质照片不受此限**——它用 `caregiver_credentials.file_id`，是 C 段已打通的那条链。

**交接单幂等（复用同一实现）**

- 服务端把原始请求体 SHA-256 作为 `requestHash`，与委托人端共用同一个 `withIdempotency`（`internal/modules/order/application/customer_service.go`）与同一张 `idempotency_keys` 表，键空间＝`(actor_type='CAREGIVER', actor_id=caregivers.id, route, idem_key)`，不建第二套语义。
- 同键同内容 → 重放首次落库的响应体（HTTP 200、字段集与取值一致）；**不保证逐字节同序**：`idempotency_keys.response_body` 是 JSONB，PostgreSQL 会归一化键序，2026-12-26 真实链路实测两次读数字段集相同而键序不同（原句「实测逐字节相等」是本轮落码前写下的断言，按实测更正）；客户端须按字段解析，不得比对原文。同键不同内容 → `40900`；首次请求仍在处理中 → `40900`「请求正在处理中，请稍后重试」；业务失败 → 删除占位行以便重试。
- 交接单提交把 `service_records` 冻结（`status='SUBMITTED'`、`submitted_at`）并把订单 `IN_SERVICE → PENDING_CONFIRM`，与委托人端 `POST /api/v1/app/orders/:id/confirm` 首尾相接；重复提交（新键）被 `status='CHECKED_IN' AND submitted_at=0` 条件更新收敛为一次成功，其余 `42001`。

**异常上报与定位采集**

- `incidents` 不新建实现：接单端只补归属校验，其余走后台 `POST /admin/orders/:id/incidents` 同一生产者（`IncidentService.report`），因此同一校验、同一 `incidents` 行、同一 `ORDER_INCIDENT` 审计、同一 `frozenCents` 取数口径（现走 `caregiver_earnings` 未结算应得，〔原写 `totalCents*3/4` 暂估，2026-12-27 按现盘更正〕，详见本文 §2.4 事故建单条）；`actor_type=CAREGIVER`、`channel=caregiver` 是唯一差异。`sos` 写 `incidents.sos` 列并进审计 detail（000007 新增列）。〔原句「按 PRE-7 只落『记录 + 冻结标记』，不触碰结算表（结算未建）」自 `de5095d` 起失真——被描述的那段代码注释也在该批改写，PRE-36 因此闭合〕现态＝先冻结该订单的 `caregiver_earnings` 应得再写工单：冻结失败整单被拒（`500`+`50000`），工单落库失败反向解冻且不写分录（见 §2.4 事故建单条）。上报不改变订单状态；账本尚无行（服务中报障）时金额为 0 且照常建单。
- 定位窗口由服务端从履约记录推导：下界＝签到时刻（含 2 分钟设备时钟容差）与「现在 − 90 天」取较大者，上界＝交接单提交时刻，未提交则为「现在 + 2 分钟」。窗口外的点位整批拒绝（`42200`，字段名形如 `points[1].recordedAt`）且**不入库**；`recorded_at` 存客户端采样时刻，`received_at` 由服务端盖。
- 90 天保留期与《数据库设计》§5 一致：入口即拒早于 `now-90d` 的采样点，避免清理任务再解释边界。单批上限 200 点（`domain.MaxLocationBatch`）。

**`CaregiverTask` 履约字段（B 段起生效）**

- `tasks[]`、`note`、`handoverNote`、`notifyWay`、`handoverSubmitted`、`checkinAt`、`checkinDistanceM`、`distanceM` 自签到起由 `service_records` 真实供给；未签到时保持 A 段空值口径（`tasks=[]`、`handoverSubmitted=false`）。
- `tasks[].doneAtLabel` 是服务端东八区 `HH:mm` 文案（客户端无格式化器），与 `timeline` 同源。
- `platformFeeCents` 不是常量 `0`（2026-12-26「单一真相」裁决推翻原裁决①中的「维持 0」处置），但**取数路径自 2026-12-27 PRE-28 起变了**：费率唯一真相仍是 `platform_fee_settings` 的生效行，可读它的只有 `settlement` 计提侧——`internal/shared/kernel/fee` 在 `internal/modules/order` 非测试代码的引用实测 0 处，接单端收益行的 `platformFeeCents`/`netCents` 直取账本行的计提时点快照列。同时给出 `netCents`，客户端不再自行做分成。〔原句「接单端与后台计提经同一端口读同一行、共用 `internal/shared/kernel/fee` 的同一函数」自 `011af57` 起失真，同批改写见 §2.7.5 的「同源」条目〕
- 待接单/任务列表（`/caregiver/orders/offers`、`/caregiver/tasks`）仍返回 `platformFeeCents: 0`，语义是「**尚未计提**」而非「平台免抽成」：抽成在订单完成计提时才产生，接单前的报价只给基数（待接单 `payNote`＝「以结算单为准」，任务列表 `settlementStatus` 为空）。

**签到失败示例（超围栏）**

```json
{
  "code": 43010,
  "message": "签到位置距离服务地点超过 500 米，请到院后重试或联系运营",
  "body": { "distanceM": 812, "limitM": 500, "canManualReview": true }
}
```

> `43010`（`CHECKIN_OUT_OF_GEOFENCE`）登记面已闭合：《工程规范与约定》§3.3:168、`@guard-care/contracts`（`ERROR_CODES.CHECKIN_OUT_OF_GEOFENCE` 与 `ERROR_MESSAGES` 文案）、Android `packages/android/core/.../ErrorCodes.kt:21,41`，服务端常量 `errs.CodeCheckinOutOfGeofence`（`internal/shared/kernel/errs/errs.go:41`）与拒绝逻辑于 2026-12-26 B 段落码（原句在落码前只有前半句成立，见台账 PRE-14）。

#### C 段已落码端点（2026-12-26 实施：文件域 + 资质 + 收益，共 5 个）

装配点（2026-12-27 按 HEAD=`011af57` 现读更正行锚）：handler 构造在 `internal/bootstrap/app.go` 的 `fileHandler :=`（:186）、`credentialHandler :=`（:190）与 PRE-28 新增的 `orderEarningSvc :=`（:237-:238）；注册在 `caregiver := v1.Group("/caregiver")` 块内，实测 :326（`fileHandler.RegisterCaregiver`）、:327（`credentialHandler.RegisterCaregiverSelf`）、:328（`orderEarningHandler.RegisterProtected`）。〔原句锚定 `app.go:243-245`，那是 `4294eb2` 时的注册行号，已随后续批次下移；行号只作定位辅助，权威判据是上述符号名〕该组链上已有 `Auth(aud=caregiver)` → `Casbin(role:caregiver)`；`config/casbin/policy.csv` 的 `p, role:caregiver, *, /api/v1/caregiver/*, *` 已覆盖本批全部路径，**无策略改动**。

| 方法 路径 | 路由注册 | 服务层 | 成功响应 / 失败码 |
|---|---|---|---|
| `POST /api/v1/caregiver/files/presign` | `internal/modules/platform/interfaces/handler.go:22` | `FileService.Presign`（`platform/application/file_service.go:192`） | `{fileId, uploadUrl, objectKey, method:"PUT", expiresAt, maxSizeBytes, requiredContentType}`；`42200`（purpose 非白名单 / 非图片 MIME / `sizeBytes≤0` 或超限）、`40100`（非接单端通道）、`50000`（对象存储不可用） |
| `POST /api/v1/caregiver/files/complete` | `handler.go:23` | `FileService.Complete`（`file_service.go:257`） | 见下方 `FileDTO`；`40400`（无此行或行属他人，两形制同文案）、`40900`（对象尚未上传完 / 行已终态）、`42200`（大小或类型与桶内实测不符 → 终态 `REJECTED`）、`40900`（超预签名时限 → 终态 `EXPIRED`）、`50000`（存储故障，行保持 `PENDING` 可重试） |
| `GET /api/v1/caregiver/credentials` | `internal/modules/caregiver/interfaces/handler.go:77` | `CredentialService.List`（`caregiver/application/credentials.go:128`） | `[{id, type, title, detail, statusLabel, status, valid, expiresOn?, submittedAt, fileId?}]`，`status` ∈ `PENDING_REVIEW`/`VERIFIED`/`EXPIRED`；空集为 `[]` |
| `POST /api/v1/caregiver/credentials` | `handler.go:78` | `CredentialService.Submit`（`credentials.go:179`） | `{message}`（必含「待…审核」字样）；`42200`（自带 `verified`/`verifiedAt`/`verifiedBy` 任一字段、`type` 不在词表、缺 `fileId`、`note` 超 500 字、照片未按提交时的资质类型绑定）、`40100`（无陪护员档案）、`40400`（`fileId` 未通过服务端核验）、`40900`（唯一索引兜底） |
| `GET /api/v1/caregiver/earnings?period=YYYY-MM` | `internal/modules/order/interfaces/caregiver_earnings_handler.go:22` | `CaregiverEarningService.List`（`order/application/caregiver_earnings.go:181`） | `[{id, orderId, orderNo, title, dateLabel, status, amountCents, orderPaidCents, platformFeeCents, netCents, deductedCents, payableCents, availableAt, settleableOn?, paidOnLabel?, note?, timeline[]}]`；`id`＝**账本行 ULID**（订单标识改由 `orderId`/`orderNo` 给出），`dateLabel`＝账本 `completed_at` 的日期文案；`amountCents`/`platformFeeCents`/`netCents` **直取 `caregiver_earnings` 的计提时点快照**（费率调整不回溯），`payableCents = net_cents - deducted_cents` 由服务端给出；`status` ∈ `ACCRUED`/`FROZEN`/`SETTLED`；`period` 形制不符 → `42200`，账本端口未注入 → `50000`（不回退自算）；缺省为全量近 100 条（`earningsLimit`，`caregiver_earnings.go:137`）。〔原形状无 `orderId`/`deductedCents`/`payableCents`/`availableAt`，且写「`platformFeeCents`＝基数 × 库内当前费率；`netCents`＝两者之差」「`status` ∈ `ACCRUED`/`FROZEN`」，自 `011af57` 起失真〕 |

**文件域口径（PRE-5 闭合）**

- 链路是三步而非一步：`presign` 只在 `files` 登记一行 `PENDING` 并给 PUT URL，客户端用 `PUT uploadUrl` 原样上传（须带 `requiredContentType`），再 `complete` 让服务端**以桶内实测为准**复核并盖 `ACTIVE`。`objectKey` 按 `caregiver-credential/<ownerId>/<fileId>.<ext>` 命名，跨用途与跨主体天然隔离；泄漏一个 URL 也够不到别的命名空间。
- `purpose` 白名单当前只有 `CAREGIVER_CREDENTIAL`（`files.purpose` 上有 DB `CHECK`，见《数据库设计》§3.7）；`ORDER_PHOTO` / `INCIDENT_PHOTO` 尚未开放，因为 `service_records`、`incidents` 都没有承接列（需新迁移，本轮工单 §4 未列）。
- `owner_actor_type='CAREGIVER'` 且 `owner_id` = 认证主体账号 ID（`caregiver_accounts.id`），不是 `caregivers.id`——与《工程规范与约定》§7.1 的 actor 规则一致。
- 预签名 TTL 与图片上限来自 `config/config.yaml:storage`（`presignPutTTL` 默认 5 分钟、`maxImageBytes`），不在代码里另设常量。`rustfs.New` 失败**不阻断进程启动**：只有 `presign`/`complete` 回 `50000`，其余接单端接口照常。
- 拒绝分级看「重试有没有用」：对象还没落桶 → 保持 `PENDING`（`40900`，客户端可稍后再 `complete`）；存储故障 → `50000` 且保持 `PENDING`；大小/类型与声明不符或空对象 → 终态 `REJECTED`；超过预签名时限 → 终态 `EXPIRED`。终态行不可复用（再 `complete` 得 `40900`）。
- 并发：`complete` 走 `UPDATE ... WHERE status='PENDING'` 条件更新，同一行多次并发只有一枚胜出（`markActiveWins==1`），其余读到同一 `ACTIVE` 结果并幂等返回。锁行见 `platform/application/file_service_test.go:TestFileCompleteConcurrentSingleWinner`。
- 服务端给下游的边界函数是 `FileService.VerifiedCredentialFile`（`file_service.go:354`）：只有「服务端自己盖过 `verified` 且属于该 owner」的行才放行，资质切片只认这个谓词，`PENDING` 行不可能进得了审核队列。

**资质（`credentials`）**

- 提交**必落待人工审核**：入参带 `verified`/`verifiedAt`/`verifiedBy` 任一字段即在一切校验之前被拒（`42200`，文案「资质审核由县站在后台完成，接单端不能自行标记已核验」），且**不写任何行**——AGENTS.md §2.5 的合规红线由服务端硬拦，后台审核面（`POST /admin/caregivers/:id/credentials` 一类）属下一棒。
- 照片走文件域：`fileId` 必须已通过 `presign → PUT → complete` 且核验主体是本人；`type` 归一到平台词表（`health_cert` / `training_pass` / `insurance` / `care_aide_level` 等，见 `credentials.go` 常量），未知类型 `42200`。
- 同一 `(caregiver_id, file_id)` 重复提交按幂等处理（返回「已提交」文案、不新增行），并有 `uq_credentials_caregiver_file` 部分唯一索引兜底；一张照片绑第二种资质类型被视为不一致，直接 `42200`。
- `note` 是 C 段新增列（`000009` 迁移），只作提交说明，最长 500 字，服务端 `Trim` 后入库。
- 接单端可见状态：`PENDING_REVIEW` → `statusLabel="待审核"`、`valid=false`；`verified=true` 且未过期 → `已核验`/`valid=true`；已过期 → `已过期`/`valid=false`。**未核验的行永远读不出 `valid=true`**（下游接单资格判据取 `verified` 列，不取这个视图）。

**收益（`earnings`）**

- 行集与来源（PRE-28 切源，2026-12-27 按 HEAD=`011af57` 现读更正）：本端点不再自行筛订单，而是读 `caregiver_earnings` 账本行——`order/application/caregiver_earnings.go:181` 的 `List` → `EarningLedger` 端口 → `bootstrap/adapters.go` 的 `caregiverEarningLedgerAdapter` → `settlementapp.Service.CaregiverEarnings` → `settlement/infrastructure/repo.go` 的 `earningColumns` + `earningFrom` 投影。行集因此等于「该陪护员已计提的账本行」：计提发生在订单首次进入 `COMPLETED` 时（《数据库设计》§3.8.5），未计提的订单在本列表读不出行。端口未注入时整表失败（`50000`「结算应得账本来源未接入」，`caregiver_earnings.go:191-194`），**刻意不回退到接单端自算**。〔原句作：行集＝「该陪护员已提交服务记录（`submitted_at>0`）且订单处于 `COMPLETED`/`AFTER_SALES`」，后半句「金额字段取 `order_items` 服务行合计（`sku_code NOT IN ('TRANSPORT','MEAL')`）与 `orders.total_cents/paid_cents/refunded_cents`，**不新建结算表依赖**（裁决①仍成立：接单端不读 `caregiver_earnings`）」自 `011af57` 起失真——裁决①已被 2026-12-26 的 PRE-28 裁决推翻〕
- 响应字段改义（三处，2026-12-27 用户授权；这是 AGENTS.md §2.4「响应字段只增不改义」的显式例外登记）：① `id` 由订单 ULID 改为**账本行 ULID**（`caregiver_earnings.id`），订单标识改由 `orderId`/`orderNo` 给出——**客户端不得把 `id` 当订单号用**（详情跳转、幂等键、对账关联一律改用 `orderId`）；现盘 `uq_earnings_order`（`migrations/000014`）保证一个订单至多一条未软删账本行，故 `id` 在单次响应内仍逐行唯一，但它与订单已无相等关系，一旦将来放宽为按订单多行计提（如分期结算）`id` 就不再能定位订单。② `platformFeeCents`/`netCents` 由「按当前费率试算」改为**计提时点快照**（直取 `platform_fee_cents`/`net_cents`）：后台改费率不再让已计提的订单换数，历史行金额也不再随 `platform_fee_settings` 变化——这正是 PRE-28 要消除的分叉。③ `dateLabel` 的时间源由 `service_records.submitted_at`（交接单提交时刻）改为账本 `completed_at`（订单完成时刻），与后台应得列表的 `completedAt` 同日。
- 本批新增的 additive 字段（不改既有字段）：`orderId`、`deductedCents`（事故扣减累计）、`payableCents`＝`net_cents - deducted_cents`、`availableAt`（可结算时刻，Unix 毫秒）。Android 侧 `GuardApiClient` 已开 `ignoreUnknownKeys = true`，旧客户端遇到新增键不会解析失败；但 Android 的收益 DTO 与汇总仍按「计提基数」口径，落差登记在《接口覆盖与补全计划》PRE-38。
- 状态三态齐备：`ACCRUED`（已计提）/ `FROZEN`（冻结原因直出账本 `frozen_reason`）/ `SETTLED`（终态）。`settleableOn` 由账本 `available_at` 格式化为可结算日（`caregiver_earnings.go:220`，无条件给出），`paidOnLabel` 仅在 `status == SETTLED && paidAt > 0` 时给出（同文件 :223-:225；`paidAt` 取未软删的 `settlement_items.paid_at`，未入批的账本行为空串默认值 ⇒ 读作 0）。〔原句「状态只有 `ACCRUED` 与 `FROZEN`；**没有 `SETTLED`**——结算切片未落码，出现该值即为虚构。`settleableOn`/`paidOnLabel` 因此恒空」自 `011af57` 起失真〕
- `note` 与 `timeline` 改由账本行叙述：`earningNote`（提交态 `dfd1e25` 起在 `caregiver_earnings.go:256`；行锚因 `940875c` 在其上方加 M-1/M-2 注释块而下移）按 `FROZEN` / `SETTLED` **三档**（`:263` 只有 `PaidAt > 0` 才说「结算批次已确认打款，打款日 …；打款按陪护员在批次内合并出账，本单无逐单实付额」，并追加「平台服务费按计提时点快照，不随后续费率调整回溯」；`:265` `DeductedCents >= NetCents` 说「事故结案已扣减 …，扣满应得 …，本单结清、无应付出账（未进入结算批次）」；`:267` 其余说「本单已标记结清（SETTLED），但结算账本里没有批次到账时刻，到账进度以后台结算批次为准」）/ 有扣减 / 有退款 / 默认「金额取自结算账本的计提快照（代收代付不计提）」分支出文案；`earningTimeline`（:295）覆盖 `ACCRUED ↔ FROZEN → SETTLED` 全链（计提 → 事故建单冻结与核实中 → 结案扣减 → 可结算日 T+N → 结算打款完成），其中 `holdDays` 由 `available_at - completed_at` 回读、不取配置缺省（函数定义在 `:282`）。〔原句保留（写于 `de5095d` 落码前）：「**注意叙述与账本的落差**：账本的 `SETTLED` 有两个生产者（打款确认 `settlement/infrastructure/repo.go:397`，以及事故扣减累计到 `net_cents` 时 `UnfreezeOrDeduct` 就地置位 `:179-183`），而这两处文案都把 `SETTLED` 讲成「已确认打款」并把「打款金额」取成读时的 `payable_cents`——足额扣减的行因此显示「已确认打款、到账 ¥0.00」，真实打款额是批次时点冻结的 `settlement_items.amount_cents`（每陪护员每批次一条，非逐单）。两条分别登记《接口覆盖与补全计划》PRE-44、PRE-45。」〕**账本不变式（2026-12-27 用户裁决＝文档定义两成因，PRE-51）**：`SETTLED` 的两个生产者＝打款确认（`settlement/infrastructure/repo.go:397-398`，同事务写 `settlement_items.paid_at`）与扣满应得时就地置位（`UnfreezeOrDeduct` `:179-181`，不建批次、不回写 `settlement_item_id`、无 `paid_at`）⇒ **`status='SETTLED'` 不蕴含「已打款」**，读端唯一判别子是 `settlement_items.paid_at`（投影经 `si.deleted_at = 0` 左连，`:104`）；接单端按该判别子分述三态、不承诺逐单到账额（`940875c` 起），权威口径见《数据库设计》§3.8.5。〔原句「无凭证、无打款节点」自 `011af57` 起失真；仍不输出支付凭证号与打款流水号〕〔原句保留：「本条按提交态 `de5095d` 写；2026-12-27 收尾复扫见该叙述面的修复已在工作树（`internal/modules/order/application/caregiver_earnings.go` 与其测试，未入库）⇒ 该批入库时本条与上面 `note`/`timeline` 的措辞须随 PRE-44 同批改写」——该批已随 `940875c`（提交时间 2026-12-27 08:30:39 +0800）入库，本棒现读 `git merge-base --is-ancestor 940875c HEAD` rc=0（HEAD＝`dfd1e25`）⇒ 本条上面两处措辞即按提交态改写后的现文，台账 PRE-44／PRE-45 行已同步翻成已入库〕
- `period` 为东八区自然月，区间**左闭右开** `[fromMs, toMs)`：`periodWindow`（`caregiver_earnings.go:158`）给出月首/月尾毫秒并**原样**交给 `settlementapp.Service.CaregiverEarnings`（`settlement/application/service.go:506`），后者也不再换算——两端共用同一条仓储谓词 `e.completed_at >= ? AND e.completed_at < ?`（`settlement/infrastructure/repo.go:430` 与 `:439`）。〔本行本轮前的原句（逐字）：「`settlementapp.Service.CaregiverEarnings` 把上界映射成 `to-1` 后再调仓储（`repo.go` 的 `ListEarnings` 上界是闭区间 `completed_at <= ?`），因此接单端满足 AGENTS.md §6 的半开区间约定；**后台同名过滤仍是闭区间**，该不一致登记在《接口覆盖与补全计划》PRE-41。」，及其后附注「〔原句只写「区间左闭右开，与 §3.6 的窗口约定一致」，未述两侧上界形制差〕」——两句均自 `de5095d` 起失真：两侧各半、互相抵消的形制已统一为共享读单点半开（＝PRE-28 评审件 J-5 取方案 (a)），仓内同形制先例见 `internal/modules/analytics/infrastructure/repository.go:53` 与 `internal/modules/order/infrastructure/caregiver_earnings_repo.go:26`；区间约定的权威面是《工程规范与约定》§2.1 与 AGENTS.md §6〕

**审计动作新增（C 段）**

- 交接单提交新增 `ORDER_HANDOVER` 审计（`actor_type=CAREGIVER`、`actor_id`/`actor_name` 为写入时快照、`resource='order'`、`detail` 带 `recordId`/`notifyWay`/`noteRunes`/`taskDone`/`taskTotal`）；**交接单正文 `note` 不进审计**（含护理细节，只记字长）。同键幂等重放与新键重试被拒时都**不再盖第二枚**审计。登记面见《工程规范与约定》§7.4。
- 该动作与既有 `ORDER_CHECKIN`（签到，含 `result=accepted|refused`）、`ORDER_INCIDENT`、`ORDER_ASSIGN`/`ORDER_REASSIGN`/`ORDER_FORCE_COMPLETE` 同表同列，只是 `action` 取值增加一枚——`audit_logs.action` 无 `CHECK` 约束，旧行不受影响。

> 履约链的 `photoFileId` 仍被拒（文案与原因见上一节），本批打通的是**资质照片**那条上传链；两者的差别是承接列是否已存在。

### 2.7 运营后台：陪护员、合作方、合规、结算

> **2026-12-26 方案定稿（六模块 + 支付结算同批）→ 2026-12-26~27 分批入库**：下表为端点总览，逐节入库态见 §2.7.1–§2.7.7 的小标题。git 证据：`96337ad`（价目表 5 条、陪护员后台 4 条 + 资质登记/人审 3 条、合作方 9 条 + 医院主数据 4 条、事故工单 4 条、结算 5 条、合同模板 5 条、支付渠道/退款/对账 10 条 + 委托人端下单 1 条 + 回调 2 条；迁移 `000010`–`000016`）、`6781d85`（`GET`/`PUT /admin/settlements/fee-config`；迁移 `000017`）、`dd2a056`（评审 M1–M6 与幂等红线 S11；迁移 `000018`）。本节未落码项只有字段级/流程级欠口：§2.7.1 列表筛选与派生字段（PRE-24）、资质驳回备注的库侧可见性（PRE-25）、后台代传文件的归属校验（PRE-26）、`caregiver_availability` 排班（PRE-3，本期不纳入）、委托人端签署/同意接口（PRE-8）、真实微信 APIv3 / 支付宝 RSA2 SDK 与商户联调（当前为 `sandbox-mock` 提供方）。〔原句：本注此前写「2026-12-26 方案定稿（六模块 + 支付结算同批，**待授权落码**）：下表为端点总览；除标注「已实现」者外均为待落码」，该措辞自 `96337ad` 起失真。〕详细请求/响应、状态机与口径见 §2.7.1–§2.7.7。权限以 `config/casbin/policy.csv` 为准（已同批补策略）。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/caregivers?countyId=&cursor=&limit=` | 陪护员列表（本迭代实现）：按 `created_at DESC, id DESC` 游标分页，`limit` 默认 50、上限 100；响应 `{ items:[{ id, name, countyId, status, rating, completedOrders, credentials:[{ type, verified, expiresAt }] }], nextCursor, hasMore }`；非 `platform_admin` 仅返回本县区（`countyId=` 越权 `403` + `40300`）；`credentials` 含全部已登记证照及有效期，供派单前资格预判（最终以指派时服务端校验为准） | 2026-12-27 治理批：支持 `status=`（ONBOARDING/ACTIVE/SUSPENDED/BLACKLISTED）与 `keyword=`（姓名包含）筛选。 |
| GET | `/api/v1/admin/caregivers/:id` | 档案、资质、培训、排班、评分（**2026-12-26 后台批已落码**：档案＋资质＋关联账号；培训/排班/处罚仍为预留，见 §2.7.1） |
| POST | `/api/v1/admin/caregivers` | 新建陪护员（入驻） |
| POST | `/api/v1/admin/caregivers/:id/verify` | 审核资质（通过/驳回 + 原因；审计） |
| POST | `/api/v1/admin/caregivers/:id/suspend` | 暂停/恢复/拉黑（`reason`） |
| GET | `/api/v1/admin/compliance/expiring?days=30` | 证照/保险到期清单（健康证、护理员证、合作方许可、车辆保险） |
| GET | `/api/v1/admin/partners` / POST `/api/v1/admin/partners` | 合作方（医院/车队/餐饮） |
| GET | `/api/v1/admin/hospitals?countyId=&status=&cursor=&limit=` · GET `/api/v1/admin/hospitals/:id` · POST `/api/v1/admin/hospitals` · PUT `/api/v1/admin/hospitals/:id` | 医院主数据（签到围栏中心点的唯一来源；**2026-12-26 后台批已落码，闭合 PRE-16**，明细见 §2.7.3） |
| POST | `/api/v1/admin/partners/:id/licenses` | 登记/更新合作方证照（到期自动下架逻辑） |
| GET | `/api/v1/admin/settlements?countyId=&status=` | 结算批次 |
| POST | `/api/v1/admin/settlements/batches` | 生成结算批次（T+7 到期、排除冻结） |
| POST | `/api/v1/admin/settlements/batches/:id/confirm-paid` | 登记线下打款回单（`payoutRef`, `paidAtMs`；审计） |
| GET | `/api/v1/admin/dashboard/overview?countyId=&date=` | 经营概览（订单、GMV、平台毛利、待派单、事故、到期） |
| GET | `/api/v1/admin/audit-logs?cursor=&limit=&actorType=&countyId=` | 审计日志（只读；`actorType` ∈ `STAFF`/`CUSTOMER`/`CAREGIVER`/`SYSTEM`，返回 `actorType/actorId/actorName` 快照；`body.items[]` 含 `id/createdAt/actorType/actorId/actorName/action/resource/resourceId/countyId/ip/requestId/detail`；非 `platform_admin` 仅返回本县区记录，`countyId` 仅 `platform_admin` 可指定） |

**账号与权限（管理身份，仅 `role:platform_admin` 超管）**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/staff-users?cursor=&limit=` | 后台账号列表：`{ items:[{ id, username, email, name, roleCode, roleName, countyId, mfaEnabled, mfaBoundAt, lastLoginAt, status, isBuiltin }], nextCursor, hasMore }` |
| POST | `/api/v1/admin/staff-users` | 新建员工账号：`{ username, email, name, phone, roleCode, countyId?, initialPassword }`；`email` 必填，trim 转小写、最长 128、按邮箱格式校验（不合法 `42200`）；校验角色白名单（`platform_admin`/`county_manager`/`dispatcher`/`finance`/`customer_service`；`ops_read` 不作为独立身份）、密码强度（`20010`）、用户名/邮箱/手机号唯一（`40900`）；写审计（`actor_type=STAFF`） |
| PATCH | `/api/v1/admin/staff-users/:id/role` | 调整管理身份角色：`{ roleCode, reason }`；`isBuiltin=true` 的首个超管禁止改角色/停用（`403` + `40300`）；写审计 |
| PATCH | `/api/v1/admin/staff-users/:id/status` | 停用/恢复/禁用员工账号（PRE-10）：`{ status: ACTIVE\|SUSPENDED\|DISABLED, reason }`；仅 `platform_admin`；`is_builtin=true` 内置超管不可停用（`403`+`40300`）；不能停用当前登录账号（`403`+`40300`）；离开 `ACTIVE` 即吊销该账号全部 refresh token；同状态为幂等空操作；写审计 `STAFF_STATUS_CHANGE`；会话每请求实时回查 `staff_users.status`，停用即刻生效 | 已实现（2026-12-27 治理批） |

- 账号列表默认按 `created_at DESC, id DESC` 游标分页；`ops_read` 仅作为权限底座，不出现在可选身份列表。
- 系统身份（`system_actors`）不提供 HTTP 管理端点，也不出现在账号列表中；只在 `cmd/bootstrap` 初始化 / 迁移中维护。

**经营概览（运营后台壳）**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/dashboard/overview?countyId=&date=` | 经营概览：`{ countyId, date, staffTotal, staffActive, systemActorCount, caregiversActive, pendingDispatch, inServiceOrders, openIncidents, todayOrders, todayGmvCents, generatedAt }`（全部为数据库实时统计；无数据返回 0） |

#### 2.7.1 陪护员与资质（`caregiver` 模块；2026-12-26 方案定稿；**本表八条路由均已在 HEAD**——列表一条自 P0 首批 `7d93a39`，其余七条随 `96337ad` 入库；未落码项只剩列表筛选与派生字段（PRE-24）与下方偏差注记）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/admin/caregivers?countyId=&cursor=&limit=` | `ops_read`（`policy.csv:5`） | **路由已实现**（P0 首批 `7d93a39` 起在库，`caregiver/interfaces/handler.go:21`），但本行此前声明的新增筛选与派生字段**未落码**：服务端只有 `EligibilityService.List(ctx, countyID, cursor, limit)`（`application/eligibility.go:117`），仓储按「县区 + `created_at DESC, id DESC` 游标」查询（`infrastructure/eligibility_repo.go:55-80`），`status`/`keyword` 传入即被忽略；`items[]` 实际字段为 `{ id, name, countyId, status, rating, completedOrders, credentials[] }`（`application/eligibility.go:32-40`），无 `accountStatus`/`credentialSummary`——缺口登记 PRE-24 ；**2026-12-27 治理批**：`status`/`keyword` 筛选已落码（`ListCaregiversFiltered`），`accountStatus`/`credentialSummary` 派生字段仍未落码 |
| GET | `/api/v1/admin/caregivers/:id` | `ops_read` | **已实现（2026-12-26 后台批）** 详情：`{ id, name, phoneMasked, countyId, status, rating, completedOrders, skills[], trainings[], credentials[{ id, type, numberMasked?, issuer?, level?, fileId?, note, verified, verifiedAt, verifiedBy, expiresAt, status }], penalties[], account:{ status, lastLoginAt }, createdAt }`；非本县区 `403`+`40300`；`skills[]`/`trainings[]`/`penalties[]` 本棒返回 `[]`（表已由并行批次的 `migrations/000011_caregiver_admin.up.sql:4,17,28` 建好，后台写入/读取归该切片、本棒未接入，登记为遗留 PRE-24 附带项）；`account.{status,lastLoginAt}` 取 `caregiver_accounts`（`LEFT JOIN`，无账号行时为空串/0 而非报错）；`phoneMasked` 由服务端解密后脱敏，密文与明文都不出接口 |
| POST | `/api/v1/admin/caregivers` | `county_manager` | **已实现（`96337ad`，`caregiver_admin_handler.go:25`）** 新建入驻：`{ name, phone, countyId, note? }`（**偏差**：定稿里的 `skills?` 不在服务端入参结构体 `CaregiverCreateInput`（`application/caregiver_admin.go:39-44`），传入被忽略，登记为待落码项）；写 `caregivers`（`status=ONBOARDING`）+ `caregiver_accounts`（`status=PENDING_ACTIVATION`，手机号加密/哈希，不设密码）；**该行的 `phone_hash` 形制与登录侧不一致、且仓内无激活端点，新建账号登不进接单端——见《接口覆盖与补全计划》PRE-27**；手机号已存在 `40900`；审计 `CAREGIVER_CREATE` |
| POST | `/api/v1/admin/caregivers/:id/credentials` | `county_manager` | **已实现（2026-12-26 后台批）** 后台登记/补录证照：`{ type, number?, issuer?, level?, fileId?, note?, expiresAt? }`；写 `caregiver_credentials`（`verified=false`、`verified_at=0`）；`type ∈ HEALTH_CERT/TRAINING_PASS/CARE_AIDE_LEVEL/INSURANCE`；审计 `CAREGIVER_CREDENTIAL_REGISTER`（`resource_id`＝证照行 id，护理员落 `detail.caregiverId`）；**入参无 `verified`/`verifiedBy` 字段**——判定只属于人审端点，服务端不存在「录入即生效」的后门；`number` 经 `iam` 加密落 `number_enc`，读回只给 `numberMasked`（后 4 位）；同一 `fileId` 重复登记命中 `uq_credentials_caregiver_file` → `409`+`40900`；`fileId` 归属校验（是否本人上传）未落，登记 PRE-26 |
| POST | `/api/v1/admin/caregivers/:id/credentials/:credentialId/verify` | `county_manager` | **已实现（2026-12-26 后台批，闭合 PRE-20）** 资质人审：`{ decision: APPROVE\|REJECT, expiresAt?, reason? }`；`APPROVE` 必填 `expiresAt > now`，写 `verified=true/verified_at/verified_by/expires_at`；`REJECT` 必填 `reason`，记录保留为未通过（`verified=false`）且写审计 `CAREGIVER_CREDENTIAL_VERIFY`；仅 `PENDING_REVIEW` 记录可审（重复审核 `40900`）；`verified_by` 恒取会话主体（不接受入参），非 `STAFF` 身份一律 `403`+`40300`——Casbin 之外再加用例层门禁，陪护员自审在服务端不可能；并发双审由条件更新（`AND verified = FALSE`）收敛为单赢，落败方 `409`+`40900`；`REJECT` 的 `reason` 目前只落审计 `detail.reason`（`caregiver_credentials` 无评审备注列，本批未加迁移），故驳回后接单端 `GET /caregiver/credentials` 仍显示 `PENDING_REVIEW`，登记 PRE-25 |
| POST | `/api/v1/admin/caregivers/:id/verify` | `county_manager` | **已实现（`96337ad`，`caregiver_admin_handler.go:26`；入参 `{ decision, reason? }` 与定稿一致）** 入驻审核：`{ decision: APPROVE\|REJECT, reason? }`；`APPROVE` 要求必填证照（`HEALTH_CERT`、`TRAINING_PASS`、`INSURANCE`，且服务要求护理员时 `CARE_AIDE_LEVEL`）全部 `verified=true` 且未过期，否则 `422`+`43003`（`application/caregiver_admin.go:149`）；通过 `ONBOARDING→ACTIVE`（同步 `caregiver_accounts.status` 保持 `PENDING_ACTIVATION`，激活由账号切片负责），驳回保持 `ONBOARDING`；审计 `CAREGIVER_VERIFY` |
| POST | `/api/v1/admin/caregivers/:id/suspend` | `county_manager` | **已实现（`96337ad`，`caregiver_admin_handler.go:27`；入参 `{ action, reason }`，非法 `action` → `422`+`42200`，见 `application/caregiver_admin.go:217`）** `{ action: SUSPEND\|RESUME\|BLACKLIST, reason }`；`SUSPEND`：`ACTIVE→SUSPENDED`；`RESUME`：`SUSPENDED→ACTIVE`（须证照有效，否则 `43003`，`caregiver_admin.go:200`）；`BLACKLIST`：`→BLACKLISTED`（终态不可逆，已 `BLACKLISTED` 再拉黑 `409`）；同步 `caregiver_accounts.status`（`SUSPENDED`/`DISABLED`），受保护接口实时回查立即生效；审计 `CAREGIVER_SUSPEND` |
| GET | `/api/v1/admin/compliance/expiring?days=30&source=` | `ops_read` | **已实现（`96337ad`，`caregiver_admin_handler.go:28`）** 证照/保险到期清单：`days` 默认 30、服务端夹紧到 ≤180（`infrastructure/caregiver_admin_repo.go:204-210`）；`source` 可选 `CAREGIVER_CREDENTIAL`/`PARTNER_LICENSE`/`PARTNER_VEHICLE`，留空＝三类全取；`items[]`：`{ source, ownerType, ownerId, ownerName, countyId, type, expiresAt, daysLeft, expired }`（`expired = expiresAt <= now`，`daysLeft` 可为负）；**偏差（未落码）**：响应未按 `expiresAt ASC` 排序（仓储无 `ORDER BY`、服务层无排序），且 `source` 传未知值返回空集而非 `422` |

- 状态机：`ONBOARDING → ACTIVE → SUSPENDED ↔ ACTIVE`；`ONBOARDING/ACTIVE/SUSPENDED → BLACKLISTED`（终态）。`BLACKLISTED` 不可恢复。
- 资质门禁：**查询时实时判定已落码**（证照过期即不可派单，复用已落码的 `caregiver` 资格校验，人工不可绕过）；**`cmd/worker` 定时扫描与 `CAREGIVER_CREDENTIAL_EXPIRED` 审计未落码**——2026-12-27 治理批后 `cmd/worker` 已具备邀约过期、24h 自动确认与 Outbox 中继（B7/B9），但证照到期扫描与 `CAREGIVER_CREDENTIAL_EXPIRED` 写入仍未落码（`internal/` 全仓无该动作码写入点，《工程规范与约定》§7.4 同批改正）。故当前只有「读时发现」这一重保险，不是定稿写的双保险。登记 PRE-32。
- 排班（`caregiver_availability`）**不纳入本期**（PRE-3 另议）；详情接口不返回排班字段。
- 页面口径（`/caregivers`）：顶部到期提醒条 + 表格（陪护员/类型/状态/健康证/培训/护理员证/保险/评分/本月单量/操作）+ 档案抽屉（含资质审核、暂停/恢复、拉黑），按 `design/console/index.html#caregivers` 实现。

#### 2.7.2 价目表（`catalog` 模块；端点见 §2.2，2026-12-26 方案定稿；**五条端点已随 `96337ad` 入库**：`internal/modules/catalog/interfaces/pricebook_handler.go:23-27`（list/detail/create/update/publish），表与约束：`price_books`/`price_book_items` 自 `000002_order_dispatch.up.sql:33,48`，加价规则表 `surcharge_rules` 由 `000010_price_book_rules.up.sql:4` 新建，`46001` 由 `errs.CodePriceBookStateInvalid` 落码（`application/pricebook.go:292,322,334`））

- 版本状态机：`DRAFT → PUBLISHED → ARCHIVED`；仅 `DRAFT` 可编辑/发布（否则 `409`+`46001`）；同一县区同时仅一个 `PUBLISHED`，发布时旧版自动归档。
- 加价规则默认口径（`surcharge_rules`）：`HOLIDAY` `valueBps=3000`（+30%）、`NIGHT_EMERGENCY` `valueBps=5000`（**+50%**，与 §2.2 已落码报价及 2026-12-26 费率口径一致）、`OVERTIME` `flatCents=2000`（¥20/小时，展示/后续接入）、`CROSS_COUNTY` 预留（首版未开通）。**设计稿 `design/console/index.html#pricebook` 的「夜间急单 +20%」与权威口径冲突，已按 +50% 修正。**
- 价目表发布后：委托人端报价与下单按最新 `PUBLISHED` 版本计算并写 `order_price_snapshots`；历史订单不回溯。
- 页面口径（`/pricebook`）：当前生效版本价格表 + 加价规则 + 版本记录 + 新建草稿/编辑草稿/发布二次确认（`county_manager` 可写，其余只读）。

#### 2.7.3 合作方与准入 + 医院主数据（`partner` 模块；2026-12-26 方案定稿；**下表 `partner_*` 九条与医院主数据四条均已在 HEAD**：注册点 `internal/modules/partner/interfaces/partner_handler.go:23-31`（九条）与 `internal/modules/partner/interfaces/handler.go:25-28`（四条），同随 `96337ad` 入库。〔原句：本注此前写「`partner_*` 各行仍待落码」，该措辞自 `96337ad` 起失真。〕本节仍未落码的只剩两块：详情的 `agreements[]` 与医院准入协议门禁（PRE-34），以及本节末「到期自动停用」里的 `cmd/worker` 每日扫描（PRE-32）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/admin/partners?countyId=&type=&status=&warning=&cursor=&limit=` | `ops_read` | **已实现（`96337ad`，`partner_handler.go:23`；`countyId`/`type`/`status`/`warning` 四个筛选与 `created_at DESC, id DESC` 游标分页真实生效，见 `partner_repo.go:54-96`）** 合作方列表：`items[]`：`{ id, countyId, type, name, contactMasked, status, licenseSummary, keyLicenseType, keyLicenseExpiresAt, warning, businessTags[] }`；`type ∈ HOSPITAL/TRANSPORT/FOOD/CARE_COMPANY`；`warning=true` 仅返回 30 天内到期或已过期 |
| POST | `/api/v1/admin/partners` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:24`）** 新建：`{ countyId, type, name, contactName?, contactPhone?, note? }`；`status=ONBOARDING`；同县区同类型同名 `40900`；审计 `PARTNER_CREATE` |
| GET | `/api/v1/admin/partners/:id` | `ops_read` | **已实现（`96337ad`，`partner_handler.go:25`）** 详情：基础信息 + `licenses[]` + `vehicles[]` + `drivers[]`（**偏差：无 `agreements[]`**——服务端详情 DTO 只有这三组（`application/partner_service.go:66-71`）；准入协议表 `hospital_access_agreements` 虽已由 `000013_partner_access.up.sql:38` 建出，但 `internal/` 全仓无该表读写命中，故定稿要求的 `agreements[]` 无数据源，登记 PRE-34） |
| PUT | `/api/v1/admin/partners/:id` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:26`）** 修改基础信息（名称/联系方式/备注）；审计 `PARTNER_UPDATE` |
| POST | `/api/v1/admin/partners/:id/licenses` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:27`）** 登记/续期证照：`{ type, number?, issuer?, fileId?, expiresAt }`；同类型新记录置旧记录软删（续期）；新记录 `verified=false`；审计 `PARTNER_LICENSE_REGISTER` |
| POST | `/api/v1/admin/partners/:id/licenses/:licenseId/verify` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:28`；核验通过时若原状态为 `ONBOARDING`/`SUSPENDED` 则自动置 `ACTIVE`，见 `partner_service.go:376`）** 证照核验：`{ decision: APPROVE\|REJECT, expiresAt?, reason? }`；通过后写 `verified=true/verified_at/verified_by`；审计 `PARTNER_LICENSE_VERIFY` |
| POST | `/api/v1/admin/partners/:id/suspend` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:29`；`43004` 由 `errs.CodePartnerLicenseIncomplete` 落码（`errs.go:48`），抛出点 `partner_service.go:416`）** `{ action: SUSPEND\|RESUME\|DISABLE, reason }`；`RESUME` 须必填证照齐备有效，否则 `422`+`43004`；审计 `PARTNER_SUSPEND`；**偏差（评审 D6/S12）**：医院类合作方 `RESUME` 的前置只数 `partner_licenses`（`partner_repo.go:257-273` 的 `RequiredLicensesValid`），从不查准入协议表，故「存在有效 `hospital_access_agreements`」这句在服务端未被强制，医院可在无任何书面准入协议的情况下被启用——登记 PRE-34 |
| POST | `/api/v1/admin/partners/:id/vehicles` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:30`）** 登记/更新合规车辆：`{ plateNo, vehicleType, transportCertNo, insuranceExpiresAt }`；写 `partner_vehicles`；审计 `PARTNER_VEHICLE_UPSERT` |
| POST | `/api/v1/admin/partners/:id/drivers` | `county_manager` | **已实现（`96337ad`，`partner_handler.go:31`）** 登记/更新合规驾驶员：`{ name, licenseNo?, qualificationNo, qualifiedExpiresAt }`；写 `partner_drivers`；审计 `PARTNER_DRIVER_UPSERT` |
| GET | `/api/v1/admin/hospitals?countyId=&status=&cursor=&limit=` | `ops_read` | **已实现（2026-12-26 后台批）** 医院主数据列表（`created_at DESC, id DESC` 游标分页，`limit` 默认 50/上限 100）：`items[]` 含 `locationLat/locationLng`、`accessAgreementId`、`status` 与派生 `fenceReady`（坐标能通过 `geo.ValidCoordinates` 即 `true`，等价于「该院的签到围栏是否会真实生效」）；`status` 非 `ACTIVE`/`SUSPENDED` → `422`+`42200`；县区范围由 `ResolveCountyScope` 从会话解析，非超管指定他县 `403`+`40300` |
| GET | `/api/v1/admin/hospitals/:id` | `ops_read` | **已实现（2026-12-26 后台批，同批补 `config/casbin/policy.csv:21` 策略 `p, role:ops_read, *, /api/v1/admin/hospitals/:id, GET`）** 详情：字段同行（含 `fenceReady`）；软删/不存在/跨县区统一 `404`+`40400`（与 `/caregivers/:id` 的 `403`+`40300` 有意不同：医院 id 由订单侧 `hospital_name` 匹配产生，后台无需区分「存在但不可见」，故不给他县探测试探面） |
| POST | `/api/v1/admin/hospitals` | `county_manager` | **已实现（2026-12-26 后台批）** 新建医院：`{ countyId, name, level?, address?, locationLat, locationLng, status? }`；**坐标改为必填**（实施裁决，取代定稿时的 `locationLat?`/`locationLng?`：缺坐标或 `0/0` 的行正是 C 段 `43011` 的来源，服务端按 `geo.ValidCoordinates` 直接拒脏值——缺任一或非法即 `422`+`42200`，不再等录入后在签到时才暴露）；`name` 连续空白归一后落库且最长 128，`level`≤32/`address`≤255；`countyId` 不存在 `422`+`42200`；`uq_hospitals_county_name_active` 冲突 `409`+`40900`；审计 `HOSPITAL_UPSERT`（`detail.mode=create`） |
| PUT | `/api/v1/admin/hospitals/:id` | `county_manager` | **已实现（2026-12-26 后台批，闭合 PRE-16）** 修改医院（整行替换式：名称/等级/地址/状态/坐标）：`locationLat`/`locationLng` **只给其一** → `422`+`42200`；两者都不给则沿用库中既有中心点（不提供「清空坐标」语义）；给了就必须通过 `geo.ValidCoordinates`，否则同样 `422`+`42200`；`countyId` 不可迁移（与库值不同 → `422`+`42200`）；跨县区/软删/不存在 `404`+`40400`，写路径为条件更新（`WHERE id = ? AND deleted_at = 0`），0 行受影响即 `404`，无法复活软删行；录入合法坐标后签到围栏真实生效；审计 `HOSPITAL_UPSERT`（`detail.mode=update`，只记 `hasLocation`，不落坐标数值） |

> **2026-12-26 后台批落码注记（医院主数据）**：四路由均挂在 `/api/v1/admin` 的 `Auth → Casbin` 链后；写接口按仓内既有后台惯例返回 `200`＋`{code:0,message:"ok"}`（全仓无 `201`/`Created` 先例，未在本批新造）；`access_agreement_id` 首版只读回显，无写入端点（准入协议登记属 `partner_*` 切片）；**本棒（医院主数据 + 资质人审）未新增迁移**——`hospitals` 表自 `migrations/000008_hospital_service_locations.up.sql`、`caregiver_credentials.verified_by` 自 `000002_order_dispatch.up.sql` 已在；仓内 `000010`–`000016` 由并行批次占用（价目/陪护员后台/事故/合作方/结算/模板/支付），与本棒无交叉，本棒未改其任何 `.sql`。

- 必填证照口径（`ACTIVE`/`RESUME` 前置）：医院 `HOSPITAL_ACCESS`（且存在有效 `hospital_access_agreements`）；车队 `ROAD_TRANSPORT_PERMIT` + 每辆车 `transportCertNo`/`insuranceExpiresAt` 有效 + 每名驾驶员 `qualifiedExpiresAt` 有效；餐饮 `FOOD_BUSINESS_LICENSE`；护理公司 `BUSINESS_LICENSE`。缺项/过期返回 `422`+`43004`。
- 状态流转：新建为 `ONBOARDING`；首次全部必填证照核验通过后由证照核验接口自动置 `ACTIVE`（无需单独接口）；`SUSPEND`/`DISABLE` 由 `POST /partners/:id/suspend` 人工触发；因证照过期自动停用后，续证核验通过自动恢复 `ACTIVE`（若未处于人工 `DISABLED`）。
- 到期自动停用：服务端在列表/详情查询与后续订单匹配时按证照有效期实时判定（过期即视为 `SUSPENDED` 语义、不可派单/不可选），原计划的 `cmd/worker` 每日扫描落审计 `PARTNER_LICENSE_EXPIRED`（`sys.expire`）**未落码**（2026-12-27 治理批后 `cmd/worker` 已具备邀约过期/24h 自动确认/Outbox 中继，但该到期扫描仍未落码、`internal/` 无该动作码写入点，登记 PRE-32）；「人工不可绕过」与「续证核验通过后自动恢复 `ACTIVE`」两条已落码（`partner_service.go:376`）。
- 页面口径（`/partners`）：到期提醒条 + 类型筛选（全部/医院准入/合规车队/餐饮/需处理）+ 列表 + 档案抽屉 + 证照登记/续期弹层，按 `design/console/index.html#partners` 实现。

#### 2.7.4 事故工单（`order` 模块；2026-12-26 方案定稿；**四条后台工单路由已随 `96337ad` 入库**：注册点 `internal/modules/order/interfaces/handler.go:37-40`（list/detail/investigate/close）；它们在 `if h.adminIncident != nil` 分支内，需 `internal/bootstrap/app.go:165` 的 `orderHandler.SetAdminIncident(adminIncidentSvc)` 注入后才挂载——HEAD 已注入，故四条真实在册；建单路由 `handler.go:35` 更早已在册。〔原句：本注此前写「待落码」〕

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/admin/orders/:id/incidents` | 已实现（`dispatcher`/`customer_service`） | 建单（保持原契约）；2026-12-26 起冻结口径改为写真实应得：若 `caregiver_earnings` 已存在且未结算则置 `FROZEN` 并记 `incidents.frozen_cents = net_cents - deducted_cents`；否则 `frozen_cents=0`，由订单完成计提时按未结案事故自动置 `FROZEN`（替换原 `totalCents*3/4` 暂估）；**`de5095d` 起冻结写失败即拒**——返回 `500`+`50000`「结算账本冻结失败，事故工单未提交，请稍后重试」，工单落库失败则反向解冻且不写分录（详见 §2.4 事故建单条） |
| GET | `/api/v1/admin/incidents?status=&severity=&countyId=&orderId=&cursor=&limit=` | `ops_read` | **已实现（`96337ad`，`handler.go:37`；`created_at DESC, id DESC` 游标分页已落，见 `incident_admin_repo.go:61`；县区范围由会话解析，`countyId` 入参只对 `platform_admin` 起作用）** 工单列表：`items[]`：`{ id, orderId, orderNo, patientName, skuName, caregiverName, type, severity, description, status, sos, frozenCents, createdAt, closedAt, closeResult }`；按 `created_at DESC, id DESC` 游标分页；DataScope 按订单县区过滤 |
| GET | `/api/v1/admin/incidents/:id` | `ops_read` | **已实现（`96337ad`，`handler.go:38`）** 详情：工单全字段 + 关联订单摘要 + 应得冻结信息（`earningStatus/netCents/deductedCents`）+ 处理记录（来自 `audit_logs` 的 `INCIDENT_INVESTIGATE`/`INCIDENT_CLOSE`） |
| POST | `/api/v1/admin/incidents/:id/investigate` | `dispatcher`/`customer_service` | **已实现（`96337ad`，`handler.go:39`；`47001` 由 `errs.CodeIncidentStateInvalid` 落码（`errs.go:62`），抛出点 `application/incident_admin.go:156,163`）** 受理/调查：`{ note? }`；`OPEN → INVESTIGATING`；其他状态 `409`+`47001`；审计 `INCIDENT_INVESTIGATE` |
| POST | `/api/v1/admin/incidents/:id/close` | `county_manager` | **已实现（`96337ad`，`handler.go:40`；状态冲突同为 `47001`（`incident_admin.go:188,217`）；`incidents.reporter_type` 自 `dd2a056` 起由会话主体写入并由 `incident_service.go:24-27` 的允许集校验（评审 M5））** 结案：`{ resolution, result: UNFREEZE\|DEDUCT, deductCents?, reason? }`；`INVESTIGATING → CLOSED`（`OPEN` 须先受理，否则 `47001`）；`UNFREEZE` 解冻对应应得 `FROZEN→ACCRUED`（`available_at` 不变，已到期则立即可入批）；`DEDUCT` 要求 `0 < deductCents <= frozenCents`，累加 `caregiver_earnings.deducted_cents`，扣完置 `SETTLED`（`note='事故扣减全额'`），其余金额解冻回 `ACCRUED`，并写 `ledger_entries`（`INCIDENT_DEDUCT`：DR `CAREGIVER_PAYABLE` / CR `PLATFORM_REVENUE`）；写 `incidents.closed_by/closed_at/close_result/deduct_cents/resolution`；审计 `INCIDENT_CLOSE`；`CLOSED` 终态不可改 |

- 状态机：`OPEN → INVESTIGATING → CLOSED`；无回退、无跳过。
- 冻结与结算顺序（2026-12-26 用户裁决）：**先落结算账本（`000014`）再落事故结案解冻**；建单接口可先落库，结案解冻依赖 `caregiver_earnings`。
- 已结算订单的边界：若应得已 `SETTLED`（＝已结清；按 PRE-51，`SETTLED` 不必然已打款），事故仍可建单/结案留痕，但不再冻结/扣减资金（`frozen_cents=0`，`DEDUCT` 返回 `42200`；追偿走线下/后续售后切片），避免篡改已归档账本。〔2026-12-27 用户裁决定档（PRE-49）：该路径的结案扣减**改指退款／线下追偿**。实测拒单点在 `internal/modules/order/application/incident_admin.go:204-205`，谓词为 `deduct <= 0` 或 `deduct > cur.FrozenCents`，抛 `errs.Validation` ⇒ `422`+`42200`「扣减金额必须大于 0 且不超过冻结金额」——闸门确实触发，但文案把成因说成「不超过冻结金额」，而该路径的真实成因是应得已结算、`frozen_cents` 恒 0；定稿要求把这条文案在此路径改指退款／售后，并区分「账本无行」与「已 SETTLED」两种 0 值来源。口径定稿、代码未落（本棒现读 `git status --porcelain internal/` 0 行）〕
- 页面口径（`/incidents`）：左列表（工单号/状态/标题/订单/冻结金额）+ 右详情（经过、订单与陪护员、冻结与处理、受理/结案操作），按 `design/console/index.html#incidents` 实现；`ops-android` 事故上报沿用建单接口，值班消息可后续切本列表数据源。

#### 2.7.5 结算对账（`settlement` 模块；2026-12-26 定稿，五个端点与 `000014_settlement_ledger` 的五张表已随 `96337ad` 入库；平台抽成「单一真相 + 工作台可视化调整」为同日裁决新增，**`fee-config` 两条已随 `6781d85` 入库**（HEAD 实测 `internal/modules/settlement/interfaces/handler.go:28-29`））

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/admin/settlements?countyId=&status=&cursor=&limit=` | `ops_read` | 结算批次列表：`items[]`：`{ id, batchNo, countyId, periodStart, periodEnd, status(PENDING/PAID), totalCents, itemCount, createdByName, paidAt, payoutRef, createdAt }` |
| GET | `/api/v1/admin/settlements/batches/:id` | `ops_read` | 批次详情：批次信息 + `items[]`：`{ id, caregiverId, caregiverName, amountCents, itemCount, status, payoutRef, paidAt }` |
| POST | `/api/v1/admin/settlements/batches` | `finance` | 生成批次：`{ countyId?, periodStart?, periodEnd? }`（默认本县区、`periodEnd=now`、`periodStart=上次批次 periodEnd` 或 7 天前）；**`periodEnd` 由服务端夹紧为 `min(入参, 服务端 now)`**，缺省或未来值都取 `now`，`periodStart` 缺省按夹紧后的 `periodEnd` 回推 7 天，`periodStart > periodEnd` 拒 `422`+`42200`（2026-12-27 评审 M4：入参定窗口会把 `availableAt` 未到 T+holdDays 的应得提前纳入应付批次）；仅纳入 `ACCRUED` 且 `availableAt<=now` 且未入批且 `net-deducted>0` 的应得（`availableAt ∈ [periodStart, periodEnd]`）；无符合记录 `422`+`47003`；按陪护员汇总生成明细与批次号 `SET-YYMMDD-NN`；写审计 `SETTLEMENT_BATCH_CREATE`；`Idempotency-Key` 必填 |
| POST | `/api/v1/admin/settlements/batches/:id/confirm-paid` | `finance` | 登记打款回单：`{ payoutRef, paidAtMs }`；仅 `PENDING` 批次可确认（否则 `409`+`47002`）；`paidAtMs > 0`；批次/明细 `PAID`、应得 `SETTLED`、写 `ledger_entries`（`PAYOUT`）与审计 `SETTLEMENT_PAYOUT_CONFIRM` |
| GET | `/api/v1/admin/settlements/earnings?status=&caregiverId=&countyId=&from=&to=&cursor=&limit=` | `ops_read` | 陪护员应得列表：`items[]`：`{ id, orderId, orderNo, skuName, caregiverId, caregiverName, countyId, completedAt, grossCents, platformFeeCents, netCents, deductedCents, payableCents, status, availableAt, settlementItemId, frozenReason, category, itemName, patientName, orderPaidCents, refundedCents, paidAt }`——后六个是 2026-12-27 PRE-28 与接单端共用同一投影后**新增**的字段（既有字段的名称与含义未变）：`itemName`＝首条非软删 `order_items.name`，`patientName`＝下单时患者快照姓名，`paidAt`＝关联 `settlement_items.paid_at`（仅未软删行）；`from`/`to` 过滤 `completed_at` 且**上界半开**（`settlement/infrastructure/repo.go:430`/`:439` 的 `e.completed_at >= ? AND e.completed_at < ?`），与区间约定的权威面《工程规范与约定》§2.1 与 AGENTS.md §6 一致 |
| GET | `/api/v1/admin/settlements/fee-config` | `ops_read`/`finance` 显式放行（`platform_admin` 走通配；`dispatcher`/`customer_service`/`county_manager` 经 `g` 链继承 `ops_read`，故亦可读） | 当前生效费率视图：`{ platformFeeBps, platformFeePercent, source(DB/CONFIG), note?, updatedBy?, updatedByName?, updatedAt, configDefaultBps, minBps, maxBps }`；`source=DB`＝库内活行生效，`source=CONFIG`＝表内尚无活行、回落 `config.yaml` 缺省（`updatedAt=0`）；非 `STAFF` 身份一律 `403`+`40300` |
| PUT | `/api/v1/admin/settlements/fee-config` | `platform_admin` | 调整平台抽成：`{ platformFeeBps, note }`；`platformFeeBps` ∈ 0–9999 基点（越界/非整数 `422`+`42200`），`note` ≤255 字（超长 `422`+`42200`）；`Idempotency-Key` 必填（缺失/超长 `422`+`42200`，同键不同体 `409`+`40900`）；单活行追加式替换，并发第二写者撞 `uq_platform_fee_active` → `409`+`40900`；同值同原因不新增版本行也不写审计；写审计 `PLATFORM_FEE_UPDATE`（`resource=platform_fee`、`resource_id`＝新行 id、`detail` 含 `beforeBps/afterBps/sourceBefore/beforePercent/afterPercent/note`）；只影响此后完成计提的订单，不回溯。写权限当前只由 `role:platform_admin` 的 `/api/v1/admin/*` 通配行覆盖：`ops_read` 是 `finance`/`dispatcher`/`customer_service`/`county_manager` 的共同继承底座，一旦给它放行本路由的 PUT，上述角色会同时获得改值权（2026-12-26 注入 `policy.csv` 实测：`finance` 随之返回 200/0 并新增版本行） |

- 计提口径（与《数据库设计》§3.8.5 同字面）：订单首次进入 `COMPLETED` 时事务内幂等创建 `caregiver_earnings`；`gross_cents` = 服务行（`BASE`+`HOLIDAY`+`NIGHT_EMERGENCY`）按实收/应付折算并扣除已退款，代收代付（`TRANSPORT`/`MEAL`）不计提；`platform_fee_cents = (gross_cents * platform_fee_bps + 5000) / 10000`，`platform_fee_bps` 取 `platform_fee_settings` 生效行（无活行时回落 `config/config.yaml` 的 `settlement.platformFeeBps=2000`，`holdDays=7`）；`net_cents = gross_cents - platform_fee_cents`；`available_at = completed_at + holdDays*86400000`；存在未结案事故置 `FROZEN`。自 2026-12-27 PRE-28 起，接单端 `GET /api/v1/caregiver/earnings` 与后台 `GET /api/v1/admin/settlements/earnings` 共用 `settlement/infrastructure/repo.go` 的同一条投影（`earningColumns` + `earningFrom`）读这些快照列，接单侧不再出现任何费率或金额算式。
- **平台抽成费率的单一真相（PRE-29 以文档口径闭合，不改 `config.yaml` 语义）**：生效费率只有一处——`platform_fee_settings` 的当前活行（`uq_platform_fee_active` 保证「单活」）。后台 `GET /api/v1/admin/settlements/fee-config` 与计提/试算共用的 `internal/shared/kernel/fee` 都读这一行；有活行时响应 `source=DB`，配置文件里的数字不再参与计算。`config/config.yaml` 的 `settlement.platformFeeBps` 降级为「缺省值 + `cmd/bootstrap` 首次 seed 值」，只在表内无活行时兜底（`source=CONFIG`，此时 `updatedAt=0`）。**`config.yaml` 无法表达 0% 抽成，这是有意裁决而非缺陷**：`internal/bootstrap/config.go:315-316` 的归一化把 `<= 0` 或 `>= 10000` 一律改写为 `2000`（20%），故 yaml 写 `0` 等价于写 `2000`；要免抽成只能由 `platform_admin` 经运营工作台 `PUT /api/v1/admin/settlements/fee-config` 落库（库侧 `chk_platform_fee_bps` 允许 `>= 0`，0 即免抽成，且只影响此后计提、不回溯已计提订单）。允许 0 写进 yaml 属 `config.yaml` 语义变更（AGENTS.md §2.4 要先取得用户确认），本批不做，口径已定稿于《数据库设计》§3.8.8 与《守伴-项目架构文档》§8。
- 状态机：`ACCRUED ↔ FROZEN → SETTLED`（`FROZEN` 仅由事故立案/结案触发；`SETTLED` 终态，由打款确认或全额事故扣减触发）。三态在后台与接单端均可见且同源：`FROZEN` 行的 `frozen_reason` 直出接单端提示语，`SETTLED` 行**只在 `paid_at > 0` 时**才带 `paidOnLabel`（`caregiver_earnings.go:223-224`），无到账时刻的 `SETTLED` 行不编日期、只给「无出账」／「无到账时刻」字样（`earningTimeline` 的 `:351`／`:360`）——`SETTLED` 的两个成因与「`paid_at` 是唯一判别子」见《数据库设计》§3.8.5 与本文 §2.6 收益条（PRE-51）；DB 侧值域由 `chk_earnings_status IN ('ACCRUED','FROZEN','SETTLED')`（`migrations/000014`）钉住，接单端三枚常量与之镜像（`order/application/caregiver_earnings.go:17-23`）。
- 账本口径（`ledger_entries`，只追加、借贷平衡）：支付成功 `PAYMENT_RECEIVED`（DR `CUSTOMER_DEPOSIT`；CR `CAREGIVER_PAYABLE` = net、CR `PLATFORM_REVENUE` = platformFee、CR `PASS_THROUGH_PAYABLE` = 代收代付）；退款成功 `REFUND`（反向冲正）；事故扣减 `INCIDENT_DEDUCT`；打款回单 `PAYOUT`（DR `CAREGIVER_PAYABLE` / CR `BANK_SETTLEMENT`）。
- 页面口径（`/settlements`）：4 个 KPI（本周应付/待结算/已冻结/本月已打款，均由接口统计，无数据为 0）+ 四 tab：结算批次（列表 + 登记打款回单弹层 + 查看回单）、陪护员应得（列表）、日终对账（列表 + 明细，数据源见 §2.7.7）、平台抽成（当前生效值 + 来源标记 + 调整人/时间/原因 + 基点输入即时换算 + 保存；仅 `platform_admin` 可写，其余角色只读并给出只读说明），按 `design/console/index.html#settlements` 实现。
- 接单端与后台「同源」的确切含义（2026-12-27 PRE-28 后的口径）：两侧读**同一张表的同一条 SQL 投影**——`settlement/infrastructure/repo.go` 的 `earningColumns` + `earningFrom`，由 `internal/bootstrap/app.go:237` 把同一个 `settlementapp.Service` 包进 `caregiverEarningLedgerAdapter`（`bootstrap/adapters.go`）注入接单端；「展示＝计提」因此由构造保证，而不是两边各算一遍再对齐。〔原句「两侧共用 `internal/shared/kernel/fee`（`AccrualBaseCents` + `Cents`）与同一行 `platform_fee_settings`（`orderapp.FeeSource` 端口由 `settlementapp.Service` 实现，在 `internal/bootstrap/app.go` 注入同一个实例）……但接单端刻意不读 `caregiver_earnings` 账本（裁决①未被推翻），所以它是按当前费率的试算值」自 `011af57` 起失真：`orderapp.FeeSource` 端口已随本批删除（命令 `git grep -n FeeSource 011af57 -- internal/` 的命中里只剩 settlement 的 `FeeSourceDB`/`FeeSourceConfig` 两枚常量与 `internal/shared/kernel/fee/fee.go:7` 的过期包注释（后者另立 PRE-40），`internal/modules/order` 非测试代码对 `kernel/fee`、`platform_fee_settings`、`PlatformFeeBps` 的引用实测 0 处，`kernel/fee` 的消费方只剩 `settlement` 的 `Accrue`（计提）、`RecordPayment`（支付分账）、`RecordRefund`（退款冲正）〕
- 本节剩余落差（2026-12-27 按 HEAD=`011af57` 现读更正）：服务端侧「`SETTLED` 态与 `settleableOn`/`paidOnLabel` 不由 `/caregiver/earnings` 产出」已随 PRE-28 闭合（见 §2.6 收益条目）；**仍存的是消费端**——Android `EarningItem` 无 `netCents`/`payableCents`/`orderId` 且收益汇总按 `amountCents`（＝计提基数）相加，后台 `SettlementsPage.tsx` 用页面本地类型消费收益、`@guard-care/contracts` 无收益类型，两条分别登记在《接口覆盖与补全计划》PRE-38、PRE-39。〔原句「尚未落地项（不在本节口径内）：`SETTLED` 态与 `settledOn/paidOnLabel` 仍不由 `/caregiver/earnings` 产出……」自 `011af57` 起失真；顺带更正该句的字段名：服务端 JSON 字段是 `settleableOn`，仓内从未有过 `settledOn`〕

#### 2.7.6 合同模板（`compliance` 模块；仅后台模板管理，2026-12-26 方案定稿；**五条路由已随 `96337ad` 入库**：注册点 `internal/modules/compliance/interfaces/handler.go:20-24`，三张表由 `000015_contract_templates.up.sql:4/24/41` 建出，`46002`/`46003` 由 `errs.CodeContractTemplateState` 与 `errs.CodeContractTemplateContent` 落码（`errs.go:59-60`），禁用词清单在 `application/template_service.go:91` 与本节同字面。〔原句：本注此前写「待落码」〕

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/admin/contracts/templates?code=&status=` | `ops_read` | **已实现（`96337ad`，`handler.go:20`；`signedCount` 由 `template_service.go:49` 产出）** 模板列表：按 `code` 分组返回当前 `PUBLISHED` 与历史版本摘要；`items[]`：`{ id, code, name, version, scene, status, effectiveFrom, publishedAt, publishedByName, signedCount }`；`code ∈ SERVICE_CONTRACT/RISK_NOTICE/PRIVACY_SENSITIVE_CONSENT/AUTHORIZATION` |
| GET | `/api/v1/admin/contracts/templates/:id` | `ops_read` | **已实现（`96337ad`，`handler.go:21`）** 模板详情（含 `content` 正文与 `fileId`） |
| POST | `/api/v1/admin/contracts/templates` | `county_manager` | **已实现（`96337ad`，`handler.go:22`）** 新建草稿：`{ code, name, version, scene, content }`；`version` 形如 `v2026-12`，同 `code` 唯一（冲突 `40900`）；写 `DRAFT` + 审计 `CONTRACT_TEMPLATE_CREATE` |
| PUT | `/api/v1/admin/contracts/templates/:id` | `county_manager` | **已实现（`96337ad`，`handler.go:23`；`46002` 抛出点 `template_service.go:189`，禁用词 `46003` 见 `template_service.go:196`）** 编辑草稿：仅 `DRAFT` 可改（否则 `409`+`46002`）；正文须过禁用词校验（`治疗、疗效、包好、包挂号、专家号保底、替代医生`，命中 `422`+`46003`）；审计 `CONTRACT_TEMPLATE_UPDATE` |
| POST | `/api/v1/admin/contracts/templates/:id/publish` | `county_manager` | **已实现（`96337ad`，`handler.go:24`；`46002` 抛出点 `template_service.go:225`，空正文与禁用词的 `46003` 见 `template_service.go:228,231`）** 发布（高敏：二次确认 + 审计 `CONTRACT_TEMPLATE_PUBLISH`）：仅 `DRAFT` 可发布（`46002`）；正文非空且过禁用词校验（`46003`）；同事务同 `code` 旧 `PUBLISHED` 转 `ARCHIVED`，本版本置 `PUBLISHED`、`publishedAt=now`、`effectiveFrom=now` |

- 范围边界（2026-12-26 用户裁决）：本期**只做后台模板版本管理/发布/预览**；`contract_instances`/`consent_records` 仅建表并由 `signedCount` 统计，**不落**委托人端 `/app/contracts/*`、`/app/compliance/consents*` 签署接口与下单前在线签署流程（后续迭代）。
- 与下单校验的关系：当前下单仍按 `config/config.yaml` 的 `compliance.contractVersion`/`consentVersion` 硬校验；后台模板发布**不自动改写** `config.yaml`，两套版本在委托人端签署切片上线时统一（届时以 DB 当前生效模板版本为准并同批更新 §2.4）。
- 页面口径（`/contracts`）：当前生效模板表 + 版本记录 + 新建草稿/发布二次确认 + 预览，按 `design/console/index.html#contracts` 实现。

#### 2.7.7 支付与日终对账（`payment` 模块；2026-12-26 方案定稿，与结算同批；**13 条路由已随 `96337ad` 入库**：运营端 `internal/modules/payment/interfaces/handler.go:24-33`（渠道配置 4 + 退款 3 + 日终对账 3）、委托人端 `handler.go:229`（发起支付）、回调 `handler.go:268-269`（微信 / 支付宝各一条）；表由 `000016_payment_core` 建出，`45001`–`45007` 落码于 `errs.go:50-56`。〔原句：本注此前写「待落码」〕仍未落码的是真实渠道 SDK 适配与真实商户联调（见本节末「渠道接入」），不是这些端点本身

**运营端支付渠道配置（`role:platform_admin` 可写；`role:finance` 只读）**

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | `/api/v1/admin/payment-channels` | `platform_admin` / `finance` 只读 | **已实现（`96337ad`，`payment/interfaces/handler.go:24`）** 列表：`items[]`：`{ channel(WECHAT/ALIPAY), env(SANDBOX/PRODUCTION), enabled, merchantId, appId, tradeTypes[], certSerialNo, notifyUrl, secretsConfigured, lastValidatedAt, lastValidateOk, sandboxVerifiedAt, updatedAt, updatedByName }`；**不返回密钥明文/密文** |
| GET | `/api/v1/admin/payment-channels/:channel?env=` | `platform_admin` / `finance` 只读 | **已实现（`96337ad`，`payment/interfaces/handler.go:25`）** 详情：同上 + 各密钥字段仅 `configured: true/false` 与掩码（尾 4 位） |
| PUT | `/api/v1/admin/payment-channels/:channel` | `platform_admin` | **已实现（`96337ad`，`payment/interfaces/handler.go:26`；生产启用的沙箱前置见 `application/service.go:622`，沙箱配置变更即清零该位见 `service.go:640`）** 保存配置：`{ env, enabled, merchantId, appId, certSerialNo, notifyUrl, tradeTypes, secrets?, clearSecrets? }`；密钥字段空/缺省表示保持原值，`clearSecrets=true` 才清空；AES-256-GCM 加密落 `payment_channel_configs.secrets_enc`（主密钥 `GC_PAYMENT_ENC_KEY`）；写审计 `PAYMENT_CHANNEL_UPDATE`（`detail` 只记字段名）；`Idempotency-Key` 必填；保存后失效配置缓存；`enabled=true` 须通过启用前置校验（基础字段 + 密钥齐全 + 该环境最近一次自检通过；生产还须 `sandboxVerifiedAt > 0`），不满足返回 `422`+`42200`（`body` 列出缺失项字段名，不含密钥值） |
| POST | `/api/v1/admin/payment-channels/:channel/validate` | `platform_admin` | 配置自检：`{ env }` → 返回 `checks[]`（`{ key, label, ok, message }`：**实测 6 项校验**：商户号格式、AppID 非空、回调地址格式（HTTPS + 路径后缀匹配，**不探测可达性**）、产品形态非空、密钥齐全、启用前置；**没有「沙箱探测」这一项**——`internal/modules/payment` 全模块无 `http.Client`/`http.NewRequest` 命中（评审 D4 复测），不回显密钥；结果持久化 `last_validated_at`/`last_validate_ok`；`env=SANDBOX` 且全部通过时写 `sandbox_verified_at=now`（`service.go:700` 的 `sandboxPassed := env=="SANDBOX" && allOK`），**其语义是「沙箱配置自检通过」而非「沙箱联调通过」**；而生产启用闸门只看这一位（`service.go:622`），故自检绿可在零外呼的情况下解锁生产收款——这是评审 D4 留下的未闭合风险，页面与文档在补真实探测之前都不得把该位称作联调结论（落码项见《接口覆盖与补全计划》PRE-35）；写审计 `PAYMENT_CHANNEL_VALIDATE`（`detail` 只记 `env`、`ok`、失败项 key，不记值） |

> **上线就绪清单（未决事项全部可视化闭环，2026-12-26 用户要求）**：原文档层未决的「真实商户参数、回调域名、产品形态（JSAPI/WAP/PAGE 是否启用）、沙箱联调时间」全部收敛到 `/payment-channels` 页「上线就绪清单」：逐项展示 商户资质（商户号/AppID）→ 回调地址与域名 → 产品形态 `tradeTypes`（微信 APP/JSAPI/MINI、支付宝 APP/WAP/PAGE 按业务勾选）→ 密钥与证书 → 配置自检 → 沙箱联调（`sandboxVerifiedAt`）→ 生产启用；未就绪时生产启用被服务端拒绝。真实商户参数未提供时生产保持未启用、沙箱联调显示「未开始」，不阻塞其他模块落码；参数到位后在页面录入并完成自检即可上线。产品形态以勾选结果为准，未勾选的形态不参与下单/预下单。

**支付与回调**

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/app/orders/:id/payments` | `role:customer`（订单归属校验） | 委托人端发起支付：`{ channel: WECHAT\|ALIPAY, tradeType: APP }`；校验订单可支付（`UNPAID`/`PENDING_PAY`，否则 `42002`）、渠道启用（`45001`）、无进行中成功支付（`45003`）；创建 `payment_orders`（`out_trade_no` 唯一）→ 调渠道统一下单 → 返回 `{ paymentOrderId, outTradeNo, channel, tradeType, env, amountCents, paymentParams }`；`Idempotency-Key` 必填 |
| POST | `/api/v1/webhooks/wechat-pay` | 公开（强制验签） | 微信支付 APIv3 结果通知：验签 + AES-GCM 解密 → `webhook_events`（`event_key` 幂等）→ `payment_txns`（`transaction_id` 唯一）→ 金额一致且订单可支付时事务更新支付单 `SUCCESS`、订单 `PAID`、`order_status_logs`（`SYSTEM`/`sys.pay`）、账本 `PAYMENT_RECEIVED`、审计（`audit_logs`，`actor_type=SYSTEM`/`actor_id=sys.pay`）；**Outbox 表/中继已落码（B9），但回调事务内尚未写 `outbox_events`**（见 §4 表前注与 PRE-32）；验签后校验报文 `timestamp`（±5 分钟，缺失/超窗 `400`+`45007`）；金额不一致/重复/非法状态只留痕不改单；验签失败 `400`+`45007` |
| POST | `/api/v1/webhooks/alipay` | 公开（强制验签） | 支付宝异步通知（form 参数 RSA2 验签）：同上口径，返回 `success`/`failure`；退款通知同入口按 `notify_type`/`refund_fee` 处理 |

**退款与对账**

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/admin/orders/:id/refund` | `finance` | **已实现（`96337ad`，`payment/interfaces/handler.go:28`；M2 的已付上限条件更新与 M3 的县区门禁随 `dd2a056` 入库）** 发起退款：`{ amountCents, reason }`；校验订单已支付且未完成（`COMPLETED` 及之后状态走事故扣减/售后流程，否则 `42001`）、可退金额（已付−已退，超额 `422`+`45005`）；创建 `refund_orders` → 调渠道退款 → 成功后更新订单 `refunded_cents/payment_status`、写 `ledger_entries`（`REFUND` 冲正）与审计 `REFUND_APPROVE`；**县区数据范围**：非 `platform_admin` 只能退本县区订单（订单 `county_id` 与会话解析出的 scope 不符 `403`+`40300`，且在任何写库动作之前拒绝，2026-12-27 评审 M3）；已付上限由单条条件更新 `... AND refunded_cents + ? <= paid_cents` + 受影响行数判定保证，并发超额的第二笔得 `422`+`45005` 并把退款单置 `FAILED`（2026-12-27 评审 M2）；`Idempotency-Key` 必填 |
| GET | `/api/v1/admin/refunds?status=&orderId=&cursor=&limit=` | `ops_read` | **已实现（`96337ad`，`handler.go:29`）** 退款列表（按会话县区范围过滤，`platform_admin` 才能全量，2026-12-27 评审 M3）：`items[]`：`{ id, refundNo, orderId, orderNo, channel, amountCents, reason, status, refundId, refundedAt, createdAt }` |
| GET | `/api/v1/admin/refunds/:id` | `ops_read` | **已实现（`96337ad`，`handler.go:30`）** 退款详情（同样按会话县区范围过滤，跨县与不存在同为 `404`+`40400`） |
| GET | `/api/v1/admin/payments/reconciliation?date=&channel=&from=&to=&cursor=&limit=` | `ops_read` | **已实现（`96337ad`，`handler.go:31`）** 日终对账结果列表（**仅 `platform_admin`**：`payment_reconciliation` 是渠道×环境×账单日的平台级唯一行、无县区维度，县区-bound 身份 `403`+`40300`，2026-12-27 评审 M3）：`items[]`：`{ id, channel, env, billDate, status(BALANCED/DIFF/REFUND_IN_TRANSIT/FAILED), channelTotalCents, platformReceivedCents, refundInTransitCents, diffCents, diffCount, summary, createdAt }`；`date` 精确某日，或 `from`/`to` 区间（默认近 30 天） |
| GET | `/api/v1/admin/payments/reconciliation/:id` | `ops_read` | **已实现（`96337ad`，`handler.go:32`）** 对账明细（`platform_admin` 限定同列表）：`summary.diffs[]`（`{ type, outTradeNo, transactionId, localCents, channelCents, note }`） |
| POST | `/api/v1/admin/payments/reconciliation/run` | `finance` | **已实现（`96337ad`，`handler.go:33`；账单来源是渠道账单或 Mock/沙箱适配器，真实账单下载未接入）** 手工触发某日对账：`{ billDate: "YYYY-MM-DD", channel?: WECHAT\|ALIPAY }`；拉取渠道账单（或 Mock/沙箱适配器）与本地 `payment_txns`/`refund_orders` 比对，生成/覆盖 `payment_reconciliation`（同 `channel+env+bill_date` 唯一）；**仅 `platform_admin`**（会覆盖当日平台级对账行，县区-bound 身份 `403`+`40300`，2026-12-27 评审 M3）；写审计 `RECONCILIATION_RUN`；`Idempotency-Key` 必填 |

- 渠道接入：`internal/modules/payment` 已落码运营端渠道配置/自检、APP 下单、回调、退款与日终对账；**当前内置的是沙箱/模拟支付提供方**（下单返回 `paymentParams.provider = "sandbox-mock"`；回调验签为 HMAC-SHA256，请求头 `X-GC-Signature`，密钥来自 `GC_PAYMENT_WEBHOOK_SECRET`，与 `GC_PAYMENT_ENC_KEY`、`GC_JWT_SECRET` 同为互不相干的密钥域，非 dev 缺变量即拒启动（2026-12-27 评审 M1 起，旧的 dev 派生实现已删除）；真实微信 APIv3 / 支付宝 RSA2 SDK 适配器与真实商户联调尚未接入，接入时替换提供方实现、不改接口契约）。真实商户参数未具备时以 Mock/沙箱完成契约与页面闭环，真实联调未执行前如实标注。
- 安全红线：密钥只来自环境变量/加密表；日志、审计、响应、迁移、种子均不得出现密钥明文；读取只返回掩码；`payment_channel_configs` 缓存按 `(channel, env)` 失效热更新。
- 页面口径：`/payment-channels` 页面**只在工作树、未入库**（截至 `dd2a056` 整目录 `apps/admin-web/src/pages/payment/` 仍是未跟踪状态，含 `paymentModel.ts` 里同一批演示商户参数的副本，登记 PRE-33），当前走 localStorage 本地预览；后端 13 条路由已在 HEAD，「切真实接口 + 移除本地预览提示」是 web 棒的收口项，不是后端缺口。`/settlements` 的「日终对账」tab 读上述对账接口。

### 2.8 系统

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 进程存活（不走 `/api/v1`） |
| GET | `/readyz` | PostgreSQL / Redis / RustFS 就绪检查 |
| GET | `/api/v1/meta/config` | 客户端配置（县区、客服电话、协议版本；可缓存） |

- `GET /api/v1/meta/config` 为公开接口（不鉴权、不过 Casbin），响应头 `Cache-Control: public, max-age=300`；响应 `body`：

```json
{
  "appName": "守伴",
  "contactPhone": "400-000-0000",
  "consentVersion": "consent-2026-12",
  "contractVersion": "contract-2026-12",
  "counties": [{ "id": "01J...", "code": "QINGHE", "name": "青禾县" }],
  "cacheTtlSeconds": 300
}
```

- 数据来源：`app.displayName`、`web.website.contactPhone`、`compliance.consentVersion` / `compliance.contractVersion` 来自 `config/config.yaml`；`counties` 只返回 `status='ACTIVE'` 且 `deleted_at=0` 的县区并按 `code` 排序；`appName` 缺省「守伴」。

---

## 3. 幂等与并发

- 写接口 `Idempotency-Key`：同用户 + 同路由 + 同 key 24h 内返回首次响应；请求体 hash 不同返回 `40900`。
- 支付回调：`transaction_id` 唯一；重复回调直接 ACK；订单状态迁移在事务内、带状态检查。
- 接单/派单：`order_assignments` 乐观锁（`UPDATE ... WHERE status='OFFERED'` 影响行数=1）；失败返回 `409` 或 `43002`。
- 订单更新：`version` 乐观锁；冲突返回 `40900`，客户端重试拉取最新状态。
- 取消/退款：`refund_orders.refund_no` 唯一；退款金额以服务端试算为准。

---

## 4. 回调（Webhook）

> **下表「→ Outbox」一步：表与中继已落码（2026-12-27 B9**——`outbox_events` 随 `000001_init.up.sql` 建出、`internal/shared/integration/outbox/` 提供 `EnqueueTx`/`GormStore.Relay`/`RelayService`，`cmd/worker` 30s 轮询中继并清理 30 天 PUBLISHED；`processed_events` 未建表、无下游消费者，handler 为 no-op 以「标记已发布」落地）；当前支付回调事务内**尚未写 `outbox_events`**，实际一致性仍由「同事务写业务表 + 状态日志」与 `shared/kernel/idem` 幂等保证，登记 PRE-32。

| 回调 | 验签 | 处理顺序 |
|---|---|---|
| 微信支付 | 平台证书验签 + 解密 | 验签 → 原始报文落 `payment_txns`（唯一 transaction_id）→ 幂等检查 → 事务更新支付/订单/Outbox → ACK |
| 支付宝 | RSA2 验签（支付宝公钥） | 验签 → 原始报文落 `webhook_events`/`payment_txns`（唯一 transaction_id/out_trade_no）→ 幂等检查 → 事务更新支付/订单/Outbox → 返回 `success`/`failure` |
| 退款 | 微信同平台证书验签、支付宝同 RSA2 验签 | 落库 → 幂等 → 更新退款单/订单/账本 → Outbox → ACK |
| 电子签 | 供应商签名校验 | 落库 → 更新 `contract_instances` → Outbox → ACK |
| 保险 | 供应商签名/密钥 | 落库 → 更新 `insurance_policies` → ACK |

回调返回体按供应商要求；内部统一记 `webhook_events`（或 `payment_txns`）便于重放与对账。

---

## 5. 错误码补充约定

- 新错误码先改《工程规范与约定》§3.3 与 `packages/ts/contracts/src/index.ts` 的 `ERROR_CODES`（2026-12-26 按现盘更正：原写 `envelope.ts` 在仓库中不存在；2026-12-27 撤掉易漂移的行区间，当日读数为基码头 `:14-39`、`43011` 在 `:40`、本批新增 15 枚在 `:41-55`），再在 Go 中定义常量（`internal/shared/kernel/errs/errs.go` 的 `const` 块，当日读数为基码头 `:12-41`、新增 `:44-64`）；三处必须一致——含中文兜底文案 `ERROR_FALLBACK_MESSAGES`（当日读数 `index.ts:58-101`）。
- 业务错误码段：`42xxx` 订单/交易、`43xxx` 履约/派单/资质、`44xxx` 合规/合同/同意；`40xxx` 通用协议错误。
- 错误 `message` 面向用户；内部细节只进日志/`requestId` 关联。

---

## 6. OpenAPI 与契约同步

- Go 服务端（仓库根 module）暴露 `/openapi.json`（后续用 `swaggo` 或手写 OpenAPI 3.1）；CI 校验 DTO 与 `packages/ts/contracts` 的字段集合一致（golden JSON 测试）。
- 本文档是接口评审入口；实际实现以 OpenAPI 与 `contracts` 为机器可读契约。
- 破坏性变更走 `/api/v2`；`/api/v1` 只做兼容新增（新增可选字段、新增枚举值须评审消费端兼容性）。
