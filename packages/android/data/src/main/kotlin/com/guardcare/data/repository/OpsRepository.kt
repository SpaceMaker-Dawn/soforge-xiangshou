package com.guardcare.data.repository

import com.guardcare.core.ApiResult
import com.guardcare.data.model.OpsCandidate
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsLoginResult
import com.guardcare.data.model.OpsMessage
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsOverview
import com.guardcare.data.model.OpsProfile
import kotlinx.coroutines.flow.StateFlow

interface OpsRepository {
    val profile: StateFlow<OpsProfile?>
    val orders: StateFlow<List<OpsOrder>>
    val messages: StateFlow<List<OpsMessage>>
    val overview: StateFlow<OpsOverview?>
    val caregivers: StateFlow<List<OpsCaregiver>>
    val dutyOn: StateFlow<Boolean>
    val lastTicket: StateFlow<OpsIncidentTicket?>

    /** 远程模式必须输入图形验证码；演示模式与设计稿一致（账号密码后直接进入 MFA）。 */
    val requiresCaptcha: Boolean

    suspend fun fetchCaptcha(): ApiResult<OpsCaptcha>
    suspend fun login(username: String, password: String, captchaId: String = "", captchaCode: String = ""): ApiResult<OpsLoginResult>
    suspend fun verifyMfa(mfaToken: String, code: String): ApiResult<OpsProfile>
    suspend fun forgotSend(username: String): ApiResult<OpsForgotSendResult>
    suspend fun forgotVerify(username: String, code: String): ApiResult<OpsForgotVerifyResult>
    suspend fun forgotReset(resetToken: String, newPassword: String): ApiResult<Unit>
    suspend fun refresh(): ApiResult<Unit>
    suspend fun loadOrderDetail(orderId: String): ApiResult<OpsOrder>
    suspend fun assignOrder(orderId: String, caregiverId: String, reason: String, reassign: Boolean = false): ApiResult<OpsOrder>
    suspend fun forceComplete(orderId: String, reason: String): ApiResult<OpsOrder>
    suspend fun reportIncident(orderId: String, type: String, level: String, description: String): ApiResult<OpsIncidentTicket>
    suspend fun setDuty(on: Boolean)
    fun markMessageRead(id: String)
    fun markAllMessagesRead()
    fun logout()

    fun orderById(id: String): OpsOrder?
    fun candidatesFor(order: OpsOrder): List<OpsCandidate>
    fun unreadMessageCount(): Int
}
