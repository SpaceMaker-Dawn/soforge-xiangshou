import { useMemo, useState } from "react";
import { SoAlert, SoButton, SoPopconfirm, message } from "soforge-design";
import { ResetIcon, ShieldIcon } from "../../components/icons";
import { useAuth } from "../../stores/auth";
import { useProfile } from "../../stores/profile";
import { AuditTrailCard } from "./components/AuditTrailCard";
import { ChannelEditor } from "./components/ChannelEditor";
import { ChannelSidebar } from "./components/ChannelSidebar";
import { ClearSecretModal } from "./components/ClearSecretModal";
import { SaveConfirmModal } from "./components/SaveConfirmModal";
import {
  createInitialAudit,
  createInitialState,
  diffPay,
  formFromState,
  missingForEnable,
  PAY_CH,
  PAY_ENV_LABEL,
  payKey,
  validatePay,
  type ChannelConfigState,
  type ChannelForm,
  type PaymentAuditItem,
  type PaymentState,
  type PayChannel,
  type PayEnv,
  type ValidationResult,
} from "./paymentModel";
import { clearPaymentStore, loadPaymentStore, persistPaymentAudit, persistPaymentState } from "./paymentStore";

interface ClearTarget {
  channel: PayChannel;
  env: PayEnv;
  key: string;
}

export function PaymentChannelsPage() {
  const { user } = useAuth();
  const { profile } = useProfile();
  const actorName = profile?.nickname || user?.name || "平台管理员";

  const [initial] = useState(() => loadPaymentStore());
  const [saved, setSaved] = useState<PaymentState>(initial.state);
  const [audit, setAudit] = useState<PaymentAuditItem[]>(initial.audit);
  const [sel, setSel] = useState<{ channel: PayChannel; env: PayEnv }>({ channel: "WECHAT", env: "PRODUCTION" });
  const [drafts, setDrafts] = useState<Partial<Record<string, ChannelForm>>>({});
  const [validation, setValidation] = useState<{ key: string; result: ValidationResult } | null>(null);
  const [saveOpen, setSaveOpen] = useState(false);
  const [clearTarget, setClearTarget] = useState<ClearTarget | null>(null);

  const key = payKey(sel.channel, sel.env);
  const def = PAY_CH[sel.channel];
  const current = saved[sel.channel][sel.env];
  const form = drafts[key] ?? formFromState(current);
  const changes = useMemo(() => diffPay(sel.channel, current, form), [sel.channel, current, form]);
  const validationResult = validation && validation.key === key ? validation.result : null;

  function patchForm(patch: Partial<ChannelForm>) {
    setDrafts((prev) => {
      const base = prev[key] ?? formFromState(current);
      return { ...prev, [key]: { ...base, ...patch } };
    });
    setValidation(null);
  }

  function handleSecretChange(secretKey: string, value: string) {
    setDrafts((prev) => {
      const base = prev[key] ?? formFromState(current);
      return { ...prev, [key]: { ...base, secrets: { ...base.secrets, [secretKey]: value } } };
    });
    setValidation(null);
  }

  function handleSelectChannel(channel: PayChannel) {
    if (channel === sel.channel) return;
    setSel((prev) => ({ ...prev, channel }));
    setValidation(null);
  }

  function handleEnvChange(env: PayEnv) {
    if (env === sel.env) return;
    setSel((prev) => ({ ...prev, env }));
    setValidation(null);
  }

  function handleValidate() {
    const result = validatePay(sel.channel, sel.env, current, form);
    setValidation({ key, result });
    if (result.ok) {
      message.success(`配置自检通过 · ${result.passes} 项检查全部通过（本地校验）`);
    } else {
      message.warning(`配置自检未通过：${result.fails} 项需修正`);
    }
  }

  function handleSaveClick() {
    if (form.tradeTypes.length === 0) {
      message.warning("请至少选择一种产品形态（tradeTypes）");
      return;
    }
    if (changes.length === 0) {
      message.info("没有需要保存的变更");
      return;
    }
    if (form.enabled) {
      const missing = missingForEnable(sel.channel, current, form);
      if (missing.length > 0) {
        message.warning(`启用前请先补全：${missing.join("、")}（可关闭启用后先保存草稿）`);
        return;
      }
    }
    setSaveOpen(true);
  }

  function handleConfirmSave() {
    const now = Date.now();
    const nextConfig: ChannelConfigState = {
      ...current,
      enabled: form.enabled,
      merchantId: form.merchantId.trim(),
      appId: form.appId.trim(),
      certSerialNo: form.certSerialNo.trim(),
      notifyUrl: form.notifyUrl.trim(),
      tradeTypes: [...form.tradeTypes],
      secrets: { ...current.secrets },
      version: current.version + 1,
      updatedBy: actorName,
      updatedAt: now,
    };
    def.secrets.forEach((secret) => {
      const typed = (form.secrets[secret.key] ?? "").trim();
      if (typed) {
        nextConfig.secrets[secret.key] = {
          configured: true,
          tail: secret.tail && typed.length >= 4 ? typed.slice(-4) : "",
        };
      }
    });
    const nextSaved: PaymentState = {
      ...saved,
      [sel.channel]: { ...saved[sel.channel], [sel.env]: nextConfig },
    };
    const nextAudit: PaymentAuditItem[] = [
      {
        id: `local-${now}`,
        time: now,
        by: actorName,
        target: `${def.name} · ${PAY_ENV_LABEL[sel.env]}`,
        note: form.enabled ? "保存并启用" : "保存配置",
        fields: changes.map((change) => change.key),
      },
      ...audit,
    ].slice(0, 50);

    setSaved(nextSaved);
    persistPaymentState(nextSaved);
    setAudit(nextAudit);
    persistPaymentAudit(nextAudit);
    setDrafts((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    setValidation(null);
    setSaveOpen(false);
    message.success(
      `配置已保存（本地预览）· ${def.name} · ${PAY_ENV_LABEL[sel.env]} · 变更字段：${changes.map((change) => change.label).join("、")}`,
    );
  }

  function handleConfirmClear() {
    if (!clearTarget) return;
    const targetDef = PAY_CH[clearTarget.channel];
    const secret = targetDef.secrets.find((item) => item.key === clearTarget.key);
    const targetConfig = saved[clearTarget.channel][clearTarget.env];
    const now = Date.now();
    const nextConfig: ChannelConfigState = {
      ...targetConfig,
      secrets: { ...targetConfig.secrets, [clearTarget.key]: { configured: false, tail: "" } },
      version: targetConfig.version + 1,
      updatedBy: actorName,
      updatedAt: now,
    };
    const nextSaved: PaymentState = {
      ...saved,
      [clearTarget.channel]: { ...saved[clearTarget.channel], [clearTarget.env]: nextConfig },
    };
    const nextAudit: PaymentAuditItem[] = [
      {
        id: `local-${now}`,
        time: now,
        by: actorName,
        target: `${targetDef.name} · ${PAY_ENV_LABEL[clearTarget.env]}`,
        note: "清除密钥（clearSecrets）",
        fields: [clearTarget.key],
      },
      ...audit,
    ].slice(0, 50);
    const draftKey = payKey(clearTarget.channel, clearTarget.env);
    setSaved(nextSaved);
    persistPaymentState(nextSaved);
    setAudit(nextAudit);
    persistPaymentAudit(nextAudit);
    setDrafts((prev) => {
      const draft = prev[draftKey];
      if (!draft || !draft.secrets[clearTarget.key]) return prev;
      const nextSecrets = { ...draft.secrets };
      delete nextSecrets[clearTarget.key];
      return { ...prev, [draftKey]: { ...draft, secrets: nextSecrets } };
    });
    setValidation(null);
    setClearTarget(null);
    message.success(`已清除「${secret?.name ?? clearTarget.key}」· ${targetDef.name} · ${PAY_ENV_LABEL[clearTarget.env]}（本地预览）`);
  }

  function handleReset() {
    clearPaymentStore();
    setSaved(createInitialState());
    setAudit(createInitialAudit());
    setDrafts({});
    setValidation(null);
    setSel({ channel: "WECHAT", env: "PRODUCTION" });
    setSaveOpen(false);
    setClearTarget(null);
    message.success("已重置本地演示数据");
  }

  function scrollToAudit() {
    document.getElementById("payment-audit")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  const clearSecretName = clearTarget
    ? PAY_CH[clearTarget.channel].secrets.find((item) => item.key === clearTarget.key)?.name ?? ""
    : "";

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">交易与合规 · Payment</div>
          <h1>支付渠道</h1>
          <p>
            微信支付（APIv3）与支付宝开放平台（RSA2）的商户号、证书与密钥由运营端可视化配置：加密落库、读取只返回掩码、变更写审计；仅平台管理员可访问。
          </p>
        </div>
        <div className="page-actions">
          <SoPopconfirm
            title="重置本地演示数据？"
            description="将清除本机保存的支付渠道演示配置与变更记录，恢复初始演示数据；不影响任何真实支付配置或服务端数据。"
            okText="重置"
            cancelText="取消"
            okVariant="danger"
            onConfirm={handleReset}
          >
            <SoButton variant="ghost" leftIcon={<ResetIcon size={15} />}>
              重置演示数据
            </SoButton>
          </SoPopconfirm>
          <SoButton variant="secondary" leftIcon={<ShieldIcon size={15} />} onClick={scrollToAudit}>
            查看变更记录
          </SoButton>
        </div>
      </div>

      <SoAlert
        type="info"
        title="本地预览模式（后端支付渠道接口待上线）"
        description="GET/PUT /api/v1/admin/payment-channels 与 /validate 尚未实现：本页配置、自检与变更记录仅保存在本机浏览器（localStorage），不会写入真实支付配置或密钥；接入后端后改为服务端加密落库（AES-256-GCM，主密钥 GC_PAYMENT_ENC_KEY）与 audit_logs（PAYMENT_CHANNEL_UPDATE）。"
      />

      <div className="pay-layout">
        <ChannelSidebar saved={saved} selected={sel.channel} onSelect={handleSelectChannel} />
        <div className="pay-main">
          <ChannelEditor
            channel={sel.channel}
            env={sel.env}
            saved={current}
            form={form}
            validation={validationResult}
            onEnvChange={handleEnvChange}
            onPatch={patchForm}
            onSecretChange={handleSecretChange}
            onClearSecret={(secretKey) => setClearTarget({ channel: sel.channel, env: sel.env, key: secretKey })}
            onValidate={handleValidate}
            onSave={handleSaveClick}
          />
          <AuditTrailCard audit={audit} />
        </div>
      </div>

      <SaveConfirmModal
        open={saveOpen}
        channel={sel.channel}
        env={sel.env}
        current={current}
        form={form}
        changes={changes}
        onOpenChange={setSaveOpen}
        onConfirm={handleConfirmSave}
      />

      <ClearSecretModal
        open={Boolean(clearTarget)}
        channel={clearTarget?.channel ?? sel.channel}
        env={clearTarget?.env ?? sel.env}
        secretName={clearSecretName}
        onOpenChange={(open) => {
          if (!open) setClearTarget(null);
        }}
        onConfirm={handleConfirmClear}
      />
    </div>
  );
}
