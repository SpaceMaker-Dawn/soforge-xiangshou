package com.guardcare.data.policy

import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsCredential
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsPermissionItem
import com.guardcare.data.model.OpsProfile
import com.guardcare.data.model.OrderStatus
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/** 待派单 SLA 口径：5 分钟告警线、15 分钟改派 / 退款线（与设计稿 ops.html 一致）。 */
object SlaRules {
    const val WARN_SECONDS = 300
    const val BREACH_SECONDS = 900

    fun elapsedSeconds(createdAt: Long, now: Long): Long = ((now - createdAt).coerceAtLeast(0L)) / 1000L

    fun isOverdue(createdAt: Long, now: Long): Boolean = elapsedSeconds(createdAt, now) >= WARN_SECONDS

    fun remainingToBreachSeconds(createdAt: Long, now: Long): Long =
        (BREACH_SECONDS - elapsedSeconds(createdAt, now)).coerceAtLeast(0L)

    fun meterPercent(createdAt: Long, now: Long): Int =
        ((elapsedSeconds(createdAt, now) * 100L) / BREACH_SECONDS).coerceIn(0L, 100L).toInt()

    fun elapsedClock(seconds: Long): String {
        val safe = seconds.coerceAtLeast(0L)
        return "${safe / 60}:${(safe % 60).toString().padStart(2, '0')}"
    }

    /** 例：「剩 8 分 48 秒」/「已超 1 分 20 秒」。 */
    fun remainingLabel(createdAt: Long, now: Long): String {
        val diff = BREACH_SECONDS - elapsedSeconds(createdAt, now)
        val prefix = if (diff >= 0) "剩" else "已超"
        val abs = kotlin.math.abs(diff)
        val minutes = abs / 60
        val seconds = abs % 60
        return when {
            minutes > 0 && seconds > 0 -> "$prefix $minutes 分 $seconds 秒"
            minutes > 0 -> "$prefix $minutes 分"
            else -> "$prefix $seconds 秒"
        }
    }

    fun isPendingDispatch(order: OpsOrder): Boolean =
        order.status == OrderStatus.PAID || order.status == OrderStatus.DISPATCHING

    fun canAssign(order: OpsOrder): Boolean = isPendingDispatch(order)

    fun canReassign(order: OpsOrder): Boolean =
        order.status == OrderStatus.ASSIGNED || order.status == OrderStatus.ACCEPTED

    fun canForceComplete(order: OpsOrder): Boolean =
        order.status == OrderStatus.IN_SERVICE || order.status == OrderStatus.PENDING_CONFIRM
}

object OpsDisplay {
    private val zone: ZoneId = ZoneId.of("Asia/Shanghai")
    private val clockFmt = DateTimeFormatter.ofPattern("HH:mm")

    fun roleLabel(roleCode: String): String = when (roleCode) {
        "platform_admin" -> "平台管理员"
        "county_manager" -> "县站负责人"
        "dispatcher" -> "运营调度"
        "finance" -> "财务"
        "customer_service" -> "客服"
        else -> roleCode
    }

    fun roleTitle(profile: OpsProfile): String {
        val role = "${roleLabel(profile.roleCode)}（${profile.roleCode}）"
        // 服务端 UserDTO 只有 countyId；县名由 meta/config 的 counties 映射补全，映射不到时不编造县站名。
        val station = profile.countyName.ifBlank { return role }
        return "$role· ${station}站"
    }

    fun orderTitle(order: OpsOrder): String {
        val patient = order.displayPatientName
        val gender = order.patientGender.ifBlank { order.patientSnapshot?.gender ?: "" }
        val age = if (order.patientAge > 0) order.patientAge else {
            val birthYear = order.patientSnapshot?.birthYear ?: 0
            if (birthYear > 0) (2026 - birthYear).coerceAtLeast(0) else 0
        }
        val patientPart = listOf(patient, gender, if (age > 0) age.toString() else "").filter { it.isNotBlank() }.joinToString(" ")
        return "${order.skuName}｜$patientPart"
    }

    fun scheduleLabel(order: OpsOrder, now: Long): String {
        if (order.scheduledStartAt <= 0L) return "待定"
        val start = Instant.ofEpochMilli(order.scheduledStartAt).atZone(zone)
        val end = Instant.ofEpochMilli(order.scheduledEndAt).atZone(zone)
        val today = Instant.ofEpochMilli(now).atZone(zone).toLocalDate()
        val dayPrefix = when {
            start.toLocalDate() == today -> "今天"
            start.toLocalDate() == today.plusDays(1) -> "明天"
            else -> start.format(DateTimeFormatter.ofPattern("MM-dd"))
        }
        return "$dayPrefix ${start.format(clockFmt)}–${end.format(clockFmt)}"
    }

    fun feeLine(order: OpsOrder): String {
        val base = GuardMoney.yuan(order.totalCents)
        val tail = order.remark.ifBlank { order.skuName }
        return "$base · $tail"
    }

    /**
     * 服务地点行：GET /admin/orders 不下发 hospitalName / campus（只有县域与时间），
     * 因此远程模式降级为县域名，不再拼「<县>医院」这类未核实的地点。
     */
    fun hospitalLine(order: OpsOrder): String {
        val hospital = order.hospitalName
        if (hospital.isBlank()) return order.countyName.ifBlank { "服务地点待服务端下发" }
        val campus = order.campus
        return if (campus.isBlank()) hospital else "$hospital $campus"
    }

    fun ratingLabel(rating: Int): String = when {
        rating <= 0 -> "—"
        rating > 5 -> String.format(java.util.Locale.US, "%.1f", rating / 10.0)
        else -> rating.toString()
    }

    fun statusLabel(status: String): String = when (status) {
        OrderStatus.DISPATCHING, OrderStatus.PAID -> "待派单"
        OrderStatus.ASSIGNED -> "已派单 · 待接单"
        OrderStatus.ACCEPTED -> "已接单"
        OrderStatus.EN_ROUTE -> "前往中"
        OrderStatus.IN_SERVICE -> "服务中"
        OrderStatus.PENDING_CONFIRM -> "待家属确认"
        OrderStatus.COMPLETED -> "已完成"
        else -> OrderStatus.label(status)
    }
}

/** 指派前候选人可派判断：状态、休息间隔与资质有效期（最终以服务端 43001 校验为准）。 */
object OpsEligibility {
    private val credentialLabels = mapOf(
        "HEALTH_CERT" to "健康证",
        "TRAINING_PASS" to "岗前培训",
        "CARE_AIDE_LEVEL" to "医疗护理员证",
        "INSURANCE" to "保险",
    )

    fun requiresCareAide(order: OpsOrder): Boolean =
        order.skuCode.contains("inpatient", ignoreCase = true) ||
            order.skuName.contains("陪护") ||
            order.skuName.contains("夜班") ||
            order.remark.contains("护理员证")

    fun requiredCredentialTypes(order: OpsOrder): List<String> = buildList {
        add("HEALTH_CERT")
        add("TRAINING_PASS")
        add("INSURANCE")
        if (requiresCareAide(order)) add("CARE_AIDE_LEVEL")
    }

    fun credentialLabel(type: String): String = credentialLabels[type] ?: type

    fun credentialValid(cred: OpsCredential, now: Long): Boolean =
        cred.verified && (cred.expiresAt == 0L || cred.expiresAt > now)

    /** 返回不可派原因；null 表示可派。服务端派单时仍会以 43001 复核，这里只做本地预校验。 */
    fun reason(order: OpsOrder, caregiver: OpsCaregiver, now: Long): String? {
        if (caregiver.status != "ACTIVE") return "不可派单：账号已暂停或非在岗"
        // restHours 只由演示稿赋值：列表接口不下发休息间隔，远程模式为 null，该项交由服务端 43001 校验。
        val rest = caregiver.restHours
        if (rest != null && rest < 8) return "不可派单：休息间隔仅 $rest 小时，未满 8 小时"
        for (type in requiredCredentialTypes(order)) {
            val cred = caregiver.credentials.firstOrNull { it.type == type }
            if (cred == null || !credentialValid(cred, now)) {
                return "不可派单：${credentialLabel(type)}无效或已过期"
            }
        }
        return null
    }

    /** 称谓来自凭证本身：持有效医疗护理员证记「医疗护理员」，否则按岗位通称「陪护员」。 */
    fun caregiverTitle(caregiver: OpsCaregiver, now: Long): String {
        val aide = caregiver.credentials.firstOrNull { it.type == "CARE_AIDE_LEVEL" }
        return if (aide != null && credentialValid(aide, now)) "医疗护理员" else "陪护员"
    }

    /**
     * 凭证行：逐项列出本单要求的证照状态，30 天内到期的附带日期（供 DutyScreen 的到期提醒命中）。
     * 只使用 /admin/caregivers 下发的 credentials[].verified / expiresAt，不写死「资质有效」。
     */
    fun credentialSummary(caregiver: OpsCaregiver, order: OpsOrder, now: Long): String {
        val parts = requiredCredentialTypes(order).map { type ->
            val cred = caregiver.credentials.firstOrNull { it.type == type }
            val label = credentialLabel(type)
            when {
                cred == null -> "${label}未提交"
                !cred.verified -> "${label}待核验"
                cred.expiresAt == 0L -> "${label}有效"
                cred.expiresAt <= now -> "${label}已过期"
                else -> {
                    val days = ((cred.expiresAt - now) / 86_400_000L).toInt()
                    if (days <= 30) "$label ${GuardTime.formatMonthDay(cred.expiresAt)} 到期" else "${label}有效"
                }
            }
        }
        return parts.joinToString(" · ")
    }

    fun candidates(order: OpsOrder, caregivers: List<OpsCaregiver>, now: Long): List<com.guardcare.data.model.OpsCandidate> {
        return caregivers.map { cg ->
            val reason = reason(order, cg, now)
            com.guardcare.data.model.OpsCandidate(
                caregiverId = cg.id,
                name = cg.name,
                title = cg.title.ifBlank { caregiverTitle(cg, now) },
                ratingLabel = OpsDisplay.ratingLabel(cg.rating),
                // 演示稿给了整行文案时原样展示；远程模式只报服务端下发的累计单量（无距离字段）。
                detailLine = cg.detailLine.ifBlank { "累计服务 ${cg.completedOrders} 单" },
                credentialLine = reason ?: cg.credentialLine.ifBlank { credentialSummary(cg, order, now) },
                distanceKm = cg.distanceKm,
                eligible = reason == null,
                reason = reason ?: "",
            )
        }
    }
}

/** 「我的 · 当前账号能做什么」：按 Casbin 角色给出可做/不可做说明（最终以服务端权限为准）。 */
object OpsPermissions {
    fun forRole(roleCode: String): List<OpsPermissionItem> = when (roleCode) {
        "platform_admin" -> listOf(
            OpsPermissionItem(true, "查看全部县区订单、时间线与证照到期清单"),
            OpsPermissionItem(true, "指派 / 改派 / 强制完成（服务端再校验资格）"),
            OpsPermissionItem(true, "上报事故、建工单并冻结结算"),
            OpsPermissionItem(true, "管理员工账号与角色、发布价目表与合同模板"),
            OpsPermissionItem(true, "发起退款、登记打款回单（财务口径）"),
            OpsPermissionItem(false, "导出患者名单（需审批并记审计日志）"),
        )
        "county_manager" -> listOf(
            OpsPermissionItem(true, "查看本县订单、时间线与证照到期清单"),
            OpsPermissionItem(true, "指派 / 改派 / 强制完成（服务端再校验资格）"),
            OpsPermissionItem(true, "上报事故、建工单并冻结结算"),
            OpsPermissionItem(true, "发布价目表、修改合同模板"),
            OpsPermissionItem(false, "发起退款、登记打款回单（财务角色）"),
            OpsPermissionItem(false, "管理员工账号与角色（超管）"),
        )
        "finance" -> listOf(
            OpsPermissionItem(true, "查看本县订单、时间线与结算批次"),
            OpsPermissionItem(true, "发起退款、登记打款回单"),
            OpsPermissionItem(false, "指派 / 改派陪护员（运营调度）"),
            OpsPermissionItem(false, "发布价目表、修改合同模板（县站负责人）"),
            OpsPermissionItem(false, "管理员工账号与角色（超管）"),
            OpsPermissionItem(false, "导出患者名单（需审批并记审计日志）"),
        )
        "customer_service" -> listOf(
            OpsPermissionItem(true, "查看本县订单、时间线与证照到期清单"),
            OpsPermissionItem(true, "上报事故、建工单并跟进客服记录"),
            OpsPermissionItem(false, "指派 / 改派陪护员（运营调度）"),
            OpsPermissionItem(false, "发起退款、登记打款回单（财务角色）"),
            OpsPermissionItem(false, "发布价目表、修改合同模板（县站负责人）"),
            OpsPermissionItem(false, "导出患者名单（需审批并记审计日志）"),
        )
        else -> listOf(
            OpsPermissionItem(true, "查看本县订单、时间线与证照到期清单"),
            OpsPermissionItem(true, "指派 / 改派陪护员（服务端再校验资格）"),
            OpsPermissionItem(true, "上报事故、建工单并冻结结算"),
            OpsPermissionItem(false, "发起退款、登记打款回单（财务角色）"),
            OpsPermissionItem(false, "发布价目表、修改合同模板（县站负责人）"),
            OpsPermissionItem(false, "导出患者名单（需审批并记审计日志）"),
        )
    }
}
