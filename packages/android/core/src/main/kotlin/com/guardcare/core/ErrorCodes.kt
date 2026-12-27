package com.guardcare.core

/** 错误码登记口径对齐 docs/工程规范与约定.md §3.3 与 docs/API契约与接口清单.md；只增不改义。 */
object ErrorCodes {
    const val OK = 0
    const val NETWORK = 10001
    const val INVALID_RESPONSE = 10002

    const val UNAUTHORIZED = 40100
    const val FORBIDDEN = 40300
    const val NOT_FOUND = 40400
    const val CONFLICT = 40900
    const val VALIDATION = 42200

    const val ORDER_STATUS_NOT_ALLOWED = 42001
    const val ORDER_ALREADY_TAKEN = 42002
    const val ORDER_NOT_FOUND = 42003

    const val CAREGIVER_INELIGIBLE = 43001
    const val OFFER_EXPIRED = 43002
    const val CHECKIN_OUT_OF_GEOFENCE = 43010

    const val SMS_TOO_FREQUENT = 20009
    const val SMS_CODE_INVALID = 20008
    const val PASSWORD_RULE = 20010
}

object ErrorMessages {
    fun messageFor(code: Int): String = when (code) {
        ErrorCodes.NETWORK -> "网络连接失败，请检查网络后重试"
        ErrorCodes.INVALID_RESPONSE -> "服务响应异常，请稍后重试"
        ErrorCodes.UNAUTHORIZED -> "登录已失效，请重新登录"
        ErrorCodes.FORBIDDEN -> "当前账号无权执行该操作"
        ErrorCodes.NOT_FOUND -> "未找到对应记录"
        ErrorCodes.CONFLICT -> "数据已变化，请刷新后重试"
        ErrorCodes.VALIDATION -> "填写内容有误，请检查后重试"
        ErrorCodes.ORDER_STATUS_NOT_ALLOWED -> "订单当前状态不允许该操作"
        ErrorCodes.ORDER_ALREADY_TAKEN -> "该订单已被其他陪护员接单"
        ErrorCodes.ORDER_NOT_FOUND -> "订单不存在或已取消"
        ErrorCodes.CAREGIVER_INELIGIBLE -> "上岗资格校验未通过，暂不可接单"
        ErrorCodes.OFFER_EXPIRED -> "邀约已过期或被释放"
        ErrorCodes.CHECKIN_OUT_OF_GEOFENCE -> "签到位置距离服务地点超过 500 米，请到院后重试或联系运营"
        ErrorCodes.SMS_TOO_FREQUENT -> "验证码发送过于频繁，请稍后再试"
        ErrorCodes.SMS_CODE_INVALID -> "短信验证码错误或已过期"
        ErrorCodes.PASSWORD_RULE -> "密码需为 8–20 位且同时包含字母与数字"
        else -> "操作失败，请稍后重试"
    }

    /** 优先使用服务端中文 message；网络类错误使用本地兜底文案。 */
    fun describe(error: ApiException): String {
        if (error.code == ErrorCodes.NETWORK || error.code == ErrorCodes.INVALID_RESPONSE) {
            return error.message.ifBlank { messageFor(error.code) }
        }
        return error.message.ifBlank { messageFor(error.code) }
    }
}
