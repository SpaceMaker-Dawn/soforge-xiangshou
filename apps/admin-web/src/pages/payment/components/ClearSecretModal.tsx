import { SoAlert, SoButton, SoModal } from "soforge-design";
import { PAY_CH, PAY_ENV_LABEL, type PayChannel, type PayEnv } from "../paymentModel";

interface Props {
  open: boolean;
  channel: PayChannel;
  env: PayEnv;
  secretName: string;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}

export function ClearSecretModal({ open, channel, env, secretName, onOpenChange, onConfirm }: Props) {
  const def = PAY_CH[channel];
  return (
    <SoModal open={open} onOpenChange={onOpenChange} title="清除已配置密钥？" showFooter={false} size="small">
      <div className="pay-clear-body">
        <p className="pay-clear-desc">
          将从 <b>{def.name} · {PAY_ENV_LABEL[env]}环境</b> 移除「<b>{secretName}</b>」。清除等价于保存时显式提交{" "}
          <span className="mono">clearSecrets</span>，立即生效。
        </p>
        <SoAlert
          type="error"
          description="清除后该渠道无法完成签名与验签：启用中的渠道新支付单将被拒绝（45001），需重新录入密钥并通过配置自检后才能恢复。"
        />
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </SoButton>
          <SoButton type="button" variant="danger" onClick={onConfirm}>
            确认清除
          </SoButton>
        </div>
      </div>
    </SoModal>
  );
}
