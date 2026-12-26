package com.guardcare.core

import java.math.BigDecimal
import java.math.RoundingMode
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.UUID

/** 毫秒时间展示工具：后端时间戳统一为 Unix 毫秒，展示层转 Asia/Shanghai。 */
object GuardTime {
    val defaultZone: ZoneId = ZoneId.of("Asia/Shanghai")
    private val dateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")
    private val clockFormatter = DateTimeFormatter.ofPattern("HH:mm")
    private val monthDayFormatter = DateTimeFormatter.ofPattern("MM-dd")

    fun formatDateTime(millis: Long, zone: ZoneId = defaultZone): String =
        Instant.ofEpochMilli(millis).atZone(zone).format(dateTimeFormatter)

    fun formatClock(millis: Long, zone: ZoneId = defaultZone): String =
        Instant.ofEpochMilli(millis).atZone(zone).format(clockFormatter)

    fun formatMonthDay(millis: Long, zone: ZoneId = defaultZone): String =
        Instant.ofEpochMilli(millis).atZone(zone).format(monthDayFormatter)

    fun formatDate(millis: Long, zone: ZoneId = defaultZone): String =
        Instant.ofEpochMilli(millis).atZone(zone).toLocalDate().toString()

    /** 例：2 小时 58 分；不足 1 分钟显示「不足 1 分钟」。 */
    fun durationLabel(startMillis: Long, endMillis: Long): String {
        val minutes = ((endMillis - startMillis).coerceAtLeast(0L)) / 60000L
        if (minutes < 1L) return "不足 1 分钟"
        val hours = minutes / 60L
        val rest = minutes % 60L
        return when {
            hours > 0L && rest > 0L -> "$hours 小时 $rest 分"
            hours > 0L -> "$hours 小时"
            else -> "$rest 分钟"
        }
    }
}

/** 金额一律为整数「分」，展示两位小数；不参与业务定价计算。 */
object GuardMoney {
    fun plainYuan(cents: Long): String =
        BigDecimal.valueOf(cents).divide(BigDecimal.valueOf(100), 2, RoundingMode.HALF_UP).toPlainString()

    fun yuan(cents: Long): String = "¥${plainYuan(cents)}"

    fun yuanWithThousands(cents: Long): String {
        val plain = plainYuan(cents)
        val parts = plain.split(".")
        val intPart = parts[0].reversed().chunked(3).joinToString(",").reversed()
        return "¥$intPart.${parts.getOrElse(1) { "00" }}"
    }

    /** 解析用户输入的「元」为分；非法输入返回 null。 */
    fun parseYuanToCents(input: String): Long? {
        val trimmed = input.trim()
        if (trimmed.isEmpty() || !Regex("^\\d{1,7}(\\.\\d{1,2})?$").matches(trimmed)) return null
        return runCatching {
            BigDecimal(trimmed).multiply(BigDecimal.valueOf(100)).setScale(0, RoundingMode.HALF_UP).longValueExact()
        }.getOrNull()
    }
}

/** ULID 校验与时间戳解码（26 位 Crockford Base32）。客户端不生成实体 ID。 */
object Ulid {
    private const val ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
    private val pattern = Regex("^[0-9A-HJKMNP-TV-Z]{26}$")

    fun isValid(value: String): Boolean = pattern.matches(value)

    fun timestampMillis(value: String): Long? {
        if (!isValid(value)) return null
        var acc = 0L
        for (i in 0 until 10) {
            val idx = ALPHABET.indexOf(value[i])
            if (idx < 0) return null
            acc = (acc shl 5) or idx.toLong()
        }
        return acc
    }
}

/** 脱敏工具：手机号 / 证件号 / 姓名展示用，日志与界面均不得出现完整敏感值。 */
object GuardMask {
    fun normalizePhone(input: String): String = input.filter { it.isDigit() }.takeLast(11)

    fun isValidPhone(input: String): Boolean = Regex("^1[3-9]\\d{9}$").matches(normalizePhone(input))

    fun phone(phone: String): String {
        val digits = normalizePhone(phone)
        if (digits.length < 7) return digits
        return digits.substring(0, 3) + "****" + digits.substring(digits.length - 4)
    }

    fun idCard(id: String): String {
        val trimmed = id.trim()
        if (trimmed.length < 10) return trimmed
        return trimmed.substring(0, 6) + "********" + trimmed.substring(trimmed.length - 4)
    }

    fun name(name: String): String {
        val trimmed = name.trim()
        return when {
            trimmed.isEmpty() -> ""
            trimmed.length == 1 -> trimmed
            else -> trimmed.first() + "*".repeat(trimmed.length - 1)
        }
    }

    /** 邮箱脱敏：保留前 2 位与域名，如 ch***@example.com。 */
    fun email(email: String): String {
        val trimmed = email.trim()
        val at = trimmed.indexOf('@')
        if (at <= 0) return trimmed
        val local = trimmed.substring(0, at)
        val domain = trimmed.substring(at)
        val visible = local.take(2)
        return "$visible***$domain"
    }
}

/** 写接口幂等键（客户端生成 UUID，不代表实体 ID）。 */
object Idempotency {
    fun newKey(): String = UUID.randomUUID().toString()
}
