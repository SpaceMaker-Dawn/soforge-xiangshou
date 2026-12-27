# guard-care/config

> 项目级配置只有两份：`config.yaml`（公共基线，入库）与 `config.local.yaml`（本机覆盖，不入库）。
> 不再拆 `android/`、`deploy/`、`server/`、`web/` 子目录——服务端、Web、小程序、Android 的配置段全部收进这两份 yaml；权限（Casbin）模型与策略按需独立放 `casbin/`。

| 路径 | 用途 | 消费者 |
|---|---|---|
| `config.yaml` | 项目级统一配置：`app`、`server`、`database`、`redis`、`rustfs`、`auth`、`smtp`、`casbin`、`storage`、`log`、`web{admin,website}`、`miniapp`、`clients`、`android`（含 `demoMode`、`sdk`、依赖版本 `android.versions`、`apps`） | Go 服务端、Web、小程序、Android（构建期读取对应段） |
| `config.local.yaml` | 本机/环境覆盖（不入库）：只写与基线不同的项，深度合并；可放本机 DSN、局域网 API 地址、本地 SDK 路径、本地开发密钥 | 本地开发 |
| `casbin/model.conf` | Casbin RBAC 模型（`sub, dom, obj, act` + `keyMatch2`，角色继承 `g`） | Go 后端 Casbin Enforcer |
| `casbin/policy.csv` | 角色-权限与角色继承种子；具体用户绑定不写这里，落 `casbin_rule` 表 | Go 后端启动时幂等导入 |
| `packaging.yml` | **非运行配置**：发布打包 descriptor（`domain: guardcare` + 每轨 `engine`/`from`/`meta`，现盘 8 轨），不含端上行为开关与任何凭据 | 仓库根打包脚本（仅发布时），运行期无消费者；须入库跟踪 |

其它与该目录平级的工程文件（不属于“配置”）：仓库根 `docker-compose.yml`（本地依赖编排 PostgreSQL/Redis/RustFS/server/worker）、仓库根 `gradle/libs.versions.toml`（Gradle 约定的版本目录，内容由 `config.yaml` 的 `android.versions` 段派生并保持同步）。

## 加载规则

1. **Go 服务端**：`GC_CONFIG_DIR` 指到 `config/`（本地从仓库根启动用 `GC_CONFIG_DIR=config`，与默认值一致；容器内 `/app/config`），读 `config.yaml`；若 `config.local.yaml` 存在则深度合并覆盖；环境变量 `GC_*` 优先级最高（如 `GC_JWT_SECRET`、`GC_DATABASE_DSN`、`GC_REDIS_ADDR`、`GC_RUSTFS_ENDPOINT`）。`auth.jwtSecret` 在 dev 环境可由 `config.local.yaml` 提供本地开发值，非 dev 环境只认 `GC_JWT_SECRET`。
2. **Web（Vite）**：`apps/admin-web`、`apps/website` 的 `vite.config.ts` 构建期读取 `../../config/config.yaml` 的 `web.<app>` 段并注入 `import.meta.env`（`VITE_API_BASE_URL` 等）；存在 `config.local.yaml` 时合并覆盖；不另设 `.env.example` 目录。`web.admin.idleScreensaverSeconds`（默认 180，0 关闭）与 `web.admin.idleLogoutSeconds`（默认 900）由 admin-web 构建期注入 `__APP_CONFIG__`，分别控制「守夜屏保」进入与自动退出登录的超时秒数（口径见 `docs/品牌与动效规范.md` §4）。
3. **小程序**：`apps/miniapp` 构建期读取 `config.yaml` 的 `miniapp` 段注入。
4. **Android**：三款 App 构建期经仓库根 `gradle/guardcare-config.gradle` 读取 `config.yaml`（合并 `config.local.yaml`）的 `android`（`demoMode`、`sdk` 版本、`versions` 依赖版本、`apps.<app>.applicationId/label`）与 `clients.apiBaseUrl` 注入 `BuildConfig` / `resValue`；`android.demoMode=true` 时首版 App 走内置演示数据（后端 `/app/*`、`/caregiver/*` 业务接口未上线前的过渡开关），`false` 走真实 HTTP 接口；`config.local.yaml` 的 `android.sdkDir` 供本机定位 SDK；依赖版本权威源是 `android.versions`，仓库根 `gradle/libs.versions.toml` 由其派生（Gradle 只能读 toml），改版本先改 `config.yaml` 再同步 toml。
5. **Casbin**：`casbin.modelPath` / `casbin.policyPath` 相对 `config/` 解析；`policy.csv` 只放角色-权限与角色继承，不放具体用户；用户绑定写 `casbin_rule`（GORM adapter）。
6. **本地依赖**：仓库根 `docker compose up -d postgres redis rustfs`；`--profile app` 起 server/worker，容器挂载 `./config:/app/config:ro`，镜像内不内置生产密钥。
7. **发布打包**：`packaging.yml` 不参与上述任何加载/合并——`internal/bootstrap/config.go` 按文件名只读 `config.yaml` 与 `config.local.yaml`。它的字段闭集、命名骨架与「引擎 × os → 容器」闭合表由用户级 skill `release-packaging` 定义，本仓在册档位与实测读数见 `docs/Monorepo工程指南.md` §4.5/§4.6 与 `.agents/skills/release-packaging/SKILL.md`。

## 安全红线

- `config/config.local.yaml`、任何真实密钥/证照/AppSecret 不提交 git（见根 `.gitignore`）。
- 生产密钥由 KMS/Secret Manager 注入环境变量，不写 yaml、不进镜像、不进日志。
- 支付渠道密钥（微信支付/支付宝的 API 密钥、商户私钥、平台证书、支付宝应用私钥等）**不进 yaml**：由运营端「支付渠道」页面可视化配置并加密落库（`payment_channel_configs.secrets_enc`，方案见 `docs/接口覆盖与补全计划.md` §4，待实施）；加密主密钥只来自环境变量 `GC_PAYMENT_ENC_KEY`（生产强制注入）；设计稿见 `design/console/index.html#payment`（2026-12-26 已同步，后端与 admin-web 未落码）。
- 系统初始化（`cmd/bootstrap`）首次创建超管读取 `GC_BOOTSTRAP_ADMIN_USERNAME`（默认 `admin`）与 `GC_BOOTSTRAP_ADMIN_PASSWORD`（必填、仅首次）；同样只走环境变量，不写 yaml、不打印日志；系统身份岗位种子（`system_actors`：`sys.init/review/verify/notify/timeout/expire/settle/pay`）也由该命令幂等写入，无需配置。
- 修改 `config.yaml` 的结构或 `casbin/policy.csv`、`model.conf` 必须同步 `docs/工程规范与约定.md`、`docs/API契约与接口清单.md` 与 `.agents/skills/` 对应规则；权限矩阵变更要评审。
- yaml 文件统一 UTF-8 无 BOM；键名用小驼峰，时间长度用 Go duration 字符串（`"15m"`/`"168h"`）。
