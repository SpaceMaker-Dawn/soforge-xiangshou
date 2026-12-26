import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useNavigate } from "react-router-dom";
import { APP_CONFIG } from "../../config";
import { useAuth } from "../../stores/auth";
import { ScreensaverOverlay } from "./ScreensaverOverlay";

interface IdleLockContextValue {
  /** 立即进入「守夜屏保」（顶栏账号菜单「锁定屏保」调用） */
  lockNow: () => void;
}

const IdleLockContext = createContext<IdleLockContextValue | null>(null);

/** 屏保期间忽略「刚进入屏保」的尾随事件，避免同一次手势把屏保瞬间关掉 */
const WAKE_GUARD_MS = 350;
/** 屏保期间鼠标需移动超过该像素才唤醒，避免桌面微抖误触 */
const WAKE_POINTER_PX = 10;

const ACTIVITY_EVENTS: Array<keyof WindowEventMap> = [
  "pointermove",
  "pointerdown",
  "keydown",
  "wheel",
  "touchstart",
  "scroll",
];

interface IdleGuardProps {
  children: ReactNode;
}

/**
 * 值守闲置保护（类似 Windows 锁屏屏保）：
 * 1. 无操作达到 `idleScreensaverSeconds`（默认 180s）→ 进入全屏「守夜屏保」，遮蔽全部业务内容；
 * 2. 屏保期间任意移动鼠标 / 点击 / 按键 → 唤醒回到工作台并重新计时；
 * 3. 持续无操作达到 `idleLogoutSeconds`（默认 900s，与登录页「15 分钟无操作自动退出」口径一致）→ 自动退出登录并回到登录页提示。
 * 仅挂载在已登录的 AppLayout 内；超时时间来自 config/config.yaml 的 web.admin 段（构建期注入）。
 */
export function IdleGuard({ children }: IdleGuardProps) {
  const { status, user, logout } = useAuth();
  const navigate = useNavigate();

  const screensaverSeconds = Math.max(0, Math.floor(APP_CONFIG.idleScreensaverSeconds ?? 0));
  const logoutSeconds = Math.max(
    Math.floor(APP_CONFIG.idleLogoutSeconds ?? 0),
    screensaverSeconds > 0 ? screensaverSeconds + 5 : 0,
  );
  const enabled = status === "authenticated" && screensaverSeconds > 0;

  const [screensaverOpen, setScreensaverOpen] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  const lastActivityRef = useRef(Date.now());
  const shownAtRef = useRef(0);
  const openRef = useRef(false);
  const loggingOutRef = useRef(false);
  const pointerRef = useRef<{ x: number; y: number } | null>(null);
  const pointerAtEnterRef = useRef<{ x: number; y: number } | null>(null);

  const enterScreensaver = useCallback((manual: boolean) => {
    if (openRef.current) return;
    const t = Date.now();
    if (manual) lastActivityRef.current = t;
    shownAtRef.current = t;
    pointerAtEnterRef.current = pointerRef.current;
    openRef.current = true;
    setNow(t);
    setScreensaverOpen(true);
  }, []);

  const wake = useCallback(() => {
    if (!openRef.current) return;
    openRef.current = false;
    lastActivityRef.current = Date.now();
    setScreensaverOpen(false);
  }, []);

  // 活动监听：未进入屏保时只刷新最近活动时间；进入屏保后用于唤醒
  useEffect(() => {
    if (!enabled) return;
    lastActivityRef.current = Date.now();

    function handleActivity(event: Event) {
      const t = Date.now();
      if (event.type === "pointermove") {
        const pe = event as PointerEvent;
        pointerRef.current = { x: pe.clientX, y: pe.clientY };
      }
      if (!openRef.current) {
        lastActivityRef.current = t;
        return;
      }
      // 刚进入屏保的尾随事件不唤醒
      if (t - shownAtRef.current < WAKE_GUARD_MS) return;
      // 鼠标需明显移动才唤醒：进入屏保时还没有指针位置（用户从未移动过鼠标），
      // 把屏保后的第一次移动记作基准点，不直接唤醒
      if (event.type === "pointermove") {
        if (!pointerAtEnterRef.current) {
          pointerAtEnterRef.current = pointerRef.current;
          return;
        }
        if (pointerRef.current) {
          const dx = pointerRef.current.x - pointerAtEnterRef.current.x;
          const dy = pointerRef.current.y - pointerAtEnterRef.current.y;
          if (Math.hypot(dx, dy) < WAKE_POINTER_PX) return;
        }
      }
      wake();
    }

    for (const type of ACTIVITY_EVENTS) {
      window.addEventListener(type, handleActivity, { passive: true, capture: true });
    }
    return () => {
      for (const type of ACTIVITY_EVENTS) {
        window.removeEventListener(type, handleActivity, { capture: true });
      }
    };
  }, [enabled, wake]);

  // 心跳：每秒检查闲置时长，驱动进入屏保 / 自动退出 / 屏保倒计时
  useEffect(() => {
    if (!enabled) return;
    const timer = window.setInterval(() => {
      const t = Date.now();
      const idleMs = t - lastActivityRef.current;

      if (!openRef.current) {
        if (idleMs >= screensaverSeconds * 1000) enterScreensaver(false);
        return;
      }

      setNow(t);
      if (logoutSeconds > 0 && idleMs >= logoutSeconds * 1000 && !loggingOutRef.current) {
        loggingOutRef.current = true;
        openRef.current = false;
        // 标记退出原因：RouteGuard 可能先于 navigate 把地址改回 /login?redirect=…，登录页统一读 sessionStorage 提示
        try {
          window.sessionStorage.setItem("gc_admin_logout_reason", "idle");
        } catch {
          // 隐私模式下 sessionStorage 不可用时忽略，仅少一条提示
        }
        void logout()
          .catch(() => undefined)
          .finally(() => {
            loggingOutRef.current = false;
            setScreensaverOpen(false);
            navigate("/login", { replace: true, state: { reason: "idle" } });
          });
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [enabled, screensaverSeconds, logoutSeconds, enterScreensaver, logout, navigate]);

  // 会话失效（他处退出 / 令牌失效）时收起屏保
  useEffect(() => {
    if (status !== "authenticated" && openRef.current) {
      openRef.current = false;
      setScreensaverOpen(false);
    }
  }, [status]);

  const lockNow = useCallback(() => {
    if (enabled) enterScreensaver(true);
  }, [enabled, enterScreensaver]);

  const value = useMemo<IdleLockContextValue>(() => ({ lockNow }), [lockNow]);

  const remainingSeconds = Math.max(0, logoutSeconds - Math.floor((now - lastActivityRef.current) / 1000));

  return (
    <IdleLockContext.Provider value={value}>
      {children}
      <ScreensaverOverlay
        open={screensaverOpen}
        now={now}
        remainingSeconds={remainingSeconds}
        logoutSeconds={logoutSeconds}
        user={user}
        onWake={wake}
      />
    </IdleLockContext.Provider>
  );
}

export function useIdleLock(): IdleLockContextValue {
  const ctx = useContext(IdleLockContext);
  return ctx ?? { lockNow: () => undefined };
}
