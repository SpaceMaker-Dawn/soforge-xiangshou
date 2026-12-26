---
name: guard-care-android
description: >-
  guard-care 三款 Android App（customer-android 委托人、caregiver-android 陪护接单、
  ops-android 运营客服）的工程细则：Kotlin + Jetpack Compose（Material 3）、共享模块
  packages/android/{core,designsystem,data}、根 gradle/libs.versions.toml 版本目录、
  构建期读取 config/config.yaml 的 android/clients 段、Envelope 解析、毫秒时间与 ULID、
  designsystem 主题组件、定位/推送/照片隐私边界、验收命令。新增/改动 Android 端前使用。
---

# 守伴 Android 端 · Kotlin + Compose 工程要求

权威来源：`docs/Monorepo工程指南.md` §3、`docs/守伴-项目架构文档.md` §4/§7、`docs/工程规范与约定.md` §6。

## 1. 三个 App 与共享模块

| App | 路径 | applicationId（`config.yaml` 的 `android.apps`） | 用户与职责 |
|---|---|---|---|
| 委托人客户端 | `apps/customer-android` | `com.guardcare.customer` | 在外子女/家属：登录、患者档案、选服务/报价、合同同意、支付、进度、确认、评价 |
| 陪护接单端 | `apps/caregiver-android` | `com.guardcare.caregiver` | 陪诊员/护理员：资质、抢单/接单、导航、签到、任务清单、拍照上传、交接、SOS、收益 |
| 运营/客服端 | `apps/ops-android` | `com.guardcare.ops` | 运营调度/客服：待派单、指派/改派、订单时间线、联系客户、事故/投诉工单、到期提醒 |

- 全部 **Kotlin + Jetpack Compose（Material 3）**，单 Activity + Compose Navigation；不支持 iOS（后续再评估 KMP）。
- `minSdk 26`、`compileSdk/targetSdk 35` 等读 `config/config.yaml` 的 `android.sdk`，不散写死。
- 共享模块（`com.android.library`，不发布 Maven）：
  - `packages/android/core`（`com.guardcare.core`）：`ApiEnvelope<T>`、`ApiError`、`ApiResult`、`GuardApiClient`（Retrofit/OkHttp）、毫秒时间扩展、ULID 校验、脱敏工具。
  - `packages/android/designsystem`（`com.guardcare.designsystem`）：`GuardCareTheme`（Material3 ColorScheme/Typography，品牌主色与 Web `soforge-design` 一致 `#0E6B5C`）、主按钮、状态标签、卡片、KPI、空态/加载态。
  - `packages/android/data`（`com.guardcare.data`）：DTO、Retrofit `GuardCareApi`、Repository（Remote/Mock）、本地缓存。
- 接口通道：customer → `/api/v1/app/*`（`aud=app`，`role:customer`）；caregiver → `/api/v1/caregiver/*`（`role:caregiver`）；ops → `/api/v1/admin/*`（`aud=admin`，后台角色）。三端均已落码：`customer-android`、`caregiver-android` 默认演示模式（`/app`、`/caregiver` 接口未上线）；`ops-android` 远程仓库已对接 `/admin/*`（登录含图形验证码 + MFA，待派单/指派/改派/强制完成/时间线/陪护员/概览），默认演示模式用于离线还原设计稿。
- 不跨端引用 `soforge-design`；Android 不复用 Web 组件。

## 2. Gradle 与版本目录

- 版本号权威源是 `config/config.yaml` 的 `android.versions` 段；仓库根 `gradle/libs.versions.toml`（`[versions]/[libraries]/[plugins]`）由其派生并保持同步（Gradle 只能读 toml），三端与共享模块共享。新增依赖：先加 `config.yaml` 的 `android.versions`，再同步 toml 的 `[versions]/[libraries]`，不在模块里写版本号字符串。
- 各 App 的 `settings.gradle.kts` 通过 `versionCatalogs { create("libs") { from(files("../../gradle/libs.versions.toml")) } }` 引用，并 `include` 三个共享模块（`projectDir` 指向 `../../packages/android/*`）。
- 依赖范围限定：AndroidX（core-ktx / activity-compose / lifecycle）、Compose BOM + Material3、Navigation、coroutines、kotlinx-serialization、Retrofit/OkHttp、DataStore（按需）。**不引入** Hilt/Dagger、Room、Coil、Firebase 等重量框架，除非先改文档并经确认。
- 构建参数（`android.sdk.*`、`applicationId`、`label`、`clients.apiBaseUrl`、`android.demoMode`）由仓库根 `gradle/guardcare-config.gradle` 在构建期解析 `config/config.yaml`（本机 `config.local.yaml` 覆盖；`android.sdkDir` 仅供本机定位 SDK）注入 `BuildConfig` / `resValue`；禁止把 baseUrl 硬编码在 Kotlin 里。`android.demoMode=true` 为首版后端 `/app/*`、`/caregiver/*` 接口未上线期间的过渡开关（走 Demo Repository），接口上线后置 `false` 并删除 Demo 仓库。

## 3. 代码与 UI 规则

- 包名 `com.guardcare.<app>`，源目录 `app/src/main/kotlin`；按 feature 分包（`feature/order`、`feature/auth`），公共在 `ui/`、`di/`（手写轻量装配）。
- UI 只用 `designsystem` + Material 3 组件；颜色、字号、间距引用 `GuardCareTheme`；不引入第二套 UI 框架。
- 每个页面覆盖加载/空/错误/成功四态；表单本地校验后再提交，服务端仍会校验；错误按 `code` 映射中文提示。
- 文案禁词同全项目：治疗、疗效、包好、包挂号、专家号保底、替代医生。

## 4. 网络、数据与隐私

- 统一解析 Envelope：`code == 0` 取 `body`，否则抛 `ApiException(code, message, httpStatus, requestId)`；`401` 触发刷新或登出。
- DTO 字段 camelCase 与后端一致；ID 为 `String`（ULID），时间为 `Long` 毫秒（展示层转 `Asia/Shanghai`），金额为 `Long` 分。
- 不在客户端生成实体 ID；不本地计算权威价格/状态。
- 定位：**仅**在 `ACCEPTED / EN_ROUTE / IN_SERVICE` 状态请求定位；前台服务通知常驻、用户可感知告知；离开服务状态立即停止并清理后续上报；不后台静默采集。
- 照片/视频：只经预签名 URL 上传 RustFS 私有桶；取景/相册权限按需申请并说明用途；不在本地长期明文保存患者证件/病历。
- 推送与离线队列：厂商推送、离线拍照上传队列只在 `caregiver-android`；本地缓存最小字段，敏感数据加密（EncryptedSharedPreferences/DataStore + Keystore）。
- 日志与崩溃上报脱敏手机号/证件号；发布包关闭调试日志。

## 5. 验收（DoD）

- [ ] 能独立用 Android Studio 打开；`./gradlew :app:assembleDebug` 与 `:app:testDebugUnitTest` 结果如实记录（无 SDK 环境写明未执行）；两 App 各自带 wrapper（8.11.1）并相对路径 include 共享模块
- [ ] 依赖版本与 `config/config.yaml` 的 `android.versions` 一致且已同步到根 `gradle/libs.versions.toml`；`applicationId` / sdk 与 `config/config.yaml` 一致
- [ ] Envelope/错误码/毫秒/ULID 单测通过；定位只在服务窗口触发（有测试或代码走查记录）
- [ ] UI 用 `designsystem`；品牌色与 Web 一致；无第二套 UI 库
- [ ] 变更同步 `docs/Monorepo工程指南.md` §3 与相关文档
