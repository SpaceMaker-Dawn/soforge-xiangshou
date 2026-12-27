package com.guardcare.data.remote

import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.core.safeApiCall
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OpsAssignRequest
import com.guardcare.data.model.OpsCandidate
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsChangePasswordRequest
import com.guardcare.data.model.OpsChangePasswordResult
import com.guardcare.data.model.OpsExpiringItem
import com.guardcare.data.model.OpsForceCompleteRequest
import com.guardcare.data.model.OpsForgotResetRequest
import com.guardcare.data.model.OpsForgotSendRequest
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyRequest
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsIncidentItem
import com.guardcare.data.model.OpsIncidentRequest
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsLoginRequest
import com.guardcare.data.model.OpsLoginResult
import com.guardcare.data.model.OpsLogoutRequest
import com.guardcare.data.model.OpsMessage
import com.guardcare.data.model.OpsMfaVerifyRequest
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsOverview
import com.guardcare.data.model.OpsProfile
import com.guardcare.data.model.OpsReassignRequest
import com.guardcare.data.model.OpsRefundItem
import com.guardcare.data.policy.OpsEligibility
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.SlaRules
import com.guardcare.data.repository.OpsRepository
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 远程模式运营端仓库：走 /api/v1/admin/ 真实接口（与 admin-web 同一套 Casbin 角色与 JWT aud=admin）。
 *
 * 消息中心没有服务端接口（docs/API接口覆盖盘点：通知类端点未开放），因此值班消息一律由已开放的
 * 只读列表现场推导：待派超时 / 待家属确认来自 GET /admin/orders，事故进展来自 GET /admin/incidents，
 * 证照到期来自 GET /admin/compliance/expiring，退款进展来自 GET /admin/refunds。
 * 消息 id 取「来源:主键」的稳定形制，本地已读态据此在刷新后仍然成立。
 */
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

    /** 本地已读集合：服务端无通知已读接口，退出登录后随 clearAll 一并清空。 */
    private val readIds = mutableSetOf<String>()
    /** countyId -> countyName，来自公开的 GET /meta/config（UserDTO 只有 countyId）。 */
    private val countyNames = mutableMapOf<String, String>()
    private var incidents: List<OpsIncidentItem> = emptyList()
    private var expiring: List<OpsExpiringItem> = emptyList()
    private var refunds: List<OpsRefundItem> = emptyList()

    init {
        tokens.onExpired = {
            _profile.value = null
            clearAll()
        }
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
            return ApiResult.Failure(ApiException(ErrorCodes.MFA_CODE_INVALID, "动态验证码错误"))
        }
        val result = safeApiCall { api.verifyMfa(OpsMfaVerifyRequest(mfaToken, code.trim())) }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                val session = result.data
                tokens.save(session.accessToken, session.refreshToken)
                loadCountyNames()
                val user = resolveCounty(session.user)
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

    /**
     * 改密走 POST /admin/auth/password/change：原密码错误 20001、策略不符 20010、
     * 15 分钟内错 5 次原密码 42900，都由服务端判定；端侧只按同规则预校验新密码与「新旧相同」，
     * 省一次必然被拒的往返（原密码我们手上就有，无需服务端才知道相同）。
     */
    override suspend fun changePassword(oldPassword: String, newPassword: String): ApiResult<Unit> {
        if (oldPassword.isEmpty()) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请输入原密码"))
        Validators.serverPasswordError(newPassword)?.let {
            return ApiResult.Failure(ApiException(ErrorCodes.PASSWORD_RULE, it))
        }
        if (oldPassword == newPassword) return ApiResult.Failure(ApiException(ErrorCodes.PASSWORD_RULE, "新密码不能与原密码相同"))
        val result = safeApiCall { api.changePassword(OpsChangePasswordRequest(oldPassword, newPassword)) }
        return when (result) {
            is ApiResult.Failure -> result
            is ApiResult.Success -> {
                // 服务端撤销该账号全部刷新令牌（auth_service.go RevokeAllForSubject），本地会话同步作废。
                if (!result.data.changed) {
                    return ApiResult.Failure(ApiException(ErrorCodes.INVALID_RESPONSE, "服务端未确认密码已修改"))
                }
                tokens.clear()
                clearAll()
                _profile.value = null
                ApiResult.Success(Unit)
            }
        }
    }

    override suspend fun refresh(): ApiResult<Unit> {
        var firstError: ApiException? = null
        loadCountyNames()
        when (val r = safeApiCall { api.orders(limit = 100) }) {
            is ApiResult.Success -> _orders.value = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.overview() }) {
            is ApiResult.Success -> {
                // overdueDispatch 由订单列表按 SlaRules 现算；todayAssigned 服务端不下发，保持 null。
                _overview.value = r.data.copy(
                    overdueDispatch = _orders.value.count {
                        SlaRules.isPendingDispatch(it) && SlaRules.isOverdue(it.createdAt, now())
                    },
                )
            }
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.caregivers(limit = 100) }) {
            is ApiResult.Success -> _caregivers.value = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.incidents(status = "OPEN", limit = 50) }) {
            is ApiResult.Success -> incidents = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.expiringCredentials(days = 30) }) {
            is ApiResult.Success -> expiring = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        when (val r = safeApiCall { api.refunds(limit = 50) }) {
            is ApiResult.Success -> refunds = r.data.items
            is ApiResult.Failure -> if (firstError == null) firstError = r.error
        }
        rebuildMessages()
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
        replaceOrder(merged.copy(countyName = merged.countyName.ifBlank { resolveCountyName(merged.countyId) }))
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

    /** 上报成功后重新拉取工单列表，消息由 GET /admin/incidents 的开放工单推导（不再本地造消息）。 */
    override suspend fun reportIncident(orderId: String, type: String, level: String, description: String): ApiResult<OpsIncidentTicket> {
        if (description.trim().length < 5) return ApiResult.Failure(ApiException(ErrorCodes.VALIDATION, "请写清时间、经过与现状"))
        val result = safeApiCall { api.reportIncident(orderId, OpsIncidentRequest(type, level, description.trim())) }
        if (result is ApiResult.Success) {
            _lastTicket.value = result.data
            refresh()
        }
        return result
    }

    override suspend fun setDuty(on: Boolean) {
        _dutyOn.value = on
    }

    override fun markMessageRead(id: String) {
        readIds += id
        _messages.value = _messages.value.map { if (it.id == id) it.copy(unread = false) else it }
    }

    override fun markAllMessagesRead() {
        readIds += _messages.value.map { it.id }
        _messages.value = _messages.value.map { it.copy(unread = false) }
    }

    /** 先请服务端撤销刷新凭证，再清本地态；服务端失败也要退出（访问令牌本就 15 分钟过期）。 */
    override suspend fun logout() {
        val refreshToken = tokens.refreshToken()
        if (!refreshToken.isNullOrBlank()) {
            safeApiCall { api.logout(OpsLogoutRequest(refreshToken)) }
        }
        tokens.clear()
        clearAll()
        _profile.value = null
    }

    override fun orderById(id: String): OpsOrder? = _orders.value.firstOrNull { it.id == id }

    override fun candidatesFor(order: OpsOrder): List<OpsCandidate> =
        OpsEligibility.candidates(order, _caregivers.value, now())

    override fun unreadMessageCount(): Int = _messages.value.count { it.unread }

    /** 一次刷新产生的消息按发生时间倒序，与「最新在前」的值班阅读顺序一致。 */
    private fun rebuildMessages() {
        val t = now()
        val rows = mutableListOf<MessageRow>()
        _orders.value.forEach { order ->
            if (SlaRules.isPendingDispatch(order) && SlaRules.isOverdue(order.createdAt, t)) {
                rows += MessageRow(
                    id = "sla:${order.id}",
                    title = "${OpsDisplay.statusLabel(order.status)}已超 5 分钟",
                    body = "${order.orderNo} · ${order.skuName} · ${OpsDisplay.scheduleLabel(order, t)}；" +
                        "距 15 分钟改派 / 退款线 ${SlaRules.remainingLabel(order.createdAt, t)}",
                    millis = order.updatedAt.ifPositive(order.createdAt),
                    tone = "red",
                    target = order.orderNo,
                )
            }
            if (order.status == OrderStatus.PENDING_CONFIRM) {
                rows += MessageRow(
                    id = "confirm:${order.id}",
                    title = "待家属确认完成",
                    body = "${order.orderNo} · ${order.skuName} · 陪护员已下钟，超 24 小时未确认将自动结算",
                    millis = order.actualCheckoutAt.ifPositive(order.updatedAt),
                    tone = "amber",
                    target = order.orderNo,
                )
            }
        }
        incidents.forEach { item ->
            if (item.status == "CLOSED") return@forEach
            rows += MessageRow(
                id = "incident:${item.id}",
                title = "事故工单${if (item.status == "INVESTIGATING") "处理中" else "待处理"}${if (item.sos) " · SOS" else ""}",
                body = "${item.orderNo} · ${item.type} · ${item.severity}；" +
                    "已冻结 ${GuardMoney.yuan(item.frozenCents)}，待值班负责人处理",
                millis = item.createdAt,
                tone = "red",
                target = item.orderNo,
            )
        }
        expiring.forEach { item ->
            rows += MessageRow(
                id = "expiring:${item.source}:${item.ownerId}:${item.type}",
                title = if (item.expired) "${OpsEligibility.credentialLabel(item.type)}已过期" else "${OpsEligibility.credentialLabel(item.type)}即将到期",
                body = "${expiringSourceLabel(item.source)} ${item.ownerName} · ${GuardTime.formatMonthDay(item.expiresAt)}" +
                    "（${if (item.expired) "已过期 ${-item.daysLeft} 天" else "剩 ${item.daysLeft} 天"}）",
                millis = item.expiresAt,
                tone = if (item.expired) "red" else "amber",
                target = "",
            )
        }
        refunds.forEach { item ->
            if (item.status == "SUCCESS") return@forEach
            rows += MessageRow(
                id = "refund:${item.id}",
                title = if (item.status == "FAILED") "退款打款失败" else "退款待处理",
                body = "${item.orderNo} · ${GuardMoney.yuan(item.amountCents)} · ${item.channel}；" +
                    "${if (item.status == "FAILED") "渠道返回失败，需财务重发起或转人工" else "财务登记回单后流转为成功"}",
                millis = item.createdAt,
                tone = if (item.status == "FAILED") "red" else "teal",
                target = item.orderNo,
            )
        }
        _messages.value = rows
            // 到期类消息的展示时间是未来的 expiresAt，排序按「不晚于此刻」压到 now，保证值班消息仍是最新在前。
            .sortedByDescending { it.millis.coerceAtMost(t) }
            .map { OpsMessage(it.id, it.title, it.body, GuardTime.formatDateTime(it.millis.ifPositive(t)), it.id !in readIds, it.tone, it.target) }
    }

    private fun clearAll() {
        _orders.value = emptyList()
        _overview.value = null
        _caregivers.value = emptyList()
        _messages.value = emptyList()
        _lastTicket.value = null
        readIds.clear()
        incidents = emptyList()
        expiring = emptyList()
        refunds = emptyList()
    }

    /** meta/config 是公开接口，无县名时页面按 countyId 留空展示，不写死县域。 */
    private suspend fun loadCountyNames() {
        if (countyNames.isNotEmpty()) return
        val result = safeApiCall { api.metaConfig() }
        if (result is ApiResult.Success) {
            result.data.counties.forEach { county ->
                if (county.id.isNotBlank() && county.name.isNotBlank()) countyNames[county.id] = county.name
            }
        }
    }

    private fun resolveCountyName(countyId: String): String =
        if (countyId.isBlank()) "" else countyNames[countyId] ?: ""

    private fun resolveCounty(profile: OpsProfile): OpsProfile =
        if (profile.countyName.isNotBlank()) profile else profile.copy(countyName = resolveCountyName(profile.countyId))

    private fun replaceOrder(order: OpsOrder) {
        _orders.value = _orders.value.map { if (it.id == order.id) order else it }
    }

    private data class MessageRow(
        val id: String,
        val title: String,
        val body: String,
        val millis: Long,
        val tone: String,
        val target: String,
    )

    private fun Long.ifPositive(fallback: Long): Long = if (this > 0L) this else fallback

    private fun expiringSourceLabel(source: String): String = when (source) {
        "CAREGIVER" -> "陪护员"
        "PARTNER" -> "合作方"
        "VEHICLE" -> "车辆"
        else -> source
    }
}
