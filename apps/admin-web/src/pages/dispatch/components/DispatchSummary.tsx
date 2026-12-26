import type { OverviewDTO } from "@guard-care/contracts";
import { KpiCard } from "../../overview/components/KpiCard";

interface Props {
  overview: OverviewDTO | null;
  queueCount: number;
  overdueCount: number;
}

export function DispatchSummary({ overview, queueCount, overdueCount }: Props) {
  return (
    <div className="kpi-grid">
      <KpiCard
        label="待派单队列"
        value={queueCount}
        hint="PAID（待进入派单）+ DISPATCHING（派单中）"
        tone={queueCount > 0 ? "amber" : "green"}
      />
      <KpiCard
        label="超时未指派（>5 分钟）"
        value={overdueCount}
        hint="SLO：支付后 5 分钟内完成指派"
        tone={overdueCount > 0 ? "red" : "green"}
      />
      <KpiCard label="服务中订单" value={overview?.inServiceOrders ?? "—"} hint="状态 IN_SERVICE" tone="blue" />
      <KpiCard label="活跃陪护员" value={overview?.caregiversActive ?? "—"} hint="caregivers.status = ACTIVE（本县区）" />
    </div>
  );
}
