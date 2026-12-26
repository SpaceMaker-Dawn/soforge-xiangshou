import type { RouteObject } from "react-router-dom";
import { AuthLayout } from "../layouts/AuthLayout";
import { AppLayout } from "../layouts/AppLayout";
import { ChangePasswordPage } from "../pages/auth/ChangePasswordPage";
import { ForgotPasswordPage } from "../pages/auth/ForgotPasswordPage";
import { LoginPage } from "../pages/auth/LoginPage";
import { AuditLogPage } from "../pages/audit/AuditLogPage";
import { OrdersPage } from "../pages/orders/OrdersPage";
import { DispatchPage } from "../pages/dispatch/DispatchPage";
import { AccountsPage } from "../pages/iam/AccountsPage";
import { OverviewPage } from "../pages/overview/OverviewPage";
import { NotFoundPage } from "../pages/NotFoundPage";
import { PlaceholderPage } from "../pages/placeholder/PlaceholderPage";
import { HomeRedirect, RequireAuth } from "./RequireAuth";
import { RouteGuard } from "./RouteGuard";
import type { RouteMeta } from "./types";

export interface MenuItem {
  to: string;
  label: string;
  meta: RouteMeta;
}
export interface MenuGroup {
  label: string;
  items: MenuItem[];
}

export const MENU_GROUPS: MenuGroup[] = [
  {
    label: "值守工作台",
    items: [
      { to: "/overview", label: "经营总览", meta: { title: "经营总览", description: "平台/县站实时值守概览", requiresAuth: true, menuGroup: "值守工作台", menuLabel: "经营总览" } },
      { to: "/orders", label: "订单工作台", meta: { title: "订单工作台", description: "全渠道订单与状态时间线", requiresAuth: true, menuGroup: "值守工作台", menuLabel: "订单工作台" } },
      { to: "/dispatch", label: "派单调度", meta: { title: "派单调度", description: "待派单 / 指派 / 改派 / 超时告警", requiresAuth: true, menuGroup: "值守工作台", menuLabel: "派单调度" } },
    ],
  },
  {
    label: "供给与准入",
    items: [
      { to: "/caregivers", label: "陪护员与资质", meta: { title: "陪护员与资质", description: "入驻审核、证照与排班", requiresAuth: true, menuGroup: "供给与准入", menuLabel: "陪护员与资质" } },
      { to: "/partners", label: "合作方与准入", meta: { title: "合作方与准入", description: "医院 / 车队 / 餐饮合作方与证照", requiresAuth: true, menuGroup: "供给与准入", menuLabel: "合作方与准入" } },
    ],
  },
  {
    label: "交易与合规",
    items: [
      { to: "/settlements", label: "结算对账", meta: { title: "结算对账", description: "T+7 应得、周结算批次与打款回单", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "结算对账" } },
      { to: "/incidents", label: "事故工单", meta: { title: "事故工单", description: "事故上报、冻结结算与结案解冻", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "事故工单" } },
      { to: "/pricebook", label: "价目表", meta: { title: "价目表", description: "县区价目表版本、发布与加价规则", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "价目表" } },
      { to: "/contracts", label: "合同与模板", meta: { title: "合同与模板", description: "合同 / 同意书模板与版本", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "合同与模板" } },
    ],
  },
  {
    label: "系统与审计",
    items: [
      { to: "/iam", label: "账号与权限", meta: { title: "账号与权限", description: "管理身份、Casbin 角色绑定与权限矩阵", requiresAuth: true, menuGroup: "系统与审计", menuLabel: "账号与权限", roles: ["platform_admin"] } },
      { to: "/audit", label: "审计日志", meta: { title: "审计日志", description: "只追加、不可修改的操作与系统动作留痕", requiresAuth: true, menuGroup: "系统与审计", menuLabel: "审计日志" } },
    ],
  },
];

function metaOf(to: string): RouteMeta {
  for (const g of MENU_GROUPS) {
    for (const it of g.items) if (it.to === to) return it.meta;
  }
  return { title: "守伴运营后台", requiresAuth: true };
}

function placeholderRoute(to: string, description: string): RouteObject {
  const meta = { ...metaOf(to), description };
  return {
    path: to,
    element: <PlaceholderPage title={meta.title} description={description} />,
    handle: { meta },
  };
}

export const appRoutes: RouteObject[] = [
  {
    element: <RouteGuard />,
    children: [
      {
        element: <AuthLayout />,
        children: [
          {
            path: "/login",
            element: <LoginPage />,
            handle: { meta: { title: "员工登录", publicOnly: true } },
          },
          {
            path: "/forgot",
            element: <ForgotPasswordPage />,
            handle: { meta: { title: "找回密码", publicOnly: true } },
          },
          {
            path: "/change-password",
            element: <ChangePasswordPage />,
            handle: { meta: { title: "修改初始密码", requiresAuth: true } },
          },
        ],
      },
      {
        path: "/",
        element: (
          <RequireAuth>
            <AppLayout />
          </RequireAuth>
        ),
        handle: { meta: { title: "守伴运营后台", requiresAuth: true } },
        children: [
          { index: true, element: <HomeRedirect /> },
          {
            path: "/overview",
            element: <OverviewPage />,
            handle: { meta: metaOf("/overview") },
          },
          {
            path: "/orders",
            element: <OrdersPage />,
            handle: { meta: metaOf("/orders") },
          },
          {
            path: "/dispatch",
            element: <DispatchPage />,
            handle: { meta: metaOf("/dispatch") },
          },
          placeholderRoute("/caregivers", "陪护员审核与资质到期属于 caregiver 模块，本迭代仅完成认证闭环与后台壳，将在陪护员模块落码时接入真实数据。"),
          placeholderRoute("/partners", "合作方与证照准入属于 partner 模块，本迭代仅完成认证闭环与后台壳，将在合作方模块落码时接入真实数据。"),
          placeholderRoute("/settlements", "结算对账属于 settlement 模块，本迭代仅完成认证闭环与后台壳，将在结算模块落码时接入真实数据。"),
          placeholderRoute("/incidents", "事故工单属于 compliance / fulfillment 模块，本迭代仅完成认证闭环与后台壳，将在事故模块落码时接入真实数据。"),
          placeholderRoute("/pricebook", "价目表属于 catalog 模块，本迭代仅完成认证闭环与后台壳，将在目录模块落码时接入真实数据。"),
          placeholderRoute("/contracts", "合同与模板属于 compliance 模块，本迭代仅完成认证闭环与后台壳，将在合规模块落码时接入真实数据。"),
          {
            path: "/iam",
            element: <AccountsPage />,
            handle: { meta: metaOf("/iam") },
          },
          {
            path: "/audit",
            element: <AuditLogPage />,
            handle: { meta: metaOf("/audit") },
          },
        ],
      },
      {
        path: "*",
        element: <NotFoundPage />,
        handle: { meta: { title: "页面不存在" } },
      },
    ],
  },
];
