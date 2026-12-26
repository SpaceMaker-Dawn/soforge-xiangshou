import { useEffect, useState, type CSSProperties } from "react";
import { BrandMark } from "../brand/BrandLogo";
import { DutySpinner } from "./DutySpinner";

export type GuardLoaderVariant = "inline" | "block" | "overlay" | "page";

export interface GuardLoaderProps {
  /** inline 行内 / block 区块 / overlay 覆盖层 / page 整页（启动屏） */
  variant?: GuardLoaderVariant;
  /** 视觉尺寸，默认按 variant 取 */
  size?: "sm" | "md" | "lg";
  label?: string;
  sub?: string;
  /** 0–100 的确定进度；不传为不确定进度（灯轨循环） */
  progress?: number;
  /** 延迟出现毫秒数，避免快请求闪一下（仅 block / overlay / page 生效） */
  delayMs?: number;
  /** overlay 是否铺满视口（fixed） */
  fullscreen?: boolean;
  className?: string;
}

function useDelayedVisible(delayMs: number, enabled: boolean): boolean {
  const [visible, setVisible] = useState(delayMs <= 0);
  useEffect(() => {
    if (!enabled) return;
    if (delayMs <= 0) {
      setVisible(true);
      return;
    }
    const timer = window.setTimeout(() => setVisible(true), delayMs);
    return () => window.clearTimeout(timer);
  }, [delayMs, enabled]);
  return visible;
}

const MARK_SIZE: Record<NonNullable<GuardLoaderProps["size"]>, number> = { sm: 44, md: 60, lg: 76 };

/**
 * 守伴统一加载动效「守夜灯点亮」：
 * 呼吸的品牌标（同轨守夜灯）+ 缓转虚线轨道 + 灯轨进度条 + 文案。
 * 全部动画走 CSS，prefers-reduced-motion 下自动静止为静态指示。
 */
export function GuardLoader({
  variant = "block",
  size,
  label = "加载中…",
  sub,
  progress,
  delayMs = 0,
  fullscreen = false,
  className,
}: GuardLoaderProps) {
  const delayed = variant !== "inline" && delayMs > 0;
  const visible = useDelayedVisible(delayMs, delayed);

  if (variant === "inline") {
    return <DutySpinner label={label} className={className} />;
  }
  if (delayed && !visible) return null;

  const resolvedSize = size ?? (variant === "page" ? "lg" : variant === "overlay" ? "md" : "sm");
  const determinate = typeof progress === "number" && Number.isFinite(progress);
  const clamped = determinate ? Math.max(0, Math.min(100, progress)) : undefined;

  return (
    <div
      className={`guard-loader guard-loader--${variant} guard-loader--${resolvedSize}${fullscreen ? " is-fullscreen" : ""}${className ? ` ${className}` : ""}`}
      role="status"
      aria-live="polite"
      aria-busy="true"
    >
      <div className="guard-loader-visual" aria-hidden="true">
        <span className="guard-loader-halo" />
        <span className="guard-loader-orbit" />
        <span className="guard-loader-mark">
          <BrandMark size={MARK_SIZE[resolvedSize]} variant="tile" title="" />
        </span>
      </div>
      <div className="guard-loader-copy">
        <div className="guard-loader-label">{label}</div>
        {sub && <div className="guard-loader-sub">{sub}</div>}
      </div>
      <div
        className={`guard-loader-track${determinate ? " is-determinate" : ""}`}
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={clamped}
        style={determinate ? ({ "--gc-loader-progress": `${clamped}%` } as CSSProperties) : undefined}
      >
        <span className="guard-loader-track-fill" />
      </div>
    </div>
  );
}
