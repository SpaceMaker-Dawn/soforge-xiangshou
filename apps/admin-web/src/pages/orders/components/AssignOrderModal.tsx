import { useEffect, useState } from "react";
import {
  assignOrderSchema,
  reassignOrderSchema,
  type CaregiverListResult,
  type OrderListItem,
} from "@guard-care/contracts";
import { orderStatusLabel } from "@guard-care/domain-rules";
import { SoAlert, SoButton, SoField, SoInput, SoModal, SoSelect, SoTag } from "soforge-design";
import { api, errorMessage } from "../../../lib/api";
import { OrderStatusTag } from "../../../components/order/OrderStatusTag";

const RELEASE_VALUE = "__release__";

export type AssignMode = "assign" | "reassign";

export interface AssignSubmit {
  caregiverId: string;
  reason: string;
}

interface Props {
  open: boolean;
  mode: AssignMode;
  order: OrderListItem | null;
  submitting: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (input: AssignSubmit) => void;
}

const REQUIRED_CREDENTIALS = ["HEALTH_CERT", "TRAINING_PASS", "INSURANCE"] as const;

function credentialIssues(c: CaregiverListResult["items"][number], nowMs: number): string[] {
  const has = (type: string) =>
    c.credentials.some((x) => x.type === type && x.verified && x.expiresAt > nowMs);
  const issues: string[] = [];
  for (const type of REQUIRED_CREDENTIALS) {
    if (!has(type)) issues.push(type === "HEALTH_CERT" ? "健康证缺失/过期" : type === "TRAINING_PASS" ? "培训未通过/过期" : "保险缺失/过期");
  }
  if (!has("CARE_AIDE_LEVEL")) issues.push("护理员证缺失/过期（部分服务必需）");
  return issues;
}

export function AssignOrderModal({ open, mode, order, submitting, error, onClose, onSubmit }: Props) {
  const [caregivers, setCaregivers] = useState<CaregiverListResult["items"]>([]);
  const [caregiverLoading, setCaregiverLoading] = useState(false);
  const [caregiverId, setCaregiverId] = useState("");
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const isReassign = mode === "reassign";

  useEffect(() => {
    if (!open) return;
    setCaregiverId("");
    setReason("");
    setErrors({});
    setCaregivers([]);
    setCaregiverLoading(true);
    api
      .get<CaregiverListResult>("/admin/caregivers", { query: { limit: 100 } })
      .then((res) => setCaregivers(res.items))
      .catch(() => setCaregivers([]))
      .finally(() => setCaregiverLoading(false));
  }, [open]);

  if (!order) return null;
  const active = caregivers.filter((c) => c.status === "ACTIVE");
  const options = active
    .map((c) => {
      const issues = credentialIssues(c, Date.now());
      return { value: c.id, label: `${c.name}${issues.length ? `（${issues.join("、")}）` : "（证照齐全，以服务端校验为准）"}`, issues };
    })
    .sort((a, b) => a.issues.length - b.issues.length)
    .map(({ value, label }) => ({ value, label }));
  if (isReassign) {
    options.unshift({ value: RELEASE_VALUE, label: "仅释放回派单池（不指定新陪护员）" });
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const next: Record<string, string> = {};
    if (!caregiverId) {
      next.caregiverId = isReassign ? "请选择新陪护员或选择「仅释放回派单池」" : "请选择要指派的陪护员";
    }
    const payload = {
      caregiverId: caregiverId === RELEASE_VALUE ? "" : caregiverId,
      reason: reason.trim() || undefined,
    };
    const schema = isReassign ? reassignOrderSchema : assignOrderSchema;
    const parsed = schema.safeParse(payload);
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit({
      caregiverId: payload.caregiverId ?? "",
      reason: reason.trim(),
    });
  }

  return (
    <SoModal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={isReassign ? "改派 / 释放" : "人工指派"}
      description={
        isReassign
          ? "改派会把订单先退回派单池（原邀约置为已取消）；选择新陪护员时会在同一事务内重新发起 90 秒邀约。"
          : "指派前服务端会做上岗资格硬校验（健康证 / 培训 / 保险 / 护理员证，按 SKU 要求）；通过后向陪护员发起 90 秒邀约。"
      }
      size="default"
      showFooter={false}
    >
      <form className="modal-form" onSubmit={handleSubmit} noValidate>
        {error && <SoAlert type="error" title="操作失败" description={error} />}
        <SoField label="订单">
          <div className="order-pick-order">
            <span className="mono">{order.orderNo}</span>
            <OrderStatusTag status={order.status} />
            <span className="cell-sub">{order.skuName}</span>
            {isReassign && order.caregiverId && (
              <SoTag tone="info" size="small">当前陪护员：{order.caregiverName || order.caregiverId.slice(0, 10) + "…"}</SoTag>
            )}
            <span className="cell-sub">{orderStatusLabel(order.status)}</span>
          </div>
        </SoField>
        <SoField
          label={isReassign ? "新陪护员（可选）" : "陪护员"}
          htmlFor="assign-caregiver"
          error={errors.caregiverId}
          hint={caregiverLoading ? "正在加载县区陪护员…" : "仅显示本县区 ACTIVE 陪护员，括号内为证照缺失提示"}
          required={!isReassign}
        >
          <SoSelect
            id="assign-caregiver"
            options={options}
            value={caregiverId || undefined}
            onValueChange={(v) => setCaregiverId(String(v ?? ""))}
            placeholder={caregiverLoading ? "加载中…" : "选择陪护员"}
            invalid={Boolean(errors.caregiverId)}
          />
        </SoField>
        <SoField
          label="原因 / 备注"
          htmlFor="assign-reason"
          error={errors.reason}
          hint={isReassign ? "必填，写入审计与状态日志" : "选填；留空默认「人工指派」"}
          required={isReassign}
        >
          <SoInput
            id="assign-reason"
            value={reason}
            onValueChange={setReason}
            placeholder={isReassign ? "例如：原陪护员档期冲突，改派" : "例如：按排班优先指派"}
            maxLength={200}
            invalid={Boolean(errors.reason)}
          />
        </SoField>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={onClose} disabled={submitting}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary" loading={submitting}>
            {isReassign ? "确认改派" : "确认指派"}
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
