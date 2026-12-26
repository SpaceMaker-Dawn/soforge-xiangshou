package com.guardcare.data.repository

import com.guardcare.core.ApiResult
import com.guardcare.data.demo.DraftDateOption
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.Hospital
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.OrderDraft
import com.guardcare.data.model.Patient
import com.guardcare.data.model.Quote
import com.guardcare.data.model.ServiceSku
import com.guardcare.data.model.SmsCodeResult
import kotlinx.coroutines.flow.StateFlow

interface CustomerRepository {
    val profile: StateFlow<CustomerProfile?>
    val orders: StateFlow<List<CustomerOrder>>
    val patients: StateFlow<List<Patient>>
    val notifications: StateFlow<List<CustomerNotification>>
    val contracts: StateFlow<List<ContractDoc>>
    val skus: StateFlow<List<ServiceSku>>
    val hospitals: StateFlow<List<Hospital>>
    val draft: StateFlow<OrderDraft>

    suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult>
    suspend fun loginBySms(phone: String, code: String): ApiResult<CustomerProfile>
    suspend fun loginByPassword(phone: String, password: String): ApiResult<CustomerProfile>
    suspend fun loginByEmail(email: String, password: String): ApiResult<CustomerProfile>
    suspend fun register(phone: String, code: String, password: String): ApiResult<CustomerProfile>
    suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit>
    fun logout()

    fun startDraft(skuCode: String? = null)
    fun updateDraft(transform: (OrderDraft) -> OrderDraft)
    fun selectDraftDate(dayOffset: Int)
    fun selectDraftSlot(slotIndex: Int)
    fun currentDraftDateOptions(): List<DraftDateOption>
    suspend fun createQuote(): ApiResult<Quote>
    suspend fun createOrder(): ApiResult<CustomerOrder>
    suspend fun payOrder(orderId: String): ApiResult<CustomerOrder>
    suspend fun confirmComplete(orderId: String): ApiResult<CustomerOrder>
    suspend fun raiseObjection(orderId: String): ApiResult<Unit>
    suspend fun submitReview(orderId: String, stars: Int, tags: List<String>, text: String): ApiResult<CustomerOrder>
    suspend fun savePatient(patient: Patient): ApiResult<Unit>
    fun markNotificationRead(id: String)
    fun markAllNotificationsRead()
    suspend fun submitInvoice(request: InvoiceRequest): ApiResult<Unit>
    suspend fun submitAfterSales(request: AfterSalesRequest): ApiResult<Unit>

    fun orderById(id: String): CustomerOrder?
    fun activeOrder(): CustomerOrder?
    fun patientById(id: String): Patient?
    fun unreadNotificationCount(): Int
}
