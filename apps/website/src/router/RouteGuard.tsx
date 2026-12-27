import { useEffect } from "react";
import { Outlet, useLocation, useMatches } from "react-router-dom";
import { SITE_CONFIG } from "../config";
import type { RouteHandle, RouteMeta } from "./types";

/**
 * 官网全局守卫（对齐 admin-web 的 Vue Router 风格守卫）：
 * - 取匹配链上最深带 handle.meta 的路由，同步 document.title 与 meta description；
 * - 锚点路由（/#price 等）进入或 hash 变化时滚动到对应版块（版块自带 scroll-margin-top 避开吸顶导航）。
 */
export function RouteGuard() {
  const matches = useMatches();
  const location = useLocation();

  let meta: RouteMeta = { title: SITE_CONFIG.siteName };
  for (let i = matches.length - 1; i >= 0; i--) {
    const m = (matches[i]?.handle as RouteHandle | undefined)?.meta;
    if (m) {
      meta = m;
      break;
    }
  }

  useEffect(() => {
    const title = meta.title.includes(SITE_CONFIG.siteName) ? meta.title : `${meta.title} · ${SITE_CONFIG.siteName}`;
    document.title = title;
    if (meta.description) {
      let tag = document.head.querySelector<HTMLMetaElement>('meta[name="description"]');
      if (!tag) {
        tag = document.createElement("meta");
        tag.name = "description";
        document.head.appendChild(tag);
      }
      tag.content = meta.description;
    }
  }, [meta.title, meta.description]);

  useEffect(() => {
    if (!location.hash) return;
    const id = decodeURIComponent(location.hash.slice(1));
    const target = document.getElementById(id);
    if (!target) return;
    const raf = requestAnimationFrame(() => {
      target.scrollIntoView({ behavior: "smooth", block: "start" });
    });
    return () => cancelAnimationFrame(raf);
  }, [location.hash, location.pathname]);

  return <Outlet />;
}
