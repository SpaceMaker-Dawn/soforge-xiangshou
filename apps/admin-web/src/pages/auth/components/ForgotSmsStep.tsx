import { useState } from "react";
import { forgotVerifySchema } from "@guard-care/contracts";
import { SoAlert, SoButton, SoField, SoInput } from "soforge-design";

interface Props {
  username: string;
  maskedPhone: string;
  devCode?: string;
  loading: boolean;
  error: string;
  countdown: number;
  onResend: () => void;
  onSubmit: (code: string) => void;
  onBack: () => void;
}

export function ForgotSmsStep({ username, maskedPhone, devCode, loading, error, countdown, onResend, onSubmit, onBack }: Props) {
  const [code, setCode] = useState("");
  const [localError, setLocalError] = useState("");

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = forgotVerifySchema.safeParse({ username, code });
    if (!parsed.success) {
      setLocalError(parsed.error.issues[0]?.message ?? "请输入 6 位短信验证码");
      return;
    }
    setLocalError("");
    onSubmit(code.trim());
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">找回密码 · 第 2 步 / 3</span>
        <h2>短信验证</h2>
        <p>
          验证码已发送至账号绑定手机 <strong>{maskedPhone || "—"}</strong>，10 分钟内有效。
        </p>
      </div>
      {error && <SoAlert type="error" title="验证失败" description={error} />}
      {devCode && (
        <SoAlert
          type="info"
          title="本地开发验证码"
          description={`仅 dev 环境回显：${devCode}`}
        />
      )}
      <SoField label="短信验证码" htmlFor="forgot-code" error={localError} required>
        <SoInput
          id="forgot-code"
          value={code}
          onValueChange={(v) => setCode(v.replace(/\D/g, "").slice(0, 6))}
          placeholder="6 位数字验证码"
          inputMode="numeric"
          maxLength={6}
          invalid={Boolean(localError)}
          autoFocus
        />
      </SoField>
      <div className="auth-row">
        <SoButton type="button" variant="ghost" size="small" onClick={onBack} disabled={loading}>
          上一步
        </SoButton>
        <button type="button" className="link-btn" onClick={onResend} disabled={countdown > 0 || loading}>
          {countdown > 0 ? `${countdown}s 后可重发` : "重新发送"}
        </button>
      </div>
      <SoButton type="submit" variant="primary" block loading={loading}>
        下一步 · 设置新密码
      </SoButton>
    </form>
  );
}
