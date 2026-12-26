import type { OrderStatusLog } from "@guard-care/contracts";
import { formatDateTime, orderStatusLabel } from "@guard-care/domain-rules";
import { SoTag } from "soforge-design";
import { operatorLabel } from "./operator";

interface Props {
  logs: OrderStatusLog[];
}

export function OrderTimeline({ logs }: Props) {
  if (logs.length === 0) {
    return <p className="order-empty-line">暂无状态流转记录</p>;
  }
  return (
    <ol className="order-timeline">
      {logs.map((log) => (
        <li key={log.id} className={`order-timeline-item${log.operatorType === "SYSTEM" ? " is-system" : ""}`}>
          <span className="order-timeline-dot" aria-hidden="true" />
          <div className="order-timeline-head">
            <span className="order-timeline-transition">
              {log.fromStatus ? `${orderStatusLabel(log.fromStatus)} → ` : "→ "}
              <strong>{orderStatusLabel(log.toStatus)}</strong>
            </span>
            {log.operatorType === "SYSTEM" && (
              <SoTag tone="warning" size="small" className="ml-4">
                SYSTEM
              </SoTag>
            )}
            <span className="order-timeline-time mono">{formatDateTime(log.createdAt)}</span>
          </div>
          <div className="order-timeline-meta">
            <span>{operatorLabel(log)}</span>
            {log.channel && <span className="order-timeline-channel mono">{log.channel}</span>}
            {log.operatorId && <span className="order-timeline-id mono">{log.operatorId}</span>}
          </div>
          {log.reason && <div className="order-timeline-reason">{log.reason}</div>}
        </li>
      ))}
    </ol>
  );
}
