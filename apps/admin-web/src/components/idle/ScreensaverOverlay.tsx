import { useEffect, useMemo, useRef } from "react";
import { createPortal } from "react-dom";
import { roleLabel, type UserDTO } from "@guard-care/contracts";
import { BrandMark } from "../brand/BrandLogo";

interface ScreensaverOverlayProps {
  open: boolean;
  /** 当前时间戳（每秒刷新，驱动时钟与倒计时） */
  now: number;
  remainingSeconds: number;
  logoutSeconds: number;
  /** 当前登录员工（来自认证上下文，不依赖个人中心资料） */
  user: UserDTO | null;
  onWake: () => void;
}

const WEEKDAYS = ["星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"];

function pad(value: number): string {
  return value < 10 ? `0${value}` : String(value);
}

function formatClock(ts: number): { time: string; date: string } {
  const d = new Date(ts);
  return {
    time: `${pad(d.getHours())}:${pad(d.getMinutes())}`,
    date: `${d.getFullYear()} 年 ${d.getMonth() + 1} 月 ${d.getDate()} 日 · ${WEEKDAYS[d.getDay()]}`,
  };
}

function formatCountdown(seconds: number): string {
  const safe = Math.max(0, Math.floor(seconds));
  return `${pad(Math.floor(safe / 60))}:${pad(safe % 60)}`;
}

/** 确定性伪随机，保证每次进入屏保星点布局稳定（不随重渲染跳动） */
function seeded(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

interface Star {
  left: number;
  top: number;
  size: number;
  duration: number;
  delay: number;
  amber: boolean;
}

function useStars(count: number): Star[] {
  return useMemo(() => {
    const rand = seeded(20261226);
    const stars: Star[] = [];
    for (let i = 0; i < count; i += 1) {
      stars.push({
        left: Math.round(rand() * 10000) / 100,
        top: Math.round(rand() * 10000) / 100,
        size: Math.round((1.2 + rand() * 2.6) * 10) / 10,
        duration: Math.round((3.2 + rand() * 4.8) * 10) / 10,
        delay: Math.round(rand() * 60) / 10,
        amber: rand() < 0.2,
      });
    }
    return stars;
  }, [count]);
}

/**
 * 「守夜屏保」全屏覆盖层（类似 Windows 锁屏屏保）：
 * 深墨夜空 + 缓慢流动的极光 + 星点 + 呼吸的品牌标与守夜灯 + 大时钟 + 自动退出倒计时。
 * 任意移动鼠标 / 点击 / 按键即唤醒（由 IdleGuard 统一监听）。
 */
export function ScreensaverOverlay({ open, now, remainingSeconds, logoutSeconds, user, onWake }: ScreensaverOverlayProps) {
  const stars = useStars(54);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    rootRef.current?.focus({ preventScroll: true });
    return () => {
      document.body.style.overflow = previousOverflow;
    };
  }, [open]);

  if (!open) return null;

  const { time, date } = formatClock(now);
  const ratio = logoutSeconds > 0 ? Math.max(0, Math.min(1, remainingSeconds / logoutSeconds)) : 0;
  const displayName = user?.name || "值班员";
  const initial = displayName.trim().slice(-1) || "守";
  const roleText = user ? user.roleName || roleLabel(user.roleCode) : "守伴运营后台";

  return createPortal(
    <div
      ref={rootRef}
      className="screensaver"
      role="dialog"
      aria-modal="true"
      aria-label="守夜屏保，移动鼠标或按任意键返回工作台"
      tabIndex={-1}
      data-testid="idle-screensaver"
      onPointerDown={onWake}
    >
      <div className="screensaver-aurora" aria-hidden="true" />
      <div className="screensaver-stars" aria-hidden="true">
        {stars.map((star, index) => (
          <span
            key={index}
            className={`screensaver-star${star.amber ? " is-amber" : ""}`}
            style={{
              left: `${star.left}%`,
              top: `${star.top}%`,
              width: `${star.size}px`,
              height: `${star.size}px`,
              animationDuration: `${star.duration}s`,
              animationDelay: `${star.delay}s`,
            }}
          />
        ))}
      </div>

      <div className="screensaver-main">
        <div className="screensaver-lamp" aria-hidden="true">
          <span className="screensaver-lamp-halo" />
          <span className="screensaver-lamp-mark">
            <BrandMark size={78} variant="bare" title="" />
          </span>
        </div>

        <div className="screensaver-clock" aria-label={`当前时间 ${time}`}>
          {time}
        </div>
        <div className="screensaver-date">{date}</div>
        <div className="screensaver-rule" aria-hidden="true" />
        <div className="screensaver-tagline">守夜屏保 · 守伴值守中</div>
        <div className="screensaver-wake" aria-hidden="true">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <rect x="7" y="3" width="10" height="18" rx="5" />
            <path d="M12 7v4" />
          </svg>
          移动鼠标、点击或按任意键返回工作台
        </div>
      </div>

      <div className="screensaver-foot">
        <div className="screensaver-user">
          <span className="screensaver-avatar" aria-hidden="true">
            {initial}
          </span>
          <div>
            <b>{displayName}</b>
            <small>{user ? `${roleText} · ${user.name} · 已离开工位，敏感数据已遮蔽` : "守伴运营后台"}</small>
          </div>
        </div>

        <div className="screensaver-countdown" role="status" aria-live="off">
          <div className="screensaver-countdown-row">
            <span>长时间未操作将自动退出登录</span>
            <b className="mono">{formatCountdown(remainingSeconds)}</b>
          </div>
          <div className="screensaver-countdown-bar" aria-hidden="true">
            <i style={{ width: `${Math.round(ratio * 100)}%` }} />
          </div>
        </div>

        <div className="screensaver-foot-brand">守伴 GUARDCARE · 县域就医陪护服务平台</div>
      </div>
    </div>,
    document.body,
  );
}
