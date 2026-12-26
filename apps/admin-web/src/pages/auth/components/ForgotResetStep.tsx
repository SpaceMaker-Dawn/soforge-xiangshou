import { useState } from "react";
import { forgotResetSchema } from "@guard-care/contracts";
import { SoAlert, SoButton } from "soforge-design";
import { PasswordField } from "./PasswordField";
import { PasswordStrength } from "./PasswordStrength";

interface Props {
  loading: boolean;
  error: string;
  onSubmit: (password: string) => void;
  onBack: () => void;
}

export function ForgotResetStep({ loading, error, onSubmit, onBack }: Props) {
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = forgotResetSchema.safeParse({ password, confirmPassword });
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit(password);
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">找回密码 · 第 3 步 / 3</span>
        <h2>设置新密码</h2>
        <p>重置成功后原密码与全部已登录会话立即失效。</p>
      </div>
      {error && <SoAlert type="error" title="重置失败" description={error} />}
      <PasswordField
        id="forgot-new-password"
        label="新密码"
        value={password}
        onChange={setPassword}
        error={errors.password}
        placeholder="8–64 位，含字母与数字"
        autoComplete="new-password"
      />
      <PasswordStrength password={password} />
      <PasswordField
        id="forgot-confirm-password"
        label="确认新密码"
        value={confirmPassword}
        onChange={setConfirmPassword}
        error={errors.confirmPassword}
        placeholder="再次输入新密码"
        autoComplete="new-password"
      />
      <div className="auth-actions">
        <SoButton type="button" variant="ghost" onClick={onBack} disabled={loading}>
          上一步
        </SoButton>
        <SoButton type="submit" variant="primary" loading={loading}>
          确认重置密码
        </SoButton>
      </div>
    </form>
  );
}
