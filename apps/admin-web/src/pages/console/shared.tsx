import type { ReactNode } from "react";
import { SoAlert } from "soforge-design";

export function PageHead({ kicker, title, desc, actions }: { kicker: string; title: string; desc: string; actions?: ReactNode }) {
  return (
    <div className="page-head">
      <div>
        <div className="page-kicker">{kicker}</div>
        <h1>{title}</h1>
        <p>{desc}</p>
      </div>
      {actions && <div className="page-actions">{actions}</div>}
    </div>
  );
}

export function ErrorAlert({ error }: { error: string }) {
  if (!error) return null;
  return <SoAlert type="error" title="加载或操作失败" description={error} />;
}

export function statusTone(status: string): "success" | "danger" | "warning" | "primary" | "default" {
  const s = (status || "").toUpperCase();
  if (["ACTIVE", "VALID", "PUBLISHED", "PAID", "SUCCESS", "COMPLETED", "CLOSED", "BALANCED", "VERIFIED"].includes(s)) return "success";
  if (["SUSPENDED", "FROZEN", "EXPIRED", "FAILED", "BLACKLISTED", "DISABLED", "REJECTED", "DIFF", "REFUND_IN_TRANSIT"].includes(s)) return "danger";
  if (["ONBOARDING", "PENDING", "PENDING_REVIEW", "PENDING_ACTIVATION", "DRAFT", "INVESTIGATING", "OPEN", "EXPIRING", "PENDING_PAYMENT"].includes(s)) return "warning";
  return "default";
}

export const STATUS_LABELS: Record<string, string> = {
  ACTIVE: "生效/可接单",
  ONBOARDING: "待入驻审核",
  SUSPENDED: "已暂停",
  BLACKLISTED: "已拉黑",
  DISABLED: "已停用",
  PENDING_REVIEW: "待审核",
  PENDING_ACTIVATION: "待激活",
  VALID: "有效",
  EXPIRED: "已过期",
  DRAFT: "草稿",
  PUBLISHED: "已发布",
  ARCHIVED: "已归档",
  OPEN: "待受理",
  INVESTIGATING: "调查中",
  CLOSED: "已结案",
  ACCRUED: "待结算",
  FROZEN: "已冻结",
  SETTLED: "已结算",
  PENDING: "待处理",
  PAID: "已打款",
  SUCCESS: "成功",
  FAILED: "失败",
  BALANCED: "已平账",
  DIFF: "有差异",
  REFUND_IN_TRANSIT: "退款在途",
  VALID_LICENSE: "有效",
};

export function labelOf(s: string): string {
  return STATUS_LABELS[(s || "").toUpperCase()] || s || "—";
}

export function formatDate(ms?: number | null): string {
  if (!ms) return "—";
  return new Date(ms).toLocaleDateString("zh-CN", { timeZone: "Asia/Shanghai" });
}

export function formatDateTime(ms?: number | null): string {
  if (!ms) return "—";
  return new Date(ms).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai", hour12: false });
}

export function yuan(cents?: number | null): string {
  if (cents == null) return "—";
  return "¥" + (cents / 100).toFixed(2);
}
