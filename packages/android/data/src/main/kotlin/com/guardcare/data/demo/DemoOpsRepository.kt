package com.guardcare.data.demo

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardTime
import com.guardcare.data.model.OpsAssignment
import com.guardcare.data.model.OpsCandidate
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsCredential
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsLoginResult
import com.guardcare.data.model.OpsMessage
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsOverview
import com.guardcare.data.model.OpsPatientSnapshot
import com.guardcare.data.model.OpsProfile
import com.guardcare.data.model.OpsStatusLog
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.OpsEligibility
import com.guardcare.data.policy.SlaRules
import com.guardcare.data.repository.OpsRepository
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.time.Instant
import java.time.ZoneId

/**
 * 演示模式运营端仓库：口径对齐 design/console/ops.html（待派 3 单/超时 1 单/今日已指派 31 单）。
 * 远程模式（android.demoMode=false）走 /api/v1/admin/ 真实接口；本类不参与。
 */
class DemoOpsRepository(
    private val now: () -> Long = { System.currentTimeMillis() },
) : OpsRepository {
    private val _profile = MutableStateFlow<OpsProfile?>(null)
    private val _orders = MutableStateFlow<List<OpsOrder>>(emptyList())
    private val _messages = MutableStateFlow<List<OpsMessage>>(emptyList())
    private val _overview = MutableStateFlow<OpsOverview?>(null)
    private val _caregivers = MutableStateFlow<List<OpsCaregiver>>(emptyList())
    private val _dutyOn = MutableStateFlow(true)
    private val _lastTicket = MutableStateFlow<OpsIncidentTicket?>(null)
    private var pendingUsername: String = "lin.lan"
    private var ticketSequence: Int = 3

    init {
        seed()
    }

    override val profile: StateFlow<OpsProfile?> = _profile.asStateFlow()
    override val orders: StateFlow<List<OpsOrder>> = _orders.asStateFlow()
    override val messages: StateFlow<List<OpsMessage>> = _messages.asStateFlow()
    override val overview: StateFlow<OpsOverview?> = _overview.asStateFlow()
    override val caregivers: StateFlow<List<OpsCaregiver>> = _caregivers.asStateFlow()
    override val dutyOn: StateFlow<Boolean> = _dutyOn.asStateFlow()
    override val lastTicket: StateFlow<OpsIncidentTicket?> = _lastTicket.asStateFlow()
    override val requiresCaptcha: Boolean = false

    private fun seed() {
        val t = now()
        val zone = ZoneId.of("Asia/Shanghai")
        val dayStart = Instant.ofEpochMilli(t).atZone(zone).toLocalDate()
            .atStartOfDay(zone).toInstant().toEpochMilli()
        val baseCreds = listOf(
            OpsCredential("HEALTH_CERT", true, t + 90L * 86_400_000L),
            OpsCredential("TRAINING_PASS", true, 0L),
            OpsCredential("CARE_AIDE_LEVEL", true, t + 300L * 86_400_000L),
            OpsCredential("INSURANCE", true, t + 30L * 86_400_000L),
        )
        _caregivers.value = listOf(
            OpsCaregiver(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T4C1", name = "周春梅", countyId = DemoSupport.COUNTY_ID,
                status = "ACTIVE", rating = 49, completedOrders = 128, credentials = baseCreds,
                title = "陪诊员 / 护理员", detailLine = "今日 1 单（12:00 结束）· 距 2.4km · 可接夜班",
                credentialLine = "健康证有效 · 护理员证四级 · 保险有效", distanceKm = 2.4, restHours = 16,
            ),
            OpsCaregiver(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T4C3", name = "李春燕", countyId = DemoSupport.COUNTY_ID,
                status = "ACTIVE", rating = 48, completedOrders = 96, credentials = baseCreds,
                title = "护理员", detailLine = "今日 1 单（接送 14:00 结束）· 距 3.1km",
                credentialLine = "全部资质有效 · 保险有效", distanceKm = 3.1, restHours = 12,
            ),
            OpsCaregiver(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T4C4", name = "刘芳", countyId = DemoSupport.COUNTY_ID,
                status = "ACTIVE", rating = 48, completedOrders = 88, credentials = baseCreds,
                title = "护理员", detailLine = "今日 2 单 · 距 4.2km",
                credentialLine = "休息间隔仅 6 小时，未满 8 小时", distanceKm = 4.2, restHours = 6,
            ),
            OpsCaregiver(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T4C2", name = "王建国", countyId = DemoSupport.COUNTY_ID,
                status = "ACTIVE", rating = 48, completedOrders = 96, credentials = baseCreds,
                title = "护理员", detailLine = "今日 1 单（10:00 结束）· 距 1.8km",
                credentialLine = "全部资质有效 · 保险 12-31 到期，不影响当前派单", distanceKm = 1.8, restHours = 12,
            ),
        )
        _orders.value = listOf(
            OpsOrder(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T8G1", orderNo = "GC2612250138",
                countyId = DemoSupport.COUNTY_ID, countyName = "青禾县",
                skuCode = "inpatient_night", skuName = "住院陪护 · 夜班", category = "CARE",
                status = OrderStatus.DISPATCHING, paymentStatus = "PAID",
                totalCents = 22000, paidCents = 22000,
                scheduledStartAt = dayStart + 20 * 3_600_000L, scheduledEndAt = dayStart + 32 * 3_600_000L,
                createdAt = t - 372_000L, updatedAt = t - 372_000L,
                customerId = "01J9Z5X8K3M2N7P4Q6R8S0T2V4", customerName = "陈晓燕", customerPhoneMasked = "138****6021",
                patientName = "王德福", patientGender = "男", patientAge = 76,
                patientLine = "男 · 76 岁 · 行动不便，夜间需翻身", patientNote = "行动不便，夜间需翻身；陪护床已确认",
                hospitalName = "青禾县中医院", campus = "住院部 5F", addressLine = "解放南路 12 号 · 已签准入协议",
                remark = "需护理员证 · 夜班", caregiverPayCents = 19000,
                patientSnapshot = OpsPatientSnapshot(name = "王**", gender = "男", birthYear = 1950, relation = "子女", note = "患者信息为脱敏快照"),
                statusLogs = listOf(
                    OpsStatusLog("sl1", "PAID", "DISPATCHING", "SYSTEM", "sys.pay", "系统支付", "WEBHOOK", "支付成功 · 进入派单", createdAt = t - 372_000L - 240_000L),
                    OpsStatusLog("sl2", "DISPATCHING", "DISPATCHING", "SYSTEM", "sys.notify", "系统通知", "SYSTEM", "推入抢单池 · 通知 3 人", createdAt = t - 372_000L - 180_000L),
                ),
            ),
            OpsOrder(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T8G2", orderNo = "GC2612250136",
                countyId = DemoSupport.COUNTY_ID, countyName = "青禾县",
                skuCode = "escort_half", skuName = "半天陪诊", category = "ESCORT",
                status = OrderStatus.DISPATCHING, paymentStatus = "PAID",
                totalCents = 12800, paidCents = 12800,
                scheduledStartAt = dayStart + 14 * 3_600_000L, scheduledEndAt = dayStart + 17 * 3_600_000L + 1_800_000L,
                createdAt = t - 125_000L, updatedAt = t - 125_000L,
                customerId = "01J9Z5X8K3M2N7P4Q6R8S0T2V5", customerName = "张建军", customerPhoneMasked = "139****7120",
                patientName = "张秀兰", patientGender = "女", patientAge = 72,
                patientLine = "女 · 72 岁 · 行动缓慢，需轮椅协助", patientNote = "行动缓慢，需轮椅协助",
                hospitalName = "青禾县人民医院", campus = "门诊楼", addressLine = "解放北路 88 号 · 已签准入协议",
                remark = "家属备注：行动缓慢，需轮椅协助", caregiverPayCents = 9600,
                patientSnapshot = OpsPatientSnapshot(name = "张**", gender = "女", birthYear = 1954, relation = "子女"),
                statusLogs = listOf(
                    OpsStatusLog("sl3", "PAID", "DISPATCHING", "SYSTEM", "sys.pay", "系统支付", "WEBHOOK", "支付成功 · 进入派单", createdAt = t - 125_000L - 200_000L),
                ),
            ),
            OpsOrder(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T8G3", orderNo = "GC2612250139",
                countyId = DemoSupport.COUNTY_ID, countyName = "青禾县",
                skuCode = "escort_half", skuName = "半天陪诊", category = "ESCORT",
                status = OrderStatus.DISPATCHING, paymentStatus = "PAID",
                totalCents = 12800, paidCents = 12800,
                scheduledStartAt = dayStart + 15 * 3_600_000L, scheduledEndAt = dayStart + 18 * 3_600_000L + 1_800_000L,
                createdAt = t - 41_000L, updatedAt = t - 41_000L,
                customerId = "01J9Z5X8K3M2N7P4Q6R8S0T2V6", customerName = "陈国强家属", customerPhoneMasked = "137****8890",
                patientName = "陈国强", patientGender = "男", patientAge = 70,
                patientLine = "男 · 70 岁 · 听障，请写字沟通", patientNote = "听障，请写字沟通",
                hospitalName = "青禾县人民医院", campus = "门诊楼", addressLine = "解放北路 88 号 · 已签准入协议",
                remark = "备注：听障，请写字沟通", caregiverPayCents = 9600,
                patientSnapshot = OpsPatientSnapshot(name = "陈**", gender = "男", birthYear = 1956, relation = "子女"),
                statusLogs = listOf(
                    OpsStatusLog("sl4", "PAID", "DISPATCHING", "SYSTEM", "sys.pay", "系统支付", "WEBHOOK", "支付成功 · 进入派单", createdAt = t - 41_000L - 120_000L),
                ),
            ),
            OpsOrder(
                id = "01J9Z5X8K3M2N7P4Q6R8S0T8G4", orderNo = "GC2612250142",
                countyId = DemoSupport.COUNTY_ID, countyName = "青禾县",
                skuCode = "escort_half", skuName = "半天陪诊", category = "ESCORT",
                status = OrderStatus.IN_SERVICE, paymentStatus = "PAID",
                totalCents = 12800, paidCents = 12800,
                scheduledStartAt = dayStart + 8 * 3_600_000L + 1_800_000L, scheduledEndAt = dayStart + 12 * 3_600_000L,
                createdAt = t - 3 * 3_600_000L, updatedAt = t - 3_600_000L,
                caregiverId = "01J9Z5X8K3M2N7P4Q6R8S0T4C1", caregiverName = "周春梅", assignmentStatus = "ACCEPTED",
                customerId = "01J9Z5X8K3M2N7P4Q6R8S0T2V4", customerName = "陈晓燕", customerPhoneMasked = "138****6021",
                patientName = "李桂兰", patientGender = "女", patientAge = 68,
                patientLine = "女 · 68 岁 · 耳背，请说方言", patientNote = "耳背，请说方言",
                hospitalName = "青禾县人民医院", campus = "门诊楼", addressLine = "解放北路 88 号 · 已签准入协议",
                remark = "老人耳背，请说方言", caregiverPayCents = 9600,
                patientSnapshot = OpsPatientSnapshot(name = "李**", gender = "女", birthYear = 1958, relation = "子女", note = "患者信息为脱敏快照"),
                statusLogs = listOf(
                    OpsStatusLog("sl5", "PAID", "DISPATCHING", "SYSTEM", "sys.pay", "系统支付", "WEBHOOK", "支付成功 · 进入派单", createdAt = t - 3 * 3_600_000L + 60_000L),
                    OpsStatusLog("sl6", "DISPATCHING", "ASSIGNED", "STAFF", "staff_demo", "林岚", "ADMIN_WEB", "人工指派：周春梅", createdAt = t - 3 * 3_600_000L + 180_000L),
                    OpsStatusLog("sl7", "ASSIGNED", "ACCEPTED", "CAREGIVER", "01J9Z5X8K3M2N7P4Q6R8S0T4C1", "周春梅", "CAREGIVER_APP", "陪护员接受邀约", createdAt = t - 3 * 3_600_000L + 300_000L),
                    OpsStatusLog("sl8", "EN_ROUTE", "IN_SERVICE", "CAREGIVER", "01J9Z5X8K3M2N7P4Q6R8S0T4C1", "周春梅", "CAREGIVER_APP", "到院签到（距离 42m）", createdAt = t - 3_600_000L),
                ),
                assignments = listOf(
                    OpsAssignment(
                        id = "as_demo_1", caregiverId = "01J9Z5X8K3M2N7P4Q6R8S0T4C1", caregiverName = "周春梅",
                        status = "ACCEPTED", offeredAt = t - 3 * 3_600_000L + 180_000L,
                        expiresAt = t - 3 * 3_600_000L + 270_000L, acceptedAt = t - 3 * 3_600_000L + 300_000L,
                    ),
                ),
            ),
        )
        _messages.value = listOf(
            OpsMessage("m1", "待派单 GC2612250138 已超 5 分钟告警线", "夜班 · 王德福 · 20:00 开始，距 15 分钟改派线还剩 8:48", "2 分钟前", unread = true, tone = "red", target = "GC2612250138"),
            OpsMessage("m2", "赵敏的健康证已过期，系统已自动停派单", "到期日 2026-12-20 · 需联系本人更新后重新核验", "1 小时前", unread = true, tone = "amber", target = ""),
            OpsMessage("m3", "王建国的保险将于 12-31 到期", "到期未续保会自动停派单，建议提前 7 天提醒", "3 小时前", unread = true, tone = "teal", target = ""),
            OpsMessage("m4", "2 单待家属确认，最早 12:10 满 24 小时", "GC2612250129 王建国 · GC2612240118 周春梅", "08:50", unread = true, tone = "teal", target = ""),
            OpsMessage("m5", "退款待审：GC2612240112 · ¥64.00", "需财务角色处理 · 当前账号仅可查看", "08:40", unread = false, tone = "amber", target = ""),
        )
        refreshOverview(t)
    }

    private fun refreshOverview(t: Long) {
        val pending = _orders.value.filter { SlaRules.isPendingDispatch(it) }
        _overview.value = OpsOverview(
            countyId = DemoSupport.COUNTY_ID,
            date = GuardTime.formatDate(t),
            staffTotal = 8,
            staffActive = 6,
            systemActorCount = 8,
            caregiversActive = _caregivers.value.count { it.status == "ACTIVE" },
            pendingDispatch = pending.size,
            overdueDispatch = pending.count { SlaRules.isOverdue(it.createdAt, t) },
            inServiceOrders = _orders.value.count { it.status == OrderStatus.IN_SERVICE },
            openIncidents = _messages.value.count { it.title.contains("事故") },
            todayOrders = 32,
            todayGmvCents = 486000,
            generatedAt = t,
            todayAssigned = 31,
        )
    }

    override suspend fun fetchCaptcha(): ApiResult<OpsCaptcha> =
        ApiResult.Success(OpsCaptcha(captchaId = "demo", imageDataUrl = "", expiresAt = now() + 120_000L))

    override suspend fun login(username: String, password: String, captchaId: String, captchaCode: String): ApiResult<OpsLoginResult> {
        if (username.isBlank() || password.isBlank()) return fail(ErrorCodes.VALIDATION, "请输入账号与登录密码")
        if (password.length < 6) {
            return fail(20001, "账号或密码不正确，还可尝试 4 次；连续 5 次失败将锁定 15 分钟")
        }
        pendingUsername = username.trim()
        return ApiResult.Success(
            OpsLoginResult(
                mfaRequired = true,
                mfaBindRequired = false,
                mfaToken = "demo-mfa-token",
                expiresAt = now() + 300_000L,
            ),
        )
    }

    override suspend fun verifyMfa(mfaToken: String, code: String): ApiResult<OpsProfile> {
        if (!Regex("^\\d{6}$").matches(code.trim())) return fail(20005, "动态验证码错误")
        val profile = OpsProfile(
            id = "01J9Z5X8K3M2N7P4Q6R8S0T4A1",
            username = pendingUsername,
            name = "林岚",
            actorType = "STAFF",
            roleCode = "dispatcher",
            roleName = "运营调度",
            countyId = DemoSupport.COUNTY_ID,
            countyName = "青禾县",
            phoneMasked = "138****6021",
            avatarText = "岚",
            mfaEnabled = true,
            mustChangePassword = false,
        )
        _profile.value = profile
        refreshOverview(now())
        return ApiResult.Success(profile)
    }

    override suspend fun forgotSend(username: String): ApiResult<OpsForgotSendResult> {
        if (username.isBlank()) return fail(ErrorCodes.VALIDATION, "请输入账号或工号")
        return ApiResult.Success(OpsForgotSendResult(maskedPhone = "138****6021", sent = true, devCode = "123456"))
    }

    override suspend fun forgotVerify(username: String, code: String): ApiResult<OpsForgotVerifyResult> {
        if (username.isBlank()) return fail(ErrorCodes.VALIDATION, "请输入账号或工号")
        Validators.smsCodeError(code)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (code.trim() != DemoSupport.SMS_CODE) return fail(20008, "验证码错误，请重新输入")
        return ApiResult.Success(OpsForgotVerifyResult(resetToken = "demo-reset-token", expiresAt = now() + 600_000L))
    }

    override suspend fun forgotReset(resetToken: String, newPassword: String): ApiResult<Unit> {
        Validators.passwordError(newPassword)?.let { return fail(ErrorCodes.PASSWORD_RULE, it) }
        return ApiResult.Success(Unit)
    }

    /** 演示态没有凭据库：只按服务端同规则做形式校验，不改登录态也不持久化新密码。 */
    override suspend fun changePassword(oldPassword: String, newPassword: String): ApiResult<Unit> {
        if (oldPassword.isEmpty()) return fail(ErrorCodes.VALIDATION, "请输入原密码")
        Validators.serverPasswordError(newPassword)?.let { return fail(ErrorCodes.PASSWORD_RULE, it) }
        if (oldPassword == newPassword) return fail(ErrorCodes.PASSWORD_RULE, "新密码不能与原密码相同")
        return ApiResult.Success(Unit)
    }

    override suspend fun refresh(): ApiResult<Unit> {
        refreshOverview(now())
        return ApiResult.Success(Unit)
    }

    override suspend fun loadOrderDetail(orderId: String): ApiResult<OpsOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        return ApiResult.Success(order)
    }

    override suspend fun assignOrder(orderId: String, caregiverId: String, reason: String, reassign: Boolean): ApiResult<OpsOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (reassign) {
            if (!SlaRules.canReassign(order)) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        } else {
            if (!SlaRules.canAssign(order)) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        }
        if (reason.trim().isEmpty()) return fail(ErrorCodes.VALIDATION, "请填写指派原因")
        val caregiver = _caregivers.value.firstOrNull { it.id == caregiverId } ?: return fail(ErrorCodes.CAREGIVER_INELIGIBLE, "陪护员不存在")
        val ineligible = OpsEligibility.reason(order, caregiver, now())
        if (ineligible != null) return fail(ErrorCodes.CAREGIVER_INELIGIBLE, ineligible)
        val t = now()
        val from = order.status
        val updated = order.copy(
            status = OrderStatus.ASSIGNED,
            caregiverId = caregiver.id,
            caregiverName = caregiver.name,
            assignmentStatus = "OFFERED",
            assignmentExpiresAt = t + 90_000L,
            updatedAt = t,
            statusLogs = order.statusLogs + OpsStatusLog(
                id = DemoSupport.newUlid(t),
                fromStatus = from,
                toStatus = OrderStatus.ASSIGNED,
                operatorType = "STAFF",
                operatorId = _profile.value?.id ?: "",
                operatorName = _profile.value?.name ?: "运营调度",
                channel = "OPS_ANDROID",
                reason = if (reassign) "改派：${reason.trim()}" else "人工指派：${reason.trim()}",
                createdAt = t,
            ),
            assignments = order.assignments + OpsAssignment(
                id = DemoSupport.newUlid(t + 1),
                caregiverId = caregiver.id,
                caregiverName = caregiver.name,
                status = "OFFERED",
                offeredAt = t,
                expiresAt = t + 90_000L,
                createdAt = t,
            ),
        )
        replaceOrder(updated)
        refreshOverview(t)
        return ApiResult.Success(updated)
    }

    override suspend fun forceComplete(orderId: String, reason: String): ApiResult<OpsOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (!SlaRules.canForceComplete(order)) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        if (reason.trim().isEmpty()) return fail(ErrorCodes.VALIDATION, "请填写强制完成原因")
        val t = now()
        val updated = order.copy(
            status = OrderStatus.COMPLETED,
            actualCheckoutAt = t,
            updatedAt = t,
            statusLogs = order.statusLogs + OpsStatusLog(
                id = DemoSupport.newUlid(t),
                fromStatus = order.status,
                toStatus = OrderStatus.COMPLETED,
                operatorType = "STAFF",
                operatorId = _profile.value?.id ?: "",
                operatorName = _profile.value?.name ?: "运营调度",
                channel = "OPS_ANDROID",
                reason = "强制完成：${reason.trim()}",
                createdAt = t,
            ),
        )
        replaceOrder(updated)
        refreshOverview(t)
        return ApiResult.Success(updated)
    }

    override suspend fun reportIncident(orderId: String, type: String, level: String, description: String): ApiResult<OpsIncidentTicket> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (description.trim().length < 5) return fail(ErrorCodes.VALIDATION, "请写清时间、经过与现状")
        val t = now()
        val ticket = OpsIncidentTicket(
            id = "INC-${GuardTime.formatDate(t).substring(2).replace("-", "")}-${ticketSequence.toString().padStart(2, '0')}",
            orderId = order.id,
            orderNo = order.orderNo,
            type = type,
            level = level,
            description = description.trim(),
            frozenCents = order.totalCents * 3 / 4,
            createdAt = t,
        )
        ticketSequence++
        _lastTicket.value = ticket
        _messages.value = listOf(
            OpsMessage(
                id = DemoSupport.newUlid(t),
                title = "事故工单 ${ticket.id} 已建立",
                body = "${order.orderNo} · $type · $level；已冻结本单应得，已通知县站负责人与客服。",
                timeLabel = GuardTime.formatClock(t),
                unread = true,
                tone = "red",
                target = order.orderNo,
            ),
        ) + _messages.value
        refreshOverview(t)
        return ApiResult.Success(ticket)
    }

    override suspend fun setDuty(on: Boolean) {
        _dutyOn.value = on
    }

    override fun markMessageRead(id: String) {
        _messages.value = _messages.value.map { if (it.id == id) it.copy(unread = false) else it }
    }

    override fun markAllMessagesRead() {
        _messages.value = _messages.value.map { it.copy(unread = false) }
    }

    override suspend fun logout() {
        _profile.value = null
        _lastTicket.value = null
    }

    override fun orderById(id: String): OpsOrder? = _orders.value.firstOrNull { it.id == id }

    override fun candidatesFor(order: OpsOrder): List<OpsCandidate> {
        val byOrder = mapOf(
            "GC2612250138" to listOf("01J9Z5X8K3M2N7P4Q6R8S0T4C1", "01J9Z5X8K3M2N7P4Q6R8S0T4C3", "01J9Z5X8K3M2N7P4Q6R8S0T4C4"),
            "GC2612250136" to listOf("01J9Z5X8K3M2N7P4Q6R8S0T4C3", "01J9Z5X8K3M2N7P4Q6R8S0T4C2"),
            "GC2612250139" to listOf("01J9Z5X8K3M2N7P4Q6R8S0T4C3", "01J9Z5X8K3M2N7P4Q6R8S0T4C2"),
            "GC2612250142" to listOf("01J9Z5X8K3M2N7P4Q6R8S0T4C1", "01J9Z5X8K3M2N7P4Q6R8S0T4C3"),
        )
        val ids = byOrder[order.orderNo]
        val list = if (ids == null) _caregivers.value else _caregivers.value.filter { it.id in ids }
        return OpsEligibility.candidates(order, list, now())
    }

    override fun unreadMessageCount(): Int = _messages.value.count { it.unread }

    private fun replaceOrder(order: OpsOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }

    private fun <T> fail(code: Int, message: String = ""): ApiResult<T> =
        ApiResult.Failure(ApiException(code, message.ifBlank { ErrorMessages.messageFor(code) }))
}
