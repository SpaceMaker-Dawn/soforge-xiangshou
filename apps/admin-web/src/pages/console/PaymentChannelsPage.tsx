import { useCallback, useEffect, useRef, useState } from "react";
import { SoAlert, SoButton, SoCard, SoCheckbox, SoField, SoInput, SoSelect, SoTag, message } from "soforge-design";
import { api, errorMessage, newIdempotencyKey } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { ErrorAlert, PageHead, formatDateTime } from "./shared";

interface ChannelView {
  channel: string;
  env: string;
  enabled: boolean;
  merchantId: string;
  appId: string;
  tradeTypes: string[];
  certSerialNo: string;
  notifyUrl: string;
  secretsConfigured: string[];
  lastValidatedAt: number;
  lastValidateOk: boolean;
  sandboxVerifiedAt: number;
  version: number;
  updatedByName: string;
  updatedAt: number;
}

interface ChannelDetail extends ChannelView {
  secrets: Record<string, { configured: boolean; mask?: string }>;
}

interface CheckItem {
  key: string;
  label: string;
  ok: boolean;
  message: string;
}

const CHANNELS = [
  { value: "WECHAT", label: "微信支付（APIv3）", secretKeys: ["apiV3Key", "merchantPrivateKey", "platformCertificate"] },
  { value: "ALIPAY", label: "支付宝（RSA2）", secretKeys: ["appPrivateKey", "alipayPublicKey"] },
];
const ENVS = [
  { value: "SANDBOX", label: "沙箱" },
  { value: "PRODUCTION", label: "生产" },
];
const TRADE_OPTIONS: Record<string, { value: string; label: string }[]> = {
  WECHAT: [
    { value: "APP", label: "APP 支付" },
    { value: "JSAPI", label: "JSAPI（公众号/H5）" },
    { value: "MINI", label: "小程序支付" },
  ],
  ALIPAY: [
    { value: "APP", label: "APP 支付" },
    { value: "WAP", label: "手机网站支付" },
    { value: "PAGE", label: "电脑网站支付" },
  ],
};
const SECRET_LABELS: Record<string, string> = {
  apiV3Key: "APIv3 密钥",
  merchantPrivateKey: "商户 API 私钥（PEM）",
  platformCertificate: "微信支付平台证书（PEM）",
  appPrivateKey: "应用私钥（RSA2）",
  alipayPublicKey: "支付宝公钥（RSA2）",
};

export function PaymentChannelsPage() {
  const { user } = useAuth();
  const canWrite = user?.roleCode === "platform_admin";

  const [channel, setChannel] = useState("WECHAT");
  const [env, setEnv] = useState("PRODUCTION");
  const [list, setList] = useState<ChannelView[]>([]);
  const [detail, setDetail] = useState<ChannelDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [checks, setChecks] = useState<CheckItem[]>([]);

  const [form, setForm] = useState({
    enabled: false,
    merchantId: "",
    appId: "",
    certSerialNo: "",
    notifyUrl: "",
    tradeTypes: [] as string[],
  });
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const [clearSecrets, setClearSecrets] = useState(false);
  // PUT /admin/payment-channels/:channel 的 Idempotency-Key：一份报文对应一把键，网络失败后原样重试命中
  // 服务端幂等回放（docs/API契约与接口清单.md:645「必填」），改任一字段即换新键。报文只在内存里存在，
  // 与上面的 secrets 表单状态同级，不落任何存储。
  const saveKeyRef = useRef<{ draft: string; key: string }>({ draft: "", key: "" });

  const loadList = useCallback(async () => {
    try {
      const res = await api.get<ChannelView[]>("/admin/payment-channels");
      setList(res || []);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, []);

  const loadDetail = useCallback(async () => {
    setLoading(true);
    setError("");
    setChecks([]);
    try {
      const d = await api.get<ChannelDetail>(`/admin/payment-channels/${channel}`, { query: { env } });
      setDetail(d);
      setForm({
        enabled: d.enabled,
        merchantId: d.merchantId,
        appId: d.appId,
        certSerialNo: d.certSerialNo,
        notifyUrl: d.notifyUrl,
        tradeTypes: d.tradeTypes || [],
      });
      setSecrets({});
      setClearSecrets(false);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [channel, env]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  useEffect(() => {
    void loadDetail();
  }, [loadDetail]);

  const secretKeys = CHANNELS.find((c) => c.value === channel)?.secretKeys || [];
  const sandbox = list.find((c) => c.channel === channel && c.env === "SANDBOX");

  const readiness = [
    {
      label: "商户资质（商户号 / AppID）",
      ok: Boolean(form.merchantId && form.appId),
      detail: form.merchantId && form.appId ? `商户号 ${form.merchantId} · AppID ${form.appId}` : "待补全：商户号或 AppID 未填写",
    },
    {
      label: "回调地址与域名",
      ok: form.notifyUrl.startsWith("https://") && !/localhost|127\.0\.0\.1/.test(form.notifyUrl),
      detail: form.notifyUrl || "待补全：HTTPS 公网可达回调地址",
    },
    {
      label: "产品形态 tradeTypes",
      ok: form.tradeTypes.length > 0,
      detail: form.tradeTypes.length ? `已启用：${form.tradeTypes.join(" / ")}` : "待选择：至少勾选 1 种",
    },
    {
      label: "密钥与证书",
      ok: secretKeys.every((k) => detail?.secrets?.[k]?.configured),
      detail: `${secretKeys.filter((k) => detail?.secrets?.[k]?.configured).length}/${secretKeys.length} 已配置`,
    },
    {
      label: "配置自检",
      ok: Boolean(detail?.lastValidateOk),
      detail: detail?.lastValidatedAt ? (detail.lastValidateOk ? `通过 · ${formatDateTime(detail.lastValidatedAt)}` : `未通过 · ${formatDateTime(detail.lastValidatedAt)}`) : "未执行",
    },
    {
      label: "沙箱联调",
      ok: Boolean(sandbox?.sandboxVerifiedAt),
      detail: sandbox?.sandboxVerifiedAt ? `已通过 · ${formatDateTime(sandbox.sandboxVerifiedAt)}` : "未开始：切换「沙箱」环境补齐配置并通过配置自检",
    },
  ];
  const pendingCount = readiness.filter((r) => !r.ok).length;

  function toggleTrade(code: string) {
    setForm((f) => ({
      ...f,
      tradeTypes: f.tradeTypes.includes(code) ? f.tradeTypes.filter((x) => x !== code) : [...f.tradeTypes, code],
    }));
  }

  async function validate() {
    setError("");
    try {
      const res = await api.post<{ checks: CheckItem[] }>(`/admin/payment-channels/${channel}/validate`, { env });
      setChecks(res.checks || []);
      message.success(res.checks?.every((c) => c.ok) ? "配置自检通过" : "配置自检未通过，请查看明细");
      void loadList();
      void loadDetail();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function save() {
    setSaving(true);
    setError("");
    try {
      const payloadSecrets: Record<string, string> = {};
      Object.entries(secrets).forEach(([k, v]) => {
        if (v.trim()) payloadSecrets[k] = v.trim();
      });
      const body = {
        env,
        enabled: form.enabled,
        merchantId: form.merchantId.trim(),
        appId: form.appId.trim(),
        certSerialNo: form.certSerialNo.trim(),
        notifyUrl: form.notifyUrl.trim(),
        tradeTypes: form.tradeTypes,
        secrets: payloadSecrets,
        clearSecrets,
      };
      const draft = JSON.stringify(body);
      if (saveKeyRef.current.draft !== draft) {
        saveKeyRef.current = { draft, key: newIdempotencyKey("chan") };
      }
      await api.put(`/admin/payment-channels/${channel}`, body, {
        headers: { "Idempotency-Key": saveKeyRef.current.key },
      });
      saveKeyRef.current = { draft: "", key: "" };
      message.success("支付渠道配置已保存（密钥加密落库，变更已写审计）");
      void loadList();
      void loadDetail();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="page">
      <PageHead
        kicker="交易与合规"
        title="支付渠道"
        desc="微信支付（APIv3）与支付宝开放平台（RSA2）的商户参数、证书与密钥由运营端可视化配置：加密落库、读取只返回掩码、变更写审计；未决事项全部在「上线就绪清单」中配置与跟踪。"
        actions={<SoButton variant="ghost" onClick={() => { void loadList(); void loadDetail(); }}>刷新</SoButton>}
      />
      <ErrorAlert error={error} />
      {!canWrite && <SoAlert type="info" title="只读视图" description="支付渠道配置、自检与清除密钥仅 platform_admin 可写；finance 可查看配置与就绪状态。" />}

      <SoCard title="渠道与环境">
        <div className="filter-bar">
          <div style={{ width: 200 }}>
            <SoSelect options={CHANNELS} value={channel} onValueChange={(v) => setChannel(String(v ?? "WECHAT"))} />
          </div>
          <div style={{ width: 140 }}>
            <SoSelect options={ENVS} value={env} onValueChange={(v) => setEnv(String(v ?? "PRODUCTION"))} />
          </div>
          {list.map((c) => (
            <SoTag key={c.channel + c.env} tone={c.enabled ? "success" : "default"} size="small">
              {c.channel}·{c.env === "SANDBOX" ? "沙箱" : "生产"}：{c.enabled ? "已启用" : "未启用"}（密钥 {c.secretsConfigured?.length ?? 0}）
            </SoTag>
          ))}
        </div>
      </SoCard>

      <SoCard title={`上线就绪清单 · ${channel} · ${env === "SANDBOX" ? "沙箱" : "生产"}`} extra={<SoTag tone={pendingCount ? "warning" : "success"} size="small">{pendingCount ? `待办 ${pendingCount} 项` : "已就绪"}</SoTag>}>
        <div style={{ display: "grid", gap: 8 }}>
          {readiness.map((r) => (
            <div key={r.label} style={{ display: "flex", gap: 10, alignItems: "flex-start", fontSize: 13 }}>
              <SoTag tone={r.ok ? "success" : "warning"} size="small">{r.ok ? "✓" : "待办"}</SoTag>
              <div>
                <b>{r.label}</b>
                <div className="cell-sub">{r.detail}</div>
              </div>
            </div>
          ))}
        </div>
      </SoCard>

      <SoCard title="渠道配置" extra={detail ? <span className="cell-sub">版本 v{detail.version} · {detail.updatedByName || "—"} · {detail.updatedAt ? formatDateTime(detail.updatedAt) : "未保存"}</span> : undefined}>
        {loading && <div className="cell-sub">加载中…</div>}
        {detail && (
          <div className="modal-form">
            <div className="form-grid-2">
              <SoField label="启用状态" hint="启用前需通过配置自检；生产环境还需完成沙箱联调">
                <SoCheckbox checked={form.enabled} onCheckedChange={(v) => setForm((f) => ({ ...f, enabled: v === true }))} label={form.enabled ? "已启用" : "未启用"} />
              </SoField>
              <SoField label="商户号 / PID">
                <SoInput value={form.merchantId} onValueChange={(v) => setForm((f) => ({ ...f, merchantId: v }))} />
              </SoField>
              <SoField label="AppID">
                <SoInput value={form.appId} onValueChange={(v) => setForm((f) => ({ ...f, appId: v }))} />
              </SoField>
              <SoField label="证书序列号">
                <SoInput value={form.certSerialNo} onValueChange={(v) => setForm((f) => ({ ...f, certSerialNo: v }))} />
              </SoField>
              <SoField label="回调地址 notifyUrl" hint="HTTPS 公网可达；路径以 /api/v1/webhooks/wechat-pay 或 /api/v1/webhooks/alipay 结尾">
                <SoInput value={form.notifyUrl} onValueChange={(v) => setForm((f) => ({ ...f, notifyUrl: v }))} />
              </SoField>
              <SoField label="产品形态 tradeTypes">
                <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
                  {(TRADE_OPTIONS[channel] || []).map((t) => (
                    <SoCheckbox key={t.value} checked={form.tradeTypes.includes(t.value)} onCheckedChange={() => toggleTrade(t.value)} label={t.label} />
                  ))}
                </div>
              </SoField>
            </div>
            <div className="cell-main">密钥与证书（AES-256-GCM 加密落库，读取只返回掩码；留空保持原值）</div>
            <div className="form-grid-2">
              {secretKeys.map((k) => {
                const st = detail.secrets?.[k];
                return (
                  <SoField key={k} label={`${SECRET_LABELS[k] || k}${st?.configured ? `（已配置 ${st.mask || ""}）` : "（未配置）"}`}>
                    <SoInput
                      value={secrets[k] || ""}
                      onValueChange={(v) => setSecrets((s) => ({ ...s, [k]: v }))}
                      placeholder={st?.configured ? "留空保持原值" : "粘贴密钥/证书内容"}
                    />
                  </SoField>
                );
              })}
            </div>
            {canWrite && (
              <SoCheckbox checked={clearSecrets} onCheckedChange={(v) => setClearSecrets(v === true)} label="清除该环境全部已配置密钥（clearSecrets）" description="高风险：清除后需重新录入密钥并重新自检" />
            )}
            <div className="page-actions">
              {canWrite && <SoButton variant="ghost" onClick={() => void validate()}>配置自检</SoButton>}
              {canWrite && <SoButton variant="primary" loading={saving} onClick={() => void save()}>保存配置</SoButton>}
            </div>
            {checks.length > 0 && (
              <div style={{ display: "grid", gap: 6 }}>
                {checks.map((c) => (
                  <div key={c.key} style={{ display: "flex", gap: 8, fontSize: 13 }}>
                    <SoTag tone={c.ok ? "success" : "danger"} size="small">{c.ok ? "✓" : "✕"}</SoTag>
                    <b>{c.label}</b>
                    <span className="cell-sub">{c.message}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </SoCard>
    </div>
  );
}
