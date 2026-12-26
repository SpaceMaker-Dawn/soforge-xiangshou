import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { changePasswordSchema } from "@guard-care/contracts";
import { SoAlert, SoButton, message } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { PasswordField } from "./components/PasswordField";
import { PasswordStrength } from "./components/PasswordStrength";

export function ChangePasswordPage() {
  const navigate = useNavigate();
  const { clearSession } = useAuth();
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    const parsed = changePasswordSchema.safeParse({ oldPassword, newPassword, confirmPassword });
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    setLoading(true);
    try {
      await api.post("/admin/auth/password/change", { oldPassword, newPassword });
      message.success("密码已修改，请使用新密码重新登录");
      clearSession();
      navigate("/login", { replace: true });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  return (
    <form className="auth-form" onSubmit={(e) => void handleSubmit(e)} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">首次登录 · 安全步骤</span>
        <h2>修改初始密码</h2>
        <p>当前账号使用初始密码（或需定期更换）。修改成功后会吊销全部已登录会话，需用新密码重新登录。</p>
      </div>
      {error && <SoAlert type="error" title="修改未通过" description={error} />}

      <PasswordField
        id="change-old-password"
        label="当前密码"
        value={oldPassword}
        onChange={setOldPassword}
        error={errors.oldPassword}
        placeholder="输入当前登录密码"
        autoComplete="current-password"
        autoFocus
      />
      <PasswordField
        id="change-new-password"
        label="新密码"
        value={newPassword}
        onChange={setNewPassword}
        error={errors.newPassword}
        placeholder="8–64 位，含字母与数字"
        autoComplete="new-password"
      />
      <PasswordStrength password={newPassword} />
      <PasswordField
        id="change-confirm-password"
        label="确认新密码"
        value={confirmPassword}
        onChange={setConfirmPassword}
        error={errors.confirmPassword}
        placeholder="再次输入新密码"
        autoComplete="new-password"
      />

      <SoButton type="submit" variant="primary" block loading={loading}>
        确认修改并重新登录
      </SoButton>
      <p className="auth-note">修改成功会写入审计日志（操作人、时间、来源）；请勿使用其他系统相同密码。</p>
    </form>
  );
}
