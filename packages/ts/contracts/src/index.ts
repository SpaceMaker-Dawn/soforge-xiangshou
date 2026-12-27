import { z } from "zod";

export interface Envelope<T> {
  code: number;
  message: string;
  body: T;
}

export type ActorType = "STAFF" | "CUSTOMER" | "CAREGIVER" | "SYSTEM";
export const ACTOR_TYPES: ActorType[] = ["STAFF", "CUSTOMER", "CAREGIVER", "SYSTEM"];

export const ERROR_CODES = {
  OK: 0,
  BAD_REQUEST: 40000,
  UNAUTHORIZED: 40100,
  FORBIDDEN: 40300,
  NOT_FOUND: 40400,
  CONFLICT: 40900,
  VALIDATION: 42200,
  RATE_LIMITED: 42900,
  INTERNAL: 50000,
  INVALID_CREDENTIALS: 20001,
  CAPTCHA_INVALID: 20002,
  ACCOUNT_LOCKED: 20003,
  ACCOUNT_DISABLED: 20004,
  MFA_CODE_INVALID: 20005,
  MFA_TOKEN_INVALID: 20006,
  REFRESH_TOKEN_INVALID: 20007,
  SMS_CODE_INVALID: 20008,
  SMS_RATE_LIMITED: 20009,
  PASSWORD_POLICY_VIOLATION: 20010,
  PASSWORD_CHANGE_REQUIRED: 20011,
  RESET_TOKEN_INVALID: 20012,
  ORDER_STATE_INVALID: 42001,
  ORDER_NOT_PAYABLE: 42002,
  ORDER_QUOTE_EXPIRED: 42003,
  CAREGIVER_NOT_ELIGIBLE: 43001,
  DISPATCH_OFFER_EXPIRED: 43002,
  CHECKIN_OUT_OF_GEOFENCE: 43010,
  CHECKIN_GEOFENCE_UNAVAILABLE: 43011,
  CAREGIVER_CREDENTIAL_INCOMPLETE: 43003,
  PARTNER_LICENSE_INCOMPLETE: 43004,
  PAYMENT_CHANNEL_DISABLED: 45001,
  PAYMENT_AMOUNT_MISMATCH: 45002,
  PAYMENT_ALREADY_PAID: 45003,
  PAYMENT_NOT_FOUND: 45004,
  REFUND_EXCEEDS_PAID: 45005,
  PAYMENT_PROVIDER_ERROR: 45006,
  PAYMENT_SIGNATURE_INVALID: 45007,
  PRICE_BOOK_STATE_INVALID: 46001,
  CONTRACT_TEMPLATE_STATE_INVALID: 46002,
  CONTRACT_TEMPLATE_CONTENT_INVALID: 46003,
  INCIDENT_STATE_INVALID: 47001,
  SETTLEMENT_BATCH_STATE_INVALID: 47002,
  EARNING_NOT_SETTLEABLE: 47003,
  PATIENT_LIMIT_REACHED: 48001,
  PATIENT_MEMBER_LIMIT_REACHED: 48002,
  PATIENT_INVITATION_INVALID: 48003,
  PATIENT_HAS_ACTIVE_ORDER: 48004,
  PATIENT_AUTHORIZATION_REQUIRED: 48005,
  SHARED_ORDER_READ_ONLY: 48006,
} as const;

export const ERROR_FALLBACK_MESSAGES: Record<number, string> = {
  [ERROR_CODES.BAD_REQUEST]: "请求格式或参数错误",
  [ERROR_CODES.UNAUTHORIZED]: "未登录或登录已失效",
  [ERROR_CODES.FORBIDDEN]: "无权限或超出数据范围",
  [ERROR_CODES.NOT_FOUND]: "资源不存在",
  [ERROR_CODES.CONFLICT]: "数据冲突，请刷新后重试",
  [ERROR_CODES.VALIDATION]: "参数校验失败",
  [ERROR_CODES.RATE_LIMITED]: "请求过于频繁，请稍后再试",
  [ERROR_CODES.INTERNAL]: "服务内部错误，请稍后重试",
  [ERROR_CODES.INVALID_CREDENTIALS]: "账号或密码错误",
  [ERROR_CODES.CAPTCHA_INVALID]: "图形验证码错误或已过期",
  [ERROR_CODES.ACCOUNT_LOCKED]: "账号连续失败已锁定，请稍后重试",
  [ERROR_CODES.ACCOUNT_DISABLED]: "账号已停用，请联系管理员",
  [ERROR_CODES.MFA_CODE_INVALID]: "动态验证码错误",
  [ERROR_CODES.MFA_TOKEN_INVALID]: "验证已过期，请重新登录",
  [ERROR_CODES.REFRESH_TOKEN_INVALID]: "登录已失效，请重新登录",
  [ERROR_CODES.SMS_CODE_INVALID]: "短信验证码错误或已过期",
  [ERROR_CODES.SMS_RATE_LIMITED]: "验证码发送过于频繁，请稍后再试",
  [ERROR_CODES.PASSWORD_POLICY_VIOLATION]: "密码不符合强度要求",
  [ERROR_CODES.PASSWORD_CHANGE_REQUIRED]: "首次登录须先修改初始密码",
  [ERROR_CODES.RESET_TOKEN_INVALID]: "重置凭证无效或已过期，请重新验证",
  [ERROR_CODES.ORDER_STATE_INVALID]: "订单当前状态不允许该操作",
  [ERROR_CODES.ORDER_NOT_PAYABLE]: "订单当前不可支付",
  [ERROR_CODES.ORDER_QUOTE_EXPIRED]: "报价已过期，需要重新报价",
  [ERROR_CODES.CAREGIVER_NOT_ELIGIBLE]: "陪护员资质、状态或排班不满足派单条件",
  [ERROR_CODES.DISPATCH_OFFER_EXPIRED]: "派单邀约已过期",
  [ERROR_CODES.CHECKIN_OUT_OF_GEOFENCE]: "签到位置距离服务地点超过 500 米，请到院后重试或联系运营",
  [ERROR_CODES.CHECKIN_GEOFENCE_UNAVAILABLE]: "该服务地点尚未录入定位基准，暂时无法核验到院位置，请联系运营",
  [ERROR_CODES.CAREGIVER_CREDENTIAL_INCOMPLETE]: "陪护员必填证照未齐或已过期",
  [ERROR_CODES.PARTNER_LICENSE_INCOMPLETE]: "合作方必填证照未齐、未核验或已过期",
  [ERROR_CODES.PAYMENT_CHANNEL_DISABLED]: "支付渠道未启用或未配置",
  [ERROR_CODES.PAYMENT_AMOUNT_MISMATCH]: "支付金额与订单应付不一致",
  [ERROR_CODES.PAYMENT_ALREADY_PAID]: "订单已支付，请勿重复支付",
  [ERROR_CODES.PAYMENT_NOT_FOUND]: "支付单不存在",
  [ERROR_CODES.REFUND_EXCEEDS_PAID]: "退款金额超过可退金额",
  [ERROR_CODES.PAYMENT_PROVIDER_ERROR]: "支付渠道调用失败，请稍后重试",
  [ERROR_CODES.PAYMENT_SIGNATURE_INVALID]: "回调验签失败",
  [ERROR_CODES.PRICE_BOOK_STATE_INVALID]: "价目表状态不允许该操作",
  [ERROR_CODES.CONTRACT_TEMPLATE_STATE_INVALID]: "合同模板状态不允许该操作",
  [ERROR_CODES.CONTRACT_TEMPLATE_CONTENT_INVALID]: "合同模板内容不合法",
  [ERROR_CODES.INCIDENT_STATE_INVALID]: "事故工单状态不允许该操作",
  [ERROR_CODES.SETTLEMENT_BATCH_STATE_INVALID]: "结算批次状态不允许该操作",
  [ERROR_CODES.EARNING_NOT_SETTLEABLE]: "当前没有可结算的应得记录",
  [ERROR_CODES.PATIENT_LIMIT_REACHED]: "最多创建 10 位被服务人档案",
  [ERROR_CODES.PATIENT_MEMBER_LIMIT_REACHED]: "共享成员已达上限（含创建者最多 6 位）",
  [ERROR_CODES.PATIENT_INVITATION_INVALID]: "邀请码无效、已过期或已使用",
  [ERROR_CODES.PATIENT_HAS_ACTIVE_ORDER]: "该被服务人名下有进行中订单，暂不能删除档案",
  [ERROR_CODES.PATIENT_AUTHORIZATION_REQUIRED]: "缺少本单《代办授权书》或版本不符",
  [ERROR_CODES.SHARED_ORDER_READ_ONLY]: "共享订单仅下单人可操作",
};

export interface StaffRoleOption {
  code: string;
  label: string;
}
export const STAFF_ROLES: StaffRoleOption[] = [
  { code: "platform_admin", label: "超管" },
  { code: "county_manager", label: "经理" },
  { code: "dispatcher", label: "运营" },
  { code: "finance", label: "财务" },
  { code: "customer_service", label: "客服" },
];
export const ASSIGNABLE_ROLES: StaffRoleOption[] = STAFF_ROLES;

export function roleLabel(code: string): string {
  const normalized = code.replace(/^role:/, "");
  return STAFF_ROLES.find((r) => r.code === normalized)?.label ?? normalized;
}

export const SYSTEM_ACTORS = [
  { code: "sys.init", name: "系统初始化" },
  { code: "sys.review", name: "系统审核" },
  { code: "sys.verify", name: "系统验证" },
  { code: "sys.notify", name: "系统通知" },
  { code: "sys.timeout", name: "系统超时" },
  { code: "sys.expire", name: "系统到期" },
  { code: "sys.settle", name: "系统结算" },
  { code: "sys.pay", name: "系统支付" },
] as const;

export function systemActorName(code: string): string {
  return SYSTEM_ACTORS.find((a) => a.code === code)?.name ?? "系统";
}

export interface UserDTO {
  id: string;
  username: string;
  name: string;
  actorType: ActorType;
  roleCode: string;
  roleName: string;
  countyId: string;
  mfaEnabled: boolean;
  mustChangePassword: boolean;
  phoneMasked?: string;
  email: string;
}

export interface CaptchaResult {
  captchaId: string;
  imageDataUrl: string;
  expiresAt: number;
}

export interface LoginInput {
  username: string;
  password: string;
  captchaId: string;
  captchaCode: string;
}

export interface LoginResult {
  mfaRequired: boolean;
  mfaBindRequired: boolean;
  mfaToken: string;
  expiresAt: number;
  mfaSecret?: string;
  otpauthUri?: string;
}

export interface TokenResult {
  accessToken: string;
  refreshToken: string;
  accessExpiresAt: number;
  refreshExpiresAt: number;
  mustChangePassword: boolean;
  user: UserDTO;
}

export interface StaffItem {
  id: string;
  username: string;
  email: string;
  name: string;
  roleCode: string;
  roleName: string;
  countyId: string;
  mfaEnabled: boolean;
  mfaBoundAt: number;
  lastLoginAt: number;
  status: string;
  isBuiltin: boolean;
  mustChangePassword: boolean;
  createdAt: number;
}

export interface ListStaffResult {
  items: StaffItem[];
  nextCursor: string;
  hasMore: boolean;
}

export interface CreateStaffInput {
  username: string;
  email: string;
  name: string;
  phone: string;
  roleCode: string;
  countyId: string;
  initialPassword: string;
}

export interface AuditLogItem {
  id: string;
  createdAt: number;
  actorType: ActorType;
  actorId: string;
  actorName: string;
  action: string;
  resource: string;
  resourceId: string;
  countyId: string;
  requestId: string;
  ip: string;
  detail: Record<string, unknown>;
}

export interface AuditLogPage {
  items: AuditLogItem[];
  nextCursor: string;
  hasMore: boolean;
}

export interface OverviewDTO {
  countyId: string;
  date: string;
  staffTotal: number;
  staffActive: number;
  systemActorCount: number;
  caregiversActive: number;
  pendingDispatch: number;
  inServiceOrders: number;
  openIncidents: number;
  todayOrders: number;
  todayGmvCents: number;
  generatedAt: number;
}

// ---- orders & dispatch ----
export type OrderStatus =
  | "DRAFT"
  | "PENDING_PAY"
  | "PAID"
  | "DISPATCHING"
  | "ASSIGNED"
  | "ACCEPTED"
  | "EN_ROUTE"
  | "IN_SERVICE"
  | "PENDING_CONFIRM"
  | "COMPLETED"
  | "CANCELLED"
  | "REFUNDING"
  | "REFUNDED"
  | "AFTER_SALES";

export const ORDER_STATUSES: { code: OrderStatus; label: string; tone: "default" | "primary" | "success" | "warning" | "danger" | "info" }[] = [
  { code: "DRAFT", label: "草稿", tone: "default" },
  { code: "PENDING_PAY", label: "待支付", tone: "warning" },
  { code: "PAID", label: "已支付 · 待派单", tone: "warning" },
  { code: "DISPATCHING", label: "派单中", tone: "warning" },
  { code: "ASSIGNED", label: "已指派 · 待接单", tone: "info" },
  { code: "ACCEPTED", label: "已接单", tone: "primary" },
  { code: "EN_ROUTE", label: "前往中", tone: "primary" },
  { code: "IN_SERVICE", label: "服务中", tone: "success" },
  { code: "PENDING_CONFIRM", label: "待家属确认", tone: "info" },
  { code: "COMPLETED", label: "已完成", tone: "success" },
  { code: "CANCELLED", label: "已取消", tone: "default" },
  { code: "REFUNDING", label: "退款中", tone: "warning" },
  { code: "REFUNDED", label: "已退款", tone: "default" },
  { code: "AFTER_SALES", label: "售后中", tone: "danger" },
];

export type AssignmentStatus = "OFFERED" | "ACCEPTED" | "REJECTED" | "EXPIRED" | "CANCELLED";

export const ASSIGNMENT_STATUS_LABELS: Record<AssignmentStatus, string> = {
  OFFERED: "待接单（90 秒邀约）",
  ACCEPTED: "已接单",
  REJECTED: "已拒单",
  EXPIRED: "邀约过期",
  CANCELLED: "已取消",
};

export interface OrderListItem {
  id: string;
  orderNo: string;
  countyId: string;
  countyName: string;
  skuCode: string;
  skuName: string;
  category: string;
  status: OrderStatus;
  paymentStatus: string;
  totalCents: number;
  paidCents: number;
  refundedCents: number;
  scheduledStartAt: number;
  scheduledEndAt: number;
  actualCheckinAt: number;
  actualCheckoutAt: number;
  createdAt: number;
  updatedAt: number;
  caregiverId: string;
  caregiverName: string;
  assignmentStatus: AssignmentStatus | "";
  assignmentExpiresAt: number;
}

export interface OrderListResult {
  items: OrderListItem[];
  nextCursor: string;
  hasMore: boolean;
}

export interface OrderItem {
  skuCode: string;
  name: string;
  quantity: number;
  unitPriceCents: number;
  amountCents: number;
}

export interface OrderPriceSnapshot {
  priceBookId: string;
  priceBookVersion: string;
  snapshot: Record<string, unknown>;
  createdAt: number;
}

export interface OrderAssignment {
  id: string;
  caregiverId: string;
  caregiverName: string;
  status: AssignmentStatus;
  offeredAt: number;
  expiresAt: number;
  acceptedAt: number;
  createdAt: number;
}

export interface OrderStatusLog {
  id: string;
  fromStatus: OrderStatus | "";
  toStatus: OrderStatus;
  operatorType: ActorType;
  operatorId: string;
  operatorName: string;
  channel: string;
  reason: string;
  requestId: string;
  createdAt: number;
}

export interface OrderDetail extends OrderListItem {
  customerId: string;
  version: number;
  items: OrderItem[];
  patientSnapshot: Record<string, unknown>;
  priceSnapshot: OrderPriceSnapshot | null;
  assignments: OrderAssignment[];
  statusLogs: OrderStatusLog[];
}

export interface CaregiverCredential {
  type: string;
  verified: boolean;
  expiresAt: number;
}

export interface CaregiverListItem {
  id: string;
  name: string;
  countyId: string;
  status: string;
  rating: number;
  completedOrders: number;
  credentials: CaregiverCredential[];
}

export interface CaregiverListResult {
  items: CaregiverListItem[];
  nextCursor: string;
  hasMore: boolean;
}

/** 医院主数据（后台围栏中心点唯一录入面：/api/v1/admin/hospitals*，2026-12-26 后台批）。 */
export type HospitalStatus = "ACTIVE" | "SUSPENDED";

export interface HospitalItem {
  id: string;
  countyId: string;
  name: string;
  level: string;
  address: string;
  locationLat: number;
  locationLng: number;
  accessAgreementId: string;
  status: HospitalStatus | string;
  /** 服务端派生：坐标能否通过 geo.ValidCoordinates，等价于「该院签到围栏是否真实生效」。 */
  fenceReady: boolean;
  createdAt: number;
  updatedAt: number;
}

export interface HospitalListResult {
  items: HospitalItem[];
  nextCursor: string;
  hasMore: boolean;
}

export interface HospitalUpsertInput {
  countyId: string;
  name: string;
  level?: string;
  address?: string;
  /** 新建必填；编辑时两者同时省略＝沿用既有中心点（只给其一服务端返回 42200）。 */
  locationLat?: number;
  locationLng?: number;
  status?: HospitalStatus | string;
}


export interface AssignOrderInput {
  caregiverId: string;
  reason?: string;
}

export interface ReassignOrderInput {
  caregiverId?: string;
  reason: string;
}

export interface ForceCompleteInput {
  reason: string;
  confirm: boolean;
}

// ---- 平台抽成（PUT /api/v1/admin/settlements/fee-config）----
// 唯一真相是库内 platform_fee_settings 的生效行，config.yaml 只作缺省 / 首次 seed；
// 因此视图必须把 source 与 configDefaultBps 一起回给前端，工作台才能说清「现在生效的是哪一个」。
// 口径见 docs/API契约与接口清单.md §2.7.5，表结构见 docs/数据库设计.md。
export type FeeConfigSource = "DB" | "CONFIG";

export const FEE_BPS_MIN = 0;
export const FEE_BPS_MAX = 9999;

export interface FeeConfigView {
  platformFeeBps: number;
  /** 服务端渲染的百分数标签（"20" / "12.5"），前端不再各自除 100。 */
  platformFeePercent: string;
  source: FeeConfigSource;
  note?: string;
  updatedBy?: string;
  updatedByName?: string;
  /** 生效行的更新时间；source = CONFIG 时为 0。 */
  updatedAt: number;
  configDefaultBps: number;
  minBps: number;
  maxBps: number;
}

export interface FeeConfigInput {
  /** 基点：1% = 100；0 表示免抽成。 */
  platformFeeBps: number;
  note: string;
}

// ---- validation schemas ----
const usernameSchema = z
  .string()
  .trim()
  .min(3, "用户名至少 3 位")
  .max(32, "用户名最多 32 位")
  .regex(/^[a-z0-9][a-z0-9._-]*$/, "仅小写字母、数字、点、下划线与短横线，且以字母或数字开头");
const phoneSchema = z.string().trim().regex(/^1\d{10}$/, "请输入 11 位手机号");
const emailSchema = z
  .string()
  .trim()
  .min(1, "请输入邮箱")
  .max(128, "邮箱最多 128 位")
  .regex(/^[^\s@]+@[^\s@]+\.[^\s@]+$/, "邮箱格式不正确");
const accountOrEmailSchema = z
  .string()
  .trim()
  .min(1, "请输入账号或邮箱")
  .max(128, "账号或邮箱最多 128 位")
  .superRefine((value, ctx) => {
    if (value.includes("@")) {
      if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, message: "邮箱格式不正确" });
      }
      return;
    }
    const parsed = usernameSchema.safeParse(value.toLowerCase());
    if (!parsed.success) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, message: parsed.error.issues[0]?.message ?? "请输入正确的账号" });
    }
  });
const passwordSchema = z
  .string()
  .min(8, "密码长度需为 8–64 位")
  .max(64, "密码长度需为 8–64 位")
  .regex(/^(?=.*[A-Za-z])(?=.*\d)\S+$/, "密码需同时包含字母与数字且不含空格");

export const loginSchema = z.object({
  username: accountOrEmailSchema,
  password: z.string().min(1, "请输入密码"),
  captchaCode: z.string().trim().min(1, "请输入图形验证码"),
});
export const mfaSchema = z.object({
  code: z.string().trim().regex(/^\d{6}$/, "请输入 6 位动态验证码"),
});
export const changePasswordSchema = z
  .object({
    oldPassword: z.string().min(1, "请输入原密码"),
    newPassword: passwordSchema,
    confirmPassword: z.string().min(1, "请再次输入新密码"),
  })
  .refine((v) => v.newPassword === v.confirmPassword, { path: ["confirmPassword"], message: "两次输入的密码不一致" });
export const forgotSendSchema = z.object({ username: accountOrEmailSchema });
export const forgotVerifySchema = z.object({
  username: accountOrEmailSchema,
  code: z.string().trim().regex(/^\d{6}$/, "请输入 6 位短信验证码"),
});
export const forgotResetSchema = z
  .object({
    password: passwordSchema,
    confirmPassword: z.string().min(1, "请再次输入新密码"),
  })
  .refine((v) => v.password === v.confirmPassword, { path: ["confirmPassword"], message: "两次输入的密码不一致" });
export const createStaffSchema = z.object({
  username: usernameSchema,
  email: emailSchema,
  name: z.string().trim().min(1, "请输入姓名").max(32, "姓名最多 32 字"),
  phone: phoneSchema,
  roleCode: z.enum(["platform_admin", "county_manager", "dispatcher", "finance", "customer_service"]),
  countyId: z.string().trim(),
  initialPassword: passwordSchema,
});
export const changeRoleSchema = z.object({
  roleCode: z.enum(["platform_admin", "county_manager", "dispatcher", "finance", "customer_service"]),
  reason: z.string().trim().min(2, "请填写调整原因（至少 2 字）"),
});

export const assignOrderSchema = z.object({
  caregiverId: z.string().trim().min(1, "请选择要指派的陪护员"),
  reason: z.string().trim().max(200, "原因最多 200 字").optional(),
});
export const reassignOrderSchema = z.object({
  caregiverId: z.string().trim().optional(),
  reason: z.string().trim().min(2, "请填写改派原因（至少 2 字）").max(200, "原因最多 200 字"),
});
export const forceCompleteSchema = z.object({
  reason: z.string().trim().min(2, "请填写强制完成原因（至少 2 字）").max(200, "原因最多 200 字"),
  confirm: z.literal(true, { errorMap: () => ({ message: "请勾选二次确认" }) }),
});
// 前端只是预校验；服务端 settlementapp.Service.UpdateFeeConfig 用同一边界再判一次（422）。
export const feeConfigSchema = z.object({
  platformFeeBps: z
    .number({ invalid_type_error: "请输入抽成基点" })
    .int("抽成基点必须是整数")
    .min(FEE_BPS_MIN, "抽成基点不能小于 0")
    .max(FEE_BPS_MAX, "抽成基点必须小于 10000（即 100%）"),
  note: z.string().trim().max(255, "调整原因最多 255 字"),
});
