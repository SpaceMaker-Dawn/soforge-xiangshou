package com.guardcare.data.remote

import com.guardcare.core.ApiEnvelope
import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.TokenProvider
import com.guardcare.data.model.AuthSession
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.CheckinRequest
import com.guardcare.data.model.Credential
import com.guardcare.data.model.CredentialUpdateRequest
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.EarningItem
import com.guardcare.data.model.Eligibility
import com.guardcare.data.model.EmailLoginRequest
import com.guardcare.data.model.HandoverRequest
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.IncidentTicket
import com.guardcare.data.model.LocationPoint
import com.guardcare.data.model.Offer
import com.guardcare.data.model.Quote
import com.guardcare.data.model.RefreshRequest
import com.guardcare.data.model.ReviewRequest
import com.guardcare.data.model.SendSmsRequest
import com.guardcare.data.model.SmsCodeResult
import com.guardcare.data.model.SmsVerifyRequest
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.Header
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query
import java.util.concurrent.atomic.AtomicReference

/** 内存态 Token 容器：不落盘；刷新/登出由 GuardApiClient 回调驱动。 */
class InMemoryTokenProvider : TokenProvider {
    private val access = AtomicReference<String?>(null)
    private val refresh = AtomicReference<String?>(null)
    var onExpired: (() -> Unit)? = null

    fun save(session: AuthSession) {
        save(session.accessToken, session.refreshToken)
    }

    fun save(accessToken: String, refreshToken: String) {
        access.set(accessToken)
        refresh.set(refreshToken)
    }

    fun clear() {
        access.set(null)
        refresh.set(null)
    }

    override fun accessToken(): String? = access.get()
    override fun refreshToken(): String? = refresh.get()
    override fun onTokensRefreshed(accessToken: String, refreshToken: String) {
        access.set(accessToken)
        refresh.set(refreshToken)
    }

    override fun onSessionExpired() {
        clear()
        onExpired?.invoke()
    }
}

@Serializable
data class QuoteRequest(
    val countyId: String,
    val skuCode: String,
    val quantity: Int = 1,
    val scheduledStartAt: Long,
    val isHoliday: Boolean = false,
    val isNightEmergency: Boolean = false,
    val transportFeeCents: Long = 0,
)

@Serializable
data class OrderWrapper(val order: CustomerOrder)

@Serializable
data class OrderPage(val items: List<CustomerOrder> = emptyList(), val nextCursor: String? = null, val hasMore: Boolean = false)

@Serializable
data class CaregiverTaskPage(val items: List<CaregiverTask> = emptyList(), val nextCursor: String? = null, val hasMore: Boolean = false)

@Serializable
data class RejectOfferRequest(val reason: String)

@Serializable
data class TaskItemUpdateRequest(val done: Boolean, val note: String = "", val photoFileId: String? = null)

@Serializable
data class PasswordLoginRequest(val phone: String, val password: String)

/**
 * POST caregiver/auth/activate（接单端激活账号）。服务端字段名是 password，
 * 与委托人端 PasswordResetRequest 的 newPassword 不同形，不能复用同一个 DTO。
 */
@Serializable
data class CaregiverActivateRequest(val phone: String, val code: String, val password: String)

/** POST caregiver/auth/password/reset：入参同样叫 password（8–64 位、含字母与数字、无空格）。 */
@Serializable
data class CaregiverResetRequest(val phone: String, val code: String, val password: String)

/** POST caregiver/auth/logout：revokeAll=true 撤销该账号的全部刷新令牌会话族，服务端幂等。 */
@Serializable
data class CaregiverLogoutRequest(val refreshToken: String = "", val revokeAll: Boolean = true)

@Serializable
data class CaregiverLogoutResult(val loggedOut: Boolean = false)

/**
 * POST caregiver/orders/:id/records/note（整单服务备注，ISS-15）。
 * 服务端按全量覆盖写入 service_records.note：空串＝清空，最多 500 字（maxFulfillmentNoteRunes）。
 */
@Serializable
data class ServiceNoteRequest(val note: String)

@Serializable
data class PasswordResetRequest(val phone: String, val code: String, val newPassword: String)

@Serializable
data class PasswordResetResult(val reset: Boolean = true)

/** POST app/orders/:id/payments：channel 取 WECHAT|ALIPAY，tradeType 取 APP。 */
@Serializable
data class PaymentRequest(val channel: String = "WECHAT", val tradeType: String = "APP")

/** 后端 PaymentResult：paymentParams 为渠道拉起参数（沙箱为 sandbox-mock，字段随渠道变化）。 */
@Serializable
data class PaymentResult(
    val paymentOrderId: String = "",
    val outTradeNo: String = "",
    val channel: String = "",
    val tradeType: String = "",
    val env: String = "",
    /** 服务端建单即 PENDING，只有渠道回调会置 PAID；客户端据此决定是否回查。 */
    val status: String = "",
    val amountCents: Long = 0,
    val paymentParams: JsonObject = JsonObject(emptyMap()),
)

@Serializable
data class MetaCounty(val id: String, val code: String = "", val name: String = "")

/** GET meta/config 公开响应：县区列表、协议版本与客服电话。 */
@Serializable
data class MetaConfig(
    val appName: String = "守伴",
    val contactPhone: String = "",
    val consentVersion: String = "",
    val contractVersion: String = "",
    val counties: List<MetaCounty> = emptyList(),
    val cacheTtlSeconds: Int = 0,
)

@Serializable
data class LocationBatchRequest(val points: List<LocationPoint>)

/** 目前服务端唯一开放的上传用途（platform/application/file_service.go 的 PurposeCaregiverCredential）。 */
const val CAREGIVER_CREDENTIAL_PURPOSE = "CAREGIVER_CREDENTIAL"

/** POST caregiver/files/presign：contentType 限 image/jpeg|jpg|png|webp|heic|heif，sizeBytes 为真实字节数。 */
@Serializable
data class PresignUploadRequest(
    val purpose: String,
    val contentType: String,
    val sizeBytes: Long,
)

/** 预签名结果：客户端要按 requiredContentType 原样 PUT 到 uploadUrl（对象存储地址，非 API 域名）。 */
@Serializable
data class PresignUploadResult(
    val fileId: String,
    val uploadUrl: String,
    val objectKey: String = "",
    val method: String = "PUT",
    val expiresAt: Long = 0,
    val maxSizeBytes: Long = 0,
    val requiredContentType: String = "",
)

/** POST caregiver/files/complete：sizeBytes 可选，一旦上报就必须与桶内实际大小一致。 */
@Serializable
data class CompleteUploadRequest(val fileId: String, val sizeBytes: Long = 0)

/** complete 返回的文件事实：只有 status=ACTIVE 且 verified=true 才能用于资质提交。 */
@Serializable
data class UploadFileResult(
    val fileId: String,
    val status: String = "",
    val verified: Boolean = false,
    val sizeBytes: Long = 0,
    val contentType: String = "",
    val purpose: String = "",
    val expiresAt: Long = 0,
)

/** POST app/logout：服务端撤销刷新凭证；revokeAll=true 时该账号全部会话失效。 */
@Serializable
data class CustomerLogoutRequest(val refreshToken: String, val revokeAll: Boolean = false)

/** GET app/catalog/hospitals → catalog.HospitalDTO（无 campus/院区字段，院区由订单侧给出）。 */
@Serializable
data class CatalogHospitalWire(
    val id: String,
    val countyId: String = "",
    val name: String = "",
    val level: String = "",
    val address: String = "",
    val fenceReady: Boolean = false,
    val status: String = "",
    val accessStatus: String = "",
    val serviceItems: List<String> = emptyList(),
)

@Serializable
data class CatalogHospitalList(val items: List<CatalogHospitalWire> = emptyList())

/** GET app/catalog/skus → catalog.SkuDTO：字段名是 skuCode/skuName，included/excluded 为字符串数组。 */
@Serializable
data class CatalogSkuWire(
    val skuCode: String,
    val skuName: String = "",
    val category: String = "",
    val unit: String = "",
    val priceCents: Long = 0,
    val requiresCareAide: Boolean = false,
    val included: List<String> = emptyList(),
    val excluded: List<String> = emptyList(),
    val complianceTips: String = "",
)

@Serializable
data class CatalogSkuList(val items: List<CatalogSkuWire> = emptyList())

/**
 * GET app/patients 的档案卡片：姓名已脱敏（`李**`），不含证件号与默认医院名。
 * `relationText` 是服务端算好的展示文本（自定义称谓优先，其次枚举中文名）。
 */
@Serializable
data class PatientCardWire(
    val id: String,
    val nameMasked: String = "",
    val relationCode: String = "",
    val relationLabel: String = "",
    val relationText: String = "",
    val gender: String = "",
    val age: Int = 0,
    val countyName: String = "",
    val isDefault: Boolean = false,
    val myRole: String = "",
    val ownerNameMasked: String = "",
    val sharedMemberCount: Int = 0,
    val lastUsedAt: Long = 0,
)

@Serializable
data class PatientListWire(val items: List<PatientCardWire> = emptyList())

/** POST / PATCH app/patients 请求体（CreatePatientInput / UpdatePatientInput）。 */
@Serializable
data class PatientCreateRequest(
    val name: String,
    val gender: String,
    val birthYear: Int,
    val relationCode: String,
    val relationLabel: String = "",
    val countyId: String,
    val defaultHospitalId: String = "",
    val careNote: String = "",
)

/** 更新走 PATCH：null 字段被 explicitNulls=false 省略，服务端只改出现的字段。 */
@Serializable
data class PatientUpdateRequest(
    val name: String? = null,
    val gender: String? = null,
    val birthYear: Int? = null,
    val countyId: String? = null,
    val defaultHospitalId: String? = null,
    val careNote: String? = null,
    val relationCode: String? = null,
    val relationLabel: String? = null,
)

/** GET app/patients/{id} → PatientDetailResult（含权限位与脱敏敏感信息）。 */
@Serializable
data class PatientRelationWire(
    val relationCode: String = "",
    val relationLabel: String = "",
    val relationText: String = "",
)

@Serializable
data class PatientSensitiveMaskedWire(
    val idCardMasked: String = "",
    val hasMedicalSummary: Boolean = false,
    val hasAllergyHistory: Boolean = false,
    val hasInfectiousDisease: Boolean = false,
    val hasCognitiveImpairment: Boolean = false,
    val hasFallRisk: Boolean = false,
    val hasEmergencyContact: Boolean = false,
)

@Serializable
data class PatientPermissionsWire(
    val canEdit: Boolean = false,
    val canManageSharing: Boolean = false,
    val canDelete: Boolean = false,
    val canRevealSensitive: Boolean = false,
    val canUpdateSensitive: Boolean = false,
)

@Serializable
data class PatientDetailWire(
    val id: String,
    val name: String = "",
    val nameMasked: String = "",
    val gender: String = "",
    val birthYear: Int = 0,
    val age: Int = 0,
    val countyId: String = "",
    val countyName: String = "",
    val defaultHospitalId: String = "",
    val careNote: String = "",
    val isDefault: Boolean = false,
    val myRole: String = "",
    val relation: PatientRelationWire = PatientRelationWire(),
    val sensitiveMasked: PatientSensitiveMaskedWire = PatientSensitiveMaskedWire(),
    val permissions: PatientPermissionsWire = PatientPermissionsWire(),
)

@Serializable
data class PatientDetailResult(
    // 服务端详情载荷必有 patient 对象，故不给默认值（避免造出无 id 的空档案）。
    val patient: PatientDetailWire,
    val relation: PatientRelationWire = PatientRelationWire(),
    val sensitiveMasked: PatientSensitiveMaskedWire = PatientSensitiveMaskedWire(),
    val permissions: PatientPermissionsWire = PatientPermissionsWire(),
)

/**
 * GET app/compliance/consents/current → ConsentCurrent。
 * 这是三个版本串（告知 / 合同 / 授权书）的唯一客户端可读来源：下单时服务端会逐字比对
 * consentVersion 与 contractVersion（不一致直接 42200），authorizationVersion 非空时也须一致。
 */
@Serializable
data class ConsentTemplateWire(
    val code: String = "",
    val name: String = "",
    val version: String = "",
    val scene: String = "",
    val content: String = "",
)

@Serializable
data class ConsentCurrentWire(
    val consentVersion: String = "",
    val contractVersion: String = "",
    val authorizationVersion: String = "",
    val templates: List<ConsentTemplateWire> = emptyList(),
)

/** POST app/compliance/consents 请求体（ConsentInput）：模板必须处于 PUBLISHED，否则 42200。 */
@Serializable
data class ConsentRecordRequest(
    val templateCode: String,
    val templateVersion: String,
    val channel: String = "APP",
    val evidence: JsonObject = JsonObject(emptyMap()),
)

/** GET app/contracts/preview?skuCode= 与 POST app/contracts/sign。 */
@Serializable
data class ContractPreviewWire(
    val templateCode: String = "",
    val templateVersion: String = "",
    val name: String = "",
    val content: String = "",
)

@Serializable
data class ContractSignRequest(
    val templateCode: String,
    val templateVersion: String = "",
    val orderId: String,
)

/** GET app/orders/{id}/payments → PaymentStatusResult（支付结果以渠道回调为准，这里读最新支付单）。 */
@Serializable
data class PaymentStatusResult(
    val paymentOrderId: String = "",
    val outTradeNo: String = "",
    val channel: String = "",
    val tradeType: String = "",
    val env: String = "",
    val status: String = "",
    val amountCents: Long = 0,
    val transactionId: String = "",
    val paidAt: Long = 0,
    val createdAt: Long = 0,
)

/** 取消与改期都返回 `{order:{...}}`（CustomerOrderWrapper），与服务端 withIdempotency 的载荷一致。 */
@Serializable
data class CancelOrderRequest(val reason: String)

@Serializable
data class RescheduleRequest(
    val scheduledStartAt: Long,
    val scheduledEndAt: Long,
    val reason: String = "",
    val hospitalId: String = "",
)

/** 委托人端接口（/api/v1/app/）：按 docs/API契约与接口清单.md 的 App 对齐口径定义。 */
interface CustomerApi {
    @POST("app/auth/sms/send")
    suspend fun sendSmsCode(@Body request: SendSmsRequest): ApiEnvelope<SmsCodeResult>

    @POST("app/auth/sms/verify")
    suspend fun verifySms(@Body request: SmsVerifyRequest): ApiEnvelope<AuthSession>

    @POST("app/auth/email/login")
    suspend fun emailLogin(@Body request: EmailLoginRequest): ApiEnvelope<AuthSession>

    @POST("app/auth/password/login")
    suspend fun passwordLogin(@Body request: PasswordLoginRequest): ApiEnvelope<AuthSession>

    @POST("app/auth/password/reset")
    suspend fun passwordReset(@Body request: PasswordResetRequest): ApiEnvelope<PasswordResetResult>

    @POST("app/auth/refresh")
    suspend fun refresh(@Body request: RefreshRequest): ApiEnvelope<AuthSession>

    @GET("meta/config")
    suspend fun metaConfig(): ApiEnvelope<MetaConfig>

    @GET("app/me")
    suspend fun me(): ApiEnvelope<CustomerProfile>

    @GET("app/orders")
    suspend fun orders(
        @Query("status") status: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 20,
    ): ApiEnvelope<OrderPage>

    @GET("app/orders/{id}")
    suspend fun order(@Path("id") id: String): ApiEnvelope<CustomerOrder>

    @POST("app/quotes")
    suspend fun createQuote(@Body request: QuoteRequest): ApiEnvelope<Quote>

    @POST("app/orders")
    suspend fun createOrder(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Body request: com.guardcare.data.model.CreateOrderRequest,
    ): ApiEnvelope<OrderWrapper>

    @POST("app/orders/{id}/confirm")
    suspend fun confirmComplete(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
    ): ApiEnvelope<CustomerOrder>

    @POST("app/orders/{id}/reviews")
    suspend fun submitReview(@Path("id") id: String, @Body request: ReviewRequest): ApiEnvelope<CustomerOrder>

    /** 发起 APP 支付：创建 payment_orders 并取回渠道拉起参数（支付结果以渠道回调为准）。 */
    @POST("app/orders/{id}/payments")
    suspend fun createPayment(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
        @Body request: PaymentRequest,
    ): ApiEnvelope<PaymentResult>

    /** 回查该单最新支付单（仅下单人可读，共享成员 404）。 */
    @GET("app/orders/{id}/payments")
    suspend fun paymentStatus(@Path("id") id: String): ApiEnvelope<PaymentStatusResult>

    /** 取消订单（PENDING_PAY 直接取消，已支付转 REFUNDING）；服务端要求 Idempotency-Key。 */
    @POST("app/orders/{id}/cancel")
    suspend fun cancelOrder(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
        @Body request: CancelOrderRequest,
    ): ApiEnvelope<OrderWrapper>

    /** 改期（PAID/DISPATCHING/ASSIGNED/ACCEPTED 且未签到）：授权书按新窗口续签。 */
    @POST("app/orders/{id}/reschedule")
    suspend fun rescheduleOrder(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
        @Body request: RescheduleRequest,
    ): ApiEnvelope<OrderWrapper>

    /** 退出登录：撤销刷新凭证（revokeAll=true 时撤销该账号全部会话）。 */
    @POST("app/logout")
    suspend fun logout(@Body request: CustomerLogoutRequest): ApiEnvelope<com.guardcare.data.model.ApiMessage>

    // GET app/catalog/counties 与 GET meta/config 是同一 handler 的同一载荷（catalog AppHandler.counties
    // 直接返回 meta.Config().Counties），客户端沿用已缓存的 metaConfig，不重复声明一份。

    @GET("app/catalog/hospitals")
    suspend fun hospitals(@Query("countyId") countyId: String? = null): ApiEnvelope<CatalogHospitalList>

    @GET("app/catalog/skus")
    suspend fun skus(@Query("countyId") countyId: String? = null): ApiEnvelope<CatalogSkuList>

    @GET("app/patients")
    suspend fun patients(): ApiEnvelope<PatientListWire>

    @POST("app/patients")
    suspend fun createPatient(@Body request: PatientCreateRequest): ApiEnvelope<PatientDetailResult>

    @GET("app/patients/{id}")
    suspend fun patient(@Path("id") id: String): ApiEnvelope<PatientDetailResult>

    @PATCH("app/patients/{id}")
    suspend fun updatePatient(@Path("id") id: String, @Body request: PatientUpdateRequest): ApiEnvelope<PatientDetailResult>

    /** 当前告知/合同/授权书版本与已发布文书正文。 */
    @GET("app/compliance/consents/current")
    suspend fun consentsCurrent(): ApiEnvelope<ConsentCurrentWire>

    /** 记录一次同意（模板必须 PUBLISHED，否则 42200）；无需 Idempotency-Key。 */
    @POST("app/compliance/consents")
    suspend fun recordConsent(@Body request: ConsentRecordRequest): ApiEnvelope<JsonObject>

    @GET("app/contracts/preview")
    suspend fun contractPreview(@Query("skuCode") skuCode: String): ApiEnvelope<ContractPreviewWire>

    /** 签署服务合同（order+template 唯一，重复签署返回 alreadySigned=true）。 */
    @POST("app/contracts/sign")
    suspend fun signContract(@Body request: ContractSignRequest): ApiEnvelope<JsonObject>

    /**
     * 站内信列表（GET /app/notifications）：服务端按 id DESC 翻页，`nextCursor` 即本页最后一行 id；
     * `limit` 是校验而非夹紧（超出 1..100 直接 42200），`unreadOnly` 认 "1"/"true"。
     */
    @GET("app/notifications")
    suspend fun notifications(
        @Query("unreadOnly") unreadOnly: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 50,
    ): ApiEnvelope<NotificationPage>

    /** 未读数由服务端计算（GET /app/notifications/unread-count），不靠客户端数列表。 */
    @GET("app/notifications/unread-count")
    suspend fun notificationUnreadCount(): ApiEnvelope<UnreadCountWire>

    /** 标记单条已读：无请求体，幂等指纹取行 id，但 Idempotency-Key 仍必填。 */
    @POST("app/notifications/{id}/read")
    suspend fun markNotificationRead(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
    ): ApiEnvelope<MarkReadWire>

    /** 全部已读，返回本次真正改动的条数。 */
    @POST("app/notifications/read-all")
    suspend fun markAllNotificationsRead(@Header("Idempotency-Key") idempotencyKey: String): ApiEnvelope<ReadAllWire>
}

/** GET app/notifications 的分页载荷（服务端字段是 CustomerNotification 的超集，未知键被忽略）。 */
@Serializable
data class NotificationPage(
    val items: List<CustomerNotification> = emptyList(),
    val nextCursor: String = "",
    val hasMore: Boolean = false,
)

/** GET app/notifications/unread-count → {unread}。 */
@Serializable
data class UnreadCountWire(val unread: Int = 0)

/** POST app/notifications/{id}/read → {changed}（该行本就未读时 changed=true）。 */
@Serializable
data class MarkReadWire(val changed: Boolean = false)

/** POST app/notifications/read-all → {marked}。 */
@Serializable
data class ReadAllWire(val marked: Int = 0)

/** 接单端接口（/api/v1/caregiver/）：按 docs/API契约与接口清单.md §2.6 定义。 */
interface CaregiverApi {
    @POST("caregiver/auth/sms/send")
    suspend fun sendSmsCode(@Body request: SendSmsRequest): ApiEnvelope<SmsCodeResult>

    @POST("caregiver/auth/sms/verify")
    suspend fun verifySms(@Body request: SmsVerifyRequest): ApiEnvelope<AuthSession>

    @POST("caregiver/auth/refresh")
    suspend fun refresh(@Body request: RefreshRequest): ApiEnvelope<AuthSession>

    /** 密码登录：连错 5 次锁 15 分钟（20003），账号非 ACTIVE 走 20004。 */
    @POST("caregiver/auth/password/login")
    suspend fun passwordLogin(@Body request: PasswordLoginRequest): ApiEnvelope<AuthSession>

    /** 激活账号：PENDING_ACTIVATION → ACTIVE，直接回会话；已激活返回 40900。 */
    @POST("caregiver/auth/activate")
    suspend fun activate(@Body request: CaregiverActivateRequest): ApiEnvelope<AuthSession>

    /** 找回密码：校验短信码 + 密码策略，成功即撤销该账号全部会话族。 */
    @POST("caregiver/auth/password/reset")
    suspend fun passwordReset(@Body request: CaregiverResetRequest): ApiEnvelope<PasswordResetResult>

    /** 登出：撤销刷新令牌（revokeAll=true 撤全部），无幂等键，重复调用静默成功。 */
    @POST("caregiver/auth/logout")
    suspend fun logout(@Body request: CaregiverLogoutRequest): ApiEnvelope<CaregiverLogoutResult>

    /** 接单端真实档案（ISS-07）：title 是服务端常量、skills 恒空，无准时率与位置描述字段。 */
    @GET("caregiver/me")
    suspend fun me(): ApiEnvelope<com.guardcare.data.model.CaregiverProfile>

    @GET("caregiver/me/eligibility")
    suspend fun eligibility(): ApiEnvelope<Eligibility>

    @GET("caregiver/offers")
    suspend fun offers(): ApiEnvelope<List<Offer>>

    @POST("caregiver/offers/{id}/accept")
    suspend fun acceptOffer(@Path("id") id: String): ApiEnvelope<CaregiverTask>

    @POST("caregiver/offers/{id}/reject")
    suspend fun rejectOffer(@Path("id") id: String, @Body request: RejectOfferRequest): ApiEnvelope<com.guardcare.data.model.ApiMessage>

    /** 我的任务：服务端 limit 默认 20、上限 100，这里显式取满一页 100 条（游标翻页端侧尚未开放）。 */
    @GET("caregiver/orders")
    suspend fun orders(
        @Query("status") status: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 100,
    ): ApiEnvelope<CaregiverTaskPage>

    @GET("caregiver/orders/{id}")
    suspend fun order(@Path("id") id: String): ApiEnvelope<CaregiverTask>

    @POST("caregiver/orders/{id}/checkin")
    suspend fun checkin(@Path("id") id: String, @Body request: CheckinRequest): ApiEnvelope<CaregiverTask>

    @POST("caregiver/orders/{id}/tasks/{taskId}")
    suspend fun updateTaskItem(
        @Path("id") id: String,
        @Path("taskId") taskId: String,
        @Body request: TaskItemUpdateRequest,
    ): ApiEnvelope<CaregiverTask>

    @POST("caregiver/orders/{id}/records")
    suspend fun submitHandover(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Path("id") id: String,
        @Body request: HandoverRequest,
    ): ApiEnvelope<CaregiverTask>

    /**
     * 整单服务备注独立写口（ISS-15）：签到后可用，覆盖 service_records.note，
     * 返回刷新后的任务详情；本路由不要求 Idempotency-Key。
     */
    @POST("caregiver/orders/{id}/records/note")
    suspend fun updateServiceNote(
        @Path("id") id: String,
        @Body request: ServiceNoteRequest,
    ): ApiEnvelope<CaregiverTask>

    @POST("caregiver/orders/{id}/incidents")
    suspend fun reportIncident(@Path("id") id: String, @Body request: IncidentRequest): ApiEnvelope<IncidentTicket>

    @POST("caregiver/orders/{id}/locations")
    suspend fun submitLocations(@Path("id") id: String, @Body request: LocationBatchRequest): ApiEnvelope<com.guardcare.data.model.ApiMessage>

    @GET("caregiver/earnings")
    suspend fun earnings(@Query("period") period: String? = null): ApiEnvelope<List<EarningItem>>

    @GET("caregiver/credentials")
    suspend fun credentials(): ApiEnvelope<List<Credential>>

    @POST("caregiver/credentials")
    suspend fun updateCredential(@Body request: CredentialUpdateRequest): ApiEnvelope<com.guardcare.data.model.ApiMessage>

    /** 资质照片上传第一段：登记 files 行并取回预签名 PUT 地址。 */
    @POST("caregiver/files/presign")
    suspend fun presignUpload(@Body request: PresignUploadRequest): ApiEnvelope<PresignUploadResult>

    /** 资质照片上传第三段：让服务端去桶里核对，通过才置 ACTIVE。 */
    @POST("caregiver/files/complete")
    suspend fun completeUpload(@Body request: CompleteUploadRequest): ApiEnvelope<UploadFileResult>
}

internal fun notImplemented(feature: String): ApiResult<Nothing> =
    ApiResult.Failure(ApiException(50100, "$feature 对应的服务端接口尚未上线，请切换 android.demoMode=true 演示模式"))
