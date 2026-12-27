package com.guardcare.data.demo

import com.guardcare.core.GuardTime
import com.guardcare.data.model.OrderDraft
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlin.random.Random

internal object DemoSupport {
    const val SMS_CODE = "123456"
    const val COUNTY_ID = "01J9Z5X8K3M2N7P4Q6R8S0T2W5"
    const val COUNTY_NAME = "青禾县"
    const val SERVICE_PHONE = "400-000-0000"
    const val CONSENT_VERSION = "v2026-12"
    const val CONTRACT_VERSION = "v2026-12"
    const val AUTHORIZATION_VERSION = "v2026-12"
    private val zone: ZoneId = ZoneId.of("Asia/Shanghai")
    private const val ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

    fun millis(year: Int, month: Int, day: Int, hour: Int, minute: Int): Long =
        LocalDateTime.of(year, month, day, hour, minute)
            .atZone(zone)
            .toInstant()
            .toEpochMilli()

    /** 演示仓库用：按 ULID 结构生成 26 位 ID（真实实体 ID 由服务端生成）。 */
    fun newUlid(nowMillis: Long): String {
        val sb = StringBuilder(26)
        var ts = nowMillis
        val chars = CharArray(10)
        for (i in 9 downTo 0) {
            chars[i] = ALPHABET[(ts and 31L).toInt()]
            ts = ts ushr 5
        }
        sb.append(chars)
        repeat(16) { sb.append(ALPHABET[Random.nextInt(32)]) }
        return sb.toString()
    }

    fun orderNo(nowMillis: Long, sequence: Int): String {
        val date = Instant.ofEpochMilli(nowMillis).atZone(zone).toLocalDate()
        val fmt = date.format(DateTimeFormatter.ofPattern("yyMMdd"))
        return "GC$fmt${sequence.toString().padStart(4, '0')}"
    }

    fun dateLabel(dayOffset: Int, nowMillis: Long): String {
        val today = Instant.ofEpochMilli(nowMillis).atZone(zone).toLocalDate()
        val target = today.plusDays(dayOffset.toLong())
        val prefix = when (dayOffset) {
            0 -> "今天"
            1 -> "明天"
            2 -> "后天"
            else -> ""
        }
        val md = target.format(DateTimeFormatter.ofPattern("MM-dd"))
        return if (prefix.isEmpty()) md else "$prefix $md"
    }
}

data class DraftDateOption(val dayOffset: Int, val label: String, val startAt: Long, val endAt: Long)
data class DraftSlotOption(val index: Int, val label: String, val startOffsetMinutes: Int, val endOffsetMinutes: Int)

/** 预约日期/时段选项与草稿计算：仅用于展示与拼装请求参数，权威报价与排期以服务端为准。 */
object DraftPlanner {
    private val zone: ZoneId = ZoneId.of("Asia/Shanghai")

    fun dateOptions(nowMillis: Long): List<DraftDateOption> = (0..2).map { offset ->
        val today = Instant.ofEpochMilli(nowMillis).atZone(zone).toLocalDate()
        val target: LocalDate = today.plusDays(offset.toLong())
        val start = target.atTime(8, 30).atZone(zone).toInstant().toEpochMilli()
        val end = target.atTime(12, 0).atZone(zone).toInstant().toEpochMilli()
        DraftDateOption(offset, DemoSupport.dateLabel(offset, nowMillis), start, end)
    }

    fun slotOptions(): List<DraftSlotOption> = listOf(
        DraftSlotOption(0, "上午 08:30–12:00", 8 * 60 + 30, 12 * 60),
        DraftSlotOption(1, "下午 14:00–17:30", 14 * 60, 17 * 60 + 30),
    )

    fun withDateAndSlot(draft: OrderDraft, dayOffset: Int, slotIndex: Int, nowMillis: Long): OrderDraft {
        val today = Instant.ofEpochMilli(nowMillis).atZone(zone).toLocalDate()
        val target = today.plusDays(dayOffset.toLong())
        val slot = slotOptions().getOrElse(slotIndex) { slotOptions().first() }
        val start = target.atTime(slot.startOffsetMinutes / 60, slot.startOffsetMinutes % 60)
            .atZone(zone).toInstant().toEpochMilli()
        val end = target.atTime(slot.endOffsetMinutes / 60, slot.endOffsetMinutes % 60)
            .atZone(zone).toInstant().toEpochMilli()
        return draft.copy(
            dateLabel = DemoSupport.dateLabel(dayOffset, nowMillis),
            slotLabel = slot.label,
            scheduledStartAt = start,
            scheduledEndAt = end,
        )
    }
}

internal fun Long.toDateTimeLabel(): String = GuardTime.formatDateTime(this)
