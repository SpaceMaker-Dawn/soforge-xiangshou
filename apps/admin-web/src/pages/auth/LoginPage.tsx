import { useCallback, useEffect, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import type { CaptchaResult, LoginResult, TokenResult } from "@guard-care/contracts";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { LoginPasswordStep, type PasswordStepValues } from "./components/LoginPasswordStep";
import { LoginMfaStep } from "./components/LoginMfaStep";

const LAST_USERNAME_KEY = "gc_admin_last_username";

export function LoginPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { loginWithTokens } = useAuth();
  const [captcha, setCaptcha] = useState<CaptchaResult | null>(null);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [step, setStep] = useState<"password" | "mfa">("password");
  const [mfaResult, setMfaResult] = useState<LoginResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const initialUsername = localStorage.getItem(LAST_USERNAME_KEY) ?? "";

  const loadCaptcha = useCallback(async () => {
    setCaptchaLoading(true);
    try {
      const res = await api.get<CaptchaResult>("/admin/auth/captcha", { auth: false });
      setCaptcha(res);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setCaptchaLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCaptcha();
  }, [loadCaptcha]);

  async function handlePasswordSubmit(values: PasswordStepValues) {
    setLoading(true);
    setError("");
    try {
      const res = await api.post<LoginResult>(
        "/admin/auth/login",
        {
          username: values.username,
          password: values.password,
          captchaId: values.captchaId,
          captchaCode: values.captchaCode,
        },
        { auth: false },
      );
      if (values.remember) localStorage.setItem(LAST_USERNAME_KEY, values.username);
      else localStorage.removeItem(LAST_USERNAME_KEY);
      setMfaResult(res);
      setStep("mfa");
    } catch (e) {
      setError(errorMessage(e));
      await loadCaptcha();
    } finally {
      setLoading(false);
    }
  }

  async function handleMfaSubmit(code: string) {
    if (!mfaResult) return;
    setLoading(true);
    setError("");
    try {
      const res = await api.post<TokenResult>(
        "/admin/auth/mfa/verify",
        { mfaToken: mfaResult.mfaToken, code },
        { auth: false },
      );
      loginWithTokens(res);
      const redirect = searchParams.get("redirect");
      const safeRedirect = redirect && redirect.startsWith("/") && !redirect.startsWith("//") ? redirect : "";
      if (res.mustChangePassword) {
        navigate("/change-password", { replace: true });
      } else {
        navigate(safeRedirect || "/overview", { replace: true });
      }
    } catch (e) {
      setError(errorMessage(e));
      await loadCaptcha();
    } finally {
      setLoading(false);
    }
  }

  function handleBack() {
    setStep("password");
    setMfaResult(null);
    setError("");
    void loadCaptcha();
  }

  if (step === "mfa" && mfaResult) {
    return <LoginMfaStep result={mfaResult} loading={loading} error={error} onSubmit={(code) => void handleMfaSubmit(code)} onBack={handleBack} />;
  }

  return (
    <LoginPasswordStep
      captcha={captcha}
      captchaLoading={captchaLoading}
      onRefreshCaptcha={() => void loadCaptcha()}
      loading={loading}
      error={error}
      initialUsername={initialUsername}
      onSubmit={(values) => void handlePasswordSubmit(values)}
    />
  );
}
