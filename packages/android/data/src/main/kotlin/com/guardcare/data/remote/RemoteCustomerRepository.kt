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
            is ApiResult.Success -> {
                tokens.save(session.data)
                val me = safeApiCall { api.me() }
                when (me) {
                    is ApiResult.Failure -> me
                    is ApiResult.Success -> {
                        _profile.value = me.data
                        loadOrders()
                        me
                    }
                }
            }
        }
    }

    private suspend fun loadOrders() {
        val result = safeApiCall { api.orders(limit = 50) }
        if (result is ApiResult.Success) _orders.value = result.data.items
    }

    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CustomerProfile> =
        notImplemented("委托人密码登录")

    override suspend fun loginByEmail(email: String, password: String): ApiResult<CustomerProfile> {
        val session = safeApiCall { api.emailLogin(EmailLoginRequest(email.trim(), password)) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> {
                tokens.save(session.data)
                val me = safeApiCall { api.me() }
                when (me) {
                    is ApiResult.Failure -> me
                    is ApiResult.Success -> {
                        _profile.value = me.data
                        loadOrders()
                        me
                    }
                }
            }
        }
    }

    override suspend fun register(phone: String, code: String, password: String): ApiResult<CustomerProfile> =
        loginBySms(phone, code)

    override suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit> =
        notImplemented("委托人找回密码")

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
        return safeApiCall {
            api.createQuote(
                QuoteRequest(
                    countyId = DemoSupport.COUNTY_ID,
                    skuCode = current.skuCode,
                    scheduledStartAt = current.scheduledStartAt,
                ),
            )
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

    override suspend fun payOrder(orderId: String): ApiResult<CustomerOrder> = notImplemented("委托人支付")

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
