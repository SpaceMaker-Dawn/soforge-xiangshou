import { useId } from "react";

export type BrandMarkVariant = "tile" | "bare" | "mono";

interface BrandMarkProps {
  size?: number;
  variant?: BrandMarkVariant;
  className?: string;
  /** 无障碍标题；传空字符串表示纯装饰（aria-hidden） */
  title?: string;
}

/**
 * 守伴 GuardCare 品牌标「同轨守夜灯」：
 * 中心琥珀守夜灯（被守护的人 / 深夜亮着的灯）+ 倾斜轨道（守护的边界与值守的运转）+ 轨道上的同行星（陪伴）。
 * 几何与 design/assets/logo/guardcare-mark*.svg 保持同一套路径。
 */
export function BrandMark({ size = 36, variant = "tile", className, title = "守伴 GuardCare" }: BrandMarkProps) {
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, "");
  const bgId = `gc-bg-${uid}`;
  const glowId = `gc-glow-${uid}`;
  const decorative = !title;

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      className={className}
      role={decorative ? undefined : "img"}
      aria-label={decorative ? undefined : title}
      aria-hidden={decorative ? true : undefined}
      focusable="false"
    >
      {variant !== "mono" && (
        <defs>
          {variant === "tile" && (
            <linearGradient id={bgId} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stopColor="#12806E" />
              <stop offset="1" stopColor="#0A4A40" />
            </linearGradient>
          )}
          <radialGradient id={glowId} cx="50%" cy="50%" r="50%">
            <stop offset="0" stopColor="#E7A53C" stopOpacity={variant === "tile" ? ".55" : ".58"} />
            <stop offset="1" stopColor="#E7A53C" stopOpacity="0" />
          </radialGradient>
        </defs>
      )}

      {variant === "tile" && <rect width="64" height="64" rx="15" fill={`url(#${bgId})`} />}
      {variant !== "mono" && <circle cx="32" cy="32" r={variant === "tile" ? 15 : 16} fill={`url(#${glowId})`} />}

      <ellipse
        cx="32"
        cy="32"
        rx="20.5"
        ry="9.8"
        transform="rotate(-26 32 32)"
        fill="none"
        stroke={variant === "mono" ? "currentColor" : "#F3F7F4"}
        strokeOpacity={variant === "tile" ? ".68" : variant === "bare" ? ".74" : ".55"}
        strokeWidth={variant === "mono" ? "2.4" : "2.3"}
      />
      <circle cx="32" cy="32" r={variant === "mono" ? 6.6 : 6.4} fill={variant === "mono" ? "currentColor" : "#E7A53C"} />
      <circle
        cx="45.35"
        cy="19.71"
        r={variant === "mono" ? 3.5 : 3.3}
        fill={variant === "mono" ? "currentColor" : "#F3F7F4"}
      />
    </svg>
  );
}

interface BrandLockupProps {
  size?: number;
  variant?: BrandMarkVariant;
  /** 深色底时用浅色文字 */
  tone?: "light" | "dark";
  subtitle?: string;
  className?: string;
}

/** 横版主标：品牌标 + 守伴 / GUARDCARE */
export function BrandLockup({ size = 40, variant = "tile", tone = "light", subtitle = "GUARDCARE", className }: BrandLockupProps) {
  return (
    <span className={`brand-lockup brand-lockup-${tone}${className ? ` ${className}` : ""}`}>
      <BrandMark size={size} variant={variant} title="" />
      <span className="brand-lockup-text">
        <b>守伴</b>
        <small>{subtitle}</small>
      </span>
    </span>
  );
}
