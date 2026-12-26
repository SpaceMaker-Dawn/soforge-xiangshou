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
    fun logout()

    suspend fun acceptOffer(offerId: String): ApiResult<CaregiverTask>
    suspend fun rejectOffer(offerId: String, reason: String): ApiResult<Unit>
    fun refreshOffers()

    suspend fun checkin(orderId: String, distanceM: Int): ApiResult<CaregiverTask>
    suspend fun toggleTaskItem(orderId: String, taskId: String): ApiResult<CaregiverTask>
    suspend fun addPhoto(orderId: String, label: String): ApiResult<CaregiverTask>
    suspend fun updateTaskNote(orderId: String, note: String)
    suspend fun submitHandover(orderId: String, note: String, notifyWay: String): ApiResult<CaregiverTask>
    suspend fun reportIncident(request: IncidentRequest): ApiResult<IncidentTicket>
    suspend fun submitLocations(orderId: String, points: List<LocationPoint>): ApiResult<Int>
    suspend fun updateCredential(type: String, note: String): ApiResult<String>
    suspend fun saveSchedule(schedule: CaregiverSchedule): ApiResult<Unit>

    fun activeTask(): CaregiverTask?
    fun taskById(id: String): CaregiverTask?
    fun offerById(id: String): Offer?
    fun credentialByType(type: String): Credential?
    fun earningById(id: String): EarningItem?
}
