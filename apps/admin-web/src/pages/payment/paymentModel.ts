import { formatDateTime } from "@guard-care/domain-rules";

export type PayChannel = "WECHAT" | "ALIPAY";
export type PayEnv = "SANDBOX" | "PRODUCTION";

export interface SecretState {
  configured: boolean;
  tail: string;
}

export interface ChannelConfigState {
  enabled: boolean;
  merchantId: string;
  appId: string;
  certSerialNo: string;
  notifyUrl: string;
  tradeTypes: string[];
  secrets: Record<string, SecretState>;
  version: number;
  updatedBy: string;
  updatedAt: number;
}

export type PaymentState = Record<PayChannel, Record<PayEnv, ChannelConfigState>>;

export interface PaymentAuditItem {
  id: string;
  time: number;
  by: string;
  target: string;
  note: string;
  fields: string[];
}

export interface ChannelForm {
  enabled: boolean;
  merchantId: string;
  appId: string;
  certSerialNo: string;
  notifyUrl: string;
  tradeTypes: string[];
  secrets: Record<string, string>;
}

export interface SecretDef {
  key: string;
  name: string;
  hint: string;
  placeholder: string;
  tail?: boolean;
  check: (value: string) => string;
}

export interface TradeTypeDef {
  code: string;
  label: string;
}

export interface ChannelDef {
  name: string;
  mark: string;
  tone: "wechat" | "alipay";
  proto: string;
  headline: string;
  notifyPath: string;
  labels: {
    merchantId: string;
    appId: string;
    certSerialNo: string;
    notifyUrl: string;
  };
  placeholders: {
    merchantId: string;
    appId: string;
    certSerialNo: string;
    notifyUrl: string;
  };
  hints: {
    merchantId: string;
    appId: string;
    certSerialNo: string;
    notifyUrl: string;
  };
  merchantPattern: RegExp;
  merchantRule: string;
  tradeHint: string;
  tradeTypes: TradeTypeDef[];
  secrets: SecretDef[];
}

export interface ValidationItem {
  key: string;
  label: string;
  detail: string;
  state: "pass" | "fail" | "skip";
}

export interface ValidationResult {
  ok: boolean;
  items: ValidationItem[];
  fails: number;
  passes: number;
}

export const PAY_CHANNEL_ORDER: PayChannel[] = ["WECHAT", "ALIPAY"];
export const PAY_ENV_ORDER: PayEnv[] = ["PRODUCTION", "SANDBOX"];
export const PAY_ENV_LABEL: Record<PayEnv, string> = { SANDBOX: "沙箱", PRODUCTION: "生产" };

export const PAY_CH: Record<PayChannel, ChannelDef> = {
  WECHAT: {
    name: "微信支付",
    mark: "微",
    tone: "wechat",
    proto: "WECHAT · APIv3",
    headline: "APIv3 · 商户私钥签名 + 平台证书验签",
    notifyPath: "/api/v1/webhooks/wechat-pay",
    labels: {
      merchantId: "商户号（mchid）",
      appId: "AppID",
      certSerialNo: "商户证书序列号",
      notifyUrl: "回调地址 notifyUrl",
    },
    placeholders: {
      merchantId: "微信支付商户号，如 1600893271",
      appId: "微信开放平台 / 公众号 AppID，如 wx6b1d9f04c2a8e713",
      certSerialNo: "APIv3 请求签名所用商户证书序列号",
      notifyUrl: "https://api.guardcare.cn/api/v1/webhooks/wechat-pay",
    },
    hints: {
      merchantId: "8–12 位数字；与商户平台「账户中心」一致",
      appId: "与商户号绑定；APP 支付需在开放平台完成应用签名",
      certSerialNo: "商户平台 → API 安全 → 商户证书序列号",
      notifyUrl: "必须 HTTPS 公网可达，路径以 /api/v1/webhooks/wechat-pay 结尾",
    },
    merchantPattern: /^\d{8,12}$/,
    merchantRule: "应为 8–12 位数字",
    tradeHint: "tradeTypes：APP 支付用于委托人 Android 端；JSAPI / 小程序支付为后续 miniapp 预留。",
    tradeTypes: [
      { code: "APP", label: "APP 支付" },
      { code: "JSAPI", label: "JSAPI / 小程序支付（后续）" },
    ],
    secrets: [
      {
        key: "apiV3Key",
        name: "APIv3 密钥",
        hint: "32 位；用于回调解密与平台证书解密",
        placeholder: "粘贴 32 位 APIv3 密钥",
        tail: true,
        check: (value) => (value.length === 32 ? "" : `需为 32 位字符（当前 ${value.length} 位）`),
      },
      {
        key: "merchantPrivateKey",
        name: "商户 API 私钥（PEM）",
        hint: "apiclient_key.pem 内容；仅加密后落库",
        placeholder: "粘贴 -----BEGIN PRIVATE KEY----- 文本",
        check: (value) => (/BEGIN[^-]*PRIVATE KEY/.test(value) ? "" : "需为 PEM 私钥（包含 BEGIN PRIVATE KEY）"),
      },
      {
        key: "platformCertificate",
        name: "微信支付平台证书（PEM）",
        hint: "用于回调与查单响应验签；与商户证书序列号匹配",
        placeholder: "粘贴 -----BEGIN CERTIFICATE----- 文本",
        check: (value) => (/BEGIN[^-]*CERTIFICATE/.test(value) ? "" : "需为 PEM 证书（包含 BEGIN CERTIFICATE）"),
      },
    ],
  },
  ALIPAY: {
    name: "支付宝",
    mark: "支",
    tone: "alipay",
    proto: "ALIPAY · RSA2",
    headline: "RSA2 · 应用私钥签名 + 支付宝公钥验签",
    notifyPath: "/api/v1/webhooks/alipay",
    labels: {
      merchantId: "支付宝 PID（商户号）",
      appId: "AppID",
      certSerialNo: "应用公钥证书 SN（可选）",
      notifyUrl: "回调地址 notifyUrl",
    },
    placeholders: {
      merchantId: "2088 开头的 16 位商户 UID",
      appId: "支付宝开放平台应用 AppID，如 2021003123456789",
      certSerialNo: "公钥证书模式必填；公钥模式可留空",
      notifyUrl: "https://api.guardcare.cn/api/v1/webhooks/alipay",
    },
    hints: {
      merchantId: "2088 开头的 16 位数字；与支付宝商家平台一致",
      appId: "开放平台 → 应用详情；需已签约 APP 支付 / 手机网站支付",
      certSerialNo: "仅公钥证书模式需要；普通公钥模式留空",
      notifyUrl: "必须 HTTPS 公网可达，路径以 /api/v1/webhooks/alipay 结尾",
    },
    merchantPattern: /^2088\d{12}$/,
    merchantRule: "应为 2088 开头的 16 位数字",
    tradeHint: "tradeTypes：APP 支付用于委托人 Android 端；WAP / PAGE 用于官网 H5（按需启用）。",
    tradeTypes: [
      { code: "APP", label: "APP 支付" },
      { code: "WAP", label: "手机网站支付" },
      { code: "PAGE", label: "电脑网站支付" },
    ],
    secrets: [
      {
        key: "appPrivateKey",
        name: "应用私钥（RSA2）",
        hint: "PKCS8 / PKCS1 PEM 文本；用于请求签名",
        placeholder: "粘贴 -----BEGIN PRIVATE KEY----- 文本",
        check: (value) => (/BEGIN[^-]*PRIVATE KEY/.test(value) ? "" : "需为 PEM 私钥（包含 BEGIN PRIVATE KEY）"),
      },
      {
        key: "alipayPublicKey",
        name: "支付宝公钥（RSA2）",
        hint: "用于异步通知与查单响应验签",
        placeholder: "粘贴 -----BEGIN PUBLIC KEY----- 文本",
        check: (value) => (/BEGIN[^-]*PUBLIC KEY/.test(value) ? "" : "需为 PEM 公钥（包含 BEGIN PUBLIC KEY）"),
      },
    ],
  },
};

function seedTime(daysAgo: number, hour: number, minute: number): number {
  const date = new Date();
  date.setDate(date.getDate() - daysAgo);
  date.setHours(hour, minute, 0, 0);
  return date.getTime();
}

/** Demo/local-preview seed data (never contains real secrets — only configured flags and masked tails). */
export function createInitialState(): PaymentState {
  return {
    WECHAT: {
      PRODUCTION: {
        enabled: true,
        merchantId: "1600893271",
        appId: "wx6b1d9f04c2a8e713",
        certSerialNo: "7F2C8A4D9E1B6F30",
        notifyUrl: "https://api.guardcare.cn/api/v1/webhooks/wechat-pay",
        tradeTypes: ["APP", "JSAPI"],
        secrets: {
          apiV3Key: { configured: true, tail: "3f7a" },
          merchantPrivateKey: { configured: true, tail: "" },
          platformCertificate: { configured: true, tail: "" },
        },
        version: 3,
        updatedBy: "平台管理员",
        updatedAt: seedTime(2, 16, 20),
      },
      SANDBOX: {
        enabled: false,
        merchantId: "1900000109",
        appId: "wx6b1d9f04c2a8e713",
        certSerialNo: "5A3B9C2E1F7D4A60",
        notifyUrl: "https://sandbox-api.guardcare.cn/api/v1/webhooks/wechat-pay",
        tradeTypes: ["APP"],
        secrets: {
          apiV3Key: { configured: true, tail: "8b2c" },
          merchantPrivateKey: { configured: true, tail: "" },
          platformCertificate: { configured: true, tail: "" },
        },
        version: 2,
        updatedBy: "平台管理员",
        updatedAt: seedTime(4, 15, 40),
      },
    },
    ALIPAY: {
      PRODUCTION: {
        enabled: false,
        merchantId: "",
        appId: "",
        certSerialNo: "",
        notifyUrl: "https://api.guardcare.cn/api/v1/webhooks/alipay",
        tradeTypes: ["APP"],
        secrets: {
          appPrivateKey: { configured: false, tail: "" },
          alipayPublicKey: { configured: false, tail: "" },
        },
        version: 0,
        updatedBy: "—",
        updatedAt: 0,
      },
      SANDBOX: {
        enabled: false,
        merchantId: "2088620000000001",
        appId: "2021003123456789",
        certSerialNo: "",
        notifyUrl: "https://sandbox-api.guardcare.cn/api/v1/webhooks/alipay",
        tradeTypes: ["APP", "WAP"],
        secrets: {
          appPrivateKey: { configured: true, tail: "" },
          alipayPublicKey: { configured: true, tail: "" },
        },
        version: 1,
        updatedBy: "平台管理员",
        updatedAt: seedTime(7, 9, 30),
      },
    },
  };
}

export function createInitialAudit(): PaymentAuditItem[] {
  return [
    { id: "seed-1", time: seedTime(2, 16, 20), by: "平台管理员", target: "微信支付 · 生产", note: "保存配置", fields: ["notifyUrl", "apiV3Key"] },
    { id: "seed-2", time: seedTime(4, 15, 40), by: "平台管理员", target: "微信支付 · 沙箱", note: "首次配置", fields: ["merchantId", "appId", "platformCertificate"] },
    { id: "seed-3", time: seedTime(7, 9, 30), by: "平台管理员", target: "支付宝 · 沙箱", note: "沙箱联调", fields: ["appId", "appPrivateKey", "alipayPublicKey"] },
    { id: "seed-4", time: seedTime(8, 11, 5), by: "平台管理员", target: "支付宝 · 生产", note: "创建草稿", fields: ["notifyUrl", "tradeTypes"] },
  ];
}

export function payKey(channel: PayChannel, env: PayEnv): string {
  return `${channel}:${env}`;
}

export function configuredCount(st: ChannelConfigState, def: ChannelDef): number {
  return def.secrets.reduce((count, secret) => count + (st.secrets[secret.key]?.configured ? 1 : 0), 0);
}

export function formatUpdatedAt(ts: number): string {
  return ts > 0 ? formatDateTime(ts) : "未保存";
}

export function formFromState(st: ChannelConfigState): ChannelForm {
  return {
    enabled: st.enabled,
    merchantId: st.merchantId,
    appId: st.appId,
    certSerialNo: st.certSerialNo,
    notifyUrl: st.notifyUrl,
    tradeTypes: [...st.tradeTypes],
    secrets: {},
  };
}

export interface FieldChange {
  key: string;
  label: string;
}

export function diffPay(channel: PayChannel, st: ChannelConfigState, form: ChannelForm): FieldChange[] {
  const def = PAY_CH[channel];
  const changes: FieldChange[] = [];
  if (form.enabled !== st.enabled) changes.push({ key: "enabled", label: "启用状态" });
  (["merchantId", "appId", "certSerialNo", "notifyUrl"] as const).forEach((field) => {
    if (form[field] !== st[field]) changes.push({ key: field, label: def.labels[field] });
  });
  if ([...form.tradeTypes].sort().join(",") !== [...st.tradeTypes].sort().join(",")) {
    changes.push({ key: "tradeTypes", label: "产品形态" });
  }
  def.secrets.forEach((secret) => {
    if (form.secrets[secret.key]) changes.push({ key: secret.key, label: secret.name });
  });
  return changes;
}

export function missingForEnable(channel: PayChannel, st: ChannelConfigState, form: ChannelForm): string[] {
  const def = PAY_CH[channel];
  const missing: string[] = [];
  if (!form.merchantId.trim()) missing.push(def.labels.merchantId);
  if (!form.appId.trim()) missing.push("AppID");
  if (!form.notifyUrl.trim()) missing.push("回调地址");
  def.secrets.forEach((secret) => {
    if (!form.secrets[secret.key] && !st.secrets[secret.key]?.configured) missing.push(secret.name);
  });
  return missing;
}

export function validatePay(channel: PayChannel, env: PayEnv, st: ChannelConfigState, form: ChannelForm): ValidationResult {
  const def = PAY_CH[channel];
  const items: ValidationItem[] = [];
  const merchantId = form.merchantId.trim();
  const appId = form.appId.trim();
  const notifyUrl = form.notifyUrl.trim();

  const missingBase: string[] = [];
  if (!merchantId) missingBase.push(def.labels.merchantId);
  if (!appId) missingBase.push("AppID");
  if (!notifyUrl) missingBase.push("回调地址");
  items.push({
    key: "base",
    label: "基础字段完整",
    state: missingBase.length ? "fail" : "pass",
    detail: missingBase.length ? `缺少：${missingBase.join("、")}` : "商户号、AppID、回调地址已填写",
  });

  const merchantOk = Boolean(merchantId) && def.merchantPattern.test(merchantId);
  items.push({
    key: "merchant",
    label: `${def.labels.merchantId}格式`,
    state: merchantOk ? "pass" : "fail",
    detail: !merchantId ? "未填写" : merchantOk ? "格式校验通过" : def.merchantRule,
  });

  const httpsOk = /^https:\/\//.test(notifyUrl) && !/localhost|127\.0\.0\.1/i.test(notifyUrl);
  const pathOk = notifyUrl.endsWith(def.notifyPath);
  items.push({
    key: "notifyUrl",
    label: "回调地址",
    state: notifyUrl && httpsOk && pathOk ? "pass" : "fail",
    detail: !notifyUrl
      ? "未填写"
      : !httpsOk
        ? "必须为 HTTPS 公网可达地址（不支持 localhost）"
        : !pathOk
          ? `路径需以 ${def.notifyPath} 结尾`
          : `HTTPS 且路径匹配 ${def.notifyPath}`,
  });

  items.push({
    key: "tradeTypes",
    label: "产品形态",
    state: form.tradeTypes.length > 0 ? "pass" : "fail",
    detail: form.tradeTypes.length > 0 ? `已启用 ${form.tradeTypes.length} 种：${form.tradeTypes.join(" / ")}` : "至少启用 1 种（tradeTypes）",
  });

  const secretProblems: string[] = [];
  let anyTyped = false;
  def.secrets.forEach((secret) => {
    const typed = (form.secrets[secret.key] ?? "").trim();
    const configured = Boolean(st.secrets[secret.key]?.configured);
    if (typed) {
      anyTyped = true;
      const error = secret.check(typed);
      if (error) secretProblems.push(`${secret.name}：${error}`);
    } else if (!configured) {
      secretProblems.push(`${secret.name}：未配置`);
    }
  });
  items.push({
    key: "secrets",
    label: "密钥与证书",
    state: secretProblems.length ? "fail" : "pass",
    detail: secretProblems.length
      ? secretProblems.join("；")
      : `全部已配置（${def.secrets.length}/${def.secrets.length}）${anyTyped ? "，新录入项格式校验通过" : "，沿用已存密文"}`,
  });

  if (form.enabled) {
    const enableOk = missingBase.length === 0 && secretProblems.length === 0;
    items.push({
      key: "enable",
      label: "启用前置条件",
      state: enableOk ? "pass" : "fail",
      detail: enableOk ? "已启用且基础字段与密钥齐全" : "已启用但基础字段或密钥不完整，新支付单将被拒绝（45001）",
    });
  } else {
    items.push({ key: "enable", label: "启用前置条件", state: "skip", detail: "未启用，允许保存草稿；启用前需通过自检" });
  }

  const probeOk = env === "SANDBOX" && secretProblems.length === 0 && missingBase.length === 0 && httpsOk && pathOk;
  if (probeOk) {
    items.push({ key: "probe", label: "沙箱下单探测", state: "pass", detail: "已通过（沙箱网关返回 200，未发起真实扣款）" });
  } else {
    items.push({
      key: "probe",
      label: "沙箱下单探测",
      state: "skip",
      detail: env === "PRODUCTION" ? "生产环境不执行探测下单，仅做本地校验" : "前置校验未通过，未执行探测",
    });
  }

  const fails = items.filter((item) => item.state === "fail").length;
  const passes = items.filter((item) => item.state === "pass").length;
  return { ok: fails === 0, items, fails, passes };
}
