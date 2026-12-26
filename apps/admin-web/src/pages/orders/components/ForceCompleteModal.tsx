import { useEffect, useState } from "react";
import { forceCompleteSchema, type OrderListItem } from "@guard-care/contracts";
import { orderStatusLabel } from "@guard-care/domain-rules";
import { SoAlert, SoButton, SoCheckbox, SoField, SoInput, SoModal } from "soforge-design";
import { OrderStatusTag } from "../../../components/order/OrderStatusTag";

interface Props {
  open: boolean;
  order: OrderListItem | null;
  submitting: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (reason: string, confirm: boolean) => void;
}

export function ForceCompleteModal({ open, order, submitting, error, onClose, onSubmit }: Props) {
  const [reason, setReason] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!open) return;
    setReason("");
    setConfirm(false);
    setErrors({});
  }, [open]);

  if (!order) return null;

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = forceCompleteSchema.safeParse({ reason: reason.trim(), confirm });
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit(reason.trim(), true);
  }

  return (
    <SoModal
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title="强制完成"
      description="仅限服务中 / 待家属确认的订单；强制完成写入状态日志与审计日志（操作者、原因），家属确认环节被跳过。"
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
            <span className="cell-sub">{orderStatusLabel(order.status)}</span>
          </div>
        </SoField>
        <SoField label="强制完成原因" htmlFor="force-reason" error={errors.reason} hint="写入 order_status_logs 与 audit_logs，最多 200 字" required>
          <SoInput
            id="force-reason"
            value={reason}
            onValueChange={setReason}
            placeholder="例如：家属失联，电话确认服务完成后关闭"
            maxLength={200}
            invalid={Boolean(errors.reason)}
          />
        </SoField>
        <SoCheckbox
          checked={confirm}
          onCheckedChange={(v) => setConfirm(v === true)}
          label="我已与家属/运营电话确认，执行强制完成"
          description="未勾选时服务端拒绝该请求（42200）。"
        />
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={onClose} disabled={submitting}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary" loading={submitting}>
            确认强制完成
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
