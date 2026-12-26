import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { SoAlert, SoButton, SoSteps } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { ForgotAccountStep } from "./components/ForgotAccountStep";
import { ForgotSmsStep } from "./components/ForgotSmsStep";
import { ForgotResetStep } from "./components/ForgotResetStep";

interface ForgotSendResult {
  maskedPhone: string;
  sent: boolean;
  devCode?: string;
}
interface ForgotVerifyResult {
  resetToken: string;
  expiresAt: number;
}

const STEPS = [
  { title: "验证账号", key: "account" },
  { title: "短信验证", key: "sms" },
  { title: "设置新密码", key: "reset" },
];

export function ForgotPasswordPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [username, setUsername] = useState("");
  const [maskedPhone, setMaskedPhone] = useState("");
  const [devCode, setDevCode] = useState<string | undefined>();
  const [resetToken, setResetToken] = useState("");
  const [done, setDone] = useState(false);
  const [countdown, setCountdown] = useState(0);

  useEffect(() => {
    if (countdown <= 0) return;
    const t = window.setTimeout(() => setCountdown((c) => Math.max(0, c - 1)), 1000);
    return () => window.clearTimeout(t);
  }, [countdown]);

  async function sendCode(name: string) {
    setLoading(true);
    setError("");
    try {
      const res = await api.post<ForgotSendResult>("/admin/auth/password/forgot/send", { username: name }, { auth: false });
      setUsername(name);
      setMaskedPhone(res.maskedPhone);
      setDevCode(res.devCode);
      setStep(1);
      setCountdown(60);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }

  async function handleResend() {
    if (!username) return;
    setLoading(true);
    setError("");
    try {
      const res = await api.post<ForgotSendResult>("/admin/auth/password/forgot/send", { username }, { auth: false });
      setMaskedPhone(res.maskedPhone);
      setDevCode(res.devCode);
      setCountdown(60);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }

  async function verifyCode(code: string) {
    setLoading(true);
    setError("");
    try {
      const res = await api.post<ForgotVerifyResult>(
        "/admin/auth/password/forgot/verify",
        { username, code },
        { auth: false },
      );
      setResetToken(res.resetToken);
      setStep(2);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }

  async function resetPassword(newPassword: string) {
    setLoading(true);
    setError("");
    try {
      await api.post("/admin/auth/password/forgot/reset", { resetToken, newPassword }, { auth: false });
      setDone(true);
      setStep(3);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="auth-form">
      <div className="auth-form-head">
        <span className="auth-kicker">员工账号 · 找回密码</span>
        <h2>{done ? "密码已重置" : "忘了密码，先证明是你。"}</h2>
        <p>支持账号或邮箱找回，需已绑定手机号；短信验证码 5 分钟内有效，60 秒可重发。</p>
      </div>

      <SoSteps items={STEPS} current={Math.min(step, 2)} className="auth-steps" />

      {done ? (
        <div className="forgot-done">
          <SoAlert
            type="success"
            title="密码重置成功"
            description="原密码与全部会话已失效。请使用新密码重新登录，并完成 MFA 两步验证。"
          />
          <SoButton variant="primary" block onClick={() => navigate("/login")}>
            返回登录
          </SoButton>
        </div>
      ) : step === 0 ? (
        <ForgotAccountStep loading={loading} error={error} onSubmit={(name) => void sendCode(name)} />
      ) : step === 1 ? (
        <ForgotSmsStep
          username={username}
          maskedPhone={maskedPhone}
          devCode={devCode}
          loading={loading}
          error={error}
          countdown={countdown}
          onResend={() => void handleResend()}
          onSubmit={(code) => void verifyCode(code)}
          onBack={() => {
            setStep(0);
            setError("");
          }}
        />
      ) : (
        <ForgotResetStep
          loading={loading}
          error={error}
          onSubmit={(pwd) => void resetPassword(pwd)}
          onBack={() => {
            setStep(1);
            setError("");
          }}
        />
      )}
    </div>
  );
}
