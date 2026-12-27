import { useEffect, useState } from "react";
import { SoAlert, SoButton, SoCheckbox, SoModal } from "soforge-design";
import {
  configuredCount,
  PAY_CH,
  PAY_ENV_LABEL,
  type ChannelConfigState,
  type ChannelForm,
  type FieldChange,
  type PayChannel,
  type PayEnv,
} from "../paymentModel";

interface Props {
  open: boolean;
  channel: PayChannel;
  env: PayEnv;
  current: ChannelConfigState;
  form: ChannelForm;
  changes: FieldChange[];
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}

export function SaveConfirmModal({ open, channel, env, current, form, changes, onOpenChange, onConfirm }: Props) {
  const [ack, setAck] = useState(false);
  const def = PAY_CH[channel];

  useEffect(() => {
    if (open) setAck(false);
  }, [open, channel, env]);

  const enablingProduction = form.enabled && env === "PRODUCTION" && !current.enabled;
  const disabling = !form.enabled && current.enabled;
  const draftOnly = !form.enabled;
  const configured = configuredCount(current, def);
  const missingSecrets = configured < def.secrets.length && def.secrets.some((secret) => !form.secrets[secret.key] && !current.secrets[secret.key]?.configured);
  const merchantLabel = form.merchantId.trim() ? `${def.labels.merchantId.split("（")[0]} ${form.merchantId.trim()}` : "未填写商户号";
  const versionLabel = current.version > 0 ? `v${current.version} → v${current.version + 1}` : "首次保存 v1";

  let alertNode = (
    <SoAlert
      type="warning"
      description="保存后立即作用于后续下单、验签与退款；进行中的支付单按快照继续。写接口带 Idempotency-Key，重复提交返回首次结果。"
    />
  );
  if (enablingProduction) {
    alertNode = (
      <SoAlert
        type="error"
        title="生产环境启用"
        description="保存后将立即真实收款，请再次核对商户号、AppID 与回调地址；配置缓存按 (channel, env) 失效重载。"
      />
    );
  } else if (disabling) {
    alertNode = (
      <SoAlert type="warning" title="关闭启用" description="该渠道的新支付单将被拒绝（45001），已进行中的支付单不受影响。" />
    );
  } else if (draftOnly) {
    alertNode = (
      <SoAlert
        type="info"
        title="草稿保存"
        description="当前未启用，启用前需补齐商户号、密钥并通过配置自检；自检未通过前不得启用。"
      />
    );
  }

  return (
    <SoModal
      open={open}
      onOpenChange={onOpenChange}
      title="保存支付渠道配置？"
      showFooter={false}
      size="default"
    >
      <div className="pay-save-body">
        <div className="pay-save-summary">
          <span className={`pay-mark is-${def.tone}`}>{def.mark}</span>
          <div className="pay-save-summary-text">
            <b>
              {def.name} · {PAY_ENV_LABEL[env]}环境
            </b>
            <small>
              {merchantLabel} · 配置版本 {versionLabel}
            </small>
          </div>
          <span className={`pay-save-mode${enablingProduction ? " is-danger" : ""}`}>
            {form.enabled && env === "PRODUCTION" ? "生产 · 真实收款" : form.enabled ? "沙箱 · 启用" : "立即生效"}
          </span>
        </div>

        <div className="pay-save-section">
          <div className="pay-save-label">
            本次将变更以下字段（<b>只列字段名，不显示字段值</b>）：
          </div>
          <div className="pay-save-changes">
            {changes.map((change) => (
              <span className="pay-save-chip" key={change.key} title={change.key}>
                {change.label}
              </span>
            ))}
          </div>
        </div>

        {alertNode}

        <SoCheckbox
          checked={ack}
          onCheckedChange={setAck}
          label={
            <span>
              我已知悉：保存后立即作用于后续下单、验签与退款；密钥保存后不再回显，审计日志仅记录字段名（
              <b className="mono">PAYMENT_CHANNEL_UPDATE</b>）。
            </span>
          }
        />

        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </SoButton>
          <SoButton type="button" variant="primary" disabled={!ack} onClick={onConfirm}>
            确认保存
          </SoButton>
        </div>
      </div>
    </SoModal>
  );
}
