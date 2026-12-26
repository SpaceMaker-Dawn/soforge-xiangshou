interface DutySpinnerProps {
  size?: number;
  label?: string;
  className?: string;
}

/**
 * 轻量行内加载指示「守夜灯环」：松绿主弧 + 琥珀尾弧，仅用于按钮旁 / 小区域 / 文本行内。
 * 页面级加载请用 GuardLoader。
 */
export function DutySpinner({ size = 18, label, className }: DutySpinnerProps) {
  return (
    <span className={`duty-spinner${className ? ` ${className}` : ""}`} role="status" aria-live="polite">
      <svg className="duty-spinner-ring" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" strokeOpacity=".16" strokeWidth="2.6" />
        <path d="M12 3a9 9 0 0 1 9 9" fill="none" stroke="var(--gc-green)" strokeWidth="2.6" strokeLinecap="round" />
        <path d="M21 12a9 9 0 0 1-2.6 6.3" fill="none" stroke="var(--gc-amber)" strokeWidth="2.6" strokeLinecap="round" />
      </svg>
      {label ? <span className="duty-spinner-label">{label}</span> : <span className="sr-only">加载中</span>}
    </span>
  );
}
