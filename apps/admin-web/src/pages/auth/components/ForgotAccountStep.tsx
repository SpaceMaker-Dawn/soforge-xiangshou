import { useState } from "react";
import { Link } from "react-router-dom";
import { forgotSendSchema } from "@guard-care/contracts";
import { SoAlert, SoButton, SoField, SoInput } from "soforge-design";

interface Props {
  loading: boolean;
  error: string;
  onSubmit: (username: string) => void;
}

export function ForgotAccountStep({ loading, error, onSubmit }: Props) {
  const [username, setUsername] = useState("");
  const [localError, setLocalError] = useState("");

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = forgotSendSchema.safeParse({ username });
    if (!parsed.success) {
      setLocalError(parsed.error.issues[0]?.message ?? "请输入正确的账号或邮箱");
      return;
    }
    setLocalError("");
    onSubmit(username.trim());
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">找回密码 · 第 1 步 / 3</span>
        <h2>验证账号</h2>
        <p>通过绑定手机号验证身份后重置密码。重置成功会立即吊销该账号所有已登录设备，并写入审计日志。</p>
      </div>
      {error && <SoAlert type="error" title="账号验证未通过" description={error} />}
      <SoField label="账号或邮箱" htmlFor="forgot-username" error={localError} required>
        <SoInput
          id="forgot-username"
          value={username}
          onValueChange={setUsername}
          placeholder="请输入账号或邮箱，如 admin 或 name@example.com"
          autoComplete="username"
          invalid={Boolean(localError)}
          autoFocus
        />
      </SoField>
      <SoButton type="submit" variant="primary" block loading={loading}>
        下一步 · 发送短信验证码
      </SoButton>
      <div className="auth-row auth-row-center">
        <Link className="auth-link" to="/login">
          返回登录
        </Link>
      </div>
    </form>
  );
}
