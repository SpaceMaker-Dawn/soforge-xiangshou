import { useEffect, useState } from "react";
import { SoAlert, SoButton, SoField, SoInput, SoModal, message } from "soforge-design";
import { useProfile, type StaffProfile } from "../../../stores/profile";

interface Props {
  open: boolean;
  profile: StaffProfile;
  onOpenChange: (open: boolean) => void;
}

const NAME_RE = /^[\u4e00-\u9fa5A-Za-z·]{2,20}$/;
const ID_RE = /^\d{17}[\dX]$/;

export function RealNameModal({ open, profile, onOpenChange }: Props) {
  const { updateProfile } = useProfile();
  const [name, setName] = useState("");
  const [idNo, setIdNo] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setName(profile.realName || "");
    setIdNo("");
    setError("");
  }, [open, profile.realName]);

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    const trimmedName = name.trim();
    const normalizedId = idNo.trim().toUpperCase();
    if (!NAME_RE.test(trimmedName)) {
      setError("请输入 2–20 位中文或字母姓名（与身份证一致）。");
      return;
    }
    if (!ID_RE.test(normalizedId)) {
      setError("请输入正确的 18 位身份证号（末位可为 X）。");
      return;
    }
    updateProfile({
      realName: trimmedName,
      idMasked: `${normalizedId.slice(0, 4)}**********${normalizedId.slice(-4)}`,
      realStatus: "待复核",
    });
    message.success("实名信息已提交修改（本地预览）· 状态：待复核");
    onOpenChange(false);
  }

  return (
    <SoModal
      open={open}
      onOpenChange={onOpenChange}
      title="修改实名信息"
      description="实名信息用于账号安全与审计追溯。提交后状态变为「待复核」，需重新完成实名核验；证件号仅脱敏保存与展示（本地预览）。"
      showFooter={false}
    >
      <form className="modal-form" onSubmit={handleSubmit} noValidate>
        {error && <SoAlert type="error" description={error} />}
        <div className="form-grid-2">
          <SoField label="真实姓名" htmlFor="real-name-input" required>
            <SoInput
              id="real-name-input"
              value={name}
              onValueChange={setName}
              placeholder="与身份证一致"
              autoComplete="off"
              invalid={Boolean(error)}
            />
          </SoField>
          <SoField label="身份证号" htmlFor="real-id-input" required>
            <SoInput
              id="real-id-input"
              value={idNo}
              onValueChange={(value) => setIdNo(value.replace(/[^\dXx]/g, "").slice(0, 18).toUpperCase())}
              placeholder="18 位身份证号"
              autoComplete="off"
              invalid={Boolean(error)}
            />
          </SoField>
        </div>
        <div className="readonly-value">
          当前证件号：<span className="mono">{profile.idMasked || "未登记"}</span> · 修改后需重新核验
        </div>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary">
            提交修改
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
