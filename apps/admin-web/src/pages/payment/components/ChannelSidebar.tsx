import { SoCard, SoTag } from "soforge-design";
import {
  configuredCount,
  PAY_CH,
  PAY_CHANNEL_ORDER,
  PAY_ENV_LABEL,
  PAY_ENV_ORDER,
  type ChannelConfigState,
  type PaymentState,
  type PayChannel,
  type PayEnv,
} from "../paymentModel";

interface Props {
  saved: PaymentState;
  selected: PayChannel;
  onSelect: (channel: PayChannel) => void;
}

type TagTone = "success" | "danger" | "warning" | "default";

function envStatus(st: ChannelConfigState, channel: PayChannel): { label: string; tone: TagTone; count: number; total: number } {
  const def = PAY_CH[channel];
  const total = def.secrets.length;
  const count = configuredCount(st, def);
  if (st.enabled) {
    return count === total ? { label: "已启用", tone: "success", count, total } : { label: "已启用 · 缺密钥", tone: "danger", count, total };
  }
  if (count === total) return { label: "未启用", tone: "default", count, total };
  if (count > 0) return { label: "未启用 · 待补全", tone: "warning", count, total };
  return { label: "未配置", tone: "default", count, total };
}

const BASELINE_ROWS = [
  { title: "加密落库", desc: "AES-256-GCM · secrets_enc", tag: "强制" },
  { title: "加密主密钥", desc: "仅来自 GC_PAYMENT_ENC_KEY", tag: "不入 yaml" },
  { title: "读取响应", desc: "仅 configured + 掩码", tag: "不回显" },
  { title: "审计 detail", desc: "只记变更字段名，不记值", tag: "留痕" },
];

export function ChannelSidebar({ saved, selected, onSelect }: Props) {
  return (
    <div className="pay-side">
      <SoCard title="渠道" extra={<span className="pay-card-extra">2 个渠道 · 沙箱 / 生产</span>} className="pay-side-card">
        <div className="pay-chan-list">
          {PAY_CHANNEL_ORDER.map((channel) => {
            const def = PAY_CH[channel];
            const active = selected === channel;
            return (
              <button
                key={channel}
                type="button"
                className={`pay-chan${active ? " is-active" : ""}`}
                aria-pressed={active}
                onClick={() => onSelect(channel)}
              >
                <span className="pay-chan-top">
                  <span className={`pay-mark is-${def.tone}`}>{def.mark}</span>
                  <span className="pay-chan-meta">
                    <b>{def.name}</b>
                    <span>{def.proto}</span>
                  </span>
                  <span className="pay-chan-check" aria-hidden="true" />
                </span>
                {PAY_ENV_ORDER.map((env: PayEnv) => {
                  const status = envStatus(saved[channel][env], channel);
                  return (
                    <span className="pay-envline" key={env}>
                      <span className="pay-envline-name">{PAY_ENV_LABEL[env]}</span>
                      <SoTag tone={status.tone} size="small">
                        {status.label}
                      </SoTag>
                      <span className="pay-envline-count mono">
                        密钥 {status.count}/{status.total}
                      </span>
                    </span>
                  );
                })}
              </button>
            );
          })}
        </div>
      </SoCard>

      <SoCard title="密钥安全基线" extra={<span className="pay-card-extra">服务端硬校验</span>} className="pay-side-card">
        <div className="pay-baseline">
          {BASELINE_ROWS.map((row) => (
            <div className="pay-baseline-row" key={row.title}>
              <div>
                <b>{row.title}</b>
                <small>{row.desc}</small>
              </div>
              <SoTag tone="success" size="small">
                {row.tag}
              </SoTag>
            </div>
          ))}
        </div>
      </SoCard>
    </div>
  );
}
