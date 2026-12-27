package com.guardcare.data.policy

import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.OrderStatus

/** 订单进度步骤映射（纯展示口径，不替代服务端状态机）。 */
object OrderProgress {
    val steps: List<String> = listOf("已支付", "已派单", "已接单", "已签到", "服务中", "待确认")

    fun doneCount(status: String): Int = when (status) {
        OrderStatus.PAID, OrderStatus.DISPATCHING -> 1
        OrderStatus.ASSIGNED -> 2
        OrderStatus.ACCEPTED, OrderStatus.EN_ROUTE -> 3
        OrderStatus.IN_SERVICE -> 4
        OrderStatus.PENDING_CONFIRM -> 5
        OrderStatus.COMPLETED -> 6
        else -> 0
    }

    fun currentIndex(status: String): Int? {
        if (status == OrderStatus.COMPLETED || status == OrderStatus.CANCELLED ||
            status == OrderStatus.REFUNDING || status == OrderStatus.REFUNDED
        ) {
            return null
        }
        val index = doneCount(status)
        return if (index in steps.indices) index else null
    }

    /** 订单卡片/列表中文状态标签：与设计稿一致（进行中显示「陪诊进行中 / 待你确认」）。 */
    fun displayLabel(order: CustomerOrder): String = when (order.status) {
        OrderStatus.IN_SERVICE -> "陪诊进行中"
        OrderStatus.PENDING_CONFIRM -> "待你确认"
        OrderStatus.DISPATCHING, OrderStatus.PAID -> "已支付 · 待派单"
        OrderStatus.ASSIGNED -> "已派单 · 待接单"
        OrderStatus.ACCEPTED -> "已接单"
        OrderStatus.EN_ROUTE -> "前往中"
        else -> OrderStatus.label(order.status)
    }
}

/** 接单端任务展示辅助：进度摘要、未完成项、签到/已签到判定。 */
object TaskProgress {
    fun remainingTitles(task: CaregiverTask): List<String> = task.tasks.filter { !it.done }.map { it.title }

    fun hint(task: CaregiverTask): String {
        if (task.totalCount == 0) return "暂无任务项"
        val remaining = remainingTitles(task)
        val tail = if (remaining.isEmpty()) "全部完成" else "还剩 ${remaining.take(3).joinToString("、")}" + if (remaining.size > 3) " 等" else ""
        return "已完成 ${task.doneCount} / ${task.totalCount} 项 · $tail"
    }

    fun hasCheckedIn(task: CaregiverTask): Boolean =
        task.checkinAt != null && task.status in setOf(OrderStatus.IN_SERVICE, OrderStatus.PENDING_CONFIRM, OrderStatus.COMPLETED)

    fun canCheckin(task: CaregiverTask): Boolean =
        task.checkinAt == null && task.status in setOf(OrderStatus.ACCEPTED, OrderStatus.EN_ROUTE)
}

/**
 * 收益汇总口径：待结算 / 已冻结 / 已结算；累计应得 = 待结算 + 已结算（冻结不计入）。
 * 金额取 payableCents（计提额 − 事故/客诉扣减），不是 amountCents 计提毛额（PRE-38 起账本口径）。
 */
object EarningsSummary {
    data class Summary(
        val accruedCents: Long,
        val frozenCents: Long,
        val settledCents: Long,
        val totalCents: Long,
    )

    fun from(items: List<EarningItem>): Summary {
        val accrued = items.filter { it.status == "ACCRUED" }.sumOf { it.payableCents }
        val frozen = items.filter { it.status == "FROZEN" }.sumOf { it.payableCents }
        val settled = items.filter { it.status == "SETTLED" }.sumOf { it.payableCents }
        return Summary(
            accruedCents = accrued,
            frozenCents = frozen,
            settledCents = settled,
            totalCents = accrued + settled,
        )
    }
}
