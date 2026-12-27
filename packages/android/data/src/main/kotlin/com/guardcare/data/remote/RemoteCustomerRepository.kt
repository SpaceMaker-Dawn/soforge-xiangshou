package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.GuardMask
import com.guardcare.core.Idempotency
import com.guardcare.core.safeApiCall
import com.guardcare.data.demo.DemoSupport
import com.guardcare.data.demo.DraftDateOption
import com.guardcare.data.demo.DraftPlanner
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.AuthSession
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.CreateOrderRequest
import com.guardcare.data.model.EmailLoginRequest
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.Hospital
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.OrderDraft
import com.guardcare.data.model.Patient
import com.guardcare.data.model.Quote
import com.guardcare.data.model.RefreshRequest
import com.guardcare.data.model.ReviewRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.ServiceSku
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import com.guardcare.data.repository.CustomerRepository
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 远程模式委托人端仓库：仅覆盖已定稿的 /app/ 接口；未上线能力返回 50100 明确提示。 */
class RemoteCustomerRepository(
    private val api: CustomerApi,
    private val tokens: InMemoryTokenProvider,
    private val now: () -> Long = { System.currentTimeMillis() },
) : CustomerRepository {
    private val _profile = MutableStateFlow<CustomerProfile?>(null)
    private val _orders = MutableStateFlow<List<CustomerOrder>>(emptyList())
    private val _patients = MutableStateFlow<List<Patient>>(emptyList())
    private val _notifications = MutableStateFlow<List<CustomerNotification>>(emptyList())
    private val _contracts = MutableStateFlow<List<ContractDoc>>(emptyList())
    private val _skus = MutableStateFlow<List<ServiceSku>>(emptyList())
    private val _hospitals = MutableStateFlow<List<Hospital>>(emptyList())
    private val _draft = MutableStateFlow(OrderDraft())
    private var draftDayOffset = 0
    private var draftSlotIndex = 0

    /** meta/config 返回的 ACTIVE 县区；演示期硬编码 ULID 与后端种子不一致，报价前必须换取。 */
    private var resolvedCountyId: String? = null

    init {
        tokens.onExpired = { _profile.value = null }
    }

    override val profile: StateFlow<CustomerProfile?> = _profile.asStateFlow()
    override val orders: StateFlow<List<CustomerOrder>> = _orders.asStateFlow()
    override val patients: StateFlow<List<Patient>> = _patients.asStateFlow()
    override val notifications: StateFlow<List<CustomerNotification>> = _notifications.asStateFlow()
    override val contracts: StateFlow<List<ContractDoc>> = _contracts.asStateFlow()
    override val skus: StateFlow<List<ServiceSku>> = _skus.asStateFlow()
    override val hospitals: StateFlow<List<Hospital>> = _hospitals.asStateFlow()
    override val draft: StateFlow<OrderDraft> = _draft.asStateFlow()

    override suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult> =
        safeApiCall { api.sendSmsCode(SendSmsRequest(GuardMask.normalizePhone(phone))) }

    override suspend fun loginBySms(phone: String, code: String): ApiResult<CustomerProfile> {
        val session = safeApiCall { api.verifySms(SmsVerifyRequest(GuardMask.normalizePhone(phone), code.trim())) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data)
        }
    }

    /** 登录成功后统一保存会话、拉 /app/me 与订单列表；me 失败时清掉半登录态。 */
    private suspend fun completeLogin(session: AuthSession): ApiResult<CustomerProfile> {
        tokens.save(session)
        val me = safeApiCall { api.me() }
        return when (me) {
            is ApiResult.Failure -> {
                tokens.clear()
                me
            }
            is ApiResult.Success -> {
                _profile.value = me.data
                loadOrders()
                me
            }
        }
    }

    private suspend fun loadOrders() {
        val result = safeApiCall { api.orders(limit = 50) }
        if (result is ApiResult.Success) _orders.value = result.data.items
    }

    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CustomerProfile> {
        if (password.isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入登录密码"))
        val session = safeApiCall { api.passwordLogin(PasswordLoginRequest(GuardMask.normalizePhone(phone), password)) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data)
        }
    }

    override suspend fun loginByEmail(email: String, password: String): ApiResult<CustomerProfile> {
        val session = safeApiCall { api.emailLogin(EmailLoginRequest(email.trim(), password)) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data)
        }
    }

    override suspend fun register(phone: String, code: String, password: String): ApiResult<CustomerProfile> =
        loginBySms(phone, code)

    override suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit> {
        val result = safeApiCall {
            api.passwordReset(PasswordResetRequest(GuardMask.normalizePhone(phone), code.trim(), newPassword))
        }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> if (result.data.reset) {
                ApiResult.Success(Unit)
            } else {
                ApiResult.Failure(ApiException(ErrorCodes.INVALID_RESPONSE, "密码重置未生效，请重试"))
            }
        }
    }

    override fun logout() {
        tokens.clear()
        _profile.value = null
        _orders.value = emptyList()
    }

    override fun startDraft(skuCode: String?) {
        draftDayOffset = 0
        draftSlotIndex = 0
        val base = OrderDraft(skuCode = skuCode ?: "escort_half")
        _draft.value = DraftPlanner.withDateAndSlot(base, 0, 0, now())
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
        val countyId = when (val resolved = resolveCountyId()) {
            is ApiResult.Failure -> return resolved
            is ApiResult.Success -> resolved.data
        }
        return safeApiCall {
            api.createQuote(
                QuoteRequest(
                    countyId = countyId,
                    skuCode = current.skuCode,
                    scheduledStartAt = current.scheduledStartAt,
                ),
            )
        }
    }

    /** 县区以 GET meta/config 返回的 ACTIVE 县区为准（DemoSupport.COUNTY_ID 仅用于演示数据）。 */
    private suspend fun resolveCountyId(): ApiResult<String> {
        resolvedCountyId?.let { return ApiResult.Success(it) }
        val config = safeApiCall { api.metaConfig() }
        return when (config) {
            is ApiResult.Failure -> config
            is ApiResult.Success -> {
                val county = config.data.counties.firstOrNull { it.name == DemoSupport.COUNTY_NAME }
                    ?: config.data.counties.firstOrNull()
                if (county == null || county.id.isBlank()) {
                    ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "当前暂无开放县区，请联系客服"))
                } else {
                    resolvedCountyId = county.id
                    ApiResult.Success(county.id)
                }
            }
        }
    }

    override suspend fun createOrder(): ApiResult<CustomerOrder> {
        val current = _draft.value
        if (!current.consentsReady()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请先完成三项告知与同意"))
        }
        val result = safeApiCall {
            api.createOrder(
                Idempotency.newKey(),
                CreateOrderRequest(
                    skuCode = current.skuCode,
                    patientId = current.patientId,
                    hospitalName = current.hospitalName,
                    scheduledStartAt = current.scheduledStartAt,
                    scheduledEndAt = current.scheduledEndAt,
                    remark = current.remark,
                ),
            )
        }
        if (result is ApiResult.Success) {
            _orders.value = listOf(result.data.order) + _orders.value
            return ApiResult.Success(result.data.order)
        }
        return result as ApiResult.Failure
    }

    override suspend fun payOrder(orderId: String): ApiResult<CustomerOrder> {
        val payment = safeApiCall {
            api.createPayment(Idempotency.newKey(), orderId, PaymentRequest(channel = "WECHAT", tradeType = "APP"))
        }
        if (payment is ApiResult.Failure) return payment
        // 支付成功由渠道回调写入订单（沙箱同样走回调），这里只回查最新状态；回查失败退回本地缓存，避免误报失败后重复下单。
        val latest = safeApiCall { api.order(orderId) }
        return when (latest) {
            is ApiResult.Success -> {
                replaceOrder(latest.data)
                latest
            }
            is ApiResult.Failure -> _orders.value.firstOrNull { it.id == orderId }?.let { ApiResult.Success(it) } ?: latest
        }
    }

    override suspend fun confirmComplete(orderId: String): ApiResult<CustomerOrder> {
        val result = safeApiCall { api.confirmComplete(Idempotency.newKey(), orderId) }
        if (result is ApiResult.Success) replaceOrder(result.data)
        return result
    }

    override suspend fun raiseObjection(orderId: String): ApiResult<Unit> = notImplemented("订单异议")

    override suspend fun submitReview(orderId: String, stars: Int, tags: List<String>, text: String): ApiResult<CustomerOrder> {
        if (stars !in 1..5) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择 1–5 星评分"))
        val result = safeApiCall { api.submitReview(orderId, ReviewRequest(stars, tags, text)) }
        if (result is ApiResult.Success) replaceOrder(result.data)
        return result
    }

    override suspend fun savePatient(patient: Patient): ApiResult<Unit> = notImplemented("家人档案")

    override fun markNotificationRead(id: String) = Unit

    override fun markAllNotificationsRead() = Unit

    override suspend fun submitInvoice(request: InvoiceRequest): ApiResult<Unit> = notImplemented("发票申请")

    override suspend fun submitAfterSales(request: AfterSalesRequest): ApiResult<Unit> = notImplemented("售后申请")

    override fun orderById(id: String): CustomerOrder? = _orders.value.firstOrNull { it.id == id }

    override fun activeOrder(): CustomerOrder? = _orders.value.firstOrNull {
        it.status == com.guardcare.data.model.OrderStatus.IN_SERVICE || it.status == com.guardcare.data.model.OrderStatus.PENDING_CONFIRM
    }

    override fun patientById(id: String): Patient? = _patients.value.firstOrNull { it.id == id }

    override fun unreadNotificationCount(): Int = 0

    private fun replaceOrder(order: CustomerOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }
}
