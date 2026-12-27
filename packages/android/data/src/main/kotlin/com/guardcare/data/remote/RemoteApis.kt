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
}

/** 接单端接口（/api/v1/caregiver/）：按 docs/API契约与接口清单.md §2.6 定义。 */
interface CaregiverApi {
    @POST("caregiver/auth/sms/send")
    suspend fun sendSmsCode(@Body request: SendSmsRequest): ApiEnvelope<SmsCodeResult>

    @POST("caregiver/auth/sms/verify")
    suspend fun verifySms(@Body request: SmsVerifyRequest): ApiEnvelope<AuthSession>

    @POST("caregiver/auth/refresh")
    suspend fun refresh(@Body request: RefreshRequest): ApiEnvelope<AuthSession>

    @GET("caregiver/me/eligibility")
    suspend fun eligibility(): ApiEnvelope<Eligibility>

    @GET("caregiver/offers")
    suspend fun offers(): ApiEnvelope<List<Offer>>

    @POST("caregiver/offers/{id}/accept")
    suspend fun acceptOffer(@Path("id") id: String): ApiEnvelope<CaregiverTask>

    @POST("caregiver/offers/{id}/reject")
    suspend fun rejectOffer(@Path("id") id: String, @Body request: RejectOfferRequest): ApiEnvelope<com.guardcare.data.model.ApiMessage>

    @GET("caregiver/orders")
    suspend fun orders(@Query("status") status: String? = null): ApiEnvelope<CaregiverTaskPage>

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
