import type { OrderStatusLog } from "@guard-care/contracts";

const TYPE_LABELS: Record<string, string> = {
  STAFF: "员工",
  CUSTOMER: "委托人",
  CAREGIVER: "陪护员",
  SYSTEM: "系统",
};

/** SYSTEM is rendered as「系统 · 岗位名」; humans show their snapshot name plus actor type. */
export function operatorLabel(log: Pick<OrderStatusLog, "operatorType" | "operatorId" | "operatorName">): string {
  if (log.operatorType === "SYSTEM") {
    return `系统 · ${log.operatorName || log.operatorId}`;
  }
  const name = log.operatorName || log.operatorId || "未知操作者";
  return `${name}（${TYPE_LABELS[log.operatorType] ?? log.operatorType}）`;
}
