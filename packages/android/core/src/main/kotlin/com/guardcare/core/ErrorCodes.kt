package com.guardcare.core

/**
 * 错误码常量：与 packages/ts/contracts/src/index.ts 的 ERROR_CODES（登记于
 * docs/工程规范与约定.md §3.3 与 docs/API契约与接口清单.md）逐条对齐，只增不改义。
 *
 * 10xxx 为客户端本地码（OkHttp/Retrofit 层构造，服务端不会下发）；其余与服务端 code 同值同名。
 */
object ErrorCodes {
    const val OK = 0

    // 客户端本地：网络与响应解析
    const val NETWORK = 10001
    const val INVALID_RESPONSE = 10002

    // 通用 HTTP 语义
    const val BAD_REQUEST = 40000
    const val UNAUTHORIZED = 40100
    const val FORBIDDEN = 40300
    const val NOT_FOUND = 40400
    const val CONFLICT = 40900
    const val VALIDATION = 42200
    const val RATE_LIMITED = 42900
    const val INTERNAL = 50000

    // 20xxx 账号与认证
    const val INVALID_CREDENTIALS = 20001
    const val CAPTCHA_INVALID = 20002
    const val ACCOUNT_LOCKED = 20003
    const val ACCOUNT_DISABLED = 20004
    const val MFA_CODE_INVALID = 20005
    const val MFA_TOKEN_INVALID = 20006
    const val REFRESH_TOKEN_INVALID = 20007
    const val SMS_CODE_INVALID = 20008
    const val SMS_TOO_FREQUENT = 20009
    const val PASSWORD_RULE = 20010
    const val PASSWORD_CHANGE_REQUIRED = 20011
    const val RESET_TOKEN_INVALID = 20012

    // 42xxx 订单与报价
    const val ORDER_STATUS_NOT_ALLOWED = 42001
    const val ORDER_NOT_PAYABLE = 42002
    const val ORDER_QUOTE_EXPIRED = 42003

    // 43xxx 派单与履约门禁
    const val CAREGIVER_INELIGIBLE = 43001
    const val OFFER_EXPIRED = 43002
    const val CAREGIVER_CREDENTIAL_INCOMPLETE = 43003
    const val PARTNER_LICENSE_INCOMPLETE = 43004
    const val CHECKIN_OUT_OF_GEOFENCE = 43010
    const val CHECKIN_GEOFENCE_UNAVAILABLE = 43011

    // 45xxx 支付与退款
    const val PAYMENT_CHANNEL_DISABLED = 45001
    const val PAYMENT_AMOUNT_MISMATCH = 45002
    const val PAYMENT_ALREADY_PAID = 45003
    const val PAYMENT_NOT_FOUND = 45004
    const val REFUND_EXCEEDS_PAID = 45005
    const val PAYMENT_PROVIDER_ERROR = 45006
    const val PAYMENT_SIGNATURE_INVALID = 45007

    // 46xxx 价目表与合同模板
    const val PRICE_BOOK_STATE_INVALID = 46001
    const val CONTRACT_TEMPLATE_STATE_INVALID = 46002
    const val CONTRACT_TEMPLATE_CONTENT_INVALID = 46003

    // 47xxx 事故工单与结算批次
    const val INCIDENT_STATE_INVALID = 47001
    const val SETTLEMENT_BATCH_STATE_INVALID = 47002
    const val EARNING_NOT_SETTLEABLE = 47003

    // 48xxx 患者档案与授权
    const val PATIENT_LIMIT_REACHED = 48001
    const val PATIENT_MEMBER_LIMIT_REACHED = 48002
    const val PATIENT_INVITATION_INVALID = 48003
    const val PATIENT_HAS_ACTIVE_ORDER = 48004
    const val PATIENT_AUTHORIZATION_REQUIRED = 48005
    const val SHARED_ORDER_READ_ONLY = 48006

    /** 文案兜底表（服务端 message 优先，见 ErrorMessages.describe）。 */
    val messages: Map<Int, String> = mapOf(
        NETWORK to "网络连接失败，请检查网络后重试",
        INVALID_RESPONSE to "服务响应异常，请稍后重试",
        BAD_REQUEST to "请求格式或参数错误",
        UNAUTHORIZED to "登录已失效，请重新登录",
        FORBIDDEN to "当前账号无权执行该操作",
        NOT_FOUND to "未找到对应记录",
        CONFLICT to "数据已变化，请刷新后重试",
        VALIDATION to "填写内容有误，请检查后重试",
        RATE_LIMITED to "请求过于频繁，请稍后再试",
        INTERNAL to "服务内部错误，请稍后重试",
        INVALID_CREDENTIALS to "账号或密码错误",
        CAPTCHA_INVALID to "图形验证码错误或已过期",
        ACCOUNT_LOCKED to "账号连续失败已锁定，请稍后重试",
        ACCOUNT_DISABLED to "账号已停用，请联系管理员",
        MFA_CODE_INVALID to "动态验证码错误",
        MFA_TOKEN_INVALID to "验证已过期，请重新登录",
        REFRESH_TOKEN_INVALID to "登录已失效，请重新登录",
        SMS_CODE_INVALID to "短信验证码错误或已过期",
        SMS_TOO_FREQUENT to "验证码发送过于频繁，请稍后再试",
        PASSWORD_RULE to "密码需为 8–20 位且同时包含字母与数字",
        PASSWORD_CHANGE_REQUIRED to "首次登录须先修改初始密码",
        RESET_TOKEN_INVALID to "重置凭证无效或已过期，请重新验证",
        ORDER_STATUS_NOT_ALLOWED to "订单当前状态不允许该操作",
        ORDER_NOT_PAYABLE to "订单当前不可支付",
        ORDER_QUOTE_EXPIRED to "报价已过期，需要重新报价",
        CAREGIVER_INELIGIBLE to "上岗资格校验未通过，暂不可接单",
        OFFER_EXPIRED to "邀约已过期或被释放",
        CAREGIVER_CREDENTIAL_INCOMPLETE to "必填证照未齐或已过期",
        PARTNER_LICENSE_INCOMPLETE to "合作方证照未齐、未核验或已过期",
        CHECKIN_OUT_OF_GEOFENCE to "签到位置距离服务地点超过 500 米，请到院后重试或联系运营",
        CHECKIN_GEOFENCE_UNAVAILABLE to "该服务地点尚未录入定位基准，暂时无法核验到院位置，请联系运营",
        PAYMENT_CHANNEL_DISABLED to "支付渠道未启用或未配置",
        PAYMENT_AMOUNT_MISMATCH to "支付金额与订单应付不一致",
        PAYMENT_ALREADY_PAID to "订单已支付，请勿重复支付",
        PAYMENT_NOT_FOUND to "支付单不存在",
        REFUND_EXCEEDS_PAID to "退款金额超过可退金额",
        PAYMENT_PROVIDER_ERROR to "支付渠道调用失败，请稍后重试",
        PAYMENT_SIGNATURE_INVALID to "回调验签失败",
        PRICE_BOOK_STATE_INVALID to "价目表状态不允许该操作",
        CONTRACT_TEMPLATE_STATE_INVALID to "合同模板状态不允许该操作",
        CONTRACT_TEMPLATE_CONTENT_INVALID to "合同模板内容校验未通过",
        INCIDENT_STATE_INVALID to "事故工单状态不允许该操作",
        SETTLEMENT_BATCH_STATE_INVALID to "结算批次状态不允许该操作",
        EARNING_NOT_SETTLEABLE to "该笔收益当前不可结算",
        PATIENT_LIMIT_REACHED to "家人档案数量已达上限",
        PATIENT_MEMBER_LIMIT_REACHED to "该家人的协作者数量已达上限",
        PATIENT_INVITATION_INVALID to "邀请已失效，请重新发起",
        PATIENT_HAS_ACTIVE_ORDER to "该家人仍有进行中的订单，暂不可删除",
        PATIENT_AUTHORIZATION_REQUIRED to "请先确认患者信息使用授权",
        SHARED_ORDER_READ_ONLY to "共享订单仅可查看，请由下单人操作",
    )
}

object ErrorMessages {
    fun messageFor(code: Int): String = ErrorCodes.messages[code] ?: "操作失败，请稍后重试"

    /** 优先使用服务端中文 message；网络类错误使用本地兜底文案。 */
    fun describe(error: ApiException): String {
        if (error.code == ErrorCodes.NETWORK || error.code == ErrorCodes.INVALID_RESPONSE) {
            return error.message.ifBlank { messageFor(error.code) }
        }
        return error.message.ifBlank { messageFor(error.code) }
    }
}
