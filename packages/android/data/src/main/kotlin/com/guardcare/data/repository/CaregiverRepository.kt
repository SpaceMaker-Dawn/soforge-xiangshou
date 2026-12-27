package com.guardcare.data.repository

import com.guardcare.core.ApiResult
import com.guardcare.data.model.CaregiverProfile
import com.guardcare.data.model.CaregiverSchedule
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.Credential
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.LocationPoint
import com.guardcare.data.model.Offer
import com.guardcare.data.model.SmsCodeResult
import kotlinx.coroutines.flow.StateFlow

interface CaregiverRepository {
    val profile: StateFlow<CaregiverProfile?>
    val eligibility: StateFlow<Eligibility?>
    val offers: StateFlow<List<Offer>>
    val tasks: StateFlow<List<CaregiverTask>>
    val earnings: StateFlow<List<EarningItem>>
    val credentials: StateFlow<List<Credential>>
    val schedule: StateFlow<CaregiverSchedule?>
    val incidents: StateFlow<List<IncidentTicket>>

    suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult>
    suspend fun loginBySms(phone: String, code: String): ApiResult<CaregiverProfile>
    suspend fun loginByPassword(phone: String, password: String): ApiResult<CaregiverProfile>
    suspend fun activateAccount(phone: String, code: String, password: String): ApiResult<CaregiverProfile>
    suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit>
    /** 退出登录：远程模式要先请服务端撤销刷新令牌（POST /caregiver/auth/logout），因此是挂起函数。 */
    suspend fun logout()

    suspend fun acceptOffer(offerId: String): ApiResult<CaregiverTask>
    suspend fun rejectOffer(offerId: String, reason: String): ApiResult<Unit>
    suspend fun refreshOffers(): ApiResult<Unit>

    suspend fun checkin(orderId: String, distanceM: Int): ApiResult<CaregiverTask>
    suspend fun toggleTaskItem(orderId: String, taskId: String): ApiResult<CaregiverTask>
    suspend fun addPhoto(orderId: String, label: String): ApiResult<CaregiverTask>
    suspend fun updateTaskNote(orderId: String, note: String): ApiResult<CaregiverTask>
    suspend fun submitHandover(orderId: String, note: String, notifyWay: String): ApiResult<CaregiverTask>
    suspend fun reportIncident(request: IncidentRequest): ApiResult<IncidentTicket>
    suspend fun submitLocations(orderId: String, points: List<LocationPoint>): ApiResult<Int>
    /**
     * 提交资质更新。服务端要求随附照片：photoBytes 为照片原始字节、contentType 为其 MIME，
     * 远程实现会先走 presign → PUT → complete 拿 fileId。传 null 表示当前没有照片来源（校验失败）。
     */
    suspend fun updateCredential(
        type: String,
        note: String,
        photoBytes: ByteArray? = null,
        contentType: String = "image/jpeg",
    ): ApiResult<String>
    suspend fun saveSchedule(schedule: CaregiverSchedule): ApiResult<Unit>

    fun activeTask(): CaregiverTask?
    fun taskById(id: String): CaregiverTask?
    fun offerById(id: String): Offer?
    fun credentialByType(type: String): Credential?
    fun earningById(id: String): EarningItem?
}
