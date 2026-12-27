import { useEffect, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { roleLabel } from "@guard-care/contracts";
import { LogoutConfirmModal } from "../../components/account/LogoutConfirmModal";
import { ProfileAvatar } from "../../components/account/ProfileAvatar";
import { ChevronDownIcon, ChevronRightIcon, LockIcon, LogoutIcon, UserIcon } from "../../components/icons";
import { useIdleLock } from "../../components/idle/IdleGuard";
import { shortScopeLabel, useProfile } from "../../stores/profile";
import { useAuth } from "../../stores/auth";

/**
 * Topbar account area: circular avatar + nickname + chevron, opening a popover with
 * account summary and 「个人中心 / 锁定屏保 / 退出登录」 (Bilibili-style avatar menu).
 */
export function AccountMenu() {
  const { user, logout } = useAuth();
  const { profile } = useProfile();
  const { lockNow } = useIdleLock();
  const navigate = useNavigate();
  const location = useLocation();
  const [open, setOpen] = useState(false);
  const [logoutOpen, setLogoutOpen] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!open) return;
    function handlePointerDown(event: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    }
    document.addEventListener("mousedown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    const first = menuRef.current?.querySelector<HTMLElement>('[role="menuitem"]');
    first?.focus();
    return () => {
      document.removeEventListener("mousedown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [open]);

  async function handleLogout() {
    setLoggingOut(true);
    try {
      await logout();
      setLogoutOpen(false);
      navigate("/login", { replace: true });
    } finally {
      setLoggingOut(false);
    }
  }

  if (!user || !profile) return null;

  return (
    <div className="account-menu" ref={rootRef}>
      <button
        type="button"
        ref={triggerRef}
        className="account-trigger"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls="topbar-account-menu"
        aria-label="账号菜单"
        onClick={() => setOpen((value) => !value)}
      >
        <ProfileAvatar profile={profile} size={32} className="account-trigger-avatar" />
        <span className="account-trigger-name">{profile.nickname}</span>
        <ChevronDownIcon size={14} className="account-trigger-chev" />
      </button>

      {open && (
        <div className="account-popover" id="topbar-account-menu" role="menu" aria-label="个人菜单" ref={menuRef}>
          <div className="account-card-head">
            <ProfileAvatar profile={profile} size={46} className="account-card-avatar" />
            <div className="account-card-meta">
              <b>{profile.nickname}</b>
              <small>
                实名：{profile.realName} · {roleLabel(profile.roleCode)}
              </small>
            </div>
          </div>
          <div className="account-card-sub">
            <span>{shortScopeLabel(profile.countyId)}</span>
            <span className="mono">账号 {profile.username}</span>
          </div>
          <div className="account-sep" />
          <button
            type="button"
            role="menuitem"
            className="account-item"
            onClick={() => {
              setOpen(false);
              navigate("/profile");
            }}
          >
            <UserIcon size={16} className="account-item-icon" />
            <span className="account-item-text">
              <b>个人中心</b>
              <small>头像、昵称、实名信息与账号安全</small>
            </span>
            <ChevronRightIcon size={13} className="account-item-chev" />
          </button>
          <button
            type="button"
            role="menuitem"
            className="account-item"
            onClick={() => {
              setOpen(false);
              lockNow();
            }}
          >
            <LockIcon size={16} className="account-item-icon" />
            <span className="account-item-text">
              <b>锁定屏保</b>
              <small>立即进入守夜屏保，遮蔽工作台内容</small>
            </span>
          </button>
          <div className="account-sep" />
          <button
            type="button"
            role="menuitem"
            className="account-item is-danger"
            onClick={() => {
              setOpen(false);
              setLogoutOpen(true);
            }}
          >
            <LogoutIcon size={16} className="account-item-icon" />
            <span className="account-item-text">
              <b>退出登录</b>
              <small>清除本机会话，下次需重新验证 MFA</small>
            </span>
          </button>
        </div>
      )}

      <LogoutConfirmModal
        open={logoutOpen}
        loading={loggingOut}
        onOpenChange={setLogoutOpen}
        onConfirm={() => void handleLogout()}
      />
    </div>
  );
}
