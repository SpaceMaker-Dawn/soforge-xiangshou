package com.guardcare.data.repository

import com.guardcare.core.ApiResult
import com.guardcare.data.demo.DraftDateOption
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.ComplianceVersions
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

    /**
     * 告知 / 合同 / 授权书当前版本（远程取自 GET /app/compliance/consents/current）。
     * 下单要逐字回传这三个版本，页面展示的版本号也必须同源，不能再写死 v2026-12。
     */
    val compliance: StateFlow<ComplianceVersions>

    suspend fun sendSmsCode(phone: String): ApiResult<SmsCodeResult>
    suspend fun loginBySms(phone: String, code: String): ApiResult<CustomerProfile>
    suspend fun loginByPassword(phone: String, password: String): ApiResult<CustomerProfile>
    suspend fun loginByEmail(email: String, password: String): ApiResult<CustomerProfile>
    suspend fun register(phone: String, code: String, password: String): ApiResult<CustomerProfile>
    suspend fun resetPassword(phone: String, code: String, newPassword: String): ApiResult<Unit>

    /** 退出登录：远程模式要先请服务端撤销刷新凭证，因此是挂起函数。 */
    suspend fun logout()

    fun startDraft(skuCode: String? = null)
    fun updateDraft(transform: (OrderDraft) -> OrderDraft)
    fun selectDraftDate(dayOffset: Int)
    fun selectDraftSlot(slotIndex: Int)
    fun currentDraftDateOptions(): List<DraftDateOption>
    suspend fun createQuote(): ApiResult<Quote>
    suspend fun createOrder(): ApiResult<CustomerOrder>
    suspend fun payOrder(orderId: String): ApiResult<CustomerOrder>
    suspend fun confirmComplete(orderId: String): ApiResult<CustomerOrder>

    /** 取消订单（PENDING_PAY 直接取消；已支付按退款规则转 REFUNDING）。服务端要求 Idempotency-Key。 */
    suspend fun cancelOrder(orderId: String, reason: String): ApiResult<CustomerOrder>

    /** 改期：仅 PAID/DISPATCHING/ASSIGNED/ACCEPTED 且未签到时允许，授权书按新窗口续签。 */
    suspend fun rescheduleOrder(
        orderId: String,
        scheduledStartAt: Long,
        scheduledEndAt: Long,
        reason: String,
        hospitalId: String = "",
    ): ApiResult<CustomerOrder>

    /** 签署服务合同（POST /app/contracts/sign），服务端按 order+template 幂等。 */
    suspend fun signContract(orderId: String): ApiResult<Unit>

    suspend fun raiseObjection(orderId: String): ApiResult<Unit>
    suspend fun submitReview(orderId: String, stars: Int, tags: List<String>, text: String): ApiResult<CustomerOrder>

    /**
     * 读取单个被服务人档案的详情（GET /app/patients/{id}）。
     * 列表接口只下发脱敏姓名、年龄与关系，编辑表单必须先用详情回填全名 / 出生年 / 默认医院 id，
     * 否则 PATCH 会把「李**」和按年龄倒推的出生年写回档案。
     */
    suspend fun loadPatientDetail(id: String): ApiResult<Patient>

    suspend fun savePatient(patient: Patient): ApiResult<Unit>

    /** 拉取站内信（GET /app/notifications + unread-count）；进入消息页与登录后各调一次。 */
    suspend fun loadNotifications(): ApiResult<Unit>

    /** 标记单条已读：本地先行置位，再请服务端落库（POST 需要 Idempotency-Key）。 */
    suspend fun markNotificationRead(id: String)

    /** 全部已读：以服务端返回的 marked 为准刷新未读数。 */
    suspend fun markAllNotificationsRead()
    suspend fun submitInvoice(request: InvoiceRequest): ApiResult<Unit>
    suspend fun submitAfterSales(request: AfterSalesRequest): ApiResult<Unit>

    fun orderById(id: String): CustomerOrder?
    fun activeOrder(): CustomerOrder?
    fun patientById(id: String): Patient?
    fun unreadNotificationCount(): Int
}
