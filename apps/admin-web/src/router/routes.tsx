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
import { PaymentChannelsPage } from "../pages/console/PaymentChannelsPage";
import { CaregiversPage } from "../pages/console/CaregiversPage";
import { PartnersPage } from "../pages/console/PartnersPage";
import { HospitalsPage } from "../pages/console/HospitalsPage";
import { SettlementsPage } from "../pages/console/SettlementsPage";
import { IncidentsPage } from "../pages/console/IncidentsPage";
import { PricebookPage } from "../pages/console/PricebookPage";
import { ContractsPage } from "../pages/console/ContractsPage";
import { ProfilePage } from "../pages/profile/ProfilePage";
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
      { to: "/hospitals", label: "医院主数据", meta: { title: "医院主数据", description: "签到围栏中心点（坐标）与营业状态维护", requiresAuth: true, menuGroup: "供给与准入", menuLabel: "医院主数据" } },
    ],
  },
  {
    label: "交易与合规",
    items: [
      { to: "/settlements", label: "结算对账", meta: { title: "结算对账", description: "T+7 应得、周结算批次与打款回单", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "结算对账" } },
      { to: "/incidents", label: "事故工单", meta: { title: "事故工单", description: "事故上报、冻结结算与结案解冻", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "事故工单" } },
      { to: "/payment-channels", label: "支付渠道", meta: { title: "支付渠道", description: "微信支付 / 支付宝商户号、证书与密钥配置（仅平台管理员）", requiresAuth: true, menuGroup: "交易与合规", menuLabel: "支付渠道", roles: ["platform_admin"] } },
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
          { path: "/caregivers", element: <CaregiversPage />, handle: { meta: metaOf("/caregivers") } },
          { path: "/partners", element: <PartnersPage />, handle: { meta: metaOf("/partners") } },
          { path: "/hospitals", element: <HospitalsPage />, handle: { meta: metaOf("/hospitals") } },
          { path: "/settlements", element: <SettlementsPage />, handle: { meta: metaOf("/settlements") } },
          { path: "/incidents", element: <IncidentsPage />, handle: { meta: metaOf("/incidents") } },
          {
            path: "/payment-channels",
            element: <PaymentChannelsPage />,
            handle: { meta: metaOf("/payment-channels") },
          },
          { path: "/pricebook", element: <PricebookPage />, handle: { meta: metaOf("/pricebook") } },
          { path: "/contracts", element: <ContractsPage />, handle: { meta: metaOf("/contracts") } },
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
          {
            path: "/profile",
            element: <ProfilePage />,
            handle: {
              meta: {
                title: "个人中心",
                description: "头像、昵称、实名信息与账号安全",
                requiresAuth: true,
                menuGroup: "我的账号",
                menuLabel: "个人中心",
              },
            },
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
