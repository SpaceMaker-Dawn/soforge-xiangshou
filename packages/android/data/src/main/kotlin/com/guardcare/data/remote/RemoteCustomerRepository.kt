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
import com.guardcare.data.model.ComplianceVersions
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.ContractSection
import com.guardcare.data.model.CreateOrderRequest
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.EmailLoginRequest
import com.guardcare.data.model.Hospital
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.OrderDraft
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.Patient
import com.guardcare.data.model.Quote
import com.guardcare.data.model.ReviewRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.ServiceSku
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import com.guardcare.data.repository.CustomerRepository
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

/**
 * 远程模式委托人端仓库：对接已上线的 /api/v1/app/ 接口；服务端没有对应能力的（异议、发票、售后）
 * 返回 50100，不用演示数据冒充。
 *
 * 登录后的五次装载（订单 / 目录 / 家人 / 合规文书 / 站内信）都是尽力而为：任一失败只让对应列表保持空
 * 或停留在上一次读数，不会把已建立的会话判死——页面按空集显示「未设置 / 暂无」，下单路径再按缺字段本地拒单。
 */
class RemoteCustomerRepository(
    private val api: CustomerApi,
    private val tokens: InMemoryTokenProvider,
    private val now: () -> Long = { System.currentTimeMillis() },
    /** 支付结果以渠道回调为准：建单后有限次回查支付单，避免把「未回调」显示成「已支付」。 */
    private val paymentPollAttempts: Int = 2,
    private val paymentPollDelayMillis: Long = 1_200L,
) : CustomerRepository {
    private val _profile = MutableStateFlow<CustomerProfile?>(null)
    private val _orders = MutableStateFlow<List<CustomerOrder>>(emptyList())
    private val _patients = MutableStateFlow<List<Patient>>(emptyList())
    private val _notifications = MutableStateFlow<List<CustomerNotification>>(emptyList())

    /** 服务端 unread-count 的最近读数；标记已读后置空，回落到本地列表计数。 */
    private var serverUnreadCount: Int? = null
    private val _contracts = MutableStateFlow<List<ContractDoc>>(emptyList())
    private val _skus = MutableStateFlow<List<ServiceSku>>(emptyList())
    private val _hospitals = MutableStateFlow<List<Hospital>>(emptyList())
    private val _draft = MutableStateFlow(OrderDraft())
    private val _compliance = MutableStateFlow(ComplianceVersions())
    private var draftDayOffset = 0
    private var draftSlotIndex = 0

    /** meta/config 返回的 ACTIVE 县区；报价与目录都按它取，演示期硬编码 ULID 与后端种子不一致。 */
    private var resolvedCountyId: String? = null

    /** 已加载目录所属县区，换号 / 换县区后不复用上一份医院与价目表。 */
    private var catalogCountyId: String = ""

    /** 服务端已发布（PUBLISHED 且正文非空）的合规文书模板，用于记录同意与签署合同。 */
    private var publishedTemplates: List<ConsentTemplateWire> = emptyList()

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
    override val compliance: StateFlow<ComplianceVersions> = _compliance.asStateFlow()

    override suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult> =
        safeApiCall { api.sendSmsCode(SendSmsRequest(GuardMask.normalizePhone(phone))) }

    override suspend fun loginBySms(phone: String, code: String): ApiResult<CustomerProfile> {
        val session = safeApiCall { api.verifySms(SmsVerifyRequest(GuardMask.normalizePhone(phone), code.trim())) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data)
        }
    }

    /** 登录成功后统一保存会话并装载首屏数据；me 失败时清掉半登录态。 */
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
                loadCatalog()
                loadPatients()
                loadCompliance()
                loadNotifications()
                me
            }
        }
    }

    private suspend fun loadOrders() {
        val result = safeApiCall { api.orders(limit = 50) }
        if (result is ApiResult.Success) _orders.value = result.data.items
    }

    /** 目录（医院 + 价目表）按县区取，服务端要求 countyId 必填且存在，取不到就保持空列表。 */
    private suspend fun loadCatalog() {
        val countyId = when (val resolved = resolveCountyId()) {
            is ApiResult.Failure -> return
            is ApiResult.Success -> resolved.data
        }
        if (countyId.isBlank()) return
        if (catalogCountyId == countyId && (_skus.value.isNotEmpty() || _hospitals.value.isNotEmpty())) return
        val hospitals = safeApiCall { api.hospitals(countyId) }
        if (hospitals is ApiResult.Success) {
            _hospitals.value = hospitals.data.items.map { Hospital(id = it.id, name = it.name) }
        }
        val skus = safeApiCall { api.skus(countyId) }
        if (skus is ApiResult.Success) {
            _skus.value = skus.data.items.map { it.toServiceSku() }
        }
        if (hospitals is ApiResult.Success || skus is ApiResult.Success) catalogCountyId = countyId
    }

    private suspend fun loadPatients() {
        val result = safeApiCall { api.patients() }
        if (result is ApiResult.Success) _patients.value = result.data.items.map { it.toPatient() }
    }

    /** 当前告知 / 合同 / 授权书版本与已发布文书正文（下单必须逐字回传版本，见 ISS-11）。 */
    private suspend fun loadCompliance(): ApiResult<ComplianceVersions> {
        val result = safeApiCall { api.consentsCurrent() }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                val wire = result.data
                publishedTemplates = wire.templates.filter { it.code.isNotBlank() }
                _compliance.value = ComplianceVersions(
                    consentVersion = wire.consentVersion.trim(),
                    contractVersion = wire.contractVersion.trim(),
                    authorizationVersion = wire.authorizationVersion.trim(),
                )
                _contracts.value = wire.templates.mapNotNull { it.toContractDoc() }
                ApiResult.Success(_compliance.value)
            }
        }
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

    /**
     * 退出登录：先请服务端撤销本次会话的刷新凭证，再清本地态。
     * 服务端撤销失败（已过期 / 已撤销）不阻塞本地登出，否则会把人困在已失效的会话里。
     */
    override suspend fun logout() {
        val refresh = tokens.refreshToken().orEmpty()
        if (refresh.isNotBlank()) safeApiCall { api.logout(CustomerLogoutRequest(refreshToken = refresh)) }
        tokens.clear()
        _profile.value = null
        _orders.value = emptyList()
        _patients.value = emptyList()
        _contracts.value = emptyList()
        _skus.value = emptyList()
        _hospitals.value = emptyList()
        _compliance.value = ComplianceVersions()
        _notifications.value = emptyList()
        serverUnreadCount = null
        _draft.value = OrderDraft()
        publishedTemplates = emptyList()
        catalogCountyId = ""
    }

    override fun startDraft(skuCode: String?) {
        draftDayOffset = 0
        draftSlotIndex = 0
        val patient = _patients.value.firstOrNull { it.isDefault } ?: _patients.value.firstOrNull()
        val hospitalName = _profile.value?.defaultHospitalName.orEmpty().ifBlank {
            _hospitals.value.firstOrNull()?.name.orEmpty()
        }
        val base = OrderDraft(
            skuCode = skuCode?.takeIf { it.isNotBlank() } ?: _skus.value.firstOrNull()?.code ?: DEFAULT_SKU_CODE,
            patientId = patient?.id.orEmpty(),
            hospitalName = hospitalName,
        )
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

    /**
     * 县区优先取 /app/me 绑定的 countyId（下单报价按该县区取价），
     * 没有绑定时退回 GET meta/config 的开放县区列表并缓存，只请求一次。
     */
    private suspend fun resolveCountyId(): ApiResult<String> {
        resolvedCountyId?.let { return ApiResult.Success(it) }
        val fromProfile = _profile.value?.countyId.orEmpty().trim()
        if (fromProfile.isNotEmpty()) {
            resolvedCountyId = fromProfile
            return ApiResult.Success(fromProfile)
        }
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
        if (current.patientId.isBlank()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择就诊人"))
        }
        val hospitalName = current.hospitalName.trim()
        if (hospitalName.isEmpty()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择就诊医院"))
        }
        val versions = when (val ensured = ensureComplianceVersions()) {
            is ApiResult.Failure -> return ensured
            is ApiResult.Success -> ensured.data
        }
        // 医院 id 命中目录时一并上报（服务端据此钉住 hospital_county_id），未命中则只送名称由服务端校验。
        val hospitalId = _hospitals.value.firstOrNull { it.name.trim() == hospitalName }?.id.orEmpty()
        val contractTemplate = fetchContractPreview(current.skuCode)
        recordConsents()
        val result = safeApiCall {
            api.createOrder(
                Idempotency.newKey(),
                CreateOrderRequest(
                    skuCode = current.skuCode,
                    patientId = current.patientId,
                    hospitalId = hospitalId,
                    hospitalName = hospitalName,
                    scheduledStartAt = current.scheduledStartAt,
                    scheduledEndAt = current.scheduledEndAt,
                    remark = current.remark.trim(),
                    consentVersion = versions.consentVersion,
                    contractVersion = versions.contractVersion,
                    authorizationVersion = versions.authorizationVersion,
                ),
            )
        }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                val order = result.data.order
                _orders.value = listOf(order) + _orders.value
                // 合同实例按 order+template 唯一，服务端未发布模板时这里会失败；
                // 订单已建成功，不把签署失败伪装成下单失败（取消/退款仍可在订单侧处理）。
                contractTemplate?.templateCode?.takeIf { it.isNotBlank() }?.let { code ->
                    signContractWith(code, contractTemplate.templateVersion, order.id)
                }
                ApiResult.Success(order)
            }
        }
    }

    /** 版本串是下单的硬前置（服务端逐字比对，不一致直接 42200），取不到就本地拒单，不发脏值。 */
    private suspend fun ensureComplianceVersions(): ApiResult<ComplianceVersions> {
        val cached = _compliance.value
        if (cached.consentVersion.isNotBlank() && cached.contractVersion.isNotBlank()) return ApiResult.Success(cached)
        when (val loaded = loadCompliance()) {
            is ApiResult.Failure -> return loaded
            is ApiResult.Success -> Unit
        }
        val fresh = _compliance.value
        return if (fresh.consentVersion.isBlank() || fresh.contractVersion.isBlank()) {
            ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "未取到当前告知与合同版本，请稍后重试或联系客服"))
        } else {
            ApiResult.Success(fresh)
        }
    }

    /**
     * 记录已勾选的同意（POST /app/compliance/consents）。模板必须 PUBLISHED，否则服务端 42200；
     * 这里按尽力而为处理——留痕失败不阻断下单，下单本身仍由服务端比对版本串把关。
     */
    private suspend fun recordConsents() {
        val targets = publishedTemplates.filter { classifyTemplate(it) in CONSENT_DOC_IDS }
        targets.forEach { tpl ->
            safeApiCall {
                api.recordConsent(
                    ConsentRecordRequest(
                        templateCode = tpl.code,
                        templateVersion = tpl.version,
                        channel = "APP",
                        evidence = buildJsonObject { put("source", JsonPrimitive(SIGN_CHANNEL)) },
                    ),
                )
            }
        }
    }

    /** 取该 SKU 对应的服务合同模板（服务端按 skuCode 里是否含 CARE 选 CONTRACT_CARE / CONTRACT_ESCORT）。 */
    private suspend fun fetchContractPreview(skuCode: String): ContractPreviewWire? {
        val result = safeApiCall { api.contractPreview(skuCode) }
        if (result !is ApiResult.Success) return null
        upsertContractDoc(result.data)
        return result.data
    }

    /** 合同正文来自模板预览；正文为空（服务端无已发布模板）时保留 consents/current 里的同名文书。 */
    private suspend fun signContractWith(templateCode: String, templateVersion: String, orderId: String): ApiResult<Unit> {
        val result = safeApiCall {
            api.signContract(
                ContractSignRequest(
                    templateCode = templateCode,
                    templateVersion = templateVersion.ifBlank { _compliance.value.contractVersion },
                    orderId = orderId,
                ),
            )
        }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> ApiResult.Success(Unit)
        }
    }

    override suspend fun payOrder(orderId: String): ApiResult<CustomerOrder> {
        val payment = safeApiCall {
            api.createPayment(Idempotency.newKey(), orderId, PaymentRequest(channel = "WECHAT", tradeType = "APP"))
        }
        // 支付成功由渠道回调写入订单（沙箱同样走回调），客户端没有 SDK 拉起，只能有限次回查支付单状态。
        var paid = when (payment) {
            is ApiResult.Failure -> return payment
            is ApiResult.Success -> payment.data.status.equals("PAID", ignoreCase = true)
        }
        var attempt = 0
        while (!paid && attempt < paymentPollAttempts.coerceAtLeast(0)) {
            if (attempt > 0 && paymentPollDelayMillis > 0) delay(paymentPollDelayMillis)
            val status = safeApiCall { api.paymentStatus(orderId) }
            if (status !is ApiResult.Success) break
            paid = status.data.status.equals("PAID", ignoreCase = true)
            attempt += 1
        }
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

    override suspend fun cancelOrder(orderId: String, reason: String): ApiResult<CustomerOrder> {
        if (reason.isBlank()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写取消原因"))
        val result = safeApiCall { api.cancelOrder(Idempotency.newKey(), orderId, CancelOrderRequest(reason.trim())) }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                replaceOrder(result.data.order)
                ApiResult.Success(result.data.order)
            }
        }
    }

    override suspend fun rescheduleOrder(
        orderId: String,
        scheduledStartAt: Long,
        scheduledEndAt: Long,
        reason: String,
        hospitalId: String,
    ): ApiResult<CustomerOrder> {
        if (scheduledStartAt <= 0L || scheduledEndAt <= scheduledStartAt) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择正确的服务时间窗口"))
        }
        val result = safeApiCall {
            api.rescheduleOrder(
                Idempotency.newKey(),
                orderId,
                RescheduleRequest(
                    scheduledStartAt = scheduledStartAt,
                    scheduledEndAt = scheduledEndAt,
                    reason = reason.trim(),
                    hospitalId = hospitalId.trim(),
                ),
            )
        }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                replaceOrder(result.data.order)
                ApiResult.Success(result.data.order)
            }
        }
    }

    override suspend fun signContract(orderId: String): ApiResult<Unit> {
        val skuCode = orderById(orderId)?.skuCode ?: _draft.value.skuCode
        val preview = fetchContractPreview(skuCode)
        val code = preview?.templateCode?.takeIf { it.isNotBlank() } ?: defaultContractCode(skuCode)
        val version = preview?.templateVersion?.takeIf { it.isNotBlank() } ?: _compliance.value.contractVersion
        if (code.isBlank() && version.isBlank()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "服务端暂无可签署的服务合同模板，请联系客服"))
        }
        return signContractWith(code, version, orderId)
    }

    override suspend fun raiseObjection(orderId: String): ApiResult<Unit> = notImplemented("订单异议")

    override suspend fun submitReview(orderId: String, stars: Int, tags: List<String>, text: String): ApiResult<CustomerOrder> {
        if (stars !in 1..5) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择 1–5 星评分"))
        val result = safeApiCall { api.submitReview(orderId, ReviewRequest(stars, tags, text)) }
        if (result is ApiResult.Success) replaceOrder(result.data)
        return result
    }

    override suspend fun loadPatientDetail(id: String): ApiResult<Patient> {
        if (id.isBlank()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "缺少被服务人编号"))
        val result = safeApiCall { api.patient(id) }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> ApiResult.Success(result.data.toPatient())
        }
    }

    override suspend fun savePatient(patient: Patient): ApiResult<Unit> {
        val name = patient.name.trim()
        if (name.isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写被服务人姓名"))
        val relationText = patient.relation.trim()
        if (relationText.isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写与你的关系"))
        val hospitalId = resolveHospitalId(patient)
        // 建档必填县区：档案自带的 countyId 优先（详情接口下发），否则沿用报价同源的那一个。
        val fallbackCountyId = when (val resolved = resolveCountyId()) {
            is ApiResult.Failure -> ""
            is ApiResult.Success -> resolved.data
        }
        val targetCountyId = patient.countyId.trim().ifEmpty { fallbackCountyId }
        if (patient.id.isBlank()) {
            if (targetCountyId.isEmpty()) {
                return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "未取到所在县区，请先在「我的」里确认账号县区"))
            }
            if (patient.birthYear <= 0) {
                return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写正确的出生年份"))
            }
            val created = safeApiCall {
                api.createPatient(
                    PatientCreateRequest(
                        name = name,
                        gender = patient.gender,
                        birthYear = patient.birthYear,
                        relationCode = relationCodeOf(relationText),
                        relationLabel = relationText,
                        countyId = targetCountyId,
                        defaultHospitalId = hospitalId,
                        careNote = patient.note.trim(),
                    ),
                )
            }
            if (created is ApiResult.Failure) return created
            loadPatients()
            return ApiResult.Success(Unit)
        }
        val relationCode = relationCodeOf(relationText)
        val patch = PatientUpdateRequest(
            name = name,
            gender = patient.gender.takeIf { it == "女" || it == "男" },
            // 出生年只有在详情里真读到（>0）时才回传，避免把列表推算的年龄写回档案。
            birthYear = patient.birthYear.takeIf { it > 0 },
            countyId = targetCountyId.takeIf { it.isNotEmpty() },
            defaultHospitalId = hospitalId.takeIf { it.isNotEmpty() },
            careNote = patient.note.trim(),
            relationCode = relationCode,
            relationLabel = relationText,
        )
        val updated = safeApiCall { api.updatePatient(patient.id, patch) }
        if (updated is ApiResult.Failure) return updated
        loadPatients()
        return ApiResult.Success(Unit)
    }

    /** Patient 只带医院名称时按目录反查 id；详情已带 id 的直接沿用。 */
    private fun resolveHospitalId(patient: Patient): String {
        patient.defaultHospitalId.trim().let { if (it.isNotEmpty()) return it }
        val name = patient.defaultHospital.trim()
        if (name.isEmpty()) return ""
        return _hospitals.value.firstOrNull { it.name.trim() == name }?.id.orEmpty()
    }

    /**
     * 站内信读的是 notification 模块挂在 /api/v1/app 的四个端点（RegisterApp）：
     * 列表按 id DESC 取一页，未读数另取 unread-count，不由本地列表长度推断。
     */
    override suspend fun loadNotifications(): ApiResult<Unit> {
        val page = safeApiCall { api.notifications(limit = NOTIFICATION_PAGE_LIMIT) }
        val items = when (page) {
            is ApiResult.Failure -> return page
            is ApiResult.Success -> page.data.items
        }
        _notifications.value = items
        val count = safeApiCall { api.notificationUnreadCount() }
        if (count is ApiResult.Success) serverUnreadCount = count.data.unread
        return ApiResult.Success(Unit)
    }

    override suspend fun markNotificationRead(id: String) {
        // 本地先行置位并作废服务端计数；两条 POST 都要 Idempotency-Key（无请求体，幂等指纹取行 id）。
        _notifications.value = _notifications.value.map { if (it.id == id) it.copy(read = true) else it }
        serverUnreadCount = null
        safeApiCall { api.markNotificationRead(Idempotency.newKey(), id) }
    }

    override suspend fun markAllNotificationsRead() {
        _notifications.value = _notifications.value.map { it.copy(read = true) }
        serverUnreadCount = null
        safeApiCall { api.markAllNotificationsRead(Idempotency.newKey()) }
    }

    override suspend fun submitInvoice(request: InvoiceRequest): ApiResult<Unit> = notImplemented("发票申请")

    override suspend fun submitAfterSales(request: AfterSalesRequest): ApiResult<Unit> = notImplemented("售后申请")

    override fun orderById(id: String): CustomerOrder? = _orders.value.firstOrNull { it.id == id }

    override fun activeOrder(): CustomerOrder? = _orders.value.firstOrNull {
        it.status == OrderStatus.IN_SERVICE || it.status == OrderStatus.PENDING_CONFIRM
    }

    override fun patientById(id: String): Patient? = _patients.value.firstOrNull { it.id == id }

    override fun unreadNotificationCount(): Int = serverUnreadCount ?: _notifications.value.count { !it.read }

    private fun replaceOrder(order: CustomerOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }

    /** 用合同预览替换（或补上）id=contract 的那份文书，正文为空时不动已有条目。 */
    private fun upsertContractDoc(preview: ContractPreviewWire) {
        val sections = splitSections(preview.content)
        if (sections.isEmpty()) return
        val doc = ContractDoc(
            id = "contract",
            title = preview.name.ifBlank { "服务合同" },
            version = preview.templateVersion.ifBlank { _compliance.value.contractVersion },
            summary = "",
            sections = sections,
        )
        val rest = _contracts.value.filter { it.id != "contract" }
        _contracts.value = listOf(doc) + rest
    }

    private companion object {
        const val DEFAULT_SKU_CODE = "escort_half"
        const val SIGN_CHANNEL = "customer-android"

        /** 一次拉取的站内信条数：服务端 limit 校验区间 1..100，越界直接 42200。 */
        const val NOTIFICATION_PAGE_LIMIT = 50

        /** 下单前需要留痕同意的文书（授权书随单由服务端生成，不在这里重复记录）。 */
        val CONSENT_DOC_IDS = setOf("risk", "privacy", "contract")
    }
}

/** 服务端 category 的中文展示名；未知取值原样透出，不做猜测归并。 */
internal fun skuCategoryLabel(category: String): String = when (category.trim().uppercase()) {
    "ESCORT" -> "陪同就医"
    "INPATIENT_CARE", "INPATIENT", "CARE" -> "住院陪护"
    "TRANSPORT" -> "合规接送"
    "MEAL" -> "助餐服务"
    else -> category.trim()
}

/** 服务端性别枚举 → 中文；UNKNOWN 返回空串，由页面决定占位文案。 */
internal fun genderLabel(gender: String): String = when (gender.trim().uppercase()) {
    "FEMALE", "F", "女" -> "女"
    "MALE", "M", "男" -> "男"
    else -> ""
}

/** 关系文本 → 服务端 RelationCode；无法归类的落 OTHER_RELATIVE，原样文本作为自定义称谓优先展示。 */
internal fun relationCodeOf(relation: String): String = when (relation.trim()) {
    "父亲", "爸爸", "父" -> "FATHER"
    "母亲", "妈妈", "母" -> "MOTHER"
    "配偶", "妻子", "老公", "丈夫", "爱人", "老婆" -> "SPOUSE"
    "儿子", "女儿", "子女", "孩子" -> "CHILD"
    "岳父", "公公", "配偶父亲" -> "SPOUSE_FATHER"
    "岳母", "婆婆", "配偶母亲" -> "SPOUSE_MOTHER"
    else -> "OTHER_RELATIVE"
}

/** skuCode 含 CARE 时服务端选 CONTRACT_CARE，否则 CONTRACT_ESCORT（见 compliance Preview）。 */
internal fun defaultContractCode(skuCode: String): String =
    if (skuCode.uppercase().contains("CARE")) "CONTRACT_CARE" else "CONTRACT_ESCORT"

/**
 * 模板正文是纯文本，服务端不返回结构化小节：按空行分段，段首若是短标题行就当小节名，
 * 否则用「第 N 段」。文本原样展示，不改写、不补写内容。
 */
internal fun splitSections(content: String): List<ContractSection> {
    val blocks = content.replace("\r\n", "\n").split("\n\n").map { it.trim() }.filter { it.isNotEmpty() }
    return blocks.mapIndexed { index, block ->
        val lines = block.split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        val first = lines.firstOrNull().orEmpty()
        val isHeading = lines.size > 1 && first.length <= 24
        ContractSection(
            heading = if (isHeading) first.trimStart('#', ' ').ifBlank { "第 ${index + 1} 段" } else "第 ${index + 1} 段",
            body = if (isHeading) lines.drop(1).joinToString("\n") else block,
        )
    }
}

/** 按模板编码 / 名称 / 场景判定文书归类，决定它在同意页与合同页的位置；判不出的用编码作 id。 */
internal fun classifyTemplate(tpl: ConsentTemplateWire): String {
    val hay = "${tpl.code} ${tpl.scene}".uppercase()
    val name = tpl.name
    return when {
        "RISK" in hay || "风险" in name || "应急" in name -> "risk"
        "PRIVACY" in hay || "隐私" in name || "敏感" in name -> "privacy"
        "AUTHORIZ" in hay || "授权" in name -> "auth"
        "CONTRACT" in hay || "合同" in name -> "contract"
        else -> tpl.code.ifBlank { name }
    }
}

private fun ConsentTemplateWire.toContractDoc(): ContractDoc? {
    if (code.isBlank()) return null
    val sections = splitSections(content)
    if (sections.isEmpty()) return null
    return ContractDoc(
        id = classifyTemplate(this),
        title = name.ifBlank { code },
        version = version,
        summary = "",
        sections = sections,
    )
}

private fun CatalogSkuWire.toServiceSku(): ServiceSku = ServiceSku(
    code = skuCode,
    name = skuName.ifBlank { skuCode },
    categoryLabel = skuCategoryLabel(category),
    // 服务端目录不含卖点短描述（complianceTips 是固定合规提示），留空由页面省略该行。
    shortDesc = "",
    priceCents = priceCents,
    priceSuffix = unit.takeIf { it.isNotBlank() }?.let { "/ $it" }.orEmpty(),
    includes = included.joinToString("、"),
    excludes = excluded.joinToString("、"),
    unitLabel = unit.ifBlank { "次" },
)

private fun PatientCardWire.toPatient(): Patient = Patient(
    id = id,
    // 列表只有脱敏姓名，编辑页要先读详情再回填，避免把「李**」写回档案。
    name = nameMasked,
    relation = relationText.ifBlank { relationLabel },
    relationCode = relationCode,
    gender = genderLabel(gender),
    birthYear = 0,
    age = age,
    countyName = countyName,
    isDefault = isDefault,
    myRole = myRole,
    sharedMemberCount = sharedMemberCount,
)

private fun PatientDetailResult.toPatient(): Patient {
    val p = patient
    val relationText = p.relation.relationText.ifBlank { relation.relationText }
        .ifBlank { p.relation.relationLabel.ifBlank { relation.relationLabel } }
    return Patient(
        id = p.id,
        name = p.name.ifBlank { p.nameMasked },
        relation = relationText,
        relationCode = p.relation.relationCode.ifBlank { relation.relationCode },
        gender = genderLabel(p.gender),
        birthYear = p.birthYear,
        age = p.age,
        countyId = p.countyId,
        countyName = p.countyName,
        defaultHospitalId = p.defaultHospitalId,
        note = p.careNote,
        idCardMasked = p.sensitiveMasked.idCardMasked.ifBlank { sensitiveMasked.idCardMasked },
        // 服务端没有「按患者读授权态」的端点（授权书按单签署），保持 null=未知。
        authorized = null,
        isDefault = p.isDefault,
        myRole = p.myRole,
    )
}
