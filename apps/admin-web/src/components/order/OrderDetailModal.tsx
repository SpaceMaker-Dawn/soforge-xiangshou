import type { ReactNode } from "react";
import type { OrderDetail } from "@guard-care/contracts";
import { ASSIGNMENT_STATUS_LABELS } from "@guard-care/contracts";
import { formatDateTime, formatYuan, isDispatchOverdue } from "@guard-care/domain-rules";
import { SoAlert, SoModal, SoTag } from "soforge-design";
import { OrderStatusTag } from "./OrderStatusTag";
import { OrderTimeline } from "./OrderTimeline";

interface Props {
  open: boolean;
  detail: OrderDetail | null;
  loading: boolean;
  error: string;
  actions?: ReactNode;
  onClose: () => void;
}

function snapshotText(value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  if (Array.isArray(value)) return value.join("、") || "—";
  if (typeof value === "boolean") return value ? "是" : "否";
  return String(value);
}

export function OrderDetailModal({ open, detail, loading, error, actions, onClose }: Props) {
  return (
    <SoModal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={
        <span className="order-detail-title">
          订单详情
          {detail && <span className="mono order-detail-no">{detail.orderNo}</span>}
        </span>
      }
      description="报价与患者信息为下单快照；时间线记录全部状态流转与操作者身份快照。"
      size="large"
      showFooter={false}
    >
      <div className="order-detail">
        {error && <SoAlert type="error" title="订单详情加载失败" description={error} />}
        {loading && !detail && <p className="order-empty-line">正在加载订单…</p>}
        {detail && (
          <>
            <div className="order-detail-summary">
              <div className="order-detail-summary-main">
                <OrderStatusTag status={detail.status} size="default" />
                {isDispatchOverdue(detail.createdAt, detail.status, Date.now()) && (
                  <SoTag tone="danger" size="small">超时未指派（&gt;5 分钟）</SoTag>
                )}
                <span className="order-detail-sku">{detail.skuName}</span>
                <span className="order-detail-amount mono">{formatYuan(detail.totalCents)}</span>
              </div>
              {actions && <div className="order-detail-actions">{actions}</div>}
            </div>

            <dl className="order-facts">
              <div><dt>县区</dt><dd>{detail.countyName || detail.countyId}</dd></div>
              <div><dt>服务编码</dt><dd className="mono">{detail.skuCode}</dd></div>
              <div><dt>支付状态</dt><dd className="mono">{detail.paymentStatus}</dd></div>
              <div><dt>已付 / 已退</dt><dd className="mono">{formatYuan(detail.paidCents)} / {formatYuan(detail.refundedCents)}</dd></div>
              <div><dt>预约时段</dt><dd className="mono">{formatDateTime(detail.scheduledStartAt)} ~ {formatDateTime(detail.scheduledEndAt)}</dd></div>
              <div><dt>实际签到 / 完成</dt><dd className="mono">{formatDateTime(detail.actualCheckinAt)} / {formatDateTime(detail.actualCheckoutAt)}</dd></div>
              <div><dt>下单时间</dt><dd className="mono">{formatDateTime(detail.createdAt)}</dd></div>
              <div><dt>版本 / 更新</dt><dd className="mono">v{detail.version} · {formatDateTime(detail.updatedAt)}</dd></div>
            </dl>

            <div className="order-detail-grid">
              <section className="order-section">
                <h3>服务明细</h3>
                <table className="order-mini-table">
                  <thead>
                    <tr><th>服务</th><th className="num">数量</th><th className="num">单价</th><th className="num">小计</th></tr>
                  </thead>
                  <tbody>
                    {detail.items.map((item) => (
                      <tr key={item.skuCode}>
                        <td><div className="cell-main">{item.name}</div><div className="cell-sub mono">{item.skuCode}</div></td>
                        <td className="num mono">{item.quantity}</td>
                        <td className="num mono">{formatYuan(item.unitPriceCents)}</td>
                        <td className="num mono">{formatYuan(item.amountCents)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>

              <section className="order-section">
                <h3>患者快照（脱敏）</h3>
                <dl className="order-snapshot">
                  {Object.entries(detail.patientSnapshot ?? {}).map(([k, v]) => (
                    <div key={k}><dt>{k}</dt><dd>{snapshotText(v)}</dd></div>
                  ))}
                </dl>
              </section>

              <section className="order-section">
                <h3>报价快照</h3>
                {detail.priceSnapshot ? (
                  <>
                    <div className="cell-sub mono">价目表 {detail.priceSnapshot.priceBookVersion} · {detail.priceSnapshot.priceBookId}</div>
                    <dl className="order-snapshot">
                      {Object.entries(detail.priceSnapshot.snapshot ?? {}).map(([k, v]) => (
                        <div key={k}><dt>{k}</dt><dd>{typeof v === "number" && /Cents$/.test(k) ? formatYuan(v) : snapshotText(v)}</dd></div>
                      ))}
                    </dl>
                  </>
                ) : (
                  <p className="order-empty-line">无报价快照</p>
                )}
              </section>

              <section className="order-section">
                <h3>指派记录</h3>
                {detail.assignments.length === 0 ? (
                  <p className="order-empty-line">尚未产生指派 / 邀约记录</p>
                ) : (
                  <ul className="order-assign-list">
                    {detail.assignments.map((a) => (
                      <li key={a.id}>
                        <div className="order-assign-head">
                          <strong>{a.caregiverName || a.caregiverId}</strong>
                          <SoTag tone={a.status === "ACCEPTED" ? "success" : a.status === "OFFERED" ? "warning" : "default"} size="small">
                            {ASSIGNMENT_STATUS_LABELS[a.status] ?? a.status}
                          </SoTag>
                        </div>
                        <div className="cell-sub mono">
                          邀约 {formatDateTime(a.offeredAt)} · 截止 {formatDateTime(a.expiresAt)}
                          {a.acceptedAt > 0 ? ` · 接单 ${formatDateTime(a.acceptedAt)}` : ""}
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </div>

            <section className="order-section">
              <h3>状态时间线（{detail.statusLogs.length}）</h3>
              <OrderTimeline logs={detail.statusLogs} />
            </section>
          </>
        )}
      </div>
    </SoModal>
  );
}
