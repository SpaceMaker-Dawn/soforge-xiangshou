import {
  createInitialAudit,
  createInitialState,
  PAY_CH,
  PAY_CHANNEL_ORDER,
  PAY_ENV_ORDER,
  type ChannelConfigState,
  type PaymentAuditItem,
  type PaymentState,
  type PayChannel,
  type PayEnv,
} from "./paymentModel";

const STATE_KEY = "gc_admin_payment_state_v1";
const AUDIT_KEY = "gc_admin_payment_audit_v1";

function normalizeConfig(channel: PayChannel, env: PayEnv, raw: unknown): ChannelConfigState {
  const fallback = createInitialState()[channel][env];
  if (!raw || typeof raw !== "object") return fallback;
  const r = raw as Partial<ChannelConfigState>;
  const secrets: ChannelConfigState["secrets"] = {};
  PAY_CH[channel].secrets.forEach((secret) => {
    const saved = r.secrets && typeof r.secrets === "object" ? r.secrets[secret.key] : undefined;
    secrets[secret.key] = {
      configured: Boolean(saved?.configured),
      tail: typeof saved?.tail === "string" ? saved.tail : "",
    };
  });
  return {
    enabled: Boolean(r.enabled),
    merchantId: typeof r.merchantId === "string" ? r.merchantId : fallback.merchantId,
    appId: typeof r.appId === "string" ? r.appId : fallback.appId,
    certSerialNo: typeof r.certSerialNo === "string" ? r.certSerialNo : fallback.certSerialNo,
    notifyUrl: typeof r.notifyUrl === "string" ? r.notifyUrl : fallback.notifyUrl,
    tradeTypes: Array.isArray(r.tradeTypes) ? r.tradeTypes.filter((item): item is string => typeof item === "string") : fallback.tradeTypes,
    secrets,
    version: typeof r.version === "number" && Number.isFinite(r.version) ? r.version : fallback.version,
    updatedBy: typeof r.updatedBy === "string" ? r.updatedBy : fallback.updatedBy,
    updatedAt: typeof r.updatedAt === "number" && Number.isFinite(r.updatedAt) ? r.updatedAt : fallback.updatedAt,
  };
}

function normalizeAudit(raw: unknown): PaymentAuditItem[] | null {
  if (!Array.isArray(raw)) return null;
  const items: PaymentAuditItem[] = [];
  for (const entry of raw) {
    if (!entry || typeof entry !== "object") continue;
    const e = entry as Partial<PaymentAuditItem>;
    if (typeof e.id !== "string" || typeof e.time !== "number" || typeof e.target !== "string") continue;
    items.push({
      id: e.id,
      time: e.time,
      by: typeof e.by === "string" ? e.by : "—",
      target: e.target,
      note: typeof e.note === "string" ? e.note : "",
      fields: Array.isArray(e.fields) ? e.fields.filter((f): f is string => typeof f === "string") : [],
    });
  }
  return items;
}

/**
 * Local-preview persistence for payment channel configuration.
 * Only masked metadata (configured flag / tail) is ever stored — never plaintext secrets.
 * Replace with GET/PUT /api/v1/admin/payment-channels when the backend slice lands.
 */
export function loadPaymentStore(): { state: PaymentState; audit: PaymentAuditItem[] } {
  const initial = createInitialState();
  let state: PaymentState = initial;
  let audit: PaymentAuditItem[] = createInitialAudit();
  try {
    const rawState = localStorage.getItem(STATE_KEY);
    if (rawState) {
      const parsed = JSON.parse(rawState) as Partial<Record<PayChannel, Partial<Record<PayEnv, unknown>>>>;
      const next = {} as PaymentState;
      PAY_CHANNEL_ORDER.forEach((channel) => {
        next[channel] = {} as Record<PayEnv, ChannelConfigState>;
        PAY_ENV_ORDER.forEach((env) => {
          next[channel][env] = normalizeConfig(channel, env, parsed?.[channel]?.[env]);
        });
      });
      state = next;
    }
  } catch {
    state = initial;
  }
  try {
    const rawAudit = localStorage.getItem(AUDIT_KEY);
    if (rawAudit) {
      const parsed = normalizeAudit(JSON.parse(rawAudit));
      if (parsed) audit = parsed;
    }
  } catch {
    audit = createInitialAudit();
  }
  return { state, audit };
}

export function persistPaymentState(state: PaymentState): void {
  try {
    localStorage.setItem(STATE_KEY, JSON.stringify(state));
  } catch {
    // storage unavailable / quota exceeded — keep in-memory state only
  }
}

export function persistPaymentAudit(audit: PaymentAuditItem[]): void {
  try {
    localStorage.setItem(AUDIT_KEY, JSON.stringify(audit.slice(0, 50)));
  } catch {
    // ignore storage errors
  }
}

export function clearPaymentStore(): void {
  try {
    localStorage.removeItem(STATE_KEY);
    localStorage.removeItem(AUDIT_KEY);
  } catch {
    // ignore storage errors
  }
}
