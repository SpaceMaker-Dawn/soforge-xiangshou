import { useState } from "react";
import { Link } from "react-router-dom";
import { loginSchema, type CaptchaResult } from "@guard-care/contracts";
import { SoAlert, SoButton, SoCheckbox, SoField, SoInput } from "soforge-design";
import { CaptchaField } from "./CaptchaField";
import { PasswordField } from "./PasswordField";

export interface PasswordStepValues {
  username: string;
  password: string;
  captchaId: string;
  captchaCode: string;
  remember: boolean;
}

interface Props {
  captcha: CaptchaResult | null;
  captchaLoading: boolean;
  onRefreshCaptcha: () => void;
  loading: boolean;
  error: string;
  /** 顶部提示（如长时间未操作自动退出后的说明） */
  notice?: string;
  initialUsername?: string;
  onSubmit: (values: PasswordStepValues) => void;
}

export function LoginPasswordStep({ captcha, captchaLoading, onRefreshCaptcha, loading, error, notice, initialUsername, onSubmit }: Props) {
  const [username, setUsername] = useState(initialUsername ?? "");
  const [password, setPassword] = useState("");
  const [captchaCode, setCaptchaCode] = useState("");
  const [remember, setRemember] = useState(Boolean(initialUsername));
  const [errors, setErrors] = useState<Record<string, string>>({});

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const parsed = loginSchema.safeParse({ username, password, captchaCode });
    const next: Record<string, string> = {};
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
    }
    if (!captcha?.captchaId) next.captchaCode = next.captchaCode || "图形验证码未加载，请点击刷新";
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    onSubmit({ username: username.trim(), password, captchaId: captcha!.captchaId, captchaCode: captchaCode.trim(), remember });
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit} noValidate>
      <div className="auth-form-head">
        <span className="auth-kicker">员工登录 · admin</span>
        <h2>登录守伴运营后台</h2>
        <p>使用管理员分配的账号或邮箱；首次登录会要求绑定 MFA 认证器。</p>
      </div>

      {notice && <SoAlert type="info" title="已安全退出" description={notice} />}

      {error && <SoAlert type="error" title="登录未通过" description={error} />}

      <SoField label="账号或邮箱" htmlFor="login-username" error={errors.username} required>
        <SoInput
          id="login-username"
          value={username}
          onValueChange={setUsername}
          placeholder="请输入账号或邮箱，如 admin 或 name@example.com"
          autoComplete="username"
          invalid={Boolean(errors.username)}
          autoFocus
        />
      </SoField>

      <PasswordField
        id="login-password"
        label="密码"
        value={password}
        onChange={setPassword}
        error={errors.password}
        placeholder="输入登录密码"
        autoComplete="current-password"
      />

      <CaptchaField
        captcha={captcha}
        captchaLoading={captchaLoading}
        code={captchaCode}
        onCodeChange={setCaptchaCode}
        onRefresh={onRefreshCaptcha}
        error={errors.captchaCode}
      />

      <div className="auth-row">
        <SoCheckbox checked={remember} onCheckedChange={setRemember} label="记住账号" />
        <Link className="auth-link" to="/forgot">
          忘记密码？
        </Link>
      </div>

      <SoButton type="submit" variant="primary" block loading={loading}>
        下一步 · 两步验证
      </SoButton>
      <p className="auth-note">仅限授权员工使用；连续 5 次失败将锁定 15 分钟。</p>
    </form>
  );
}
