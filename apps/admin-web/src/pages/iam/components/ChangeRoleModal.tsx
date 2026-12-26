import { useEffect, useState } from "react";
import { ASSIGNABLE_ROLES, changeRoleSchema, roleLabel, type StaffItem } from "@guard-care/contracts";
import { SoAlert, SoButton, SoField, SoInput, SoModal, SoSelect } from "soforge-design";

interface Props {
  target: StaffItem | null;
  submitting: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (roleCode: string, reason: string) => void;
}

const roleOptions = ASSIGNABLE_ROLES.map((r) => ({ label: `${r.label}（${r.code}）`, value: r.code }));

export function ChangeRoleModal({ target, submitting, error, onClose, onSubmit }: Props) {
  const [roleCode, setRoleCode] = useState("dispatcher");
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!target) return;
    setRoleCode(target.roleCode);
    setReason("");
    setErrors({});
  }, [target]);

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = changeRoleSchema.safeParse({ roleCode, reason });
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    if (next.roleCode === undefined && target && roleCode === target.roleCode) {
      next.roleCode = "请选择与当前不同的管理身份";
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit(roleCode, reason.trim());
  }

  return (
    <SoModal
      open={Boolean(target)}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={target ? `调整角色 · ${target.name}` : "调整角色"}
      description="调整角色绑定会写入审计日志（操作人、原角色、新角色、原因），需二次确认。"
      showFooter={false}
    >
      <form className="modal-form" onSubmit={handleSubmit} noValidate>
        {error && <SoAlert type="error" title="调整失败" description={error} />}
        <SoField label="当前管理身份">
          <div className="readonly-value">
            {target ? `${roleLabel(target.roleCode)}（role:${target.roleCode}）` : "—"}
          </div>
        </SoField>
        <SoField label="新管理身份" htmlFor="role-new" error={errors.roleCode} required>
          <SoSelect id="role-new" options={roleOptions} value={roleCode} onValueChange={(v) => setRoleCode(String(v ?? ""))} />
        </SoField>
        <SoField label="调整原因" htmlFor="role-reason" error={errors.reason} required>
          <SoInput id="role-reason" value={reason} onValueChange={setReason} placeholder="例如：转岗客服 / 县站负责人调整" invalid={Boolean(errors.reason)} />
        </SoField>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={onClose} disabled={submitting}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary" loading={submitting}>
            确认调整
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
