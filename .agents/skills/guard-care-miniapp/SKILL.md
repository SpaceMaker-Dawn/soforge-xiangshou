---
name: guard-care-miniapp
description: >-
  guard-care 微信小程序（apps/miniapp）的工程细则：Taro 4 + React 18 + TS 独立渠道，
  只共享 @guard-care/contracts 与 @guard-care/domain-rules、不使用 soforge-design DOM 组件，
  构建期读取 config/config.yaml 的 miniapp 段，接口走 /api/v1/mini/*（role:customer），
  页面范围、微信原生 UI 规范、合规文案与验收。改动 miniapp 前使用；不用于 Web 或 Android App。
---

# 守伴小程序 · Taro 工程要求

权威来源：`docs/Monorepo工程指南.md` §2.4、`docs/守伴-项目架构文档.md` §0/§7、`docs/API契约与接口清单.md`。

## 1. 定位与边界

- 路径 `apps/miniapp`；技术 Taro 4 + React 18 + TS（Taro peer 约束 React 18；与 Web 的 React 19 在 workspaces 中各自版本）。
- 用途：在外子女/家属、村团长的轻量渠道——下单、支付、查进度、分享转介绍。
- **不使用 `soforge-design`**（Web DOM 组件在小程序运行时没有 `div/button`）；视觉按微信原生组件与 WeUI 风格自实现，品牌主色与 Web/Android 保持一致 `#0E6B5C`。
- 仅共享 `@guard-care/contracts`、`@guard-care/domain-rules`；不 import Web app 代码或 `soforge-design`。
- 接口通道 `/api/v1/mini/*`，JWT `aud=mini`，Casbin 角色 `role:customer`；不直连模型/引擎/数据库。

## 2. 页面与路由

| 页面 | 路径 | 说明 |
|---|---|---|
| 首页 | `pages/index/index` | 服务卡片（从服务端目录读取）、下单入口、价格公示 |
| 下单 | `pages/order-create/index` | 选服务/患者/时间/地址，展示报价明细与定金 |
| 订单列表 / 详情 | `pages/orders/index`、`pages/order-detail/index` | 状态时间线、服务记录（图片/交接单）、确认与评价 |
| 患者档案 | `pages/patient/index` | 新增/编辑患者，脱敏展示证件与手机号 |
| 我的 | `pages/mine/index` | 登录绑定手机号、协议、客服入口 |

- 页面配置放 `app.config.ts`；请求/状态用轻量 hooks；禁止把业务规则（价格、取消扣款、状态流转）写在小程序端，只展示与预校验，权威以服务端为准。
- 图片上传走预签名 URL 直传 RustFS 私有桶；不在本地保存患者证件原图长期缓存。

## 3. 配置与构建

- 配置唯一来源 `config/config.yaml` 的 `miniapp` 段（`appId`、`apiBaseUrl`），本机覆盖写 `config/config.local.yaml`；构建期注入（Taro `defineConstants` 或构建脚本），不在源码硬编码接口地址/AppID。
- 权限与隐私：只申请必要能力（手机号、相册/相机、位置仅用于上门地址选择）；按微信隐私协议规范弹窗告知；不得诱导分享/虚假承诺。
- 合规文案：禁止「治疗、疗效、包好、包挂号、专家号保底、替代医生」等表述；服务说明与价格从服务端配置读取。
- 命令：根 `npm install` → `npm run build:packages` → `npm run build -w @guard-care/miniapp`（或 `npm run dev:miniapp`）；也可用微信开发者工具打开 `apps/miniapp` 预览。

## 4. 验收（DoD）

- [ ] 未引入 `soforge-design`；共享包只来自 `@guard-care/*`；无跨 app import
- [ ] 配置来自 `config.yaml`/`config.local.yaml` 的 `miniapp` 段；无硬编码 baseUrl/AppID
- [ ] 构建产出成功（`npm run build -w @guard-care/miniapp`）；真机或开发者工具预览结果如实记录（未执行则写明）
- [ ] 支付/登录/隐私授权流程有本地 mock 走查记录；文案合规抽检通过
- [ ] 变更同步 `docs/Monorepo工程指南.md` §2.4 与 `docs/API契约与接口清单.md`（若涉及接口）
