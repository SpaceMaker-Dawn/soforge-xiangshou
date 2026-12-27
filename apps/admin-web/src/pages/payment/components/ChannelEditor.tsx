import {
  SoAlert,
  SoButton,
  SoCard,
  SoCheckboxGroup,
  SoField,
  SoInput,
  SoSegmented,
  SoSwitch,
  SoTag,
} from "soforge-design";
import { ShieldIcon } from "../../../components/icons";
import {
  configuredCount,
  formatUpdatedAt,
  PAY_CH,
  PAY_ENV_LABEL,
  type ChannelConfigState,
  type ChannelForm,
  type PayChannel,
  type PayEnv,
  type ValidationResult,
} from "../paymentModel";
import { ValidationResultPanel } from "./ValidationResult";

interface Props {
  channel: PayChannel;
  env: PayEnv;
  saved: ChannelConfigState;
  form: ChannelForm;
  validation: ValidationResult | null;
  onEnvChange: (env: PayEnv) => void;
  onPatch: (patch: Partial<ChannelForm>) => void;
  onSecretChange: (key: string, value: string) => void;
  onClearSecret: (key: string) => void;
  onValidate: () => void;
  onSave: () => void;
}

function switchDesc(env: PayEnv, enabled: boolean): string {
  if (enabled) {
    return env === "PRODUCTION"
      ? "启用后委托人端可拉起真实支付；关闭后新支付单将被拒绝（45001）。"
      : "沙箱环境用于联调，不产生真实扣款；启用后仅沙箱配置生效。";
  }
  return env === "PRODUCTION"
    ? "未启用：生产环境暂不收款，可先保存草稿；启用前需通过配置自检。"
    : "未启用：沙箱环境仅用于联调验证，不影响生产收款。";
}

export function ChannelEditor({
  channel,
  env,
  saved,
  form,
  validation,
  onEnvChange,
  onPatch,
  onSecretChange,
  onClearSecret,
  onValidate,
  onSave,
}: Props) {
  const def = PAY_CH[channel];
  const total = def.secrets.length;
  const configured = configuredCount(saved, def);
  const envOptions = [
    { label: "沙箱", value: "SANDBOX" },
    { label: "生产", value: "PRODUCTION" },
  ];

  return (
    <SoCard className="pay-editor-card">
      <div className="pay-editor-head">
        <span className={`pay-mark is-${def.tone}`}>{def.mark}</span>
        <div className="pay-editor-title">
          <h2>
            {def.name} · {PAY_ENV_LABEL[env]}环境
          </h2>
          <p className="mono">
            {channel} / {env} · {def.headline}
          </p>
        </div>
        <div className="pay-editor-tags">
          <SoTag tone={form.enabled ? "success" : "default"} size="small">
            {form.enabled ? "已启用" : "未启用"}
          </SoTag>
          <SoTag tone={configured === total ? "success" : configured > 0 ? "warning" : "danger"} size="small">
            密钥 {configured}/{total}
          </SoTag>
        </div>
        <SoSegmented
          ariaLabel="环境切换"
          size="small"
          options={envOptions}
          value={env}
          onValueChange={(value) => onEnvChange(value as PayEnv)}
        />
      </div>

      <div className="pay-editor-body">
        {saved.enabled && configured < total && (
          <SoAlert
            type="error"
            className="pay-inline-alert"
            title={`已启用但密钥不完整（${configured}/${total}）`}
            description="新支付单将被拒绝（45001）。请补齐密钥并通过配置自检，或关闭启用后保存。"
          />
        )}

        <div className="pay-meta">
          <div>
            <span>最近修改</span>
            <b>
              {saved.updatedBy} · {formatUpdatedAt(saved.updatedAt)}
            </b>
          </div>
          <div>
            <span>配置版本</span>
            <b>{saved.version > 0 ? `v${saved.version} → 保存后 v${saved.version + 1}` : "首次保存 v1"}</b>
          </div>
          <div>
            <span>加密与主密钥</span>
            <b>AES-256-GCM · GC_PAYMENT_ENC_KEY</b>
          </div>
        </div>

        <section className="pay-sec">
          <h4>
            基础配置
            <span className="pay-sec-extra">保存后按 (channel, env) 失效缓存并重载</span>
          </h4>
          <div className="pay-switch-row">
            <SoSwitch
              checked={form.enabled}
              onCheckedChange={(checked) => onPatch({ enabled: checked })}
              label="启用该渠道"
            />
            <div className="pay-switch-text">
              <b>
                {form.enabled ? "已启用" : "未启用"} · {PAY_ENV_LABEL[env]}环境
              </b>
              <small>{switchDesc(env, form.enabled)}</small>
            </div>
            <SoTag tone={form.enabled ? "success" : "default"} size="small">
              {form.enabled ? "启用中" : "未启用"}
            </SoTag>
          </div>

          <div className="pay-form-grid">
            <SoField label={def.labels.merchantId} labelEn="merchantId" htmlFor="pay-merchant-id" hint={def.hints.merchantId}>
              <SoInput
                id="pay-merchant-id"
                value={form.merchantId}
                onValueChange={(value) => onPatch({ merchantId: value })}
                placeholder={def.placeholders.merchantId}
                autoComplete="off"
                inputMode="numeric"
              />
            </SoField>
            <SoField label={def.labels.appId} labelEn="appId" htmlFor="pay-app-id" hint={def.hints.appId}>
              <SoInput
                id="pay-app-id"
                value={form.appId}
                onValueChange={(value) => onPatch({ appId: value })}
                placeholder={def.placeholders.appId}
                autoComplete="off"
              />
            </SoField>
            <SoField
              label={def.labels.notifyUrl}
              labelEn="notifyUrl"
              htmlFor="pay-notify-url"
              hint={def.hints.notifyUrl}
              className="pay-field-wide"
            >
              <SoInput
                id="pay-notify-url"
                value={form.notifyUrl}
                onValueChange={(value) => onPatch({ notifyUrl: value })}
                placeholder={def.placeholders.notifyUrl}
                autoComplete="off"
                spellCheck={false}
              />
            </SoField>
            <SoField
              label={def.labels.certSerialNo}
              labelEn="certSerialNo"
              htmlFor="pay-cert-serial"
              hint={def.hints.certSerialNo}
              className="pay-field-wide"
            >
              <SoInput
                id="pay-cert-serial"
                value={form.certSerialNo}
                onValueChange={(value) => onPatch({ certSerialNo: value })}
                placeholder={def.placeholders.certSerialNo}
                autoComplete="off"
                spellCheck={false}
              />
            </SoField>
            <SoField
              label="产品形态"
              labelEn="tradeTypes"
              hint={def.tradeHint}
              className="pay-field-wide"
            >
              <SoCheckboxGroup
                options={def.tradeTypes.map((item) => ({ label: `${item.label}（${item.code}）`, value: item.code }))}
                value={form.tradeTypes}
                onValueChange={(values) => onPatch({ tradeTypes: values.map(String) })}
                orientation="horizontal"
              />
            </SoField>
          </div>
        </section>

        <section className="pay-sec">
          <h4>
            密钥与证书
            <span className="pay-sec-extra">
              已配置 {configured}/{total} · 留空表示保持原值
            </span>
          </h4>
          <div className="pay-secret-list">
            {def.secrets.map((secret) => {
              const savedSecret = saved.secrets[secret.key];
              const isConfigured = Boolean(savedSecret?.configured);
              const typed = form.secrets[secret.key] ?? "";
              let tagTone: "success" | "warning" | "info" | "default" = "default";
              let tagLabel = "未配置";
              if (isConfigured && typed) {
                tagTone = "warning";
                tagLabel = "待覆盖";
              } else if (isConfigured) {
                tagTone = "success";
                tagLabel = "已配置";
              } else if (typed) {
                tagTone = "info";
                tagLabel = "待保存";
              }
              const placeholder = isConfigured
                ? savedSecret?.tail
                  ? `已配置（尾号 ${savedSecret.tail}）· 留空保持原值`
                  : "已配置 · 留空保持原值"
                : secret.placeholder;
              return (
                <div className="pay-secret-row" key={secret.key}>
                  <div className="pay-secret-info">
                    <div className="pay-secret-name">
                      <b>{secret.name}</b>
                      <SoTag tone={tagTone} size="small">
                        {tagLabel}
                      </SoTag>
                    </div>
                    <small>{secret.hint}</small>
                  </div>
                  <SoInput
                    id={`pay-secret-${secret.key}`}
                    type="password"
                    value={typed}
                    onValueChange={(value) => onSecretChange(secret.key, value)}
                    placeholder={placeholder}
                    autoComplete="off"
                    spellCheck={false}
                    aria-label={secret.name}
                  />
                  <SoButton
                    type="button"
                    variant="ghost"
                    size="small"
                    className="pay-secret-clear"
                    disabled={!isConfigured}
                    onClick={() => onClearSecret(secret.key)}
                  >
                    清除
                  </SoButton>
                </div>
              );
            })}
          </div>
          <SoAlert
            type="info"
            className="pay-secret-note"
            description={
              <>
                密钥字段以 <span className="mono">AES-256-GCM</span> 加密写入{" "}
                <span className="mono">payment_channel_configs.secrets_enc</span>；接口响应只返回{" "}
                <span className="mono">configured</span> 与掩码，本页不提供明文回显。留空 = 保持原值；清除需二次确认（
                <span className="mono">clearSecrets</span>）。当前为本地预览：输入的密钥不会保存明文，仅记录已配置标记与尾号。
              </>
            }
          />
        </section>

        {validation && <ValidationResultPanel channel={channel} result={validation} />}
      </div>

      <div className="pay-editor-foot">
        <div className="pay-foot-tip">
          保存后立即作用于后续下单、验签与退款；进行中的支付单按快照继续。写接口带{" "}
          <span className="mono">Idempotency-Key</span>，重复提交返回首次结果。
        </div>
        <div className="pay-foot-actions">
          <SoButton variant="secondary" leftIcon={<ShieldIcon size={15} />} onClick={onValidate}>
            配置自检
          </SoButton>
          <SoButton variant="primary" onClick={onSave}>
            保存配置
          </SoButton>
        </div>
      </div>
    </SoCard>
  );
}
