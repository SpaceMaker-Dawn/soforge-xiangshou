import type { OverviewDTO } from "@guard-care/contracts";
import { formatYuan } from "@guard-care/domain-rules";
import { KpiCard } from "./KpiCard";

export function OverviewKpiGrid({ data }: { data: OverviewDTO }) {
  return (
    <div className="kpi-grid">
      <KpiCard
        label="管理账号（活跃 / 总数）"
        value={`${data.staffActive} / ${data.staffTotal}`}
        hint="首个超管由初始化创建，其余由超管开通"
        tone="green"
      />
      <KpiCard label="系统身份岗位" value={data.systemActorCount} hint="system_actors 初始化写入 · 不登录" />
      <KpiCard label="待派单" value={data.pendingDispatch} hint="状态 DISPATCHING · 需人工指派/改派" tone="amber" />
      <KpiCard label="服务中订单" value={data.inServiceOrders} hint="状态 IN_SERVICE" tone="blue" />
      <KpiCard label="今日订单" value={data.todayOrders} hint={`统计日 ${data.date}（Asia/Shanghai）`} />
      <KpiCard label="今日已收款（GMV）" value={formatYuan(data.todayGmvCents)} hint="已支付 / 已付定金订单 paid_cents 合计" tone="green" />
      <KpiCard label="活跃陪护员" value={data.caregiversActive} hint="caregivers.status = ACTIVE" />
      <KpiCard label="开放事故工单" value={data.openIncidents} hint="OPEN / INVESTIGATING" tone={data.openIncidents > 0 ? "red" : "default"} />
    </div>
  );
}
