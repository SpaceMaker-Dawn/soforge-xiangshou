import { SoCard, SoTag } from "soforge-design";
import { formatUpdatedAt, type PaymentAuditItem } from "../paymentModel";

interface Props {
  audit: PaymentAuditItem[];
}

export function AuditTrailCard({ audit }: Props) {
  return (
    <SoCard
      title="变更记录"
      description="本地预览的变更记录（对应 audit_logs · action=PAYMENT_CHANNEL_UPDATE，只记字段名不记值）"
      className="pay-audit-card"
      id="payment-audit"
    >
      <div className="pay-audit-list">
        {audit.length === 0 && <div className="pay-audit-empty">暂无变更记录。</div>}
        {audit.map((item) => (
          <div className="pay-audit-row" key={item.id}>
            <span className="pay-audit-time mono">{formatUpdatedAt(item.time)}</span>
            <div className="pay-audit-main">
              <div className="pay-audit-line">
                <b>{item.by}</b>
                <span>
                  · {item.target} · {item.note}
                </span>
              </div>
              <div className="pay-audit-fields">
                {item.fields.map((field) => (
                  <span className="pay-audit-field mono" key={field}>
                    {field}
                  </span>
                ))}
              </div>
            </div>
            <SoTag tone="success" size="small">
              已记录
            </SoTag>
          </div>
        ))}
      </div>
    </SoCard>
  );
}
