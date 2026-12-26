import { useEffect } from "react";
import { Outlet, useLocation, useMatches, useNavigate } from "react-router-dom";
import { APP_CONFIG } from "../config";
import { useAuth } from "../stores/auth";
import type { RouteHandle, RouteMeta } from "./types";

/**
 * Vue Router-like global guard: reads the deepest matched route's handle.meta and
 * enforces auth / publicOnly / mustChangePassword rules, and syncs document.title.
 */
export function RouteGuard() {
  const { status, user } = useAuth();
  const matches = useMatches();
  const location = useLocation();
  const navigate = useNavigate();
  // 取匹配链上最深且带 handle.meta 的路由（index 等无 meta 的子路由向上回退到父路由），
  // 避免无 handle 的 index 路由把 requiresAuth 丢掉导致未登录时渲染空白。
  let meta: RouteMeta = { title: "" };
  for (let i = matches.length - 1; i >= 0; i--) {
    const m = (matches[i]?.handle as RouteHandle | undefined)?.meta;
    if (m) {
      meta = m;
      break;
    }
  }

  useEffect(() => {
    document.title = meta.title ? `${meta.title} · ${APP_CONFIG.appName}` : APP_CONFIG.appName;
  }, [meta.title]);

  const roleDenied = status === "authenticated" && Boolean(meta.roles?.length) && !meta.roles!.includes(user?.roleCode ?? "");

  useEffect(() => {
    if (status === "loading") return;
    if (meta.requiresAuth && status !== "authenticated") {
      const redirect = encodeURIComponent(location.pathname + location.search);
      navigate(`/login?redirect=${redirect}`, { replace: true });
      return;
    }
    if (meta.publicOnly && status === "authenticated") {
      navigate(user?.mustChangePassword ? "/change-password" : "/overview", { replace: true });
      return;
    }
    if (status === "authenticated" && user?.mustChangePassword && location.pathname !== "/change-password") {
      navigate("/change-password", { replace: true });
      return;
    }
    if (roleDenied) {
      navigate("/overview", { replace: true });
    }
  }, [status, user, meta.requiresAuth, meta.publicOnly, meta.roles, roleDenied, location.pathname, location.search, navigate]);

  if (roleDenied) return null;

  if (status === "loading") {
    return (
      <div className="boot-screen">
        <div className="boot-card">
          <div className="boot-bar" />
          <div className="boot-title">守伴运营后台</div>
          <div className="boot-sub">正在确认登录状态…</div>
        </div>
      </div>
    );
  }
  return <Outlet />;
}
