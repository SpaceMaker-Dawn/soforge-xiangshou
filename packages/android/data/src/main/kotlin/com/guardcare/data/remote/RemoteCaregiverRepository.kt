package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMask
import com.guardcare.core.Idempotency
import com.guardcare.core.safeApiCall
import com.guardcare.data.model.AuthSession
import com.guardcare.data.model.CaregiverProfile
import com.guardcare.data.model.CaregiverSchedule
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CheckinRequest
import com.guardcare.data.model.Credential
import com.guardcare.data.model.CredentialUpdateRequest
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.HandoverRequest
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.LocationPoint
import com.guardcare.data.model.Offer
import com.guardcare.data.model.RefreshRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * 预签名直传专用客户端：必须与 [com.guardcare.core.GuardApiClient] 分开建。
 * uploadUrl 指向 RustFS 私有桶（签名已在 URL 查询串里），既不能带 API 的 Authorization /
 * X-Request-Id 头（GuardHeaderInterceptor 会加，桶侧按签名头校验会拒），也不能拼到 clients.apiBaseUrl 后。
 */
private val presignUploadClient: OkHttpClient by lazy {
    OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()
}

/** 远程模式接单端仓库：覆盖 docs/API契约与接口清单.md §2.6 已登记的 /caregiver/ 接口。 */
class RemoteCaregiverRepository(
    private val api: CaregiverApi,
    private val tokens: InMemoryTokenProvider,
) : CaregiverRepository {
    private val _profile = MutableStateFlow<CaregiverProfile?>(null)
    private val _eligibility = MutableStateFlow<Eligibility?>(null)
    private val _offers = MutableStateFlow<List<Offer>>(emptyList())
    private val _tasks = MutableStateFlow<List<CaregiverTask>>(emptyList())
    private val _earnings = MutableStateFlow<List<EarningItem>>(emptyList())
    private val _credentials = MutableStateFlow<List<Credential>>(emptyList())
    private val _schedule = MutableStateFlow<CaregiverSchedule?>(null)
    private val _incidents = MutableStateFlow<List<IncidentTicket>>(emptyList())

    init {
        tokens.onExpired = { _profile.value = null }
    }

    override val profile: StateFlow<CaregiverProfile?> = _profile.asStateFlow()
    override val eligibility: StateFlow<Eligibility?> = _eligibility.asStateFlow()
    override val offers: StateFlow<List<Offer>> = _offers.asStateFlow()
    override val tasks: StateFlow<List<CaregiverTask>> = _tasks.asStateFlow()
    override val earnings: StateFlow<List<EarningItem>> = _earnings.asStateFlow()
    override val credentials: StateFlow<List<Credential>> = _credentials.asStateFlow()
    override val schedule: StateFlow<CaregiverSchedule?> = _schedule.asStateFlow()
    override val incidents: StateFlow<List<IncidentTicket>> = _incidents.asStateFlow()

    override suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult> =
        safeApiCall { api.sendSmsCode(SendSmsRequest(GuardMask.normalizePhone(phone))) }

    override suspend fun loginBySms(phone: String, code: String): ApiResult<CaregiverProfile> {
        val session = safeApiCall { api.verifySms(SmsVerifyRequest(GuardMask.normalizePhone(phone), code.trim())) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data, phone)
        }
    }

    /**
     * 会话落地统一收口：存令牌 → 用登录输入的脱敏号占位 → refreshAll（第一步即 GET /caregiver/me，
     * ISS-07 之后档案字段全部来自服务端）。档案读不到时会话仍然有效，姓名/评分留空由页面显示
     * 「未读取」，不再编一个「陪护员」顶上去。
     */
    private suspend fun completeLogin(session: AuthSession, loginPhone: String): ApiResult<CaregiverProfile> {
        tokens.save(session)
        val masked = GuardMask.phone(GuardMask.normalizePhone(loginPhone))
        val placeholder = CaregiverProfile(id = "", name = "", phoneMasked = masked, registeredPhoneMasked = masked)
        _profile.value = placeholder
        refreshAll()
        return ApiResult.Success(_profile.value ?: placeholder)
    }

    /** 登录后/进入首页的尽力装载：任一失败只让对应列表保持原状，不推翻已建立的会话。 */
    private suspend fun refreshAll() {
        (safeApiCall { api.me() } as? ApiResult.Success)?.let { fresh ->
            // /caregiver/me 不下发登录号，registeredPhoneMasked 沿用端侧从登录输入推导的值。
            _profile.value = fresh.data.copy(
                registeredPhoneMasked = fresh.data.registeredPhoneMasked.ifBlank {
                    _profile.value?.registeredPhoneMasked.orEmpty()
                },
            )
        }
        (safeApiCall { api.eligibility() } as? ApiResult.Success)?.let { _eligibility.value = it.data }
        (safeApiCall { api.offers() } as? ApiResult.Success)?.let { _offers.value = it.data }
        (safeApiCall { api.orders() } as? ApiResult.Success)?.let { _tasks.value = it.data.items }
        (safeApiCall { api.earnings() } as? ApiResult.Success)?.let { _earnings.value = it.data }
        (safeApiCall { api.credentials() } as? ApiResult.Success)?.let { _credentials.value = it.data }
    }

    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CaregiverProfile> {
        val normalized = GuardMask.normalizePhone(phone)
        if (password.isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入密码"))
        val session = safeApiCall { api.passwordLogin(PasswordLoginRequest(normalized, password)) }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data, normalized)
        }
    }

    /** 激活即登录：服务端在 PENDING_ACTIVATION→ACTIVE 的同一事务里发会话，无需再走一次短信校验。 */
    override suspend fun activateAccount(phone: String, code: String, password: String): ApiResult<CaregiverProfile> {
        val normalized = GuardMask.normalizePhone(phone)
        val passwordError = Validators.serverPasswordError(password)
        if (passwordError != null) return ApiResult.Failure(ApiException(ErrorCodes.PASSWORD_RULE, passwordError))
        val session = safeApiCall {
            api.activate(CaregiverActivateRequest(normalized, code.trim(), password))
        }
        return when (session) {
            is ApiResult.Failure -> session
            is ApiResult.Success -> completeLogin(session.data, normalized)
        }
    }

    /**
     * 找回密码：服务端入参字段叫 password（不是委托人端的 newPassword），
     * 成功后该账号全部刷新令牌会话族被撤销，需要重新登录。
     */
    override suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit> {
        val passwordError = Validators.serverPasswordError(newPassword)
        if (passwordError != null) return ApiResult.Failure(ApiException(ErrorCodes.PASSWORD_RULE, passwordError))
        if (code.trim().isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入验证码"))
        val result = safeApiCall {
            api.passwordReset(CaregiverResetRequest(GuardMask.normalizePhone(phone), code.trim(), newPassword))
        }
        return when (result) {
            is ApiResult.Failure -> result
            // 改密已撤销服务端会话，本地令牌同步清掉，避免带着失效刷新令牌继续请求。
            is ApiResult.Success -> {
                tokens.clear()
                _profile.value = null
                ApiResult.Success(Unit)
            }
        }
    }

    /** 退出登录：先请服务端撤销刷新令牌（revokeAll=true 撤该账号全部会话），再清本地状态。 */
    override suspend fun logout() {
        val refresh = tokens.refreshToken().orEmpty()
        safeApiCall { api.logout(CaregiverLogoutRequest(refreshToken = refresh, revokeAll = true)) }
        tokens.clear()
        _profile.value = null
        _offers.value = emptyList()
        _tasks.value = emptyList()
        _earnings.value = emptyList()
        _credentials.value = emptyList()
        _eligibility.value = null
        _incidents.value = emptyList()
    }

    override suspend fun acceptOffer(offerId: String): ApiResult<CaregiverTask> {
        val result = safeApiCall { api.acceptOffer(offerId) }
        if (result is ApiResult.Success) {
            _offers.value = _offers.value.filterNot { it.id == offerId }
            _tasks.value = listOf(result.data) + _tasks.value
        }
        return result
    }

    override suspend fun rejectOffer(offerId: String, reason: String): ApiResult<Unit> {
        if (reason.trim().isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写拒单原因"))
        val result = safeApiCall { api.rejectOffer(offerId, RejectOfferRequest(reason.trim())) }
        if (result is ApiResult.Success) _offers.value = _offers.value.filterNot { it.id == offerId }
        return when (result) {
            is ApiResult.Success -> ApiResult.Success(Unit)
            is ApiResult.Failure -> result
        }
    }

    override suspend fun refreshOffers(): ApiResult<Unit> {
        val result = safeApiCall { api.offers() }
        return when (result) {
            is ApiResult.Success -> {
                _offers.value = result.data
                ApiResult.Success(Unit)
            }
            is ApiResult.Failure -> result
        }
    }

    override suspend fun checkin(orderId: String, distanceM: Int): ApiResult<CaregiverTask> {
        val result = safeApiCall { api.checkin(orderId, CheckinRequest(orderId = orderId, distanceM = distanceM)) }
        if (result is ApiResult.Success) replaceTask(result.data)
        return result
    }

    override suspend fun toggleTaskItem(orderId: String, taskId: String): ApiResult<CaregiverTask> {
        val task = taskById(orderId) ?: return ApiResult.Failure(ApiException(ErrorCodes.NOT_FOUND, "任务不存在或已刷新"))
        val item = task.tasks.firstOrNull { it.id == taskId } ?: return ApiResult.Failure(ApiException(ErrorCodes.NOT_FOUND))
        val result = safeApiCall { api.updateTaskItem(orderId, taskId, TaskItemUpdateRequest(done = !item.done)) }
        if (result is ApiResult.Success) replaceTask(result.data)
        return result
    }

    /**
     * 记录照片上传仍是占位，服务端还没开放这条链路：
     * `POST caregiver/files/presign` 目前只认 `CAREGIVER_CREDENTIAL` 用途（file_service.go 的
     * objectKeyPrefix 白名单），服务记录照片没有可用 purpose；并且 checkin 与 tasks 两条路由对非空
     * `photoFileId` 一律回 42200「照片上传将在文件切片开放」（caregiver_fulfillment.go
     * rejectUnsupportedPhotos），事故建单入参 IncidentInput 更是没有照片字段——根因是
     * service_records / incidents 表还没有 photos 列，由后续迁移负责。行为保持不变，勿在此伪造照片。
     */
    override suspend fun addPhoto(orderId: String, label: String): ApiResult<CaregiverTask> =
        notImplemented("记录照片上传")

    /**
     * 整单服务备注走独立写口 `POST caregiver/orders/{id}/records/note`（ISS-15 已落码）：
     * 服务端按全量覆盖写 `service_records.note`（空串＝清空，上限 500 字），签到后即可用，
     * 且状态窗口比 `tasks/:taskId` 更宽（IN_SERVICE 与 PENDING_CONFIRM 都允许）。
     */
    override suspend fun updateTaskNote(orderId: String, note: String): ApiResult<CaregiverTask> {
        val trimmed = note.trim()
        if (trimmed.length > SERVICE_NOTE_MAX_CHARS) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "服务备注最多 $SERVICE_NOTE_MAX_CHARS 字"))
        }
        val result = safeApiCall { api.updateServiceNote(orderId, ServiceNoteRequest(trimmed)) }
        if (result is ApiResult.Success) replaceTask(result.data)
        return result
    }

    override suspend fun submitHandover(orderId: String, note: String, notifyWay: String): ApiResult<CaregiverTask> {
        if (note.trim().length < 5) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写给家属的交接说明"))
        val result = safeApiCall {
            api.submitHandover(Idempotency.newKey(), orderId, HandoverRequest(orderId, note.trim(), notifyWay))
        }
        if (result is ApiResult.Success) replaceTask(result.data)
        return result
    }

    override suspend fun reportIncident(request: IncidentRequest): ApiResult<IncidentTicket> {
        if (request.description.trim().length < 5) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请写清时间、地点、现状与已做的处理"))
        }
        val result = safeApiCall { api.reportIncident(request.orderId, request) }
        if (result is ApiResult.Success) _incidents.value = listOf(result.data) + _incidents.value
        return result
    }

    override suspend fun submitLocations(orderId: String, points: List<LocationPoint>): ApiResult<Int> {
        val result = safeApiCall { api.submitLocations(orderId, LocationBatchRequest(points)) }
        return when (result) {
            is ApiResult.Success -> ApiResult.Success(points.size)
            is ApiResult.Failure -> result
        }
    }

    /**
     * 资质提交必须带照片：presign → PUT 原图 → complete → POST caregiver/credentials。
     * 服务端（credentials.go Submit）对空 fileId 直接 42200「请先上传资质照片再提交」，
     * 且只接受自己核验为 ACTIVE 的文件行；审核结论（verified/有效期）只能由县站在后台写入。
     *
     * 调用方需要补的输入：photoBytes = 资质照片原始字节（相机或相册解码后的原件，服务端上限取
     * config `storage.maxImageBytes`，当前 20MB；HEIC 可直接透传，桶存原始字节），
     * contentType = 该字节的 MIME（image/jpeg|jpg|png|webp|heic|heif 之一，须与实际一致，
     * 不一致 complete 会把文件判为 REJECTED）。MineScreens 的更新弹窗目前只有类型 + 说明两个输入，
     * 还没接相机/选图，所以 photoBytes 传 null 时按校验失败本地返回，不去打一个必然被拒的写接口。
     */
    override suspend fun updateCredential(
        type: String,
        note: String,
        photoBytes: ByteArray?,
        contentType: String,
    ): ApiResult<String> {
        val bytes = photoBytes ?: return ApiResult.Failure(
            ApiException(ErrorCodes.VALIDATION, "请先上传资质照片（接单端尚未接入拍照/选图，暂无法提交）"),
        )
        val uploaded = uploadCredentialPhoto(bytes, contentType)
        val fileId = when (uploaded) {
            is ApiResult.Success -> uploaded.data
            is ApiResult.Failure -> return uploaded
        }
        val result = safeApiCall { api.updateCredential(CredentialUpdateRequest(type, note, fileId)) }
        if (result is ApiResult.Success) {
            // 提交后进入待审核：列表以服务端为准重新拉一次，不在本地伪造核验状态。
            (safeApiCall { api.credentials() } as? ApiResult.Success)?.let { _credentials.value = it.data }
        }
        return when (result) {
            is ApiResult.Success -> ApiResult.Success(result.data.message.ifBlank { "已提交更新" })
            is ApiResult.Failure -> result
        }
    }

    /** 照片三段式上传：presign → 直传 PUT → complete，成功返回服务端已核验为 ACTIVE 的 fileId。 */
    private suspend fun uploadCredentialPhoto(bytes: ByteArray, contentType: String): ApiResult<String> {
        if (bytes.isEmpty()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "照片内容为空，请重新拍摄或选择"))
        }
        val declaredType = contentType.trim().lowercase().ifBlank { "image/jpeg" }
        val presign = safeApiCall {
            api.presignUpload(PresignUploadRequest(CAREGIVER_CREDENTIAL_PURPOSE, declaredType, bytes.size.toLong()))
        }
        val target = when (presign) {
            is ApiResult.Success -> presign.data
            is ApiResult.Failure -> return presign
        }
        if (target.fileId.isBlank() || target.uploadUrl.isBlank()) {
            return ApiResult.Failure(ApiException(ErrorCodes.INVALID_RESPONSE, "未取到上传地址，请稍后重试"))
        }
        // 桶侧按申请时登记的 Content-Type 复核，优先用服务端回传的 requiredContentType。
        val put = putBytesToPresignedUrl(target.uploadUrl, target.requiredContentType.ifBlank { declaredType }, bytes)
        if (put is ApiResult.Failure) return put
        val complete = safeApiCall {
            api.completeUpload(CompleteUploadRequest(target.fileId, bytes.size.toLong()))
        }
        return when (complete) {
            is ApiResult.Failure -> complete
            is ApiResult.Success -> if (!complete.data.verified || complete.data.status != "ACTIVE") {
                ApiResult.Failure(ApiException(ErrorCodes.CONFLICT, "资质照片未通过服务端核验，请重新上传"))
            } else {
                ApiResult.Success(complete.data.fileId.ifBlank { target.fileId })
            }
        }
    }

    /** 直传原始字节：不带任何 API 头，非 2xx 与 IO 异常都按网络失败返回。 */
    private suspend fun putBytesToPresignedUrl(
        uploadUrl: String,
        contentType: String,
        bytes: ByteArray,
    ): ApiResult<Unit> = withContext(Dispatchers.IO) {
        val request = Request.Builder()
            .url(uploadUrl)
            .put(bytes.toRequestBody(contentType.toMediaType()))
            .build()
        try {
            presignUploadClient.newCall(request).execute().use { response ->
                if (!response.isSuccessful) {
                    return@withContext ApiResult.Failure(
                        ApiException(ErrorCodes.NETWORK, "照片上传失败（存储返回 ${response.code}），请重试"),
                    )
                }
                ApiResult.Success(Unit)
            }
        } catch (e: IOException) {
            ApiResult.Failure(ApiException(ErrorCodes.NETWORK, ErrorMessages.messageFor(ErrorCodes.NETWORK)))
        }
    }

    /**
     * 排班只写本地：现 `HEAD`（`c1198d1`）的入库态里 `internal/modules/caregiver/` 没有 GET/POST /caregiver/schedule
     * 的 handler、service 或仓储（`migrations/` 入库面只有 `000001_init`，`caregiver_availability` 只出现在文档与
     * 未跟踪的 `000026` 工作区文件里），《API契约与接口清单》记的「B14 已落码」
     * 在入库态不成立，已按文档漂移登记。工作区另有并发批次正在写这一片（未跟踪的 `application/schedule.go`、
     * `infrastructure/schedule_repo.go` 与 handler 里的两条路由注册）；契约未入库前端侧不发请求，
     * 待其合入后把本方法切到 POST /caregiver/schedule。
     */
    override suspend fun saveSchedule(schedule: CaregiverSchedule): ApiResult<Unit> {
        _schedule.value = schedule
        return ApiResult.Success(Unit)
    }

    override fun activeTask(): CaregiverTask? = _tasks.value.firstOrNull {
        !it.history && it.status in setOf("ACCEPTED", "EN_ROUTE", "IN_SERVICE", "PENDING_CONFIRM")
    }

    override fun taskById(id: String): CaregiverTask? = _tasks.value.firstOrNull { it.id == id }

    override fun offerById(id: String): Offer? = _offers.value.firstOrNull { it.id == id }

    override fun credentialByType(type: String): Credential? = _credentials.value.firstOrNull { it.type == type }

    override fun earningById(id: String): EarningItem? = _earnings.value.firstOrNull { it.id == id }

    private companion object {
        /** 服务端 maxFulfillmentNoteRunes = 500（caregiver_fulfillment.go），端侧同上限先拦一次。 */
        const val SERVICE_NOTE_MAX_CHARS = 500
    }

    private fun replaceTask(task: CaregiverTask) {
        val known = _tasks.value.any { it.id == task.id }
        _tasks.value = if (known) {
            _tasks.value.map { if (it.id == task.id) task else it }
        } else {
            listOf(task) + _tasks.value
        }
    }
}
