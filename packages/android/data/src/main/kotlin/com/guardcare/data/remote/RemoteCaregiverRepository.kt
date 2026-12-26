package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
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
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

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

    override fun refreshOffers() = Unit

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

    override suspend fun addPhoto(orderId: String, label: String): ApiResult<CaregiverTask> =
        notImplemented("记录照片上传")

    override suspend fun updateTaskNote(orderId: String, note: String) {
        val task = taskById(orderId) ?: return
        replaceTask(task.copy(note = note))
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

    override suspend fun updateCredential(type: String, note: String): ApiResult<String> {
        val result = safeApiCall { api.updateCredential(CredentialUpdateRequest(type, note)) }
        return when (result) {
            is ApiResult.Success -> ApiResult.Success(result.data.message.ifBlank { "已提交更新" })
            is ApiResult.Failure -> result
        }
    }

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
        _tasks.value = _tasks.value.map { if (it.id == task.id) task else it }
    }
}
