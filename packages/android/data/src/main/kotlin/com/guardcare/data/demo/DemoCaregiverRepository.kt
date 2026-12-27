package com.guardcare.data.demo

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMask
import com.guardcare.core.GuardTime
import com.guardcare.data.model.CaregiverProfile
import com.guardcare.data.model.CaregiverSchedule
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CaregiverTaskItem
import com.guardcare.data.model.Credential
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.LocationPoint
import com.guardcare.data.model.Offer
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OrderTimelineItem
import com.guardcare.data.model.ServicePhoto
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.policy.CheckinGate
import com.guardcare.data.policy.LocationPolicy
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 演示模式接单端仓库：首版后端 /caregiver/ 接口未上线，App 以本地状态模拟接单 → 上岗 → 签到 → 任务 → 交接 → 收益闭环。
 * 定位窗口与围栏口径由 LocationPolicy 统一约束；真实定位/推送/离线队列后续接入。
 */
class DemoCaregiverRepository(
    private val now: () -> Long = { System.currentTimeMillis() },
) : CaregiverRepository {
    private val _profile = MutableStateFlow<CaregiverProfile?>(null)
    private val eligibilityFlow = MutableStateFlow(DemoCaregiverFixtures.eligibility)
    private val _offers = MutableStateFlow(DemoCaregiverFixtures.offers(now()))
    private val _tasks = MutableStateFlow(DemoCaregiverFixtures.tasks)
    private val _earnings = MutableStateFlow(DemoCaregiverFixtures.earnings)
    private val _credentials = MutableStateFlow(DemoCaregiverFixtures.credentials)
    private val _schedule = MutableStateFlow<CaregiverSchedule?>(DemoCaregiverFixtures.schedule)
    private val _incidents = MutableStateFlow<List<IncidentTicket>>(emptyList())
    private var orderSequence = 144
    private var taskSequence = 2

    override val profile: StateFlow<CaregiverProfile?> = _profile.asStateFlow()
    override val eligibility: StateFlow<Eligibility?> = eligibilityFlow.asStateFlow()
    override val offers: StateFlow<List<Offer>> = _offers.asStateFlow()
    override val tasks: StateFlow<List<CaregiverTask>> = _tasks.asStateFlow()
    override val earnings: StateFlow<List<EarningItem>> = _earnings.asStateFlow()
    override val credentials: StateFlow<List<Credential>> = _credentials.asStateFlow()
    override val schedule: StateFlow<CaregiverSchedule?> = _schedule.asStateFlow()
    override val incidents: StateFlow<List<IncidentTicket>> = _incidents.asStateFlow()

    override suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult> {
        Validators.phoneError(phone)?.let { return fail(ErrorCodes.VALIDATION, it) }
        return ApiResult.Success(SmsCodeResult(sent = true, devCode = DemoSupport.SMS_CODE))
    }

    override suspend fun loginBySms(phone: String, code: String): ApiResult<CaregiverProfile> {
        Validators.phoneError(phone)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (code.trim() != DemoSupport.SMS_CODE) return fail(20008, "验证码错误，请重新输入")
        return completeLogin(phone)
    }

    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CaregiverProfile> {
        Validators.phoneError(phone)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (Validators.passwordError(password) != null) return fail(20001, "手机号或密码错误")
        return completeLogin(phone)
    }

    override suspend fun activateAccount(phone: String, code: String, password: String): ApiResult<CaregiverProfile> {
        Validators.phoneError(phone)?.let { return fail(ErrorCodes.VALIDATION, it) }
        Validators.smsCodeError(code)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (code.trim() != DemoSupport.SMS_CODE) return fail(20008, "验证码错误，请重新输入")
        Validators.passwordError(password)?.let { return fail(ErrorCodes.PASSWORD_RULE, it) }
        return completeLogin(phone)
    }

    override suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit> {
        Validators.phoneError(phone)?.let { return fail(ErrorCodes.VALIDATION, it) }
        Validators.smsCodeError(code)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (code.trim() != DemoSupport.SMS_CODE) return fail(20008, "验证码错误，请重新输入")
        Validators.passwordError(newPassword)?.let { return fail(ErrorCodes.PASSWORD_RULE, it) }
        return ApiResult.Success(Unit)
    }

    private fun completeLogin(phone: String): ApiResult<CaregiverProfile> {
        val base = DemoCaregiverFixtures.profile
        val masked = GuardMask.phone(phone)
        val user = base.copy(phoneMasked = masked, registeredPhoneMasked = masked)
        _profile.value = user
        return ApiResult.Success(user)
    }

    override suspend fun logout() {
        _profile.value = null
    }

    override suspend fun acceptOffer(offerId: String): ApiResult<CaregiverTask> {
        val offer = _offers.value.firstOrNull { it.id == offerId } ?: return fail(ErrorCodes.OFFER_EXPIRED)
        val t = now()
        if (t > offer.expiresAtMs) {
            _offers.value = _offers.value.filterNot { it.id == offerId }
            return fail(ErrorCodes.OFFER_EXPIRED)
        }
        val task = taskFromOffer(offer, t)
        _offers.value = _offers.value.filterNot { it.id == offerId }
        _tasks.value = listOf(task) + _tasks.value
        return ApiResult.Success(task)
    }

    private fun taskFromOffer(offer: Offer, t: Long): CaregiverTask {
        val parts = offer.location.split("·").map { it.trim() }.filter { it.isNotEmpty() }
        val hospital = parts.firstOrNull() ?: "青禾县人民医院"
        val campus = parts.getOrNull(1) ?: "门诊楼"
        val start = t + 3_600_000L
        val end = start + offer.durationHours * 3_600_000L
        val orderNo = DemoSupport.orderNo(t, orderSequence++)
        return CaregiverTask(
            id = DemoSupport.newUlid(t + taskSequence++),
            orderNo = orderNo,
            skuName = offer.skuName.ifBlank { offer.categoryLabel },
            patientName = offer.patientName.ifBlank { "待服务患者" },
            patientLine = offer.patientLine,
            patientNote = "",
            familyLine = "家属 陈晓燕（女儿）",
            familyPhoneMasked = "138****6021",
            hospitalName = hospital,
            campus = campus,
            addressLine = offer.location,
            timeLabel = offer.title,
            scheduledStartAt = start,
            scheduledEndAt = end,
            status = OrderStatus.ACCEPTED,
            statusLabel = "已接单 · 待上岗",
            payCents = offer.payCents,
            orderPaidCents = offer.orderPaidCents,
            platformFeeCents = offer.platformFeeCents,
            tasks = templateTasks(offer.categoryFilter),
            timeline = listOf(
                OrderTimelineItem(
                    GuardTime.formatClock(t),
                    "已接单 · 待上岗",
                    "请在约定时间到院；定位仅在已接单 / 前往 / 服务中开启。",
                    done = false,
                    current = true,
                ),
            ),
            locationLine = offer.location,
            distanceM = (offer.distanceKm * 1000).toInt(),
        )
    }

    private fun templateTasks(category: String): List<CaregiverTaskItem> {
        val titles = when (category) {
            "陪护" -> listOf("到院签到", "床边生活照护", "异常报告护士", "提交交接单")
            "接送" -> listOf("到达上车点", "核对车辆与司机", "上下车交接", "向家属汇报")
            "餐点" -> listOf("核对忌口", "代订餐点", "送达交接", "向家属汇报")
            else -> listOf("取号", "陪同候诊", "陪同检查", "取报告", "取药", "记录医嘱并上传", "向家属汇报")
        }
        return titles.mapIndexed { index, title ->
            CaregiverTaskItem("new_${index + 1}", title, "按服务标准完成并留痕")
        }
    }

    override suspend fun rejectOffer(offerId: String, reason: String): ApiResult<Unit> {
        if (reason.trim().isEmpty()) return fail(ErrorCodes.VALIDATION, "请填写拒单原因")
        val exists = _offers.value.any { it.id == offerId }
        if (!exists) return fail(ErrorCodes.OFFER_EXPIRED)
        _offers.value = _offers.value.filterNot { it.id == offerId }
        return ApiResult.Success(Unit)
    }

    override suspend fun refreshOffers(): ApiResult<Unit> {
        // 演示模式：重新拉取一份可抢单池并重置 90 秒邀约倒计时
        _offers.value = DemoCaregiverFixtures.offers(now())
        return ApiResult.Success(Unit)
    }

    override suspend fun checkin(orderId: String, distanceM: Int): ApiResult<CaregiverTask> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        return when (val gate = LocationPolicy.evaluateCheckin(task.status, distanceM)) {
            is CheckinGate.OutOfGeofence -> fail(
                ErrorCodes.CHECKIN_OUT_OF_GEOFENCE,
                "签到位置距离服务地点超过 500 米，请到院后重试或联系运营",
            )
            is CheckinGate.StatusNotAllowed -> fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "当前状态不允许签到")
            CheckinGate.Allowed -> {
                val t = now()
                val updated = task.copy(
                    status = OrderStatus.IN_SERVICE,
                    statusLabel = "服务中 · 已签到 ${GuardTime.formatClock(t)}",
                    checkinAt = t,
                    checkinDistanceM = distanceM,
                    timeline = task.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                        GuardTime.formatClock(t),
                        "到院签到",
                        "距离服务地点 ${distanceM}m，围栏 500m 内；定位仅在本单服务窗口开启。",
                        done = false,
                        current = true,
                    ),
                )
                replaceTask(updated)
                ApiResult.Success(updated)
            }
        }
    }

    override suspend fun toggleTaskItem(orderId: String, taskId: String): ApiResult<CaregiverTask> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (task.status != OrderStatus.IN_SERVICE) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "服务开始后才能更新任务清单")
        val t = now()
        val updated = task.copy(
            tasks = task.tasks.map { item ->
                if (item.id == taskId) {
                    val next = !item.done
                    item.copy(done = next, doneAtLabel = if (next) GuardTime.formatClock(t) else null)
                } else {
                    item
                }
            },
        )
        replaceTask(updated)
        return ApiResult.Success(updated)
    }

    override suspend fun addPhoto(orderId: String, label: String): ApiResult<CaregiverTask> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (task.status != OrderStatus.IN_SERVICE) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "服务开始后才能上传记录照片")
        val t = now()
        val updated = task.copy(
            photos = task.photos + ServicePhoto(GuardTime.formatClock(t), label.ifBlank { "服务记录" }),
        )
        replaceTask(updated)
        return ApiResult.Success(updated)
    }

    override suspend fun updateTaskNote(orderId: String, note: String): ApiResult<CaregiverTask> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        val updated = task.copy(note = note)
        replaceTask(updated)
        return ApiResult.Success(updated)
    }

    override suspend fun submitHandover(orderId: String, note: String, notifyWay: String): ApiResult<CaregiverTask> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (task.status != OrderStatus.IN_SERVICE) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "仅服务中任务可提交交接单")
        if (note.trim().length < 5) return fail(ErrorCodes.VALIDATION, "请填写给家属的交接说明")
        val t = now()
        val updated = task.copy(
            status = OrderStatus.PENDING_CONFIRM,
            statusLabel = "待家属确认",
            handoverSubmitted = true,
            handoverNote = note.trim(),
            notifyWay = notifyWay,
            signedAtLabel = GuardTime.formatDateTime(t),
            settlementStatus = "ACCRUED",
            timeline = task.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t),
                "提交交接单 · 待家属确认",
                "家属已收到通知，24 小时内确认；本单应得进入待结算（ACCRUED）。",
                done = false,
                current = true,
            ),
        )
        replaceTask(updated)
        ensureEarning(updated, t)
        return ApiResult.Success(updated)
    }

    private fun ensureEarning(task: CaregiverTask, t: Long) {
        if (_earnings.value.any { it.orderNo == task.orderNo }) return
        val settleable = GuardTime.formatDate(t + 7L * 86_400_000L)
        val item = EarningItem(
            id = DemoSupport.newUlid(t),
            orderNo = task.orderNo,
            title = "${task.skuName} · ${task.patientName}",
            dateLabel = GuardTime.formatMonthDay(t),
            status = "ACCRUED",
            amountCents = task.payCents,
            orderPaidCents = task.orderPaidCents,
            platformFeeCents = task.platformFeeCents,
            // 演示件按「计提即应得」简化：net/payable 与 amount 同值；远程模式三者由账本分别下发。
            netCents = task.payCents,
            payableCents = task.payCents,
            settleableOn = settleable,
            timeline = listOf(
                OrderTimelineItem(
                    GuardTime.formatClock(t),
                    "交接单提交 · 待家属确认",
                    "订单进入 PENDING_CONFIRM；确认后进入 COMPLETED。",
                ),
                OrderTimelineItem(
                    GuardTime.formatClock(t),
                    "计提应得 ${com.guardcare.core.GuardMoney.yuan(task.payCents)}（ACCRUED）",
                    "平台服务费 ${com.guardcare.core.GuardMoney.yuan(task.platformFeeCents)} 已扣除，应得不可提现、不垫付。",
                ),
                OrderTimelineItem(
                    GuardTime.formatMonthDay(t + 7L * 86_400_000L),
                    "满 7 天，进入周结算批次",
                    "若期间无投诉或事故，将自动纳入批次。",
                    done = false,
                    current = true,
                ),
            ),
        )
        _earnings.value = listOf(item) + _earnings.value
    }

    override suspend fun reportIncident(request: IncidentRequest): ApiResult<IncidentTicket> {
        if (request.description.trim().length < 5) return fail(ErrorCodes.VALIDATION, "请写清时间、地点、现状与已做的处理")
        val task = _tasks.value.firstOrNull { it.id == request.orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        val t = now()
        val ticket = IncidentTicket(
            id = DemoSupport.newUlid(t),
            orderId = task.id,
            orderNo = task.orderNo,
            type = request.type,
            level = request.level,
            description = request.description.trim(),
            createdAt = t,
            frozen = true,
        )
        _incidents.value = listOf(ticket) + _incidents.value
        _earnings.value = _earnings.value.map {
            if (it.orderNo == task.orderNo) it.copy(status = "FROZEN", note = "异常/事故核实中（${request.type}）") else it
        }
        replaceTask(
            task.copy(
                settlementStatus = "FROZEN",
                timeline = task.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                    GuardTime.formatClock(t),
                    if (request.sos) "SOS 紧急上报 · 结算已冻结" else "异常上报 · 结算已冻结",
                    "${request.type} · ${request.level}；已通知值班调度与家属。",
                    done = false,
                    current = true,
                ),
            ),
        )
        return ApiResult.Success(ticket)
    }

    override suspend fun submitLocations(orderId: String, points: List<LocationPoint>): ApiResult<Int> {
        val task = _tasks.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (!LocationPolicy.shouldCollect(task.status)) {
            return fail(ErrorCodes.FORBIDDEN, "当前状态不在定位采集窗口内，已停止上报")
        }
        return ApiResult.Success(points.size)
    }

    /** 演示态：不产生真实文件行，photoBytes / contentType 只用于保持与远程实现同签名。 */
    override suspend fun updateCredential(
        type: String,
        note: String,
        photoBytes: ByteArray?,
        contentType: String,
    ): ApiResult<String> {
        val exists = _credentials.value.any { it.type == type }
        if (!exists) return fail(ErrorCodes.VALIDATION, "未找到对应资质")
        _credentials.value = _credentials.value.map {
            if (it.type == type) it.copy(statusLabel = "审核中", detail = if (note.isBlank()) it.detail else "${it.detail} · 新提交：$note") else it
        }
        return ApiResult.Success("已提交更新，县站会在 1 个工作日内人工核验")
    }

    override suspend fun saveSchedule(schedule: CaregiverSchedule): ApiResult<Unit> {
        _schedule.value = schedule
        return ApiResult.Success(Unit)
    }

    override fun activeTask(): CaregiverTask? =
        _tasks.value.firstOrNull { !it.history && it.status in setOf(OrderStatus.ACCEPTED, OrderStatus.EN_ROUTE, OrderStatus.IN_SERVICE, OrderStatus.PENDING_CONFIRM) }

    override fun taskById(id: String): CaregiverTask? = _tasks.value.firstOrNull { it.id == id }

    override fun offerById(id: String): Offer? = _offers.value.firstOrNull { it.id == id }

    override fun credentialByType(type: String): Credential? = _credentials.value.firstOrNull { it.type == type }

    override fun earningById(id: String): EarningItem? = _earnings.value.firstOrNull { it.id == id }

    private fun replaceTask(task: CaregiverTask) {
        _tasks.value = _tasks.value.map { if (it.id == task.id) task else it }
    }

    private fun <T> fail(code: Int, message: String = ""): ApiResult<T> =
        ApiResult.Failure(ApiException(code, message.ifBlank { ErrorMessages.messageFor(code) }))
}
