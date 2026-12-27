import { useEffect, useState } from "react";
import { SoAlert, SoButton, SoField, SoInput, SoModal, message } from "soforge-design";
import { useProfile, type StaffProfile } from "../../../stores/profile";

interface Props {
  mode: "email" | "phone" | null;
  profile: StaffProfile;
  onClose: () => void;
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/;
const PHONE_RE = /^1[3-9]\d{9}$/;

export function ContactModal({ mode, profile, onClose }: Props) {
  const { updateProfile } = useProfile();
  const isEmail = mode === "email";
  const [value, setValue] = useState("");
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [seconds, setSeconds] = useState(0);

  useEffect(() => {
    if (!mode) return;
    setValue("");
    setCode("");
    setError("");
    setSeconds(0);
  }, [mode]);

  useEffect(() => {
    if (seconds <= 0) return;
    const timer = window.setTimeout(() => setSeconds((s) => Math.max(0, s - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [seconds]);

  function normalizedValue(): string {
    const raw = value.trim();
    return isEmail ? raw.toLowerCase() : raw.replace(/\D/g, "");
  }

  function validateTarget(target: string): string {
    if (!target) return isEmail ? "请输入新邮箱。" : "请输入新手机号。";
    if (isEmail) return EMAIL_RE.test(target) ? "" : "请输入正确的邮箱地址。";
    return PHONE_RE.test(target) ? "" : "请输入正确的 11 位手机号。";
  }

  function maskedTarget(target: string): string {
    if (isEmail) return target;
    return `${target.slice(0, 3)}****${target.slice(-4)}`;
  }

  function sendCode() {
    const target = normalizedValue();
    const targetError = validateTarget(target);
    if (targetError) {
      setError(targetError);
      return;
    }
    setError("");
    setSeconds(60);
    message.success(`验证码已发送至 ${maskedTarget(target)}（演示：输入任意 6 位数字）`);
  }

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    const target = normalizedValue();
    const targetError = validateTarget(target);
    if (targetError) {
      setError(targetError);
      return;
    }
    if (!/^\d{6}$/.test(code.trim())) {
      setError("请输入 6 位验证码（演示可输入任意 6 位数字）。");
      return;
    }
    if (isEmail) {
      if (target === profile.email) {
        setError("新邮箱与当前邮箱相同，请更换其他邮箱。");
        return;
      }
      updateProfile({ email: target });
      message.success(`邮箱已更换为 ${target}（本地预览）`);
    } else {
      const masked = maskedTarget(target);
      if (masked === profile.phoneMasked) {
        setError("新手机号与当前手机号相同，请更换其他号码。");
        return;
      }
      updateProfile({ phoneMasked: masked });
      message.success(`手机号已更换为 ${masked}（本地预览）`);
    }
    onClose();
  }

  return (
    <SoModal
      open={Boolean(mode)}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={isEmail ? "更换邮箱" : "更换手机号"}
      description={
        isEmail
          ? "更换后可用于登录、找回密码与接收安全通知；需验证码校验（本地预览，不改变服务端登录邮箱）。"
          : "更换后可用于找回密码短信验证与紧急联系；需验证码校验（本地预览，不改变服务端绑定手机）。"
      }
      showFooter={false}
    >
      <form className="modal-form" onSubmit={handleSubmit} noValidate>
        {error && <SoAlert type="error" description={error} />}
        <SoField label={isEmail ? "新邮箱" : "新手机号"} htmlFor="contact-target" required>
          <SoInput
            id="contact-target"
            type={isEmail ? "email" : "tel"}
            value={value}
            onValueChange={(next) => {
              setValue(isEmail ? next : next.replace(/\D/g, "").slice(0, 11));
              setError("");
            }}
            placeholder={isEmail ? "name@example.com" : "11 位手机号"}
            autoComplete="off"
            invalid={Boolean(error) && !code}
          />
        </SoField>
        <SoField
          label="验证码"
          htmlFor="contact-code"
          hint="演示环境输入任意 6 位数字即可；验证码发送到新联系方式，10 分钟内有效。"
          required
        >
          <div className="contact-code-row">
            <SoInput
              id="contact-code"
              value={code}
              onValueChange={(next) => {
                setCode(next.replace(/\D/g, "").slice(0, 6));
                setError("");
              }}
              placeholder="6 位验证码"
              inputMode="numeric"
              maxLength={6}
              autoComplete="one-time-code"
            />
            <SoButton type="button" variant="secondary" disabled={seconds > 0} onClick={sendCode}>
              {seconds > 0 ? `重新发送（${seconds}s）` : "发送验证码"}
            </SoButton>
          </div>
        </SoField>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={onClose}>
            取消
          </SoButton>
          <SoButton type="submit" variant="primary">
            确认更换
          </SoButton>
        </div>
      </form>
    </SoModal>
  );
}
