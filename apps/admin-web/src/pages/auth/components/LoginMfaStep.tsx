import { useState } from "react";
import { mfaSchema, type LoginResult } from "@guard-care/contracts";
import { SoAlert, SoButton, SoField } from "soforge-design";
import { MfaBindPanel } from "./MfaBindPanel";
import { OtpInput } from "./OtpInput";

interface Props {
  result: LoginResult;
  loading: boolean;
  error: string;
  onSubmit: (code: string) => void;
  onBack: () => void;
}

export function LoginMfaStep({ result, loading, error, onSubmit, onBack }: Props) {
  const [code, setCode] = useState("");
  const [localError, setLocalError] = useState("");

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = mfaSchema.safeParse({ code: code.trim() });
    if (!parsed.success) {
      setLocalError(parsed.error.issues[0]?.message ?? "请输入 6 位动态验证码");
      return;
    }
    setLocalError("");
    onSubmit(code.trim());
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">两步验证 · MFA</span>
        <h2>{result.mfaBindRequired ? "首次登录：绑定 MFA 认证器" : "请输入 6 位动态验证码"}</h2>
        <p>
          {result.mfaBindRequired
            ? "任选一种方式把账号添加到认证器 App（如 Microsoft Authenticator / Google Authenticator）：扫描下方二维码，或手动输入密钥，再输入生成的 6 位动态码完成绑定。"
            : "打开已绑定的认证器 App，输入当前 6 位动态码。"}
        </p>
      </div>

      {error && <SoAlert type="error" title="验证未通过" description={error} />}

      {result.mfaBindRequired && result.mfaSecret && (
        <MfaBindPanel secret={result.mfaSecret} otpauthUri={result.otpauthUri} />
      )}

      <SoField label="6 位动态验证码" htmlFor="mfa-code" error={localError} required>
        <OtpInput
          id="mfa-code"
          value={code}
          onChange={setCode}
          length={6}
          invalid={Boolean(localError)}
          autoFocus
          ariaLabel="6 位动态验证码"
        />
      </SoField>

      <div className="auth-actions">
        <SoButton type="button" variant="ghost" onClick={onBack} disabled={loading}>
          返回上一步
        </SoButton>
        <SoButton type="submit" variant="primary" loading={loading}>
          验证并进入工作台
        </SoButton>
      </div>
      <p className="auth-note">登录会话最长保持 7 天，退出登录会立即吊销会话；公共电脑请勿勾选「记住账号」。</p>
    </form>
  );
}
