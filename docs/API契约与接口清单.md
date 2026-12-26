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
| `role:platform_admin` | `/api/v1/admin/*` · `*`（含 `staff-users` 管理） | 平台管理员/超管；继承 `county_manager`；`staff-users` 仅超管可管理 |
| `role:county_manager` | 继承 `dispatcher`/`finance`/`customer_service` + 陪护员审核、暂停、价目表创建/发布、合作方/证照登记、强制完成 | 县站负责人 |
| `role:dispatcher` | `GET /api/v1/admin/orders`、`/orders/:id`；`POST /orders/:id/assign`、`/reassign`、`/incidents`；`GET /caregivers`、`/caregivers/:id`、`/compliance/expiring`、`/dashboard/overview` | 运营调度（运营后台 / ops-android） |
| `role:finance` | `GET /settlements`、`/payments/reconciliation`、`/orders*`（只读）；`POST /orders/:id/refund`、`/settlements/batches`、`/settlements/batches/:id/confirm-paid` | 财务 |
| `role:customer_service` | 继承 `ops_read` + `POST /orders/:id/incidents` | 客服（运营后台 / ops-android） |
| `role:ops_read` | 各 `/api/v1/admin/*` 列表/详情 `GET` + `GET /api/v1/admin/me` + `POST /api/v1/admin/auth/logout`、`POST /api/v1/admin/auth/password/change` | 只读底座角色（不单列为登录身份） |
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
| POST | `/api/v1/admin/auth/logout` | 吊销 refresh token（body `{ refreshToken }`，需 Bearer access） | P1 |
| GET | `/api/v1/{mini\|app}/me` | 当前用户信息、默认县区；`/app/me` 需 Bearer access（`aud=app`、Casbin `role:customer`），当前返回 `{ id, name, phoneMasked, emailMasked, relationLabel, cityLine, countyId, countyName, defaultHospitalName, avatarText }` | P1 |
| GET | `/api/v1/caregiver/me/eligibility` | 是否可接单、缺哪些资质、保险是否有效 | P1 |

**客户端已调用/已定义但后端尚未实现（2026-12-26 登记，待补全；现状与排期见《接口覆盖与补全计划.md》。2026-12-26 接单端 A/B 段后，下表三行 `caregiver/auth/{sms/send,sms/verify,refresh}` 已落码、状态列已按现盘改写，其余行仍未实现或路径待定稿）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| POST | `/api/v1/caregiver/auth/sms/send` | 接单端发送短信验证码（`CaregiverApi.sendSmsCode` 已调用） | **已实现**（2026-12-26 接单端 A 段落码，口径见 §2.6） |
| POST | `/api/v1/caregiver/auth/sms/verify` | 接单端短信验证码登录（`CaregiverApi.verifySms` 已调用） | **已实现**（同上；无接单档案走 `20001`/401） |
| POST | `/api/v1/caregiver/auth/refresh` | 接单端刷新 token（`CaregiverApi.refresh` 已调用；本端会话口径已随 A 段落码定为陪护员主体，见 §2.6「A 段已落码端点」） | **已实现**（2026-12-26 接单端 A 段落码） |
| POST | `/api/v1/caregiver/auth/password/login`（拟用路径，待定稿） | 接单端密码登录（远程当前返回 `50100`） | 未实现 |
| POST | `/api/v1/caregiver/auth/activate`（拟用路径，待定稿） | 接单端激活账号（远程当前返回 `50100`） | 未实现 |
| POST | `/api/v1/caregiver/auth/password/reset`（拟用路径，待定稿） | 接单端找回密码（远程当前返回 `50100`） | 未实现 |

**运营后台（`/api/v1/admin/auth/*`，管理身份 `STAFF`，本迭代完整实现）**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/auth/captcha` | 获取图形验证码：`{ captchaId, imageDataUrl, expiresAt }`（Redis TTL 2 分钟，一次性消费） |
| POST | `/api/v1/admin/auth/login` | 账号或邮箱登录：`{ username, password, captchaId, captchaCode }`（`username` 字段可填后台账号或员工邮箱，二选一）→ `200`：`{ mfaRequired:true, mfaBindRequired, mfaToken, expiresAt, mfaSecret?, otpauthUri? }`（未绑 MFA 时返回绑定密钥；失败返回 `20001`/`20002`/`20003`/`20004`）。入参 trim 后转小写：含 `@` 按邮箱格式校验（格式错 `42200`，最长 128）并按 `staff_users.email` 查找；否则按 `username` 查找；账号不存在或密码错误统一 `20001`（不暴露账号是否存在）；锁定、停用、图形验证码与 MFA 口径不变 |
| POST | `/api/v1/admin/auth/mfa/verify` | 两步验证：`{ mfaToken, code }` → `{ accessToken, refreshToken, accessExpiresAt, refreshExpiresAt, mustChangePassword, user }`；`mfaBindRequired=true` 时首验即绑定 TOTP；`mfaToken` 一次性消费，同一动态码（时间步）不可重放；同一 `mfaToken` 连续 5 次动态码错误即作废（`20005`/`20006`） |
| POST | `/api/v1/admin/auth/password/change` | 已登录修改密码：`{ oldPassword, newPassword }`（Bearer access；`mustChangePassword=true` 时仅允许本接口 / `me` / `logout` / `refresh`）→ 清除 `must_change_password` 并吊销其他 refresh token（`20010`/`20001`） |
| POST | `/api/v1/admin/auth/password/forgot/send` | 找回密码第 1 步：`{ username }`（可填后台账号或员工邮箱）→ `{ maskedPhone, sent:true, devCode? }`（向绑定手机发短信验证码；`devCode` 仅 `env=dev` 返回，生产不返回；`20009` 频控） |
| POST | `/api/v1/admin/auth/password/forgot/verify` | 第 2 步：`{ username, code }`（`username` 同第 1 步填账号或邮箱，须与第 1 步解析到同一员工）→ `{ resetToken, expiresAt }`（`20008` 验证码错误；同一短信验证码连续 5 次错误即作废，需重新发送） |
| POST | `/api/v1/admin/auth/password/forgot/reset` | 第 3 步：`{ resetToken, newPassword }` → `{ reset:true }`；`resetToken` 10 分钟有效且一次性消费；重置密码、清除锁定与失败计数、吊销全部 refresh token（`20012`/`20010`） |
| GET | `/api/v1/admin/me` | 当前员工：`id`、`username`、`email`、`name`、`actorType=STAFF`、`roleCode`、管理身份名、`countyId`、`mfaEnabled`、`mustChangePassword` |

- 认证流程：员工先用「账号或邮箱 + 密码 + 图形验证码」换取 5 分钟有效、一次性消费的 MFA 挑战令牌（`mfaToken`，`aud=admin-mfa`，不可访问业务接口）；首次登录或未绑定时返回 TOTP 绑定密钥（Base32）与 `otpauth://` URI，登录页同时提供「扫码添加」（二维码内容即 `otpauth://` URI）与「手动输入密钥」两种方式，用户输入 6 位动态码完成绑定并登录；已绑定直接输入 6 位动态码登录。同一 `mfaToken` 连续 5 次动态码错误即作废，需重新输入密码登录；每个 TOTP 时间步成功使用后即在 90 秒内拒绝重复提交。
- 连续 5 次密码错误锁定 15 分钟（`20003`）；`must_change_password=true`（如初始化创建的首个超管）登录后访问业务接口返回 `403` + `20011`。
- `refreshToken` 仅存哈希（`refresh_tokens` 表），刷新即轮换（旧 token 原子吊销、记录 `replacedById`；轮换竞争失败或已轮换 token 被重放时吊销该主体全部 refresh token）；登出、改密、重置密码吊销相应会话。
- 缺口登记：接单端认证（`/caregiver/auth/*`）、委托人短信/密码认证与业务端点、支付渠道配置等**已登记但后端未实现**的端点，逐项在《接口覆盖与补全计划.md》§2 台账与 §3 文档漂移清单中列明；未登记状态前不落码。
- 验证码与密钥：图形验证码 Redis TTL 2 分钟、一次性消费；短信验证码 TTL 5 分钟、60 秒重发间隔、连续 5 次错误作废；MFA 为 TOTP（SHA-1、30 秒步长、±1 窗口，成功后按时间步防重放）；`mfa_token` / `reset_token` 为一次性短期凭证（分别 5 / 10 分钟，Redis 记录 `jti` 消费状态）；`mfa_secret_enc` 用 AES-256-GCM 加密（开发期密钥由 `GC_JWT_SECRET` 域分离派生，生产可注入 `GC_MFA_ENC_KEY`）；密码用 bcrypt 哈希；`staff_users.phone_enc`/`mfa_secret_enc` 解密密钥同源。

### 2.2 目录与报价（小程序 / 后台）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/mini/catalog/counties` | 已开通县区列表 |
| GET | `/api/v1/mini/catalog/hospitals?countyId=` | 县域合作医院与准入状态 |
| GET | `/api/v1/mini/catalog/skus?countyId=` | 可售 SKU、挂牌价、包含/不包含服务、合规提示 |
| POST | `/api/v1/mini/quotes` | 服务端报价：`{ countyId, skuCode, quantity?, scheduledStartAt, isHoliday?, isNightEmergency?, transportFeeCents? }` → `lines[]`、`totalCents`、`quoteId`、`expiresAt` |
| GET | `/api/v1/admin/price-books?countyId=` | 价目表版本列表 |
| POST | `/api/v1/admin/price-books` | 新建草稿版本 |
| POST | `/api/v1/admin/price-books/:id/publish` | 发布（高敏操作：二次确认 + 审计） |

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
| GET | `/api/v1/mini/patients` | 我的患者档案列表（脱敏） |
| POST | `/api/v1/mini/patients` | 新增患者（姓名、性别、出生年、县区、风险项）；敏感信息单独加密 |
| PATCH | `/api/v1/mini/patients/:id` | 修改基础信息；敏感字段修改需重新授权 |
| POST | `/api/v1/mini/patients/:id/authorize` | 提交授权（关系、范围、电子签名/证据） |
| GET | `/api/v1/mini/compliance/consents/current` | 当前生效的隐私政策、敏感信息、风险告知版本 |
| POST | `/api/v1/mini/compliance/consents` | 记录同意（模板 code + 版本 + 渠道 + 证据） |
| GET | `/api/v1/mini/contracts/preview?skuCode=` | 合同模板预览（含价格、服务边界、禁止项） |
| POST | `/api/v1/mini/contracts/sign` | 签署合同（电子签或手写签名 + 短信存证） |

### 2.4 订单（小程序 / App / 后台）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/mini/orders` | 创建订单（需 `Idempotency-Key`、`consentVersion`、`contractVersion`、患者；服务端重新报价并锁快照） |
| GET | `/api/v1/mini/orders?status=&cursor=&limit=` | 我的订单列表 |
| GET | `/api/v1/mini/orders/:id` | 订单详情（状态时间线、合同、服务记录摘要、可执行操作） |
| POST | `/api/v1/mini/orders/:id/cancel` | 取消并试算退款（`reason`；`Idempotency-Key`） |
| POST | `/api/v1/mini/orders/:id/confirm` | 家属确认完成（`Idempotency-Key`；24h 自动确认由 Worker 执行） |
| POST | `/api/v1/mini/orders/:id/reviews` | 评价（1–5 星 + 文本；敏感词审核） |
| POST | `/api/v1/mini/orders/:id/reschedule` | 改期（重算价格快照或按新版本报价） |

**委托人端（`/api/v1/app/*`，2026-12-26 实现报价与订单核心切片，需 Bearer access `aud=app` + Casbin `role:customer`）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| POST | `/api/v1/app/quotes` | 委托人端服务端报价：`{ countyId, skuCode, quantity?, scheduledStartAt, isHoliday?, isNightEmergency?, transportFeeCents? }` → `{ quoteId, countyId, skuCode, lines[], totalCents, expiresAt }`（与 `/mini/quotes` 同口径，费率见 §2.2；校验失败 `42200`，未发布价目 `40400`） | 已实现（2026-12-26） |
| POST | `/api/v1/app/orders` | 创建订单：**必须带 `Idempotency-Key`**（缺失/超 128 字符 `42200`）；body `{ skuCode, patientId, hospitalName, scheduledStartAt, scheduledEndAt, remark?, consentVersion, contractVersion }`；须已建客户档案（无档案 `40300`「请先完善患者档案后再下单」）；患者须归属当前委托人（不存在/他人患者统一 `40400`「就诊人不存在」）；`hospitalName` 必填 ≤128 字、`scheduledEndAt > scheduledStartAt`、`remark` ≤255 字、`consentVersion`/`contractVersion` 必须等于当前配置版本；服务端按已发布价目重算 `totalCents`（数量 1），初始状态 `PENDING_PAY` / 支付 `UNPAID`；`orderNo = GC + yyMMdd(CST) + 4 位当日序号`；事务内写 `orders`、`order_items`、`order_patient_snapshots`（姓名脱敏如 `李**`）、`order_price_snapshots`、`order_status_logs`（`DRAFT→PENDING_PAY`，`CUSTOMER`，渠道 `app`，reason「提交订单」）；返回 `{ order: CustomerOrder }` | 已实现（2026-12-26） |
| GET | `/api/v1/app/orders?status=&cursor=&limit=` | 我的订单列表：`{ items, nextCursor, hasMore }`；`status` 非法 `42200`；`limit` 默认 20、最大 100；未建客户档案返回空列表；`items` 为 `CustomerOrder`（与客户端 `Models.kt` 对齐） | 已实现（2026-12-26） |
| GET | `/api/v1/app/orders/:id` | 订单详情（`CustomerOrder`：脱敏就诊人快照、排班日期/时段标签、陪护员信息与统计/脱敏电话、签到时间与距离、时间线、评价等）；非本人或不存在统一 `40400` | 已实现（2026-12-26） |
| POST | `/api/v1/app/orders/:id/confirm` | 家属确认完成：**必须带 `Idempotency-Key`**；仅 `PENDING_CONFIRM → COMPLETED`（其他状态 `42001`，HTTP 422，`body` 含 `{ currentStatus, allowedStatus }`）；写 `checkout_at`（为空则 now）、`CUSTOMER` 状态日志（reason「家属确认完成」）、乐观锁 version；返回 `{ order: CustomerOrder }`；24h 自动确认由 Worker 后续执行 | 已实现（2026-12-26） |
| POST | `/api/v1/app/orders/:id/reviews` | 评价：仅 `COMPLETED` 订单（否则 `42001`）；body `{ stars, tags?, text? }`，`stars` 1–5、标签去空 trim 后单个 ≤16 字、`text` ≤500 字（非法 `42200`）；每单仅一次（重复 `40900`「该订单已评价」）；写 `orders.review_stars/review_text/review_tags` 并 bump version；返回 `{ order: CustomerOrder }`；敏感词审核后续接入 | 已实现（2026-12-26） |
| POST | `/api/v1/app/orders/:id/cancel`（拟，客户端远程仓库暂未接） | 取消并试算退款（`reason`；`Idempotency-Key`） | 未实现 |
| POST | `/api/v1/app/orders/:id/payments`（拟） | 委托人端 APP 支付参数（见 §2.5） | 未实现 |

- `Idempotency-Key` 语义（创建/确认共用）：同用户 + 同路由 + 同 key 24 小时内重放首次成功响应的原始 JSON；请求体哈希不同 `40900`；首次请求仍在处理时重试 `40900`；业务失败释放预留记录允许重试；过期记录清理后重建。幂等记录落 `idempotency_keys` 表（见《数据库设计.md》）。
- `CustomerOrder` 字段映射（对齐 `packages/android/data/.../Models.kt`）：`patientName` 为脱敏快照姓名（如 `李**`）、`patientGender` 中文化（女/男）、`patientAge` = CST 当前年 − 出生年、`patientRelation` 缺省「家属」；`scheduledDateLabel` 为 CST `MM-DD`，`scheduledSlotLabel` 为 `上午|下午 HH:mm–HH:mm`；`category` 缺省 `ESCORT`，`campus` 缺省「门诊楼」，`contractVersion` 缺省 `v2026-12`；有有效邀约/指派（`OFFERED`/`ACCEPTED`）时输出 `caregiverId/caregiverName/caregiverTitle`（`CARE`→护理员，否则陪诊员）、`caregiverStats`（`服务 N 单 · 评分 X.X`，评分为 `rating/10`）、`caregiverPhoneMasked`（解密后脱敏）；`checkinAt/checkinDistanceM` 仅实际签到后输出；`reviewStars/reviewText` 有值才输出；`timeline` 由 `order_status_logs` 映射（CST `HH:mm`、中文状态标题、`desc=reason`，最后一条未终态时 `current=true`）；`caregiverTags/timeline/photos/reviewTags` 保持数组（缺省空数组）；交接单/照片/任务明细暂不输出。
- 委托人端其余能力缺口（家人档案、同意/合同、通知、异议、发票、售后、取消、支付等）见《接口覆盖与补全计划.md》§2.3；`/app/*` 下未登记端点一律以该台账为准补齐文档后再落码。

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
- 事故建单 `POST /api/v1/admin/orders/:id/incidents`（本迭代最小实现）：body `{ type, level, description }`（Android 传中文标签，如 `type="身体不适"`、`level="较大 · 值班负责人牵头"`）；`type` 必填、trim 后最多 32 字，`level` 必填、trim 后最多 16 字，`description` trim 后至少 5 字、最多 1000 字（不合法 `422` + `42200`，`body.fields` 指出字段）；须对该订单有县区 DataScope（不存在 `404` + `40400`，越权 `403` + `40300`）。写 `incidents`（`reporter_id=当前员工`、`severity=level`、`status=OPEN`）与审计（action `ORDER_INCIDENT`、resource `order`）；返回 `{ id, orderId, orderNo, type, level, description, frozenCents, createdAt }`，其中 `frozenCents = totalCents * 3 / 4`（陪护员应得暂估冻结口径，支付/结算账本落地后以账本为准；本接口暂不改订单状态）。工单列表/详情/处理/结案解冻随事故模块后续补齐。
- 上岗资格硬校验（本迭代已实现）：陪护员存在、未删除、`status=ACTIVE`、与订单同县区，且 `caregiver_credentials` 中 `verified=true` 且未过期的 `HEALTH_CERT`、`TRAINING_PASS`、`INSURANCE`（SKU `requires_care_aide=true` 时追加 `CARE_AIDE_LEVEL`）；暂停/拉黑按非 `ACTIVE` 处理。`24h 班后休息 ≥ 8h` 与医院准入协议校验依赖排班/医院表，尚未建表；落地后在 `caregiver` 模块补齐（未通过同样返回 `43001`）。

### 2.5 支付与退款（小程序 / 后台 / 回调）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/mini/orders/:id/payments` | 发起支付（`Idempotency-Key`）→ 返回微信小程序支付参数；陪诊全额、陪护首日/定金 |
| GET | `/api/v1/mini/orders/:id/payments` | 支付状态 |
| POST | `/api/v1/mini/orders/:id/invoices` | 申请开票（P2） |
| POST | `/api/v1/app/orders/:id/payments`（拟） | 委托人 Android 端发起支付（`Idempotency-Key`）→ 返回对应渠道 APP 支付拉起参数（微信/支付宝按渠道配置） |
| GET | `/api/v1/app/orders/:id/payments`（拟） | 委托人端支付状态查询 |
| POST | `/api/v1/webhooks/wechat-pay` | 微信支付回调：验签 → 落库 → 幂等 → 返回成功；订单状态变更异步/事务内完成 |
| POST | `/api/v1/webhooks/alipay`（2026-12-26 补登记） | 支付宝异步通知（`notify_url`）：form 参数 RSA2 验签 → 落库 → 幂等 → 返回 `success`/`failure`；支付与退款通知处理口径实施前定稿 |
| POST | `/api/v1/webhooks/refund` | 退款回调（如与支付回调分开） |
| GET | `/api/v1/admin/payments/reconciliation?date=` | 日终对账结果（只读） |
| GET | `/api/v1/admin/refunds?cursor=&limit=`（拟） | 退款单列表（后台退款记录/状态查询） |
| GET | `/api/v1/admin/refunds/:id`（拟） | 退款单详情（关联订单、渠道退款单号、回调流水） |

**运营端支付渠道可视化配置（2026-12-26 补登记，方案定稿、待实施；详见《接口覆盖与补全计划.md》§4）**

| 方法 | 路径 | 说明 | 后端状态 |
|---|---|---|---|
| GET | `/api/v1/admin/payment-channels` | 支付渠道配置列表（微信支付/支付宝；按 `channel`、`env` 展示启用状态、商户号、AppID、回调地址、密钥已配置标记与最近修改人；**不返回密钥明文/密文**） | 未实现 |
| GET | `/api/v1/admin/payment-channels/:channel?env=` | 渠道配置详情（密钥字段仅返回 `configured` 与掩码） | 未实现 |
| PUT | `/api/v1/admin/payment-channels/:channel` | 保存渠道配置（`env`、`enabled`、`merchantId`、`appId`、`certSerialNo`、`notifyUrl` 及密钥字段；密钥加密落库，空值表示保持原值；写审计且 `detail` 不记密钥；`Idempotency-Key`） | 未实现 |
| POST | `/api/v1/admin/payment-channels/:channel/validate` | 配置自检（证书/密钥匹配或沙箱探测；只返回检查项结果） | 未实现 |

> 支付 key 由运营端可视化配置、加密落库（AES-256-GCM，主密钥来自 `GC_PAYMENT_ENC_KEY` 环境变量），不写 `config/config.yaml`、不入代码/日志/响应；权限、表结构、适配器与回调设计见《接口覆盖与补全计划.md》§4。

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
| POST | `/api/v1/caregiver/orders/:id/incidents` | 异常上报/SOS（类型、描述、照片）（**已实现**，2026-12-26 B 段；复用后台 `ORDER_INCIDENT` 同一生产者，照片待 C 段） |
| POST | `/api/v1/caregiver/orders/:id/locations` | 批量位置点（`points:[{lat,lng,atMs,accuracyM}]`）（**已实现**，2026-12-26 B 段；采集窗口与保留期由服务端硬校验） |
| POST | `/api/v1/caregiver/files/presign` | 申请 RustFS 预签名上传（`purpose`, `contentType`, `sizeBytes`）→ `uploadUrl`, `fileId`, `objectKey`（**已实现**，2026-12-26 C 段；口径见下方「C 段已落码端点」） |
| POST | `/api/v1/caregiver/files/complete` | 确认上传完成（`fileId`, `sizeBytes`）（**已实现**，2026-12-26 C 段） |
| GET | `/api/v1/caregiver/earnings?period=` | 收益与结算单（ACCRUED/FROZEN/SETTLED）（**已实现 ACCRUED/FROZEN 两态**，2026-12-26 C 段；`SETTLED` 属结算切片，服务端不产出，见下方「C 段已落码端点」） |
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
| `restHoursSinceLast24hShift` / `restHoursRequired` | **否** | 依赖排班/班次时长，`caregiver_availability` 未建表（§5.0 PRE-3；本文 §2.5:276 同一结论） |
| `hospitalAdmissionValid` / `hospitalName` | **否** | 依赖 `hospital_access_agreements`（已设计、未建表） |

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
| POST | `/api/v1/caregiver/orders/:id/incidents` | `{type, level, description, sos?}` | `IncidentTicket`（`{id, orderId, orderNo, type, level, description, frozenCents, createdAt}`） | `42200`(422) 类型/级别必填、描述 5–1000 字（同后台 `incidents` 校验）；`40400`(404) 订单不属于你 |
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

- `incidents` 不新建实现：接单端只补归属校验，其余走后台 `POST /admin/orders/:id/incidents` 同一生产者（`IncidentService.report`），因此同一校验、同一 `incidents` 行、同一 `ORDER_INCIDENT` 审计、同一 `frozenCents = totalCents*3/4` 暂估口径；`actor_type=CAREGIVER`、`channel=caregiver` 是唯一差异。`sos` 写 `incidents.sos` 列并进审计 detail（000007 新增列）。按 PRE-7 只落「记录 + 冻结标记」，不触碰结算表（结算未建）。上报不改变订单状态。
- 定位窗口由服务端从履约记录推导：下界＝签到时刻（含 2 分钟设备时钟容差）与「现在 − 90 天」取较大者，上界＝交接单提交时刻，未提交则为「现在 + 2 分钟」。窗口外的点位整批拒绝（`42200`，字段名形如 `points[1].recordedAt`）且**不入库**；`recorded_at` 存客户端采样时刻，`received_at` 由服务端盖。
- 90 天保留期与《数据库设计》§5 一致：入口即拒早于 `now-90d` 的采样点，避免清理任务再解释边界。单批上限 200 点（`domain.MaxLocationBatch`）。

**`CaregiverTask` 履约字段（B 段起生效）**

- `tasks[]`、`note`、`handoverNote`、`notifyWay`、`handoverSubmitted`、`checkinAt`、`checkinDistanceM`、`distanceM` 自签到起由 `service_records` 真实供给；未签到时保持 A 段空值口径（`tasks=[]`、`handoverSubmitted=false`）。
- `tasks[].doneAtLabel` 是服务端东八区 `HH:mm` 文案（客户端无格式化器），与 `timeline` 同源。
- `platformFeeCents` 仍恒为 `0`（裁决①）：仓内无平台抽成权威源，接单端不声称到手金额，定稿归结算切片。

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

装配点统一在 `internal/bootstrap/app.go:243-245`（`caregiver` 组内，链上已有 `Auth(aud=caregiver)` → `Casbin(role:caregiver)`；`config/casbin/policy.csv` 的 `p, role:caregiver, *, /api/v1/caregiver/*, *` 已覆盖本批全部路径，**无策略改动**）。

| 方法 路径 | 路由注册 | 服务层 | 成功响应 / 失败码 |
|---|---|---|---|
| `POST /api/v1/caregiver/files/presign` | `internal/modules/platform/interfaces/handler.go:22` | `FileService.Presign`（`platform/application/file_service.go:192`） | `{fileId, uploadUrl, objectKey, method:"PUT", expiresAt, maxSizeBytes, requiredContentType}`；`42200`（purpose 非白名单 / 非图片 MIME / `sizeBytes≤0` 或超限）、`40100`（非接单端通道）、`50000`（对象存储不可用） |
| `POST /api/v1/caregiver/files/complete` | `handler.go:23` | `FileService.Complete`（`file_service.go:257`） | 见下方 `FileDTO`；`40400`（无此行或行属他人，两形制同文案）、`40900`（对象尚未上传完 / 行已终态）、`42200`（大小或类型与桶内实测不符 → 终态 `REJECTED`）、`40900`（超预签名时限 → 终态 `EXPIRED`）、`50000`（存储故障，行保持 `PENDING` 可重试） |
| `GET /api/v1/caregiver/credentials` | `internal/modules/caregiver/interfaces/handler.go:77` | `CredentialService.List`（`caregiver/application/credentials.go:128`） | `[{id, type, title, detail, statusLabel, status, valid, expiresOn?, submittedAt, fileId?}]`，`status` ∈ `PENDING_REVIEW`/`VERIFIED`/`EXPIRED`；空集为 `[]` |
| `POST /api/v1/caregiver/credentials` | `handler.go:78` | `CredentialService.Submit`（`credentials.go:179`） | `{message}`（必含「待…审核」字样）；`42200`（自带 `verified`/`verifiedAt`/`verifiedBy` 任一字段、`type` 不在词表、缺 `fileId`、`note` 超 500 字、照片未按提交时的资质类型绑定）、`40100`（无陪护员档案）、`40400`（`fileId` 未通过服务端核验）、`40900`（唯一索引兜底） |
| `GET /api/v1/caregiver/earnings?period=YYYY-MM` | `internal/modules/order/interfaces/caregiver_earnings_handler.go:22` | `CaregiverEarningService.List`（`order/application/caregiver_earnings.go:114`） | `[{id, orderNo, title, dateLabel, status, amountCents, orderPaidCents, platformFeeCents, settleableOn?, paidOnLabel?, note?, timeline[]}]`，`status` ∈ `ACCRUED`/`FROZEN`；`period` 形制不符 → `42200`；缺省为全量近 100 条（`earningsLimit`） |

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

- 行集＝「该陪护员已提交服务记录（`submitted_at>0`）且订单处于 `COMPLETED`/`AFTER_SALES`」，即履约完成后的计提；金额字段直取 `order_items` 快照（`amount_cents` / `paid_cents` / `refunded_cents`），**不新建结算表依赖**（裁决①）。
- `platformFeeCents` 恒为 `0` 且不宣称到手金额：仓内无平台抽成权威源（`grep` `migrations/*.sql` 与 `config/config.yaml` 的费率/分账/结算列＝0 命中），文案统一称「计提基数」，`note` 里明说「计提基数按订单服务项快照，未扣平台服务费（抽成口径未在仓内定稿）；结算批次与打款回单属结算切片，尚未开放」。
- 状态只有 `ACCRUED`（计提）与 `FROZEN`（该订单存在 `OPEN` 异常/投诉建单时冻结计提）；**没有 `SETTLED`**——结算切片未落码，出现该值即为虚构。`settleableOn`/`paidOnLabel` 因此恒空。
- `timeline` 只输出服务端观测到的步骤（交接单提交 → 计提基数 …（`ACCRUED`）→ 异常建单 · 计提冻结（`FROZEN`）），退款存在时另给一行；无凭证、无打款节点。
- `period` 为东八区自然月（`^\d{4}-(0[1-9]|1[0-2])$`），区间左闭右开，与 §3.6 的窗口约定一致。

**审计动作新增（C 段）**

- 交接单提交新增 `ORDER_HANDOVER` 审计（`actor_type=CAREGIVER`、`actor_id`/`actor_name` 为写入时快照、`resource='order'`、`detail` 带 `recordId`/`notifyWay`/`noteRunes`/`taskDone`/`taskTotal`）；**交接单正文 `note` 不进审计**（含护理细节，只记字长）。同键幂等重放与新键重试被拒时都**不再盖第二枚**审计。登记面见《工程规范与约定》§7.4。
- 该动作与既有 `ORDER_CHECKIN`（签到，含 `result=accepted|refused`）、`ORDER_INCIDENT`、`ORDER_ASSIGN`/`ORDER_REASSIGN`/`ORDER_FORCE_COMPLETE` 同表同列，只是 `action` 取值增加一枚——`audit_logs.action` 无 `CHECK` 约束，旧行不受影响。

> 履约链的 `photoFileId` 仍被拒（文案与原因见上一节），本批打通的是**资质照片**那条上传链；两者的差别是承接列是否已存在。

### 2.7 运营后台：陪护员、合作方、合规、结算

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/caregivers?countyId=&cursor=&limit=` | 陪护员列表（本迭代实现）：按 `created_at DESC, id DESC` 游标分页，`limit` 默认 50、上限 100；响应 `{ items:[{ id, name, countyId, status, rating, completedOrders, credentials:[{ type, verified, expiresAt }] }], nextCursor, hasMore }`；非 `platform_admin` 仅返回本县区（`countyId=` 越权 `403` + `40300`）；`credentials` 含全部已登记证照及有效期，供派单前资格预判（最终以指派时服务端校验为准） |
| GET | `/api/v1/admin/caregivers/:id` | 档案、资质、培训、排班、评分 |
| POST | `/api/v1/admin/caregivers` | 新建陪护员（入驻） |
| POST | `/api/v1/admin/caregivers/:id/verify` | 审核资质（通过/驳回 + 原因；审计） |
| POST | `/api/v1/admin/caregivers/:id/suspend` | 暂停/恢复/拉黑（`reason`） |
| GET | `/api/v1/admin/compliance/expiring?days=30` | 证照/保险到期清单（健康证、护理员证、合作方许可、车辆保险） |
| GET | `/api/v1/admin/partners` / POST `/api/v1/admin/partners` | 合作方（医院/车队/餐饮） |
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

- 账号列表默认按 `created_at DESC, id DESC` 游标分页；`ops_read` 仅作为权限底座，不出现在可选身份列表。
- 系统身份（`system_actors`）不提供 HTTP 管理端点，也不出现在账号列表中；只在 `cmd/bootstrap` 初始化 / 迁移中维护。

**经营概览（运营后台壳）**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/admin/dashboard/overview?countyId=&date=` | 经营概览：`{ countyId, date, staffTotal, staffActive, systemActorCount, caregiversActive, pendingDispatch, inServiceOrders, openIncidents, todayOrders, todayGmvCents, generatedAt }`（全部为数据库实时统计；无数据返回 0） |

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

- 新错误码先改《工程规范与约定》§3.3 与 `packages/ts/contracts/src/index.ts:14-38`（2026-12-26 按现盘更正：原写 `envelope.ts` 在仓库中不存在），再在 Go 中定义常量（`internal/shared/kernel/errs/errs.go:14-40`）；三处必须一致。
- 业务错误码段：`42xxx` 订单/交易、`43xxx` 履约/派单/资质、`44xxx` 合规/合同/同意；`40xxx` 通用协议错误。
- 错误 `message` 面向用户；内部细节只进日志/`requestId` 关联。

---

## 6. OpenAPI 与契约同步

- Go 服务端（仓库根 module）暴露 `/openapi.json`（后续用 `swaggo` 或手写 OpenAPI 3.1）；CI 校验 DTO 与 `packages/ts/contracts` 的字段集合一致（golden JSON 测试）。
- 本文档是接口评审入口；实际实现以 OpenAPI 与 `contracts` 为机器可读契约。
- 破坏性变更走 `/api/v2`；`/api/v1` 只做兼容新增（新增可选字段、新增枚举值须评审消费端兼容性）。
