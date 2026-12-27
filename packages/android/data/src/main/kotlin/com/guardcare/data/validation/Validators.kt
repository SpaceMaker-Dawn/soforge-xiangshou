package com.guardcare.data.validation

import com.guardcare.core.GuardMask

/** 客户端本地预校验：只做提示，最终以服务端校验为准。 */
object Validators {
    fun phoneError(input: String): String? {
        val phone = GuardMask.normalizePhone(input)
        return when {
            phone.isEmpty() -> "请输入手机号"
            !GuardMask.isValidPhone(phone) -> "请输入正确的 11 位手机号"
            else -> null
        }
    }

    fun smsCodeError(code: String): String? {
        val trimmed = code.trim()
        return when {
            trimmed.isEmpty() -> "请输入短信验证码"
            !Regex("^\\d{6}$").matches(trimmed) -> "验证码为 6 位数字"
            else -> null
        }
    }

    fun passwordError(password: String): String? {
        return when {
            password.isEmpty() -> "请输入登录密码"
            password.length !in 8..20 -> "密码需为 8–20 位"
            !password.any { it.isLetter() } || !password.any { it.isDigit() } -> "密码需同时包含字母与数字"
            else -> null
        }
    }

    /**
     * 改密/重置类接口用的预校验，与服务端 internal/modules/iam/domain/password.go 同规则
     * （8–64 位、同时含字母与数字、无空格）。上面的 passwordError 是注册与登录表单的设计稿口径（8–20 位），
     * 改密用它会把 21–64 位的服务端合法密码提前拦掉；服务端拒绝码是 20010。
     */
    fun serverPasswordError(password: String): String? = when {
        password.length < 8 || password.length > 64 -> "密码长度需为 8–64 位"
        password.any { it.isWhitespace() } -> "密码不能包含空格"
        password.none { it.isLetter() } || password.none { it.isDigit() } -> "密码需同时包含字母与数字"
        else -> null
    }

    fun confirmPasswordError(password: String, confirm: String): String? = when {
        confirm.isEmpty() -> "请再次输入密码"
        password != confirm -> "两次输入的密码不一致"
        else -> null
    }

    fun requiredError(value: String, fieldName: String): String? =
        if (value.trim().isEmpty()) "请填写$fieldName" else null

    fun emailError(email: String): String? {
        val trimmed = email.trim()
        return when {
            trimmed.isEmpty() -> "请填写接收邮箱"
            !Regex("^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}$").matches(trimmed) -> "邮箱格式不正确"
            else -> null
        }
    }

    fun loginAgreementError(agreed: Boolean): String? =
        if (!agreed) "请先阅读并同意《用户协议》《隐私政策》与《敏感个人信息处理规则》" else null

    fun consentCountError(draftConsentsReady: Boolean, remaining: Int): String? =
        if (draftConsentsReady) null else "还需勾选 $remaining 项告知与同意"
}
