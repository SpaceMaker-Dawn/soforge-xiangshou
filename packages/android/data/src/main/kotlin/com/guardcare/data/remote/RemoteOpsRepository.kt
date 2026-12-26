package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.GuardTime
import com.guardcare.core.safeApiCall
import com.guardcare.data.demo.DemoSupport
import com.guardcare.data.model.OpsAssignRequest
import com.guardcare.data.model.OpsCandidate
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsForceCompleteRequest
import com.guardcare.data.model.OpsForgotResetRequest
import com.guardcare.data.model.OpsForgotSendRequest
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyRequest
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsIncidentRequest
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsLoginRequest
import com.guardcare.data.model.OpsLoginResult
import com.guardcare.data.model.OpsMessage
import com.guardcare.data.model.OpsMfaVerifyRequest
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsOverview
import com.guardcare.data.model.OpsProfile
import com.guardcare.data.model.OpsReassignRequest
import com.guardcare.data.policy.OpsEligibility
import com.guardcare.data.repository.OpsRepository
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 远程模式运营端仓库：走 /api/v1/admin/ 真实接口（与 admin-web 同一套 Casbin 角色与 JWT aud=admin）。 */
class RemoteOpsRepository(
    private val api: OpsApi,
    private val tokens: InMemoryTokenProvider,
    private val now: () -> Long = { System.currentTimeMillis() },
) : OpsRepository {
    private val _profile = MutableStateFlow<OpsProfile?>(null)
    private val _orders = MutableStateFlow<List<OpsOrder>>(emptyList())
    private val _messages = MutableStateFlow<List<OpsMessage>>(emptyList())
    private val _overview = MutableStateFlow<OpsOverview?>(null)
    private val _caregivers = MutableStateFlow<List<OpsCaregiver>>(emptyList())
    private val _dutyOn = MutableStateFlow(true)
    private val _lastTicket = MutableStateFlow<OpsIncidentTicket?>(null)

    init {
        tokens.onExpired = { _profile.value = null }
    }

    override val profile: StateFlow<OpsProfile?> = _profile.asStateFlow()
    override val orders: StateFlow<List<OpsOrder>> = _orders.asStateFlow()
    override val messages: StateFlow<List<OpsMessage>> = _messages.asStateFlow()
    override val overview: StateFlow<OpsOverview?> = _overview.asStateFlow()
    override val caregivers: StateFlow<List<OpsCaregiver>> = _caregivers.asStateFlow()
    override val dutyOn: StateFlow<Boolean> = _dutyOn.asStateFlow()
    override val lastTicket: StateFlow<OpsIncidentTicket?> = _lastTicket.asStateFlow()
    override val requiresCaptcha: Boolean = true

    override suspend fun fetchCaptcha(): ApiResult<OpsCaptcha> = safeApiCall { api.captcha() }

    override suspend fun login(username: String, password: String, captchaId: String, captchaCode: String): ApiResult<OpsLoginResult> {
        if (username.isBlank() || password.isBlank()) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入账号与登录密码"))
        }
        return safeApiCall { api.login(OpsLoginRequest(username.trim(), password, captchaId, captchaCode.trim())) }
    }

    override suspend fun verifyMfa(mfaToken: String, code: String): ApiResult<OpsProfile> {
        if (!Regex("^\\d{6}$").matches(code.trim())) {
            return ApiResult.Failure(ApiException(20005, "动态验证码错误"))
        }
        val result = safeApiCall { api.verifyMfa(OpsMfaVerifyRequest(mfaToken, code.trim())) }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                val session = result.data
                tokens.save(session.accessToken, session.refreshToken)
                val user = session.user.copy(
                    avatarText = session.user.name.take(1),
                    countyName = session.user.countyName.ifBlank { "青禾县" },
                )
                _profile.value = user
                refresh()
                ApiResult.Success(user)
            }
        }
    }

    override suspend fun forgotSend(username: String): ApiResult<OpsForgotSendResult> {
        if (username.isBlank()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入账号或工号"))
        return safeApiCall { api.forgotSend(OpsForgotSendRequest(username.trim())) }
    }

    override suspend fun forgotVerify(username: String, code: String): ApiResult<OpsForgotVerifyResult> {
        if (username.isBlank()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入账号或工号"))
        if (!Regex("^\\d{6}$").matches(code.trim())) {
            return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入 6 位短信验证码"))
        }
        return safeApiCall { api.forgotVerify(OpsForgotVerifyRequest(username.trim(), code.trim())) }
    }

    override suspend fun forgotReset(resetToken: String, newPassword: String): ApiResult<Unit> {
        val result = safeApiCall { api.forgotReset(OpsForgotResetRequest(resetToken, newPassword)) }
        return when (result) {
            is ApiResult.Success -> ApiResult.Success(Unit)
            is ApiResult.Failure -> result
        }
    }

    override suspend fun refresh(): ApiResult<Unit> {
        var firstError: ApiException? = null
        when (val r = safeApiCall { api.overview() }) {
            is ApiResult.Success -> _overview.value = r.data
            is ApiResult.Failure -> firstError = r.error
        }
        when (val r = safeApiCall { api.orders(limit = 100) }) {
            is ApiResult.Success -> _orders.value = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.caregivers(limit = 100) }) {
            is ApiResult.Success -> _caregivers.value = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        return if (firstError != null) ApiResult.Failure(firstError) else ApiResult.Success(Unit)
    }

    override suspend fun loadOrderDetail(orderId: String): ApiResult<OpsOrder> {
        val detail = safeApiCall { api.order(orderId) }
        if (detail is ApiResult.Failure) return detail
        val order = (detail as ApiResult.Success).data
        val merged = if (order.statusLogs.isEmpty()) {
            val logs = safeApiCall { api.statusLogs(orderId) }
            if (logs is ApiResult.Success) order.copy(statusLogs = logs.data.items) else order
        } else {
            order
        }
        replaceOrder(merged)
        return ApiResult.Success(merged)
    }

    override suspend fun assignOrder(orderId: String, caregiverId: String, reason: String, reassign: Boolean): ApiResult<OpsOrder> {
        if (caregiverId.isBlank()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请选择一位可派单的陪护员"))
        if (reason.trim().isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写指派原因"))
        val result = if (reassign) {
            safeApiCall { api.reassign(orderId, OpsReassignRequest(caregiverId, reason.trim())) }
        } else {
            safeApiCall { api.assign(orderId, OpsAssignRequest(caregiverId, reason.trim())) }
        }
        if (result is ApiResult.Success) {
            replaceOrder(result.data)
            refresh()
        }
        return result
    }

    override suspend fun forceComplete(orderId: String, reason: String): ApiResult<OpsOrder> {
        if (reason.trim().isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请填写强制完成原因"))
        val result = safeApiCall { api.forceComplete(orderId, OpsForceCompleteRequest(reason.trim(), true)) }
        if (result is ApiResult.Success) {
            replaceOrder(result.data)
            refresh()
        }
        return result
    }

    override suspend fun reportIncident(orderId: String, type: String, level: String, description: String): ApiResult<OpsIncidentTicket> {
        if (description.trim().length < 5) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请写清时间、经过与现状"))
        val result = safeApiCall { api.reportIncident(orderId, OpsIncidentRequest(type, level, description.trim())) }
        if (result is ApiResult.Success) {
            _lastTicket.value = result.data
            val t = now()
            _messages.value = listOf(
                OpsMessage(
                    id = DemoSupport.newUlid(t),
                    title = "事故工单 ${result.data.id} 已建立",
                    body = "${result.data.orderNo} · $type · $level；已冻结本单应得并通知值班负责人。",
                    timeLabel = GuardTime.formatClock(t),
                    unread = true,
                    tone = "red",
                    target = result.data.orderNo,
                ),
            ) + _messages.value
        }
        return result
    }

    override suspend fun setDuty(on: Boolean) {
        _dutyOn.value = on
    }

    override fun markMessageRead(id: String) {
        _messages.value = _messages.value.map { if (it.id == id) it.copy(unread = false) else it }
    }

    override fun markAllMessagesRead() {
        _messages.value = _messages.value.map { it.copy(unread = false) }
    }

    override fun logout() {
        tokens.clear()
        _profile.value = null
        _orders.value = emptyList()
        _overview.value = null
        _caregivers.value = emptyList()
    }

    override fun orderById(id: String): OpsOrder? = _orders.value.firstOrNull { it.id == id }

    override fun candidatesFor(order: OpsOrder): List<OpsCandidate> =
        OpsEligibility.candidates(order, _caregivers.value, now())

    override fun unreadMessageCount(): Int = _messages.value.count { it.unread }

    private fun replaceOrder(order: OpsOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }
}
