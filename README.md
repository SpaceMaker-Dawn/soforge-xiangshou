# 守伴 GuardCare

> 软件名称：**守伴**（GuardCare） · 项目名称：**乡守 · 县域就医陪护服务平台**
> 你不在场，我们替你在场。

县域就医陪护服务平台 monorepo：面向在外子女提供陪诊、住院生活照护、合规接送代办与餐点代办，服务可追溯、有保险、边界清晰。

> 状态：**已获授权落码（2026-12-26）**。已完成四批垂直切片：① 认证闭环（Go `health` + `iam` 认证/Casbin/审计/概览 + `cmd/bootstrap` + `apps/admin-web` 登录/MFA/找回密码/改密/概览/账号权限/审计日志）；② 订单工作台与人工派单（`order` 状态机/列表/详情/时间线/指派/改派/强制完成 + `caregiver` 上岗资格校验 + `cmd/seed` 演示数据 + `admin-web` 订单工作台/派单调度真实页面）；③ 安卓 Kotlin 客户端 `apps/customer-android`（委托人端）与 `apps/caregiver-android`（接单端）+ `packages/android/{core,designsystem,data}`，按 `design/client`、`design/caregiver` 美术样式还原，首版走演示模式（`android.demoMode=true`）跑通业务闭环；④ 安卓运营客服端 `apps/ops-android`，按 `design/console/ops.html` 还原登录+MFA、找回密码、待派调度台+指派弹层、订单时间线、值班消息、事故上报、我的与权限范围，远程仓库对接已上线的 `/api/v1/admin/*`。其余业务模块保留路由占位，待后续迭代接入。

## 目录

```
guard-care/
├─ apps/                         # 6 个 UI 工程
│  ├─ customer-android/          # Kotlin + Jetpack Compose · 委托人客户端
│  ├─ caregiver-android/         # Kotlin + Jetpack Compose · 陪护 / 接单端
│  ├─ ops-android/               # Kotlin + Jetpack Compose · 运营 / 客服端
│  ├─ admin-web/                 # React 19 + Vite + TS + soforge-design · 运营后台
│  ├─ website/                   # React 19 + Vite + TS + soforge-design · 官网 / H5 官网
│  └─ miniapp/                   # Taro 4 + React 18 + TS · 微信小程序（独立渠道）
├─ packages/
│  ├─ ts/                        # npm workspaces 共享包 @guard-care/*
│  │  ├─ contracts/              # Zod 契约、DTO、枚举、错误码
│  │  ├─ domain-rules/           # 报价 / 取消 / 超时 / 状态机纯函数
│  │  └─ api-client/             # Envelope 客户端、错误映射
│  └─ android/                   # Gradle 共享模块（core / designsystem / data）
├─ go.mod / go.sum              # Go module（module guard-care；仓库根即 module 根）
├─ cmd/                         # Go 后端进程入口：api、worker、seed（仅 dev/staging）
├─ internal/                    # Go 后端核心：bootstrap、shared、modules（DDD 四层）
├─ migrations/                  # PostgreSQL SQL 迁移
├─ Dockerfile                   # Go 后端镜像构建（compose 的 server/worker 共用）
├─ config/                       # 项目级配置：config.yaml、config.local.yaml、casbin/
├─ gradle/libs.versions.toml     # Android 版本目录（由 config.yaml 的 android.versions 派生）
├─ docker-compose.yml            # 本地依赖编排
├─ .agents/skills/               # 代理协作 skills（前后端/UI/项目管理规则）
├─ docs/                         # 架构文档与工程规范（唯一文档源）
├─ design/                       # .dio 架构图（源）+ .html 预览 + 五端 UI 设计稿（index.html 总览）
├─ package.json  tsconfig.base.json  README.md  .gitignore
```

## 技术口径（已定稿）

- **App 全 Kotlin**：委托人、陪护接单、运营客服三款 Android 应用均使用 Kotlin + Jetpack Compose，共享 `packages/android/{core,designsystem,data}` 与仓库根 `gradle/libs.versions.toml`。
- **Web 全 React + 自研 `soforge-design`**：运营后台与官网 / H5 官网使用 React 全家桶，UI 组件统一来自 `npm i soforge-design`。
- **权限统一 Casbin**：模型/策略在 `config/casbin/`，Go 中间件执行，用户绑定落 `casbin_rule`。
- **配置统一两份 yaml**：项目级配置只在 `config/config.yaml`（基线）+ `config/config.local.yaml`（本机覆盖），服务端/Web/小程序/Android 各占一段；权限模型与策略在 `config/casbin/`；`docker-compose.yml` 与 `gradle/libs.versions.toml` 在仓库根。
- **代理规则**：`.agents/skills/` 下的 skills 约束项目管理与前端/后端/UI 工程实现细节。
- **后端**：Go（Gin + GORM + Redis + RustFS + PostgreSQL），DDD 四层，模块化单体。
- **数据约定**：主键 ULID（char(26)）；所有时间戳为 Unix 毫秒整数（bigint）；响应统一 `{ code, message, body }`；`code=0` 成功。
- **合规**：资质门禁、合同/同意、医疗边界、定位窗口、事故冻结全部服务端硬校验；不自营车辆/餐饮/医疗。

## 本地运行（认证 + 订单派单切片）

```bash
# 1. 依赖（仓库根）
docker compose up -d postgres redis rustfs

# 2. 迁移（仓库根，按序执行）
docker exec -i guard-care-postgres-1 psql -U guard_care -d guard_care -v ON_ERROR_STOP=1 < migrations/000001_init.up.sql
docker exec -i guard-care-postgres-1 psql -U guard_care -d guard_care -v ON_ERROR_STOP=1 < migrations/000002_order_dispatch.up.sql

# 3. 系统初始化（幂等；首次创建 system_actors 8 岗位 + 内置超管；已有超管时无需再传密码）
GC_CONFIG_DIR=config GC_JWT_SECRET='<至少32字节随机串>' \
  GC_BOOTSTRAP_ADMIN_USERNAME=admin GC_BOOTSTRAP_ADMIN_PHONE=13800000000 \
  GC_BOOTSTRAP_ADMIN_PASSWORD='<8位以上含字母与数字>' go run ./cmd/bootstrap

# 4. 演示数据（仅 dev/staging，须在 bootstrap 之后；幂等可重复执行）
GC_CONFIG_DIR=config GC_JWT_SECRET='<至少32字节随机串>' go run ./cmd/seed

# 5. 启动 API（:8080）
GC_CONFIG_DIR=config GC_JWT_SECRET='<至少32字节随机串>' go run ./cmd/api
# 本地 dev 也可把 jwtSecret 写进 config/config.local.yaml 后直接 go run ./cmd/api（GC_JWT_SECRET 仍最高优先）
```

**PowerShell（Windows 原生终端）等价写法**：环境变量用 `$env:NAME = "value"`（仅当前会话有效；
`GC_CONFIG_DIR` 默认就是 `config`，可不设）；迁移文件重定向改用 `Get-Content` 管道：

```powershell
# 2) 迁移（PowerShell 版）
Get-Content -Raw -Encoding UTF8 migrations/000001_init.up.sql | docker exec -i guard-care-postgres-1 psql -U guard_care -d guard_care -v ON_ERROR_STOP=1
Get-Content -Raw -Encoding UTF8 migrations/000002_order_dispatch.up.sql | docker exec -i guard-care-postgres-1 psql -U guard_care -d guard_care -v ON_ERROR_STOP=1

# 3)~5) 初始化 / 种子 / 启动 API（同一会话内设置一次即可）
$env:GC_JWT_SECRET = "<至少32字节随机串>"
$env:GC_BOOTSTRAP_ADMIN_USERNAME = "admin"
$env:GC_BOOTSTRAP_ADMIN_PHONE = "13800000000"
$env:GC_BOOTSTRAP_ADMIN_PASSWORD = "<8位以上含字母与数字>"   # 仅 bootstrap 首次需要
go run ./cmd/bootstrap
go run ./cmd/seed
go run ./cmd/api
```

```bash
# 6. 前端（:5173；被占用时可附加 -- --port 5180 或改端口代理）
npm install
npm run build:packages
npm run dev:admin

# 官网/H5（占位脚手架，:5175）
npm run dev:website    # 构建：npm run build:website
```

- 默认管理员首次登录需绑定 MFA（页面展示手动密钥与 otpauth URI）并修改初始密码；找回密码在 dev 环境回显短信验证码。
- 演示数据：青禾县 10 笔订单（含 2 笔待派单、1 笔超 5 分钟超时单）；陪护员「李桂芳」健康证已过期，用于演示指派被 `43001` 拒绝；运营账号可在「账号与权限」新建（县区填 `config.yaml`/种子县 ID）。
- 权限：订单工作台只读对所有员工开放（县区数据范围）；指派/改派需运营（`dispatcher`，经理/超管继承）；强制完成仅经理（`county_manager`）与超管；账号与权限仅超管。
- 验证命令：`go vet ./... && go test ./... && go build ./...`、`npm run build`、`npm run test:rules`。
- 已知限制：客户下单/支付回调/接单签到/事故/结算/价目表管理等其余业务模块接口尚未实现（页面为占位视图或只读演示数据）；`cmd/worker` 仍为空转占位（90 秒邀约过期、超时改派、24h 自动确认未自动执行）；上岗资格校验已含证照/状态/县区，排班休息间隔与医院准入待排班/医院模块；短信通道仅 dev 可观测。

## 文档入口

见 [docs/README.md](docs/README.md)；架构图见 `design/守伴-系统架构图.dio`；五端 UI 设计稿从 [design/index.html](design/index.html) 进入（规则见 `design/README.md`）。
