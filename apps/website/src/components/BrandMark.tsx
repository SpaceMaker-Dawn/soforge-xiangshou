interface BrandMarkProps {
  href?: string;
  className?: string;
  label?: string;
}

/**
 * 品牌标「同轨守夜灯」：中心琥珀守夜灯 + 倾斜轨道 + 轨道上的同行星（陪伴）。
 * 与 design/assets/logo/guardcare-mark.svg 同一套几何。
 */
export function BrandMark({ href = "#top", className = "brand", label = "守伴 GuardCare 首页" }: BrandMarkProps) {
  return (
    <a className={className} href={href} aria-label={label}>
      <svg viewBox="0 0 64 64" aria-hidden="true">
        <defs>
          <linearGradient id="gcBrandBg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#12806E" />
            <stop offset="1" stopColor="#0A4A40" />
          </linearGradient>
          <radialGradient id="gcBrandGlow" cx="50%" cy="50%" r="50%">
            <stop offset="0" stopColor="#E7A53C" stopOpacity=".55" />
            <stop offset="1" stopColor="#E7A53C" stopOpacity="0" />
          </radialGradient>
        </defs>
        <rect width="64" height="64" rx="15" fill="url(#gcBrandBg)" />
        <circle cx="32" cy="32" r="15" fill="url(#gcBrandGlow)" />
        <ellipse
          cx="32"
          cy="32"
          rx="20.5"
          ry="9.8"
          transform="rotate(-26 32 32)"
          fill="none"
          stroke="#F3F7F4"
          strokeOpacity=".68"
          strokeWidth="2.3"
        />
        <circle cx="32" cy="32" r="6.4" fill="#E7A53C" />
        <circle cx="45.35" cy="19.71" r="3.3" fill="#F3F7F4" />
      </svg>
      <span>
        <b>守伴</b>
        <small>GUARDCARE</small>
      </span>
    </a>
  );
}
