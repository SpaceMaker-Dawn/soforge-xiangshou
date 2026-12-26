import { useEffect, useState } from "react";
import { ASSIGNABLE_ROLES, createStaffSchema, type CreateStaffInput } from "@guard-care/contracts";
import { SoAlert, SoButton, SoField, SoInput, SoModal, SoSelect } from "soforge-design";
import { PasswordField } from "../../auth/components/PasswordField";

interface Props {
  open: boolean;
  submitting: boolean;
  error: string;
  defaultCountyId: string;
  onOpenChange: (open: boolean) => void;
  onSubmit: (input: CreateStaffInput) => void;
}

const roleOptions = ASSIGNABLE_ROLES.map((r) => ({ label: `${r.label}（${r.code}）`, value: r.code }));

export function CreateAccountModal({ open, submitting, error, defaultCountyId, onOpenChange, onSubmit }: Props) {
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [phone, setPhone] = useState("");
  const [roleCode, setRoleCode] = useState("dispatcher");
  const [countyId, setCountyId] = useState(defaultCountyId);
  const [initialPassword, setInitialPassword] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!open) return;
    setUsername("");
    setEmail("");
    setName("");
    setPhone("");
    setRoleCode("dispatcher");
    setCountyId(defaultCountyId);
    setInitialPassword("");
    setErrors({});
  }, [open, defaultCountyId]);

  const requiresCounty = roleCode !== "platform_admin";

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const payload: CreateStaffInput = {
      username: username.trim(),
      email: email.trim().toLowerCase(),
      name: name.trim(),
      phone: phone.trim(),
      roleCode: roleCode as CreateStaffInput["roleCode"],
      countyId: requiresCounty ? countyId.trim() : "",
      initialPassword,
    };
    const parsed = createStaffSchema.safeParse(payload);
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    if (requiresCounty && !payload.countyId) next.countyId = "经理 / 运营 / 客服 / 财务须指定所属县区";
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit(payload);
  }

  return (
    <SoModal
      open={open}
      onOpenChange={onOpenChange}
      title="新建员工账号"
      description="账号由超管分配管理身份与县区范围；首次登录强制修改初始密码并绑定 MFA。"
      size="large"
      showFooter={false}
    >
      <form className="modal-form" onSubmit={handleSubmit} noValidate>
        {error && <SoAlert type="error" title="创建失败" description={error} />}
        <div className="form-grid-2">
          <SoField label="账号（小写字母 / 数字）" htmlFor="new-username" error={errors.username} required>
            <SoInput id="new-username" value={username} onValueChange={setUsername} placeholder="例如 lin.lan" invalid={Boolean(errors.username)} />
          </SoField>
          <SoField label="邮箱" htmlFor="new-email" error={errors.email} hint="用于登录与找回密码，唯一" required>
            <SoInput id="new-email" value={email} onValueChange={setEmail} placeholder="例如 lin.lan@example.com" invalid={Boolean(errors.email)} />
          </SoField>
          <SoField label="姓名" htmlFor="new-name" error={errors.name} required>
            <SoInput id="new-name" value={name} onValueChange={setName} placeholder="员工真实姓名" invalid={Boolean(errors.name)} />
          </SoField>
          <SoField label="绑定手机号" htmlFor="new-phone" error={errors.phone} hint="用于找回密码短信验证" required>
            <SoInput id="new-phone" value={phone} onValueChange={(v) => setPhone(v.replace(/\D/g, "").slice(0, 11))} placeholder="11 位手机号" invalid={Boolean(errors.phone)} />
          </SoField>
          <SoField label="管理身份" htmlFor="new-role" error={errors.roleCode} required>
            <SoSelect id="new-role" options={roleOptions} value={roleCode} onValueChange={(v) => setRoleCode(String(v ?? ""))} />
          </SoField>
          <SoField
            label="所属县区 ID"
            htmlFor="new-county"
            error={errors.countyId}
            hint={requiresCounty ? "非超管身份必须限定县区" : "超管为平台范围（*），无需县区"}
            required={requiresCounty}
          >
            <SoInput id="new-county" value={requiresCounty ? countyId : ""} onValueChange={setCountyId} disabled={!requiresCounty} placeholder="县区 ULID（默认取 config web.admin.defaultCountyId）" invalid={Boolean(errors.countyId)} />
          </SoField>
          <PasswordField
            id="new-initial-password"
            label="初始密码"
            value={initialPassword}
            onChange={setInitialPassword}
            error={errors.initialPassword}
            placeholder="8–64 位，含字母与数字"
            autoComplete="new-password"
          />
        </div>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)} disabled={submitting}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary" loading={submitting}>
            创建账号
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
