package com.guardcare.data

import com.guardcare.core.ApiEnvelope
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.data.model.ApiMessage
import com.guardcare.data.model.AuthSession
import com.guardcare.data.model.CaregiverProfile
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CaregiverTaskItem
import com.guardcare.data.model.CheckinRequest
import com.guardcare.data.model.ComplianceVersions
import com.guardcare.data.model.Credential
import com.guardcare.data.model.CredentialUpdateRequest
import com.guardcare.data.model.CreateOrderRequest
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.EmailLoginRequest
import com.guardcare.data.model.HandoverRequest
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.Offer
import com.guardcare.data.model.Patient
import com.guardcare.data.model.Quote
import com.guardcare.data.model.RefreshRequest
import com.guardcare.data.model.ReviewRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import com.guardcare.data.remote.CaregiverApi
import com.guardcare.data.remote.CaregiverActivateRequest
import com.guardcare.data.remote.CaregiverLogoutRequest
import com.guardcare.data.remote.CaregiverLogoutResult
import com.guardcare.data.remote.CaregiverResetRequest
import com.guardcare.data.remote.CaregiverTaskPage
import com.guardcare.data.remote.CancelOrderRequest
import com.guardcare.data.remote.CatalogHospitalList
import com.guardcare.data.remote.CatalogHospitalWire
import com.guardcare.data.remote.CatalogSkuList
import com.guardcare.data.remote.CatalogSkuWire
import com.guardcare.data.remote.CompleteUploadRequest
import com.guardcare.data.remote.ConsentCurrentWire
import com.guardcare.data.remote.ConsentRecordRequest
import com.guardcare.data.remote.ConsentTemplateWire
import com.guardcare.data.remote.ContractPreviewWire
import com.guardcare.data.remote.ContractSignRequest
import com.guardcare.data.remote.CustomerApi
import com.guardcare.data.remote.CustomerLogoutRequest
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.LocationBatchRequest
import com.guardcare.data.remote.MarkReadWire
import com.guardcare.data.remote.MetaConfig
import com.guardcare.data.remote.MetaCounty
import com.guardcare.data.remote.NotificationPage
import com.guardcare.data.remote.OrderPage
import com.guardcare.data.remote.OrderWrapper
import com.guardcare.data.remote.PasswordLoginRequest
import com.guardcare.data.remote.PasswordResetRequest
import com.guardcare.data.remote.PasswordResetResult
import com.guardcare.data.remote.PatientCardWire
import com.guardcare.data.remote.PatientCreateRequest
import com.guardcare.data.remote.PatientDetailResult
import com.guardcare.data.remote.PatientDetailWire
import com.guardcare.data.remote.PatientListWire
import com.guardcare.data.remote.PatientRelationWire
import com.guardcare.data.remote.PatientSensitiveMaskedWire
import com.guardcare.data.remote.PatientUpdateRequest
import com.guardcare.data.remote.PaymentRequest
import com.guardcare.data.remote.PaymentResult
import com.guardcare.data.remote.PaymentStatusResult
import com.guardcare.data.remote.PresignUploadRequest
import com.guardcare.data.remote.PresignUploadResult
import com.guardcare.data.remote.QuoteRequest
import com.guardcare.data.remote.ReadAllWire
import com.guardcare.data.remote.RejectOfferRequest
import com.guardcare.data.remote.RemoteCaregiverRepository
import com.guardcare.data.remote.RemoteCustomerRepository
import com.guardcare.data.remote.RescheduleRequest
import com.guardcare.data.remote.ServiceNoteRequest
import com.guardcare.data.remote.TaskItemUpdateRequest
import com.guardcare.data.remote.UnreadCountWire
import com.guardcare.data.remote.UploadFileResult
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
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
    var notificationItems: List<CustomerNotification> = emptyList()
    var notificationsFailed = false
    var notificationsCalls = 0
    var unreadCountResponse: ApiEnvelope<UnreadCountWire> = ApiEnvelope(body = UnreadCountWire())
    val readKeys = mutableListOf<Pair<String, String>>()
    val readAllKeys = mutableListOf<String>()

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

    override suspend fun createOrder(idempotencyKey: String, request: CreateOrderRequest): ApiEnvelope<OrderWrapper> {
        createdOrderIdempotencyKey = idempotencyKey
        createdOrderRequest = request
        return ApiEnvelope(body = OrderWrapper(sampleOrder("o2")))
    }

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
                status = paymentStatusOnCreate,
                amountCents = 22800,
            ),
        )
    }

    // ---------------- 本轮新增的 /app 端点（默认按「服务端无数据」回答） ----------------

    var paymentStatusOnCreate: String = "PENDING"
    var paymentStatusResponse: ApiEnvelope<PaymentStatusResult> =
        ApiEnvelope(code = ErrorCodes.NOT_FOUND, message = "该订单尚无支付记录", body = null)
    var paymentStatusCalls = 0
    var cancelKey: String? = null
    var cancelBody: CancelOrderRequest? = null
    var rescheduleKey: String? = null
    var rescheduleBody: RescheduleRequest? = null
    var logoutRequest: CustomerLogoutRequest? = null
    var catalogCountyId: String? = null
    var hospitalsResponse: CatalogHospitalList = CatalogHospitalList(
        listOf(CatalogHospitalWire(id = "h1", countyId = "01SEED00000000000000000000", name = "青禾县人民医院")),
    )
    var skusResponse: CatalogSkuList = CatalogSkuList(
        listOf(
            CatalogSkuWire(
                skuCode = "ESCORT_HALF",
                skuName = "半天陪诊",
                category = "ESCORT",
                unit = "半天",
                priceCents = 12800,
                included = listOf("取号引导", "陪同候诊"),
                excluded = listOf("医疗建议"),
            ),
        ),
    )
    var patientsResponse: PatientListWire = PatientListWire(
        listOf(
            PatientCardWire(
                id = "p1",
                nameMasked = "李**",
                relationCode = "CHILD",
                relationLabel = "女儿",
                relationText = "女儿",
                gender = "FEMALE",
                age = 68,
                countyName = "青禾县",
                isDefault = true,
                myRole = "OWNER",
            ),
        ),
    )
    var patientDetailResponse: PatientDetailResult = PatientDetailResult(
        patient = PatientDetailWire(
            id = "p1",
            name = "李桂兰",
            nameMasked = "李**",
            gender = "FEMALE",
            birthYear = 1958,
            age = 68,
            countyId = "01SEED00000000000000000000",
            countyName = "青禾县",
            defaultHospitalId = "h1",
            careNote = "耳背",
            isDefault = true,
            myRole = "OWNER",
            relation = PatientRelationWire(relationCode = "CHILD", relationLabel = "女儿", relationText = "女儿"),
            sensitiveMasked = PatientSensitiveMaskedWire(idCardMasked = "330102********1234"),
        ),
        relation = PatientRelationWire(relationCode = "CHILD", relationLabel = "女儿", relationText = "女儿"),
        sensitiveMasked = PatientSensitiveMaskedWire(idCardMasked = "330102********1234"),
    )
    var createdPatient: PatientCreateRequest? = null
    var updatedPatient: Pair<String, PatientUpdateRequest>? = null
    var consentsCurrentResponse: ApiEnvelope<ConsentCurrentWire> = ApiEnvelope(
        body = ConsentCurrentWire(
            consentVersion = "v2027-01",
            contractVersion = "v2027-01",
            authorizationVersion = "v2027-01",
            templates = listOf(
                ConsentTemplateWire(
                    code = "RISK_NOTICE",
                    name = "风险告知与应急预案",
                    version = "v2027-01",
                    scene = "ORDER",
                    content = "跌倒处置\n第一时间呼叫现场医护，不擅自搬动。\n\n边界\n不判读检查结果、不建议用药。",
                ),
                ConsentTemplateWire(
                    code = "CONTRACT_ESCORT",
                    name = "陪诊服务合同",
                    version = "v2027-01",
                    scene = "ORDER",
                    content = "服务内容\n半天陪诊 4 小时内。\n",
                ),
            ),
        ),
    )
    val recordedConsents = mutableListOf<ConsentRecordRequest>()
    var contractPreviewSkuCodes = mutableListOf<String>()
    var contractPreviewResponse: ApiEnvelope<ContractPreviewWire> = ApiEnvelope(
        body = ContractPreviewWire(templateCode = "CONTRACT_ESCORT", templateVersion = "v2027-01", name = "陪诊服务合同", content = "服务内容\n半天陪诊 4 小时内。\n"),
    )
    val signedContracts = mutableListOf<ContractSignRequest>()
    var createdOrderRequest: CreateOrderRequest? = null
    var createdOrderIdempotencyKey: String? = null

    override suspend fun paymentStatus(id: String): ApiEnvelope<PaymentStatusResult> {
        paymentStatusCalls += 1
        return paymentStatusResponse
    }

    override suspend fun cancelOrder(idempotencyKey: String, id: String, request: CancelOrderRequest): ApiEnvelope<OrderWrapper> {
        cancelKey = idempotencyKey
        cancelBody = request
        return ApiEnvelope(body = OrderWrapper(orderDetail.copy(status = "CANCELLED")))
    }

    override suspend fun rescheduleOrder(idempotencyKey: String, id: String, request: RescheduleRequest): ApiEnvelope<OrderWrapper> {
        rescheduleKey = idempotencyKey
        rescheduleBody = request
        return ApiEnvelope(body = OrderWrapper(orderDetail.copy(scheduledStartAt = request.scheduledStartAt)))
    }

    override suspend fun logout(request: CustomerLogoutRequest): ApiEnvelope<ApiMessage> {
        logoutRequest = request
        return ApiEnvelope(body = ApiMessage(message = "ok"))
    }

    override suspend fun hospitals(countyId: String?): ApiEnvelope<CatalogHospitalList> {
        catalogCountyId = countyId
        return ApiEnvelope(body = hospitalsResponse)
    }

    override suspend fun skus(countyId: String?): ApiEnvelope<CatalogSkuList> {
        catalogCountyId = countyId
        return ApiEnvelope(body = skusResponse)
    }

    override suspend fun patients(): ApiEnvelope<PatientListWire> = ApiEnvelope(body = patientsResponse)

    override suspend fun createPatient(request: PatientCreateRequest): ApiEnvelope<PatientDetailResult> {
        createdPatient = request
        return ApiEnvelope(body = patientDetailResponse)
    }

    override suspend fun patient(id: String): ApiEnvelope<PatientDetailResult> = ApiEnvelope(body = patientDetailResponse)

    override suspend fun updatePatient(id: String, request: PatientUpdateRequest): ApiEnvelope<PatientDetailResult> {
        updatedPatient = id to request
        return ApiEnvelope(body = patientDetailResponse)
    }

    override suspend fun consentsCurrent(): ApiEnvelope<ConsentCurrentWire> = consentsCurrentResponse

    override suspend fun recordConsent(request: ConsentRecordRequest): ApiEnvelope<JsonObject> {
        recordedConsents += request
        return ApiEnvelope(body = JsonObject(emptyMap()))
    }

    override suspend fun contractPreview(skuCode: String): ApiEnvelope<ContractPreviewWire> {
        contractPreviewSkuCodes += skuCode
        return contractPreviewResponse
    }

    override suspend fun signContract(request: ContractSignRequest): ApiEnvelope<JsonObject> {
        signedContracts += request
        return ApiEnvelope(body = JsonObject(emptyMap()))
    }

    override suspend fun notifications(unreadOnly: String?, cursor: String?, limit: Int): ApiEnvelope<NotificationPage> {
        notificationsCalls += 1
        return if (notificationsFailed) {
            ApiEnvelope(code = ErrorCodes.INTERNAL, message = "消息服务不可用", body = null)
        } else {
            ApiEnvelope(body = NotificationPage(items = notificationItems))
        }
    }

    override suspend fun notificationUnreadCount(): ApiEnvelope<UnreadCountWire> = unreadCountResponse

    override suspend fun markNotificationRead(idempotencyKey: String, id: String): ApiEnvelope<MarkReadWire> {
        readKeys += idempotencyKey to id
        return ApiEnvelope(body = MarkReadWire(changed = true))
    }

    override suspend fun markAllNotificationsRead(idempotencyKey: String): ApiEnvelope<ReadAllWire> {
        readAllKeys += idempotencyKey
        return ApiEnvelope(body = ReadAllWire(marked = 2))
    }
}

private class FakeCaregiverApi : CaregiverApi {
    var orderDetail: CaregiverTask = sampleTask()
    var offersResponse: List<Offer> = emptyList()
    var lastTaskOrderId: String? = null
    var lastTaskId: String? = null
    var lastTaskBody: TaskItemUpdateRequest? = null
    var updateTaskResponse: CaregiverTask = sampleTask()
    var meResponse: CaregiverProfile = CaregiverProfile(
        id = "cg1",
        name = "王桂芳",
        phoneMasked = "138****8000",
        countyId = "c-1",
        countyName = "云阳县",
        status = "ACTIVE",
        title = "陪诊员",
        rating = 4.7,
        completedOrders = 31,
        joinedAt = 1780000000000L,
    )
    var meFailed = false
    var meCalls = 0
    var passwordLoginCalls = 0
    var lastPasswordLogin: PasswordLoginRequest? = null
    var activateCalls = 0
    var lastActivate: CaregiverActivateRequest? = null
    var resetCalls = 0
    var lastReset: CaregiverResetRequest? = null
    val logoutBodies = mutableListOf<CaregiverLogoutRequest>()
    val noteBodies = mutableListOf<Pair<String, ServiceNoteRequest>>()
    var noteResponse: CaregiverTask = sampleTask(note = "已陪同完成检查")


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

    override suspend fun orders(status: String?, cursor: String?, limit: Int): ApiEnvelope<CaregiverTaskPage> =
        ApiEnvelope(body = CaregiverTaskPage(listOf(orderDetail)))

    override suspend fun passwordLogin(request: PasswordLoginRequest): ApiEnvelope<AuthSession> {
        passwordLoginCalls += 1
        lastPasswordLogin = request
        return ApiEnvelope(body = sampleSession())
    }

    override suspend fun activate(request: CaregiverActivateRequest): ApiEnvelope<AuthSession> {
        activateCalls += 1
        lastActivate = request
        return ApiEnvelope(body = sampleSession())
    }

    override suspend fun passwordReset(request: CaregiverResetRequest): ApiEnvelope<PasswordResetResult> {
        resetCalls += 1
        lastReset = request
        return ApiEnvelope(body = PasswordResetResult())
    }

    override suspend fun logout(request: CaregiverLogoutRequest): ApiEnvelope<CaregiverLogoutResult> {
        logoutBodies += request
        return ApiEnvelope(body = CaregiverLogoutResult(loggedOut = true))
    }

    override suspend fun me(): ApiEnvelope<CaregiverProfile> {
        meCalls += 1
        return if (meFailed) {
            ApiEnvelope(code = ErrorCodes.INTERNAL, message = "档案读取失败", body = null)
        } else {
            ApiEnvelope(body = meResponse)
        }
    }

    override suspend fun updateServiceNote(id: String, request: ServiceNoteRequest): ApiEnvelope<CaregiverTask> {
        noteBodies += id to request
        return ApiEnvelope(body = noteResponse)
    }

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
        val repo = RemoteCustomerRepository(api, tokens, { 1798161120000L })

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
        val repo = RemoteCustomerRepository(api, tokens, { 1798161120000L })

        val empty = repo.loginByPassword("13800138000", "")
        assertTrue(empty is ApiResult.Failure)
        assertEquals(ErrorCodes.VALIDATION, (empty as ApiResult.Failure).error.code)
        assertNull(api.lastPasswordLogin)
        assertNull(tokens.accessToken())
    }

    @Test
    fun `password reset forwards normalized input and surfaces business error`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })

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
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })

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
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        api.orderDetail = sampleOrder("o1", status = "PAID", paymentStatus = "PAID")

        val result = repo.payOrder("o1")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        val request = api.paymentRequests.single()
        assertTrue(request.first.isNotBlank())
        assertEquals(PaymentRequest(channel = "WECHAT", tradeType = "APP"), request.second)
        assertEquals("PAID", (result as ApiResult.Success).data.paymentStatus)
    }

    @Test
    fun `service note posts to the dedicated records note endpoint`() = runBlocking {
        val api = FakeCaregiverApi()
        api.orderDetail = sampleTask()
        api.noteResponse = sampleTask(note = "已陪同完成检查")
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())
        // 登录后 refreshAll 会把任务列表灌进来，备注写回才有本地断言对象。
        repo.loginBySms("13800138000", "123456")

        val result = repo.updateTaskNote("t1", " 已陪同完成检查 ")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        // ISS-15：不再借道 tasks/:taskId 的第一条清单项，整单备注走 POST /orders/:id/records/note。
        assertEquals(listOf("t1" to ServiceNoteRequest("已陪同完成检查")), api.noteBodies)
        assertNull(api.lastTaskId)
        assertEquals("已陪同完成检查", repo.taskById("t1")?.note)
    }

    @Test
    fun `over long service note is refused before calling backend`() = runBlocking {
        val api = FakeCaregiverApi()
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        // 服务端 maxFulfillmentNoteRunes = 500，端侧同上限先拦，避免一次必然 42200 的往返。
        val result = repo.updateTaskNote("t1", "备".repeat(501))

        assertTrue(result is ApiResult.Failure)
        assertEquals(42200, (result as ApiResult.Failure).error.code)
        assertTrue(api.noteBodies.isEmpty())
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
    fun `caregiver auth endpoints are wired to the real password flows`() = runBlocking {
        val api = FakeCaregiverApi()
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        // iam/interfaces/caregiver_handler.go 已注册这三条路由，端侧不再回 50100。
        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)
        assertEquals(PasswordLoginRequest("13800138000", "Guard1234"), api.lastPasswordLogin)
        assertEquals("王桂芳", repo.profile.value?.name)

        assertTrue(repo.activateAccount("13800138000", "123456", "Guard1234") is ApiResult.Success)
        assertEquals(CaregiverActivateRequest("13800138000", "123456", "Guard1234"), api.lastActivate)

        assertTrue(repo.resetPassword("13800138000", "123456", "NewPass1234") is ApiResult.Success)
        // 服务端字段名是 password（不是 newPassword）；重置成功即撤销全部会话族，端侧同步清态。
        assertEquals(CaregiverResetRequest("13800138000", "123456", "NewPass1234"), api.lastReset)
        assertNull(repo.profile.value)
    }

    @Test
    fun `weak caregiver password is refused locally before the request`() = runBlocking {
        val api = FakeCaregiverApi()
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.resetPassword("13800138000", "123456", "short")

        assertTrue(result is ApiResult.Failure)
        // 服务端策略违规走 iam/domain/password.go ⇒ 20010，端侧预校验同码，UI 提示才一致。
        assertEquals(20010, (result as ApiResult.Failure).error.code)
        assertEquals(0, api.resetCalls)
    }

    @Test
    fun `login reads the profile from caregiver me instead of demo placeholders`() = runBlocking {
        val api = FakeCaregiverApi()
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.loginBySms("13800138000", "123456")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals(1, api.meCalls)
        val profile = checkNotNull(repo.profile.value)
        // ISS-07 / ISS-20：姓名、评分、单量都来自 /caregiver/me，不再回落演示稿的周春梅 / 4.9 / 128。
        assertEquals("cg1", profile.id)
        assertEquals("王桂芳", profile.name)
        assertEquals(4.7, profile.rating)
        assertEquals(31, profile.completedOrders)
        assertEquals("云阳县", profile.countyName)
        // /caregiver/me 不下发登录号与准时率：登录号由端侧按输入推导，准时率保持 null。
        assertEquals("138****8000", profile.registeredPhoneMasked)
        assertNull(profile.onTimeRate)
        assertEquals("", profile.locationLine)
    }

    @Test
    fun `profile read failure keeps the session alive with an unread profile`() = runBlocking {
        val api = FakeCaregiverApi()
        api.meFailed = true
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())

        val result = repo.loginBySms("13800138000", "123456")

        // 会话已建立，档案读失败只让页面显示「未读取」，不把登录判死、也不编一个岗位名。
        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals("", repo.profile.value?.name)
        assertEquals("138****8000", repo.profile.value?.registeredPhoneMasked)
        assertNull(repo.profile.value?.rating)
    }

    @Test
    fun `logout revokes refresh tokens server side and clears every loaded flow`() = runBlocking {
        val api = FakeCaregiverApi()
        api.offersResponse = listOf(sampleOffer("of1"))
        val repo = RemoteCaregiverRepository(api, InMemoryTokenProvider())
        repo.loginBySms("13800138000", "123456")
        assertTrue(repo.offers.value.isNotEmpty())

        repo.logout()

        assertEquals(listOf(CaregiverLogoutRequest(refreshToken = "refresh-1", revokeAll = true)), api.logoutBodies)
        assertNull(repo.profile.value)
        assertTrue(repo.offers.value.isEmpty())
        assertTrue(repo.tasks.value.isEmpty())
        assertTrue(repo.earnings.value.isEmpty())
        assertNull(repo.eligibility.value)
    }

    @Test
    fun `login also loads catalog, patients and compliance versions`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })

        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)

        assertEquals(listOf("h1"), repo.hospitals.value.map { it.id })
        assertEquals("", repo.hospitals.value.single().campus)
        val sku = repo.skus.value.single()
        assertEquals("ESCORT_HALF", sku.code)
        assertEquals("陪同就医", sku.categoryLabel)
        assertEquals("/ 半天", sku.priceSuffix)
        assertEquals("取号引导、陪同候诊", sku.includes)
        assertEquals("", sku.shortDesc)
        // 列表只有脱敏姓名与年龄，出生年留 0 表示未知，不能让模型默认值冒充。
        val patient = repo.patientById("p1")
        assertEquals("李**", patient?.name)
        assertEquals("女儿", patient?.relation)
        assertEquals("CHILD", patient?.relationCode)
        assertEquals("女", patient?.gender)
        assertEquals(0, patient?.birthYear)
        assertEquals(68, patient?.age)
        assertNull(patient?.authorized)
        assertEquals("OWNER", patient?.myRole)
        assertEquals(ComplianceVersions("v2027-01", "v2027-01", "v2027-01"), repo.compliance.value)
        assertEquals(listOf("contract", "risk"), repo.contracts.value.map { it.id }.sorted())
        assertEquals(2, repo.contracts.value.first { it.id == "risk" }.sections.size)
        assertEquals("跌倒处置", repo.contracts.value.first { it.id == "risk" }.sections.first().heading)
    }

    @Test
    fun `create order sends current versions, resolved hospital id and records the documents`() = runBlocking {
        val api = FakeCustomerApi()
        api.orderPage = OrderPage(listOf(sampleOrder("o1")))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")
        repo.startDraft("ESCORT_HALF")
        repo.updateDraft { it.copy(consentRisk = true, consentPrivacy = true, consentContract = true) }

        val result = repo.createOrder()

        assertTrue("expected success but was $result", result is ApiResult.Success)
        val key = api.createdOrderIdempotencyKey
        assertTrue("idempotency key must be sent", key != null && key.isNotBlank())
        val request = api.createdOrderRequest!!
        assertEquals("ESCORT_HALF", request.skuCode)
        assertEquals("p1", request.patientId)
        assertEquals("h1", request.hospitalId)
        assertEquals("青禾县人民医院", request.hospitalName)
        assertEquals("v2027-01", request.consentVersion)
        assertEquals("v2027-01", request.contractVersion)
        assertEquals("v2027-01", request.authorizationVersion)
        assertEquals(listOf("RISK_NOTICE", "CONTRACT_ESCORT"), api.recordedConsents.map { it.templateCode })
        val signed = api.signedContracts.single()
        assertEquals("CONTRACT_ESCORT", signed.templateCode)
        assertEquals("o2", signed.orderId)
        assertEquals(listOf("o2", "o1"), repo.orders.value.map { it.id })
    }

    @Test
    fun `create order is refused locally when compliance versions are unavailable`() = runBlocking {
        val api = FakeCustomerApi()
        api.consentsCurrentResponse = ApiEnvelope(code = ErrorCodes.VALIDATION, message = "合规版本未配置", body = null)
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")
        repo.startDraft("ESCORT_HALF")
        repo.updateDraft { it.copy(consentRisk = true, consentPrivacy = true, consentContract = true) }

        val result = repo.createOrder()

        assertTrue("expected refusal but was $result", result is ApiResult.Failure)
        assertEquals(ErrorCodes.VALIDATION, (result as ApiResult.Failure).error.code)
        assertNull(api.createdOrderRequest)
        assertTrue(api.recordedConsents.isEmpty())
    }

    @Test
    fun `patient edit prefills from detail and patches only fields the detail proved`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")

        val detail = repo.loadPatientDetail("p1")
        assertTrue("expected success but was $detail", detail is ApiResult.Success)
        val loaded = (detail as ApiResult.Success).data
        assertEquals("李桂兰", loaded.name)
        assertEquals(1958, loaded.birthYear)
        assertEquals("h1", loaded.defaultHospitalId)
        assertEquals("01SEED00000000000000000000", loaded.countyId)
        assertEquals("330102********1234", loaded.idCardMasked)

        val saved = repo.savePatient(loaded.copy(note = "耳背，请说方言"))
        assertTrue("expected success but was $saved", saved is ApiResult.Success)
        val (id, patch) = api.updatedPatient!!
        assertEquals("p1", id)
        assertEquals("李桂兰", patch.name)
        assertEquals(1958, patch.birthYear)
        assertEquals("CHILD", patch.relationCode)
        assertEquals("女儿", patch.relationLabel)
        assertEquals("h1", patch.defaultHospitalId)
        assertEquals("耳背，请说方言", patch.careNote)
        // 详情读取不得把全名写回列表：列表面继续展示脱敏值。
        assertEquals("李**", repo.patientById("p1")?.name)

        // 只有列表数据时（birthYear=0）不能把推算值 PATCH 回档案。
        repo.savePatient(repo.patientById("p1")!!.copy(name = "李桂兰"))
        assertEquals(null, api.updatedPatient!!.second.birthYear)
    }

    @Test
    fun `new patient create maps relation label to server enum code`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")

        val saved = repo.savePatient(
            Patient(id = "", name = "王大爷", relation = "邻居", gender = "男", birthYear = 1950, age = 76, countyName = "青禾县"),
        )

        assertTrue("expected success but was $saved", saved is ApiResult.Success)
        val created = api.createdPatient!!
        assertEquals("OTHER_RELATIVE", created.relationCode)
        assertEquals("邻居", created.relationLabel)
        assertEquals("01SEED00000000000000000000", created.countyId)
        assertEquals("", created.defaultHospitalId)
    }

    @Test
    fun `logout revokes the refresh token then clears local state`() = runBlocking {
        val api = FakeCustomerApi()
        val tokens = InMemoryTokenProvider()
        val repo = RemoteCustomerRepository(api, tokens, { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")
        assertEquals("access-1", tokens.accessToken())

        repo.logout()

        assertEquals(CustomerLogoutRequest(refreshToken = "refresh-1"), api.logoutRequest)
        assertNull(tokens.accessToken())
        assertNull(repo.profile.value)
        assertTrue(repo.orders.value.isEmpty())
        assertTrue(repo.patients.value.isEmpty())
        assertTrue(repo.contracts.value.isEmpty())
        assertEquals(ComplianceVersions(), repo.compliance.value)
    }

    @Test
    fun `cancel and reschedule carry an idempotency key and update the cached order`() = runBlocking {
        val api = FakeCustomerApi()
        api.orderPage = OrderPage(listOf(sampleOrder("o1")))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        repo.loginByPassword("13800138000", "Guard1234")

        val cancelled = repo.cancelOrder("o1", " 临时有事 ")
        assertTrue("expected success but was $cancelled", cancelled is ApiResult.Success)
        assertTrue(api.cancelKey!!.isNotBlank())
        assertEquals("临时有事", api.cancelBody?.reason)
        assertEquals("CANCELLED", repo.orderById("o1")?.status)

        val rescheduled = repo.rescheduleOrder("o1", 1798257600000L, 1798272000000L, "改到明天")
        assertTrue("expected success but was $rescheduled", rescheduled is ApiResult.Success)
        assertTrue(api.rescheduleKey!!.isNotBlank())
        assertEquals(RescheduleRequest(1798257600000L, 1798272000000L, "改到明天", ""), api.rescheduleBody)

        val blank = repo.cancelOrder("o1", " ")
        assertTrue(blank is ApiResult.Failure)
        assertEquals(ErrorCodes.VALIDATION, (blank as ApiResult.Failure).error.code)
        assertEquals("临时有事", api.cancelBody?.reason)
    }

    @Test
    fun `pay order polls the payment order while it is still pending`() = runBlocking {
        val api = FakeCustomerApi()
        api.paymentStatusOnCreate = "PENDING"
        api.paymentStatusResponse = ApiEnvelope(body = PaymentStatusResult(paymentOrderId = "po1", status = "PENDING"))
        api.orderDetail = sampleOrder("o1", status = "PAID", paymentStatus = "PAID")
        val repo = RemoteCustomerRepository(
            api,
            InMemoryTokenProvider(),
            { 1798161120000L },
            paymentPollAttempts = 2,
            paymentPollDelayMillis = 0L,
        )

        val result = repo.payOrder("o1")

        assertTrue("expected success but was $result", result is ApiResult.Success)
        assertEquals(2, api.paymentStatusCalls)
        assertEquals("PAID", (result as ApiResult.Success).data.paymentStatus)
    }

    @Test
    fun `pay order stops polling when the payment order read fails`() = runBlocking {
        val api = FakeCustomerApi()
        api.orderDetail = sampleOrder("o1", status = "PAID", paymentStatus = "PAID")
        val repo = RemoteCustomerRepository(
            api,
            InMemoryTokenProvider(),
            { 1798161120000L },
            paymentPollAttempts = 3,
            paymentPollDelayMillis = 0L,
        )

        repo.payOrder("o1")

        assertEquals(1, api.paymentStatusCalls)
    }

    @Test
    fun `unimplemented customer surfaces answer 50100 instead of demo data`() = runBlocking {
        val api = FakeCustomerApi()
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })

        val objection = repo.raiseObjection("o1")
        val invoice = repo.submitInvoice(com.guardcare.data.model.InvoiceRequest(orderId = "o1", title = "个人", email = "a@b.c"))
        val afterSales = repo.submitAfterSales(com.guardcare.data.model.AfterSalesRequest("o1", "服务态度", "描述"))

        listOf(objection, invoice, afterSales).forEach {
            assertTrue(it is ApiResult.Failure)
            assertEquals(50100, (it as ApiResult.Failure).error.code)
        }
        assertEquals(0, repo.unreadNotificationCount())
    }

    @Test
    fun `login loads notifications and prefers server unread count`() = runBlocking {
        val api = FakeCustomerApi()
        api.notificationItems = listOf(
            CustomerNotification(id = "n2", title = "派单成功", body = "王陪护已接单", timeLabel = "10:20"),
            CustomerNotification(id = "n1", title = "支付成功", body = "订单已支付", timeLabel = "10:12", read = true),
        )
        // 服务端未读数可能包含未加载的页，客户端数不出来，因此 unread-count 优先。
        api.unreadCountResponse = ApiEnvelope(body = UnreadCountWire(unread = 7))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })

        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)

        assertEquals(1, api.notificationsCalls)
        assertEquals(listOf("n2", "n1"), repo.notifications.value.map { it.id })
        assertEquals(7, repo.unreadNotificationCount())
    }

    @Test
    fun `marking a notification read posts an idempotency key and invalidates server count`() = runBlocking {
        val api = FakeCustomerApi()
        api.notificationItems = listOf(
            CustomerNotification(id = "n2", title = "派单成功", body = "王陪护已接单", timeLabel = "10:20"),
            CustomerNotification(id = "n1", title = "支付成功", body = "订单已支付", timeLabel = "10:12"),
        )
        api.unreadCountResponse = ApiEnvelope(body = UnreadCountWire(unread = 2))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)

        repo.markNotificationRead("n2")

        assertEquals(1, api.readKeys.size)
        assertEquals("n2", api.readKeys[0].second)
        assertTrue("Idempotency-Key 不能为空", api.readKeys[0].first.isNotBlank())
        assertEquals(listOf(true, false), repo.notifications.value.map { it.read })
        // 服务端读数已失效，回落到本地列表：还剩 n1 未读。
        assertEquals(1, repo.unreadNotificationCount())
    }

    @Test
    fun `mark all read posts an idempotency key and clears the badge`() = runBlocking {
        val api = FakeCustomerApi()
        api.notificationItems = listOf(
            CustomerNotification(id = "n2", title = "派单成功", body = "王陪护已接单", timeLabel = "10:20"),
            CustomerNotification(id = "n1", title = "支付成功", body = "订单已支付", timeLabel = "10:12"),
        )
        api.unreadCountResponse = ApiEnvelope(body = UnreadCountWire(unread = 2))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)

        repo.markAllNotificationsRead()

        assertEquals(1, api.readAllKeys.size)
        assertTrue("Idempotency-Key 不能为空", api.readAllKeys[0].isNotBlank())
        assertEquals(0, repo.unreadNotificationCount())
    }

    @Test
    fun `notification fetch failure keeps previous list and is reported to caller`() = runBlocking {
        val api = FakeCustomerApi()
        api.notificationItems = listOf(CustomerNotification(id = "n1", title = "支付成功", body = "订单已支付", timeLabel = "10:12"))
        val repo = RemoteCustomerRepository(api, InMemoryTokenProvider(), { 1798161120000L })
        assertTrue(repo.loginByPassword("13800138000", "Guard1234") is ApiResult.Success)
        assertEquals(1, repo.notifications.value.size)

        api.notificationsFailed = true

        val reload = repo.loadNotifications()
        assertTrue(reload is ApiResult.Failure)
        assertEquals(ErrorCodes.INTERNAL, (reload as ApiResult.Failure).error.code)
        assertEquals(listOf("n1"), repo.notifications.value.map { it.id })
    }
}
