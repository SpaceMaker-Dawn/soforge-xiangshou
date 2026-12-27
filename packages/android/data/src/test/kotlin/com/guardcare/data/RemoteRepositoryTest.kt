package com.guardcare.data

import com.guardcare.core.ApiEnvelope
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.data.model.ApiMessage
import com.guardcare.data.model.AuthSession
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CaregiverTaskItem
import com.guardcare.data.model.CheckinRequest
import com.guardcare.data.model.Credential
import com.guardcare.data.model.CredentialUpdateRequest
import com.guardcare.data.model.CreateOrderRequest
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.EmailLoginRequest
import com.guardcare.data.model.HandoverRequest
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.Offer
import com.guardcare.data.model.Quote
import com.guardcare.data.model.RefreshRequest
import com.guardcare.data.model.ReviewRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import com.guardcare.data.remote.CaregiverApi
import com.guardcare.data.remote.CaregiverTaskPage
import com.guardcare.data.remote.CompleteUploadRequest
import com.guardcare.data.remote.CustomerApi
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.LocationBatchRequest
import com.guardcare.data.remote.MetaConfig
import com.guardcare.data.remote.MetaCounty
import com.guardcare.data.remote.OrderPage
import com.guardcare.data.remote.OrderWrapper
import com.guardcare.data.remote.PasswordLoginRequest
import com.guardcare.data.remote.PasswordResetRequest
import com.guardcare.data.remote.PasswordResetResult
import com.guardcare.data.remote.PaymentRequest
import com.guardcare.data.remote.PaymentResult
import com.guardcare.data.remote.PresignUploadRequest
import com.guardcare.data.remote.PresignUploadResult
import com.guardcare.data.remote.QuoteRequest
import com.guardcare.data.remote.RejectOfferRequest
import com.guardcare.data.remote.RemoteCaregiverRepository
import com.guardcare.data.remote.RemoteCustomerRepository
import com.guardcare.data.remote.TaskItemUpdateRequest
import com.guardcare.data.remote.UploadFileResult
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private fun sampleSession(access: String = "access-1", refresh: String = "refresh-1") =
    AuthSession(access, refresh, 1798164720000L, 1798770000000L)

private fun sampleOrder(id: String, status: String = "PENDING_PAY", paymentStatus: String = "UNPAID") = CustomerOrder(
    id = id,
    orderNo = "GC2612260001",
    skuCode = "escort_half",
    skuName = "半日陪诊",
    status = status,
    paymentStatus = paymentStatus,
    patientId = "p1",
    patientName = "陈阿婆",
    patientRelation = "母亲",
    patientAge = 68,
    hospitalName = "青禾县人民医院",
    scheduledDateLabel = "12-27",
    scheduledSlotLabel = "上午",
    scheduledStartAt = 1798257600000L,
    scheduledEndAt = 1798272000000L,
    totalCents = 22800,
    paidCents = if (paymentStatus == "PAID") 22800 else 0,
    createdAt = 1798161120000L,
    updatedAt = 1798161120000L,
)

private fun sampleTask(
    id: String = "t1",
    tasks: List<CaregiverTaskItem> = emptyList(),
    note: String = "",
) = CaregiverTask(
    id = id,
    orderNo = "GC2612260001",
    skuName = "半日陪诊",
    patientName = "陈阿婆",
    patientLine = "68 岁 · 女",
    patientNote = "",
    familyLine = "家属 陈晓燕",
    familyPhoneMasked = "138****8000",
    hospitalName = "青禾县人民医院",
    campus = "门诊楼",
    addressLine = "青禾县人民医院 · 门诊楼",
    timeLabel = "上午",
    scheduledStartAt = 1798257600000L,
    scheduledEndAt = 1798272000000L,
    status = "IN_SERVICE",
    statusLabel = "服务中",
    payCents = 22800,
    orderPaidCents = 22800,
    platformFeeCents = 0,
    tasks = tasks,
    note = note,
)

private fun sampleOffer(id: String = "of1") = Offer(
    id = id,
    categoryLabel = "陪诊",
    categoryFilter = "ESCORT",
    title = "半日陪诊",
    timeLabel = "今天 09:00",
    location = "青禾县人民医院",
    distanceKm = 1.2,
    payCents = 22800,
    patientLine = "68 岁 · 女",
    requirementLine = "取号、陪同检查",
    expiresAtMs = 1798161520000L,
)

private class FakeCustomerApi : CustomerApi {
    var lastPasswordLogin: PasswordLoginRequest? = null
    var lastReset: PasswordResetRequest? = null
    var resetResponse: ApiEnvelope<PasswordResetResult> = ApiEnvelope(body = PasswordResetResult(true))
    var metaConfigCalls = 0
    var quotedCountyId: String? = null
    val paymentRequests = mutableListOf<Pair<String, PaymentRequest>>()
    var orderDetail: CustomerOrder = sampleOrder("o1")
    var orderPage: OrderPage = OrderPage(emptyList())
    var meResponse: CustomerProfile = CustomerProfile("u1", "陈晓燕", "138****8000")

    override suspend fun sendSmsCode(request: SendSmsRequest): ApiEnvelope<SmsCodeResult> =
        ApiEnvelope(body = SmsCodeResult())

    override suspend fun verifySms(request: SmsVerifyRequest): ApiEnvelope<AuthSession> =
        ApiEnvelope(body = sampleSession())

    override suspend fun emailLogin(request: EmailLoginRequest): ApiEnvelope<AuthSession> =
        ApiEnvelope(body = sampleSession())

    override suspend fun passwordLogin(request: PasswordLoginRequest): ApiEnvelope<AuthSession> {
        lastPasswordLogin = request
        return ApiEnvelope(body = sampleSession())
    }

    override suspend fun passwordReset(request: PasswordResetRequest): ApiEnvelope<PasswordResetResult> {
        lastReset = request
        return resetResponse
    }

    override suspend fun refresh(request: RefreshRequest): ApiEnvelope<AuthSession> =
        ApiEnvelope(body = sampleSession())

    override suspend fun metaConfig(): ApiEnvelope<MetaConfig> {
        metaConfigCalls += 1
        return ApiEnvelope(
            body = MetaConfig(counties = listOf(MetaCounty(id = "01SEED00000000000000000000", code = "QINGHE", name = "青禾县"))),
        )
    }

    override suspend fun me(): ApiEnvelope<CustomerProfile> = ApiEnvelope(body = meResponse)

    override suspend fun orders(status: String?, cursor: String?, limit: Int): ApiEnvelope<OrderPage> =
        ApiEnvelope(body = orderPage)

    override suspend fun order(id: String): ApiEnvelope<CustomerOrder> = ApiEnvelope(body = orderDetail)

    override suspend fun createQuote(request: QuoteRequest): ApiEnvelope<Quote> {
        quotedCountyId = request.countyId
        return ApiEnvelope(body = Quote("q1", request.skuCode, "半日陪诊", emptyList(), 22800, 0))
    }

    override suspend fun createOrder(idempotencyKey: String, request: CreateOrderRequest): ApiEnvelope<OrderWrapper> =
        ApiEnvelope(body = OrderWrapper(sampleOrder("o2")))

    override suspend fun confirmComplete(idempotencyKey: String, id: String): ApiEnvelope<CustomerOrder> =
        ApiEnvelope(body = orderDetail.copy(status = "COMPLETED"))

    override suspend fun submitReview(id: String, request: ReviewRequest): ApiEnvelope<CustomerOrder> =
        ApiEnvelope(body = orderDetail)

    override suspend fun createPayment(
        idempotencyKey: String,
        id: String,
        request: PaymentRequest,
    ): ApiEnvelope<PaymentResult> {
        paymentRequests += idempotencyKey to request
        return ApiEnvelope(
            body = PaymentResult(
                paymentOrderId = "po1",
                outTradeNo = "PO2612260001",
                channel = request.channel,
                tradeType = request.tradeType,
                env = "SANDBOX",
                amountCents = 22800,
            ),
        )
    }
}

private class FakeCaregiverApi : CaregiverApi {
    var orderDetail: CaregiverTask = sampleTask()
    var offersResponse: List<Offer> = emptyList()
    var lastTaskOrderId: String? = null
    var lastTaskId: String? = null
    var lastTaskBody: TaskItemUpdateRequest? = null
    var updateTaskResponse: CaregiverTask = sampleTask()

    override suspend fun sendSmsCode(request: SendSmsRequest): ApiEnvelope<SmsCodeResult> =
        ApiEnvelope(body = SmsCodeResult())

    override suspend fun verifySms(request: SmsVerifyRequest): ApiEnvelope<AuthSession> =
        ApiEnvelope(body = sampleSession())

    override suspend fun refresh(request: RefreshRequest): ApiEnvelope<AuthSession> =
        ApiEnvelope(body = sampleSession())

    override suspend fun eligibility(): ApiEnvelope<Eligibility> = ApiEnvelope(body = Eligibility(true))

    override suspend fun offers(): ApiEnvelope<List<Offer>> = ApiEnvelope(body = offersResponse)

    override suspend fun acceptOffer(id: String): ApiEnvelope<CaregiverTask> = ApiEnvelope(body = orderDetail)

    override suspend fun rejectOffer(id: String, request: RejectOfferRequest): ApiEnvelope<ApiMessage> =
        ApiEnvelope(body = ApiMessage())

    override suspend fun orders(status: String?): ApiEnvelope<CaregiverTaskPage> =
        ApiEnvelope(body = CaregiverTaskPage(listOf(orderDetail)))

    override suspend fun order(id: String): ApiEnvelope<CaregiverTask> = ApiEnvelope(body = orderDetail)

    override suspend fun checkin(id: String, request: CheckinRequest): ApiEnvelope<CaregiverTask> =
        ApiEnvelope(body = orderDetail)

    override suspend fun updateTaskItem(id: String, taskId: String, request: TaskItemUpdateRequest): ApiEnvelope<CaregiverTask> {
        lastTaskOrderId = id
        lastTaskId = taskId
        lastTaskBody = request
        return ApiEnvelope(body = updateTaskResponse)
    }

    override suspend fun submitHandover(idempotencyKey: String, id: String, request: HandoverRequest): ApiEnvelope<CaregiverTask> =
        ApiEnvelope(body = orderDetail)

    override suspend fun reportIncident(id: String, request: IncidentRequest): ApiEnvelope<IncidentTicket> =
        ApiEnvelope(body = IncidentTicket("i1", id, "GC2612260001", "FALL", "HIGH", "desc", 0))

    override suspend fun submitLocations(id: String, request: LocationBatchRequest): ApiEnvelope<ApiMessage> =
        ApiEnvelope(body = ApiMessage())

    override suspend fun earnings(period: String?): ApiEnvelope<List<EarningItem>> = ApiEnvelope(body = emptyList())

    override suspend fun credentials(): ApiEnvelope<List<Credential>> = ApiEnvelope(body = emptyList())

    override suspend fun updateCredential(request: CredentialUpdateRequest): ApiEnvelope<ApiMessage> =
        ApiEnvelope(body = ApiMessage())

    override suspend fun presignUpload(request: PresignUploadRequest): ApiEnvelope<PresignUploadResult> =
        ApiEnvelope(body = PresignUploadResult("f1", ""))

    override suspend fun completeUpload(request: CompleteUploadRequest): ApiEnvelope<UploadFileResult> =
        ApiEnvelope(body = UploadFileResult("f1"))
}

class RemoteRepositoryTest {
    @Test
    fun `password login saves session then loads me and orders`() = runBlocking {
        val api = FakeCustomerApi()
        api.orderPage = OrderPage(listOf(sampleOrder("o1")))
        val tokens = InMemoryTokenProvider()
        val repo = RemoteCustomerRepository(api, tokens) { 1798161120000L }

        val result = repo.loginByPassword("138 0013 8000", "Guard1234")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals(PasswordLoginRequest("13800138000", "Guard1234"), api.lastPasswordLogin)
        assertEquals("access-1", tokens.accessToken())
        assertEquals("refresh-1", tokens.refreshToken())
        assertEquals("u1", repo.profile.value?.id)
        assertEquals(listOf("o1"), repo.orders.value.map { it.id })
    }

    @Test
    fun `password login failure leaves tokens untouched and empty password is refused locally`() = runBlocking {
        val api = FakeCustomerApi()
        val tokens = InMemoryTokenProvider()
        val repo = RemoteCustomerRepository(api, tokens) { 1798161120000L }

        val empty = repo.loginByPassword("13800138000", "")
        assertTrue(empty is ApiResult.Failure)
        assertEquals(ErrorCodes.VALIDATION, (empty as ApiResult.Failure).error.code)
        assertNull(api.lastPasswordLogin)
        assertNull(tokens.accessToken())
    }

    @Test
    fun `password reset forwards normalized input and surfaces business error`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider()) { 1798161120000L }

        val ok = repo.resetPassword("138 0013 8000", " 123456 ", "NewPass1234")
        assertTrue("expected success but was $ok", ok is ApiResult.Success)
        assertEquals(PasswordResetRequest("13800138000", "123456", "NewPass1234"), api.lastReset)

        api.resetResponse = ApiEnvelope(code = ErrorCodes.SMS_CODE_INVALID, message = "短信验证码错误或已过期", body = null)
        val failed = repo.resetPassword("13800138000", "000000", "NewPass1234")
        assertTrue(failed is ApiResult.Failure)
        assertEquals(ErrorCodes.SMS_CODE_INVALID, (failed as ApiResult.Failure).error.code)
    }

    @Test
    fun `quote resolves county from meta config and caches it`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider()) { 1798161120000L }

        repo.startDraft("escort_half")
        val first = repo.createQuote()
        val second = repo.createQuote()

        assertTrue(first is ApiResult.Success)
        assertTrue(second is ApiResult.Success)
        assertEquals("01SEED00000000000000000000", api.quotedCountyId)
        assertEquals(1, api.metaConfigCalls)
    }

    @Test
    fun `pay order creates app payment then refreshes the order`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider()) { 1798161120000L }
        api.orderDetail = sampleOrder("o1", status = "PAID", paymentStatus = "PAID")

        val result = repo.payOrder("o1")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        val request = api.paymentRequests.single()
        assertTrue(request.first.isNotBlank())
        assertEquals(PaymentRequest(channel = "WECHAT", tradeType = "APP"), request.second)
        assertEquals("PAID", (result as ApiResult.Success).data.paymentStatus)
    }

    @Test
    fun `task note goes through the first checklist item endpoint`() = runBlocking {
        val api = FakeCaregiverApi()
        val items = listOf(
            CaregiverTaskItem(id = "k1", title = "核对就诊人", hint = "", done = true),
            CaregiverTaskItem(id = "k2", title = "取号", hint = "", done = false),
        )
        api.orderDetail = sampleTask(tasks = items)
        api.updateTaskResponse = sampleTask(tasks = items, note = "已核对就诊人信息")
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.updateTaskNote("t1", " 已核对就诊人信息 ")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals("t1", api.lastTaskOrderId)
        assertEquals("k1", api.lastTaskId)
        assertEquals(TaskItemUpdateRequest(done = true, note = "已核对就诊人信息"), api.lastTaskBody)
        assertEquals("已核对就诊人信息", repo.taskById("t1")?.note)
    }

    @Test
    fun `task note without a checklist is refused before calling backend`() = runBlocking {
        val api = FakeCaregiverApi()
        api.orderDetail = sampleTask(tasks = emptyList())
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.updateTaskNote("t1", "备注")

        assertTrue(result is ApiResult.Failure)
        assertNull(api.lastTaskId)
    }

    @Test
    fun `refresh offers reloads from the caregiver offers endpoint`() = runBlocking {
        val api = FakeCaregiverApi()
        api.offersResponse = listOf(sampleOffer("of1"), sampleOffer("of2"))
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.refreshOffers()

        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals(listOf("of1", "of2"), repo.offers.value.map { it.id })
    }

    @Test
    fun `caregiver password endpoints stay not implemented until backend ships them`() = runBlocking {
        val repo = RemoteCaregiverRepository(FakeCaregiverApi(), InMemoryTokenProvider())

        val login = repo.loginByPassword("13800138000", "Guard1234")
        val activate = repo.activateAccount("13800138000", "123456", "Guard1234")
        val reset = repo.resetPassword("13800138000", "123456", "NewPass1234")

        listOf(login, activate, reset).forEach {
            assertTrue(it is ApiResult.Failure)
            assertEquals(50100, (it as ApiResult.Failure).error.code)
        }
    }
}
