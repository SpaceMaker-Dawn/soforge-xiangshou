import { SoAlert, SoTag } from "soforge-design";
import type { PayChannel, ValidationResult } from "../paymentModel";

interface Props {
  channel: PayChannel;
  result: ValidationResult;
}

const STATE_META: Record<string, { mark: string; className: string; tone: "success" | "danger" | "default" }> = {
  pass: { mark: "✓", className: "is-pass", tone: "success" },
  fail: { mark: "✕", className: "is-fail", tone: "danger" },
  skip: { mark: "–", className: "is-skip", tone: "default" },
};

export function ValidationResultPanel({ channel, result }: Props) {
  return (
    <div className="pay-check" id="payCheckResult">
      <div className="pay-check-head">
        <b>配置自检结果</b>
        <SoTag tone={result.ok ? "success" : "danger"} size="small">
          {result.ok ? `全部通过（${result.passes} 项）` : `${result.fails} 项未通过`}
        </SoTag>
        <span className="pay-check-endpoint mono">POST /api/v1/admin/payment-channels/{channel}/validate</span>
      </div>
      {result.items.map((item) => {
        const meta = STATE_META[item.state];
        return (
          <div className={`pay-check-row ${meta.className}`} key={item.key}>
            <span className="pay-check-mark" aria-hidden="true">
              {meta.mark}
            </span>
            <div>
              <b>{item.label}</b>
              <span className="pay-check-detail">{item.detail}</span>
            </div>
          </div>
        );
      })}
      {!result.ok && (
        <SoAlert
          type="warning"
          className="pay-check-tip"
          description="自检未通过项需修正后才能启用或保存为有效配置；当前仅做本地校验，未调用真实渠道网关。"
        />
      )}
    </div>
  );
}
