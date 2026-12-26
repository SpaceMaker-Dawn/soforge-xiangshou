import { ORDER_STATUSES, type OrderStatus } from "@guard-care/contracts";

export function orderStatusLabel(status: string): string {
  return ORDER_STATUSES.find((s) => s.code === status)?.label ?? status;
}

export function orderStatusTone(status: string): "default" | "primary" | "success" | "warning" | "danger" | "info" {
  return ORDER_STATUSES.find((s) => s.code === status)?.tone ?? "default";
}

/** DISPATCH_DELAY_MS: orders still PAID/DISPATCHING after 5 minutes are flagged overdue for dispatch. */
export const DISPATCH_DELAY_MS = 5 * 60 * 1000;

export function isDispatchOverdue(createdAt: number, status: string, nowMs: number): boolean {
  if (status !== "PAID" && status !== "DISPATCHING") return false;
  return nowMs - createdAt > DISPATCH_DELAY_MS;
}

export function canAssignOrder(status: string): boolean {
  return status === "PAID" || status === "DISPATCHING";
}

export function canReassignOrder(status: string): boolean {
  return status === "ASSIGNED" || status === "ACCEPTED";
}

export function canForceCompleteOrder(status: string): boolean {
  return status === "IN_SERVICE" || status === "PENDING_CONFIRM";
}

/** Management roles allowed to dispatch (mirrors Casbin: dispatcher, inherited by county_manager/platform_admin). */
export function canDispatchRole(roleCode: string | null | undefined): boolean {
  return roleCode === "dispatcher" || roleCode === "county_manager" || roleCode === "platform_admin";
}

/** Management roles allowed to force-complete (Casbin: county_manager, inherited by platform_admin). */
export function canForceCompleteRole(roleCode: string | null | undefined): boolean {
  return roleCode === "county_manager" || roleCode === "platform_admin";
}

export function passwordPolicyError(pwd: string): string {
  if (pwd.length < 8 || pwd.length > 64) return "密码长度需为 8–64 位";
  if (/\s/.test(pwd)) return "密码不能包含空格";
  if (!/[A-Za-z]/.test(pwd) || !/\d/.test(pwd)) return "密码需同时包含字母与数字";
  return "";
}

export interface PasswordStrength {
  score: 0 | 1 | 2 | 3 | 4;
  label: string;
}

export function passwordStrength(pwd: string): PasswordStrength {
  if (!pwd) return { score: 0, label: "未输入" };
  let score = 0;
  if (pwd.length >= 8) score++;
  if (pwd.length >= 12) score++;
  if (/[A-Za-z]/.test(pwd) && /\d/.test(pwd)) score++;
  if (/[^A-Za-z0-9]/.test(pwd)) score++;
  const clamped = Math.min(score, 4) as 0 | 1 | 2 | 3 | 4;
  const labels = ["很弱", "弱", "中", "强", "很强"];
  return { score: clamped, label: labels[clamped] };
}

export function validUsername(username: string): boolean {
  return /^[a-z0-9][a-z0-9._-]{2,31}$/.test(username.trim());
}

export function validPhone(phone: string): boolean {
  return /^1\d{10}$/.test(phone.trim());
}

export function maskPhone(phone: string): string {
  const p = phone.trim();
  if (p.length < 7) return "****";
  return `${p.slice(0, 3)}****${p.slice(-4)}`;
}

export function formatDateTime(ms: number | null | undefined): string {
  if (!ms || !Number.isFinite(ms)) return "—";
  try {
    const parts = new Intl.DateTimeFormat("zh-CN", {
      timeZone: "Asia/Shanghai",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    }).formatToParts(new Date(ms));
    const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "";
    return `${get("year")}-${get("month")}-${get("day")} ${get("hour")}:${get("minute")}:${get("second")}`;
  } catch {
    return "—";
  }
}

export function formatDate(ms: number | null | undefined): string {
  const full = formatDateTime(ms);
  return full === "—" ? full : full.slice(0, 10);
}

export function formatTimeShort(ms: number | null | undefined): string {
  const full = formatDateTime(ms);
  return full === "—" ? full : full.slice(5, 16);
}

/** Integer-cent formatting to yuan with two decimals; never uses floating point arithmetic for the integer part. */
/** 基点 → 百分数标签，与后端 internal/shared/kernel/fee.PercentLabel 同规则（去尾随 0）。 */
export function feePercentLabel(bps: number | null | undefined): string {
  if (!Number.isFinite(bps as number)) return "";
  const value = (bps as number) / 100;
  return String(Number(value.toFixed(2)));
}

export function formatYuan(cents: number | null | undefined): string {
  if (cents === null || cents === undefined || !Number.isFinite(cents)) return "—";
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(Math.trunc(cents));
  const integer = Math.trunc(abs / 100);
  const fraction = String(abs % 100).padStart(2, "0");
  const withGroups = String(integer).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${sign}¥${withGroups}.${fraction}`;
}
