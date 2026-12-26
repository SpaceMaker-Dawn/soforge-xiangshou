import { useCallback, useEffect, useState } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router-dom";
import type { CaptchaResult, LoginResult, TokenResult } from "@guard-care/contracts";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { LoginPasswordStep, type PasswordStepValues } from "./components/LoginPasswordStep";
import { LoginMfaStep } from "./components/LoginMfaStep";

const LAST_USERNAME_KEY = "gc_admin_last_username";
const IDLE_NOTICE = "长时间未操作，已自动退出登录以保护值守数据。请重新验证身份后再进入工作台。";

function readIdleNotice(): string {
  try {
    if (sessionStorage.getItem("gc_admin_logout_reason") === "idle") return IDLE_NOTICE;
  } catch {
    // 隐私模式下 sessionStorage 不可用时忽略
  }
  return "";
}

export function LoginPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const { loginWithTokens } = useAuth();
  const [captcha, setCaptcha] = useState<CaptchaResult | null>(null);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [step, setStep] = useState<"password" | "mfa">("password");
  const [mfaResult, setMfaResult] = useState<LoginResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [idleNotice] = useState(() => {
    const fromStorage = readIdleNotice();
    const fromState = (location.state as { reason?: string } | null)?.reason === "idle";
    return fromStorage || (fromState ? IDLE_NOTICE : "");
  });
  const initialUsername = localStorage.getItem(LAST_USERNAME_KEY) ?? "";

  // 一次性提示：读过后立即清除标记与 history state，刷新页面不再重复提示
  useEffect(() => {
    try {
      sessionStorage.removeItem("gc_admin_logout_reason");
    } catch {
      // ignore
    }
    const state = location.state as { reason?: string } | null;
    if (state?.reason) {
      navigate(`${location.pathname}${location.search}`, { replace: true, state: null });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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
      notice={idleNotice}
      initialUsername={initialUsername}
      onSubmit={(values) => void handlePasswordSubmit(values)}
    />
  );
}
