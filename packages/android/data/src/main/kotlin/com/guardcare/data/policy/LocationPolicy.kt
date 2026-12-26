package com.guardcare.data.policy

import com.guardcare.data.model.OrderStatus

sealed interface CheckinGate {
    data object Allowed : CheckinGate
    data class OutOfGeofence(val distanceM: Int, val limitM: Int) : CheckinGate
    data class StatusNotAllowed(val status: String) : CheckinGate
}

/**
 * 定位采集窗口与签到围栏口径（docs/工程规范与约定.md §6、guard-care-android skill §4）：
 * - 仅在 ACCEPTED / EN_ROUTE / IN_SERVICE 采集定位；
 * - 离开服务窗口立即停止上报；
 * - 签到围栏 500m，超围栏返回 43010 并允许申请人工复核。
 */
object LocationPolicy {
    const val GEOFENCE_LIMIT_M = 500
    const val CODE_OUT_OF_GEOFENCE = 43010

    val serviceWindowStatuses: Set<String> = setOf(
        OrderStatus.ACCEPTED,
        OrderStatus.EN_ROUTE,
        OrderStatus.IN_SERVICE,
    )

    fun shouldCollect(status: String): Boolean = status in serviceWindowStatuses

    fun disclosure(status: String): String? =
        if (shouldCollect(status)) "定位仅在已接单 / 前往 / 服务中三个状态开启；离开服务状态后自动停止上报。" else null

    fun evaluateCheckin(status: String, distanceM: Int): CheckinGate {
        if (!shouldCollect(status)) return CheckinGate.StatusNotAllowed(status)
        if (distanceM > GEOFENCE_LIMIT_M) return CheckinGate.OutOfGeofence(distanceM, GEOFENCE_LIMIT_M)
        return CheckinGate.Allowed
    }
}

/** 演示/预校验用：接单池按服务类型筛选。 */
object OfferFilter {
    const val ALL = "全部"

    fun matches(filter: String, categoryFilter: String): Boolean =
        filter == ALL || filter == categoryFilter

    fun filters(): List<String> = listOf(ALL, "陪诊", "陪护", "接送", "餐点")
}

/** 排班可接天数统计：FULL / AM / PM 计为可接，OFF 不可接。 */
object ScheduleRules {
    val options = listOf(
        "FULL" to "全天",
        "AM" to "上午",
        "PM" to "下午",
        "OFF" to "休",
    )

    fun isAvailable(value: String): Boolean = value == "FULL" || value == "AM" || value == "PM"

    fun availableDayCount(values: List<String>): Int = values.count { isAvailable(it) }
}
