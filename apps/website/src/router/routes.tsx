import { Navigate, type RouteObject } from "react-router-dom";
import { SiteLayout } from "../layouts/SiteLayout";
import { HomePage } from "../pages/home/HomePage";
import { RouteGuard } from "./RouteGuard";
import type { RouteMeta } from "./types";

/** 官网第一版为单页 + 锚点（#services / #flow / #price / #boundary / #trust / #partner / #faq），路由表预留后续子页扩展。 */
export const HOME_META: RouteMeta = {
  title: "守伴 GuardCare · 县域就医陪护服务平台",
  description: "守伴在青禾县，替在外工作的子女陪父母看病、住院照护、叫合规的车、订一口热饭。每一单有合同、有保险、有签到和照片。",
};

export const siteRoutes: RouteObject[] = [
  {
    element: <RouteGuard />,
    children: [
      {
        path: "/",
        element: <SiteLayout />,
        handle: { meta: HOME_META },
        children: [
          {
            index: true,
            element: <HomePage />,
            handle: { meta: HOME_META },
          },
        ],
      },
      {
        path: "*",
        element: <Navigate to="/" replace />,
        handle: { meta: { title: "页面不存在" } },
      },
    ],
  },
];
