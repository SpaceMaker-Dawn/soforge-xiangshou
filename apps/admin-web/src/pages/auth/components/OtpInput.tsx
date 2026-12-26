import { useRef, useState } from "react";

interface Props {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  length?: number;
  invalid?: boolean;
  autoFocus?: boolean;
  disabled?: boolean;
  ariaLabel?: string;
}

/**
 * 分格验证码输入：6 个小方块展示，底层用一个透明原生 input 承接输入、粘贴与
 * 系统短信/认证器自动填充（one-time-code），点击任意方块即可聚焦。
 */
export function OtpInput({
  id,
  value,
  onChange,
  length = 6,
  invalid,
  autoFocus,
  disabled,
  ariaLabel = "6 位验证码",
}: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [focused, setFocused] = useState(false);
  const digits = value.split("");
  const activeIndex = Math.min(value.length, length - 1);

  return (
    <div
      className={`otp-boxes${invalid ? " is-invalid" : ""}${focused ? " is-focused" : ""}`}
      onClick={() => inputRef.current?.focus()}
    >
      {Array.from({ length }).map((_, i) => {
        const char = digits[i] ?? "";
        const isActive = focused && i === activeIndex;
        return (
          <span
            key={i}
            className={`otp-box${char ? " is-filled" : ""}${isActive ? " is-active" : ""}`}
            data-testid={`otp-box-${i}`}
          >
            {char}
          </span>
        );
      })}
      <input
        ref={inputRef}
        id={id}
        className="otp-native"
        value={value}
        onChange={(e) => onChange(e.target.value.replace(/\D/g, "").slice(0, length))}
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        inputMode="numeric"
        pattern="[0-9]*"
        autoComplete="one-time-code"
        maxLength={length}
        autoFocus={autoFocus}
        disabled={disabled}
        aria-label={ariaLabel}
      />
    </div>
  );
}
