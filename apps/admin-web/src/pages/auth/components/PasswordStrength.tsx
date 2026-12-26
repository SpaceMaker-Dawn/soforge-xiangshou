import { passwordStrength } from "@guard-care/domain-rules";

export function PasswordStrength({ password }: { password: string }) {
  const s = passwordStrength(password);
  return (
    <div className="strength" aria-live="polite">
      <div className="strength-bars" aria-hidden="true">
        {[1, 2, 3, 4].map((n) => (
          <span key={n} className={`strength-bar${s.score >= n ? ` is-on strength-${s.score}` : ""}`} />
        ))}
      </div>
      <span className="strength-label">
        密码强度：{s.label} <span className="strength-rule">（8 位以上，含字母与数字）</span>
      </span>
    </div>
  );
}
