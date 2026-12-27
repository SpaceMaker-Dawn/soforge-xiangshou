package com.guardcare.data.demo

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMask
import com.guardcare.core.GuardTime
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.ComplianceVersions
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.Hospital
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.OrderDraft
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OrderTimelineItem
import com.guardcare.data.model.Patient
import com.guardcare.data.model.Quote
import com.guardcare.data.model.QuoteLine
import com.guardcare.data.model.ServiceSku
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 演示模式委托人端仓库：首版后端 /app/ 接口未上线，App 以本地状态模拟完整业务闭环。
 * 状态机/价格/围栏等权威规则仍在服务端；切到 Remote 后本类不参与。
 */
class DemoCustomerRepository(
    private val now: () -> Long = { System.currentTimeMillis() },
) : CustomerRepository {
    private val _profile = MutableStateFlow<CustomerProfile?>(null)
    private val _orders = MutableStateFlow(DemoCustomerFixtures.orders)
    private val _patients = MutableStateFlow(DemoCustomerFixtures.patients)
    private val _notifications = MutableStateFlow(DemoCustomerFixtures.notifications)
    private val _contracts = MutableStateFlow(DemoCustomerFixtures.contracts)
    private val _skus = MutableStateFlow(DemoCustomerFixtures.skus)
    private val _hospitals = MutableStateFlow(DemoCustomerFixtures.hospitals)
    private val _draft = MutableStateFlow(OrderDraft())
    private val _compliance = MutableStateFlow(
        ComplianceVersions(
            consentVersion = DemoSupport.CONSENT_VERSION,
            contractVersion = DemoSupport.CONTRACT_VERSION,
            authorizationVersion = DemoSupport.AUTHORIZATION_VERSION,
        ),
    )
    private var draftDayOffset: Int = 0
    private var draftSlotIndex: Int = 0
    private var orderSequence: Int = 143

    override val profile: StateFlow<CustomerProfile?> = _profile.asStateFlow()
    override val orders: StateFlow<List<CustomerOrder>> = _orders.asStateFlow()
    override val patients: StateFlow<List<Patient>> = _patients.asStateFlow()
    override val notifications: StateFlow<List<CustomerNotification>> = _notifications.asStateFlow()
    override val contracts: StateFlow<List<ContractDoc>> = _contracts.asStateFlow()
    override val skus: StateFlow<List<ServiceSku>> = _skus.asStateFlow()
    override val hospitals: StateFlow<List<Hospital>> = _hospitals.asStateFlow()
    override val draft: StateFlow<OrderDraft> = _draft.asStateFlow()
    override val compliance: StateFlow<ComplianceVersions> = _compliance.asStateFlow()

    override suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult> {
        if (Validators.phoneError(phone) != null) return fail(ErrorCodes.VALIDATION, Validators.phoneError(phone) ?: "手机号有误")
        return ApiResult.Success(SmsCodeResult(sent = true, devCode = DemoSupport.SMS_CODE))
    }

    override suspend fun loginBySms(phone: String, code: String): ApiResult<CustomerProfile> {
        if (Validators.phoneError(phone) != null) return fail(ErrorCodes.VALIDATION, Validators.phoneError(phone) ?: "手机号有误")
        if (code.trim() != DemoSupport.SMS_CODE) return fail(20008, "验证码错误，请重新输入")
        return completeLogin(phone)
    }

    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CustomerProfile> {
        if (Validators.phoneError(phone) != null) return fail(ErrorCodes.VALIDATION, Validators.phoneError(phone) ?: "手机号有误")
        if (Validators.passwordError(password) != null) return fail(20001, "手机号或密码错误")
        return completeLogin(phone)
    }

    override suspend fun loginByEmail(email: String, password: String): ApiResult<CustomerProfile> {
        Validators.emailError(email)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (Validators.passwordError(password) != null) return fail(20001, "邮箱或密码错误")
        val base = DemoCustomerFixtures.profile
        val user = base.copy(phoneMasked = "", emailMasked = GuardMask.email(email))
        _profile.value = user
        return ApiResult.Success(user)
    }

    override suspend fun register(phone: String, code: String, password: String): ApiResult<CustomerProfile> {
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

    private fun completeLogin(phone: String): ApiResult<CustomerProfile> {
        val base = DemoCustomerFixtures.profile
        val user = base.copy(phoneMasked = GuardMask.phone(phone))
        _profile.value = user
        return ApiResult.Success(user)
    }

    override suspend fun logout() {
        _profile.value = null
    }

    override fun startDraft(skuCode: String?) {
        draftDayOffset = 0
        draftSlotIndex = 0
        val base = OrderDraft(
            skuCode = skuCode ?: "escort_half",
            patientId = _patients.value.firstOrNull()?.id ?: "",
            hospitalName = _hospitals.value.firstOrNull()?.name ?: "青禾县人民医院",
        )
        _draft.value = DraftPlanner.withDateAndSlot(base, draftDayOffset, draftSlotIndex, now())
    }

    override fun updateDraft(transform: (OrderDraft) -> OrderDraft) {
        _draft.value = transform(_draft.value)
    }

    override fun selectDraftDate(dayOffset: Int) {
        draftDayOffset = dayOffset.coerceIn(0, 2)
        _draft.value = DraftPlanner.withDateAndSlot(_draft.value, draftDayOffset, draftSlotIndex, now())
    }

    override fun selectDraftSlot(slotIndex: Int) {
        draftSlotIndex = slotIndex.coerceIn(0, 1)
        _draft.value = DraftPlanner.withDateAndSlot(_draft.value, draftDayOffset, draftSlotIndex, now())
    }

    override fun currentDraftDateOptions(): List<DraftDateOption> = DraftPlanner.dateOptions(now())

    override suspend fun createQuote(): ApiResult<Quote> {
        val current = _draft.value
        val sku = _skus.value.firstOrNull { it.code == current.skuCode }
            ?: return fail(ErrorCodes.VALIDATION, "所选服务不存在")
        val t = now()
        return ApiResult.Success(
            Quote(
                quoteId = DemoSupport.newUlid(t),
                skuCode = sku.code,
                skuName = sku.name,
                lines = listOf(QuoteLine("BASE", "${sku.name} × 1${sku.unitLabel}", sku.priceCents)),
                totalCents = sku.priceCents,
                expiresAt = t + 5 * 60_000L,
            ),
        )
    }

    override suspend fun createOrder(): ApiResult<CustomerOrder> {
        val current = _draft.value
        if (!current.consentsReady()) return fail(ErrorCodes.VALIDATION, "请先完成三项告知与同意")
        val patient = _patients.value.firstOrNull { it.id == current.patientId }
            ?: return fail(ErrorCodes.VALIDATION, "请选择就诊人")
        val sku = _skus.value.firstOrNull { it.code == current.skuCode }
            ?: return fail(ErrorCodes.VALIDATION, "所选服务不存在")
        if (current.scheduledStartAt <= 0L) return fail(ErrorCodes.VALIDATION, "请选择服务日期与时段")
        val t = now()
        val sequence = orderSequence++
        val order = CustomerOrder(
            id = DemoSupport.newUlid(t),
            orderNo = DemoSupport.orderNo(t, sequence),
            skuCode = sku.code,
            skuName = sku.name,
            category = sku.categoryLabel,
            status = OrderStatus.PENDING_PAY,
            paymentStatus = "UNPAID",
            patientId = patient.id,
            patientName = patient.name,
            patientRelation = patient.relation,
            patientAge = patient.age,
            patientGender = patient.gender,
            hospitalName = current.hospitalName,
            campus = _hospitals.value.firstOrNull { it.name == current.hospitalName }?.campus ?: "门诊楼",
            scheduledDateLabel = current.dateLabel,
            scheduledSlotLabel = current.slotLabel,
            scheduledStartAt = current.scheduledStartAt,
            scheduledEndAt = current.scheduledEndAt,
            totalCents = sku.priceCents,
            paidCents = 0,
            remark = current.remark,
            dutyTitle = "已支付后进入派单",
            dutyFoot = "待支付 · 支付后进入派单",
            dutyTimeLabel = GuardTime.formatClock(t),
            timeline = listOf(
                OrderTimelineItem(GuardTime.formatClock(t), "订单已创建", "等待支付；支付后进入派单。", done = true, current = true),
            ),
            contractVersion = DemoSupport.CONTRACT_VERSION,
            createdAt = t,
            updatedAt = t,
        )
        _orders.value = listOf(order) + _orders.value
        return ApiResult.Success(order)
    }

    override suspend fun payOrder(orderId: String): ApiResult<CustomerOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (order.status != OrderStatus.PENDING_PAY && order.status != OrderStatus.DRAFT) {
            return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        }
        val t = now()
        val updated = order.copy(
            status = OrderStatus.DISPATCHING,
            paymentStatus = "PAID",
            paidCents = order.totalCents,
            dutyTitle = "已支付 · 待派单",
            dutyFoot = "运营将在 5 分钟内为你派单；超时可申请改派或全额退款",
            dutyTimeLabel = GuardTime.formatClock(t),
            timeline = order.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t), "支付成功，进入派单", "平台自营收款并开具发票；款项不进入个人账户。", done = false, current = true,
            ),
            updatedAt = t,
        )
        replaceOrder(updated)
        return ApiResult.Success(updated)
    }

    override suspend fun confirmComplete(orderId: String): ApiResult<CustomerOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (order.status != OrderStatus.IN_SERVICE && order.status != OrderStatus.PENDING_CONFIRM) {
            return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        }
        val t = now()
        val updated = order.copy(
            status = OrderStatus.COMPLETED,
            dutyTitle = "已完成",
            dutyFoot = "已完成 · 家属已确认",
            dutyTimeLabel = GuardTime.formatClock(t),
            handover = order.handover?.copy(statusLabel = "已确认"),
            timeline = order.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t), "家属确认完成", "陪护员应得费用进入待结算（T+7 后可结算）。", done = true, current = false,
            ),
            updatedAt = t,
        )
        replaceOrder(updated)
        return ApiResult.Success(updated)
    }

    /** 演示稿的取消口径与服务端一致：未支付直接取消，已支付且未开工转退款中。 */
    override suspend fun cancelOrder(orderId: String, reason: String): ApiResult<CustomerOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (reason.trim().length > 200) return fail(ErrorCodes.VALIDATION, "取消原因过长（最多 200 字）")
        val target = when (order.status) {
            OrderStatus.DRAFT, OrderStatus.PENDING_PAY -> OrderStatus.CANCELLED
            OrderStatus.PAID, OrderStatus.DISPATCHING, OrderStatus.ASSIGNED, OrderStatus.ACCEPTED -> OrderStatus.REFUNDING
            else -> return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED)
        }
        val t = now()
        val updated = order.copy(
            status = target,
            dutyTitle = if (target == OrderStatus.CANCELLED) "已取消" else "退款中",
            dutyFoot = if (target == OrderStatus.CANCELLED) "未支付订单已取消，授权书同步作废" else "已提交取消，款项按退款单原路退回",
            dutyTimeLabel = GuardTime.formatClock(t),
            timeline = order.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t),
                if (target == OrderStatus.CANCELLED) "订单已取消" else "已提交取消，转入退款",
                if (reason.isBlank()) "未填写原因" else "原因：${reason.trim()}",
                done = true,
                current = false,
            ),
            updatedAt = t,
        )
        replaceOrder(updated)
        addNotification(
            title = if (target == OrderStatus.CANCELLED) "订单已取消" else "取消申请已提交",
            body = "订单 ${order.orderNo} ${if (target == OrderStatus.CANCELLED) "已取消" else "进入退款流程"}，款项按退款单原路退回。",
            target = "order",
        )
        return ApiResult.Success(updated)
    }

    /** 演示稿的改期口径：仅未开工状态可改，改期后原派单作废需重新派单。 */
    override suspend fun rescheduleOrder(
        orderId: String,
        scheduledStartAt: Long,
        scheduledEndAt: Long,
        reason: String,
        hospitalId: String,
    ): ApiResult<CustomerOrder> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (order.status !in setOf(OrderStatus.PAID, OrderStatus.DISPATCHING, OrderStatus.ASSIGNED, OrderStatus.ACCEPTED)) {
            return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "服务已开始或已退款，无法改期")
        }
        if (scheduledEndAt <= scheduledStartAt) return fail(ErrorCodes.VALIDATION, "结束时间必须晚于开始时间")
        val t = now()
        val updated = order.copy(
            scheduledStartAt = scheduledStartAt,
            scheduledEndAt = scheduledEndAt,
            dutyFoot = "已改期，运营需按新时段重新派单",
            dutyTimeLabel = GuardTime.formatClock(t),
            timeline = order.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t),
                "已改期",
                "${GuardTime.formatDateTime(scheduledStartAt)} 起；授权书窗口同步顺延至服务结束后 24 小时。",
                done = false,
                current = true,
            ),
            updatedAt = t,
        )
        replaceOrder(updated)
        return ApiResult.Success(updated)
    }

    override suspend fun signContract(orderId: String): ApiResult<Unit> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        replaceOrder(order.copy(contractVersion = DemoSupport.CONTRACT_VERSION, updatedAt = now()))
        return ApiResult.Success(Unit)
    }

    override suspend fun raiseObjection(orderId: String): ApiResult<Unit> {
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        val t = now()
        val updated = order.copy(
            timeline = order.timeline.map { it.copy(done = true, current = false) } + OrderTimelineItem(
                GuardTime.formatClock(t), "已提出异议", "客服会在 10 分钟内联系你，本单结算已暂缓。", done = false, current = true,
            ),
            updatedAt = t,
        )
        replaceOrder(updated)
        addNotification(
            title = "异议已记录 · 结算已暂缓",
            body = "订单 ${order.orderNo} 的异议已受理，客服会在 10 分钟内联系你。",
            target = "order",
        )
        return ApiResult.Success(Unit)
    }

    override suspend fun submitReview(orderId: String, stars: Int, tags: List<String>, text: String): ApiResult<CustomerOrder> {
        if (stars !in 1..5) return fail(ErrorCodes.VALIDATION, "请选择 1–5 星评分")
        val order = _orders.value.firstOrNull { it.id == orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        val updated = order.copy(
            reviewStars = stars,
            reviewTags = tags,
            reviewText = text.trim(),
            updatedAt = now(),
        )
        replaceOrder(updated)
        return ApiResult.Success(updated)
    }

    /** 演示稿的列表数据本就含全名与出生年，详情读取直接回指列表项。 */
    override suspend fun loadPatientDetail(id: String): ApiResult<Patient> {
        val patient = _patients.value.firstOrNull { it.id == id } ?: return fail(ErrorCodes.NOT_FOUND, "家人档案不存在")
        return ApiResult.Success(patient)
    }

    override suspend fun savePatient(patient: Patient): ApiResult<Unit> {
        if (patient.name.isBlank()) return fail(ErrorCodes.VALIDATION, "请填写姓名")
        val exists = _patients.value.any { it.id == patient.id }
        _patients.value = if (exists) {
            _patients.value.map { if (it.id == patient.id) patient else it }
        } else {
            _patients.value + patient.copy(id = DemoSupport.newUlid(now()), isDefault = _patients.value.isEmpty())
        }
        return ApiResult.Success(Unit)
    }

    override suspend fun markNotificationRead(id: String) {
        _notifications.value = _notifications.value.map { if (it.id == id) it.copy(read = true) else it }
    }

    override suspend fun loadNotifications(): ApiResult<Unit> = ApiResult.Success(Unit)

    override suspend fun markAllNotificationsRead() {
        _notifications.value = _notifications.value.map { it.copy(read = true) }
    }

    override suspend fun submitInvoice(request: InvoiceRequest): ApiResult<Unit> {
        val order = _orders.value.firstOrNull { it.id == request.orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (request.title.isBlank()) return fail(ErrorCodes.VALIDATION, "请填写发票抬头")
        Validators.emailError(request.email)?.let { return fail(ErrorCodes.VALIDATION, it) }
        if (order.status != OrderStatus.COMPLETED) return fail(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, "仅已完成订单可申请开票")
        addNotification("开票申请已提交", "订单 ${order.orderNo} 的电子普通发票将在 3 个工作日内发送至 ${request.email}。", "profile")
        return ApiResult.Success(Unit)
    }

    override suspend fun submitAfterSales(request: AfterSalesRequest): ApiResult<Unit> {
        val order = _orders.value.firstOrNull { it.id == request.orderId } ?: return fail(ErrorCodes.NOT_FOUND, "订单不存在或已取消")
        if (request.description.trim().length < 5) return fail(ErrorCodes.VALIDATION, "请写清时间、发生了什么与希望的处理方式")
        addNotification("售后工单已建立", "订单 ${order.orderNo} 的售后已受理，核实期间结算已暂缓，客服会在 2 小时内回复。", "order")
        return ApiResult.Success(Unit)
    }

    override fun orderById(id: String): CustomerOrder? = _orders.value.firstOrNull { it.id == id }

    override fun activeOrder(): CustomerOrder? =
        _orders.value.firstOrNull { it.status == OrderStatus.IN_SERVICE || it.status == OrderStatus.PENDING_CONFIRM }
            ?: _orders.value.firstOrNull { OrderStatus.isActive(it.status) }

    override fun patientById(id: String): Patient? = _patients.value.firstOrNull { it.id == id }

    override fun unreadNotificationCount(): Int = _notifications.value.count { !it.read }

    private fun replaceOrder(order: CustomerOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }

    private fun addNotification(title: String, body: String, target: String) {
        val t = now()
        _notifications.value = listOf(
            CustomerNotification(
                id = DemoSupport.newUlid(t),
                title = title,
                body = body,
                timeLabel = GuardTime.formatClock(t),
                read = false,
                target = target,
            ),
        ) + _notifications.value
    }

    private fun <T> fail(code: Int, message: String = ""): ApiResult<T> =
        ApiResult.Failure(ApiException(code, message.ifBlank { ErrorMessages.messageFor(code) }))
}
