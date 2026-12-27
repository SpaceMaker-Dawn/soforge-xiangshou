package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMask
import com.guardcare.core.Idempotency
import com.guardcare.core.safeApiCall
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
            is ApiResult.Success -> {
                tokens.save(session.data)
                refreshAll()
                val base = CaregiverProfile(
                    id = "",
                    name = "陪护员",
                    phoneMasked = GuardMask.phone(phone),
                    registeredPhoneMasked = GuardMask.phone(phone),
                )
                _profile.value = base
                ApiResult.Success(base)
            }
        }
    }

    private suspend fun refreshAll() {
        (safeApiCall { api.eligibility() } as? ApiResult.Success)?.let { _eligibility.value = it.data }
        (safeApiCall { api.offers() } as? ApiResult.Success)?.let { _offers.value = it.data }
        (safeApiCall { api.orders() } as? ApiResult.Success)?.let { _tasks.value = it.data.items }
        (safeApiCall { api.earnings() } as? ApiResult.Success)?.let { _earnings.value = it.data }
        (safeApiCall { api.credentials() } as? ApiResult.Success)?.let { _credentials.value = it.data }
    }

    /** 接单端密码面三端点（password/login|activate|password/reset）后端尚未实现（PRE-17），保留占位提示。 */
    override suspend fun loginByPassword(phone: String, password: String): ApiResult<CaregiverProfile> =
        notImplemented("接单端密码登录")

    override suspend fun activateAccount(phone: String, code: String, password: String): ApiResult<CaregiverProfile> =
        notImplemented("接单端激活账号")

    override suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit> =
        notImplemented("接单端找回密码")

    override fun logout() {
        tokens.clear()
        _profile.value = null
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
        val task = taskById(orderId) ?: return ApiResult.Failure(ApiException(ErrorCodes.ORDER_NOT_FOUND))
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
     * 服务备注落到整单 `service_records.note`，但服务端唯一写入口是
     * `POST caregiver/orders/{id}/tasks/{taskId}`（note 非空覆盖、缺省不覆盖；taskId 必须是清单内一项）。
     * 这里取清单首项作为写入口并原样带回它的 done 状态，其余清单状态由服务端返回后覆盖本地。
     */
    override suspend fun updateTaskNote(orderId: String, note: String): ApiResult<CaregiverTask> {
        val task = taskById(orderId) ?: when (val detail = safeApiCall { api.order(orderId) }) {
            is ApiResult.Success -> detail.data
            is ApiResult.Failure -> return detail
        }
        val item = task.tasks.firstOrNull()
            ?: return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请先完成到院签到并生成任务清单"))
        val result = safeApiCall {
            api.updateTaskItem(orderId, item.id, TaskItemUpdateRequest(done = item.done, note = note.trim()))
        }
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

    /** 排班只写本地：/caregiver 下没有排班接口，库表也未建（docs 未登记该切片），保持演示态不落库。 */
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

    private fun replaceTask(task: CaregiverTask) {
        val known = _tasks.value.any { it.id == task.id }
        _tasks.value = if (known) {
            _tasks.value.map { if (it.id == task.id) task else it }
        } else {
            listOf(task) + _tasks.value
        }
    }
}
