package com.guardcare.data.remote

import com.guardcare.core.ApiEnvelope
import com.guardcare.data.model.ApiMessage
import com.guardcare.data.model.OpsAssignRequest
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiverPage
import com.guardcare.data.model.OpsChangePasswordRequest
import com.guardcare.data.model.OpsChangePasswordResult
import com.guardcare.data.model.OpsForceCompleteRequest
import com.guardcare.data.model.OpsForgotResetRequest
import com.guardcare.data.model.OpsForgotSendRequest
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyRequest
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsExpiringResult
import com.guardcare.data.model.OpsIncidentPage
import com.guardcare.data.model.OpsIncidentRequest
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsLoginRequest
import com.guardcare.data.model.OpsLoginResult
import com.guardcare.data.model.OpsLogoutRequest
import com.guardcare.data.model.OpsMfaVerifyRequest
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OpsOrderPage
import com.guardcare.data.model.OpsOverview
import com.guardcare.data.model.OpsProfile
import com.guardcare.data.model.OpsReassignRequest
import com.guardcare.data.model.OpsRefreshRequest
import com.guardcare.data.model.OpsRefundPage
import com.guardcare.data.model.OpsResetResult
import com.guardcare.data.model.OpsSession
import com.guardcare.data.model.OpsStatusLogsResult
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

/** 运营/客服端接口（/api/v1/admin/）：与 admin-web 共用同一套 Casbin 后台角色与 JWT aud=admin。 */
interface OpsApi {
    @GET("admin/auth/captcha")
    suspend fun captcha(): ApiEnvelope<OpsCaptcha>

    @POST("admin/auth/login")
    suspend fun login(@Body request: OpsLoginRequest): ApiEnvelope<OpsLoginResult>

    @POST("admin/auth/mfa/verify")
    suspend fun verifyMfa(@Body request: OpsMfaVerifyRequest): ApiEnvelope<OpsSession>

    @POST("admin/auth/refresh")
    suspend fun refresh(@Body request: OpsRefreshRequest): ApiEnvelope<OpsSession>

    @POST("admin/auth/logout")
    suspend fun logout(@Body request: OpsLogoutRequest): ApiEnvelope<ApiMessage>

    /**
     * POST /admin/auth/password/change：自助改密与首登强制改密（20011）共用同一路由。
     * 服务端在 mustChangePassword=true 时只放行本接口、/auth/logout 与 /me（shared/transport/http/auth.go）。
     */
    @POST("admin/auth/password/change")
    suspend fun changePassword(@Body request: OpsChangePasswordRequest): ApiEnvelope<OpsChangePasswordResult>

    @POST("admin/auth/password/forgot/send")
    suspend fun forgotSend(@Body request: OpsForgotSendRequest): ApiEnvelope<OpsForgotSendResult>

    @POST("admin/auth/password/forgot/verify")
    suspend fun forgotVerify(@Body request: OpsForgotVerifyRequest): ApiEnvelope<OpsForgotVerifyResult>

    @POST("admin/auth/password/forgot/reset")
    suspend fun forgotReset(@Body request: OpsForgotResetRequest): ApiEnvelope<OpsResetResult>

    @GET("admin/me")
    suspend fun me(): ApiEnvelope<OpsProfile>

    @GET("admin/dashboard/overview")
    suspend fun overview(@Query("countyId") countyId: String? = null): ApiEnvelope<OpsOverview>

    @GET("admin/orders")
    suspend fun orders(
        @Query("status") status: String? = null,
        @Query("overdue") overdue: String? = null,
        @Query("limit") limit: Int = 50,
    ): ApiEnvelope<OpsOrderPage>

    @GET("admin/orders/{id}")
    suspend fun order(@Path("id") id: String): ApiEnvelope<OpsOrder>

    @GET("admin/orders/{id}/status-logs")
    suspend fun statusLogs(@Path("id") id: String): ApiEnvelope<OpsStatusLogsResult>

    @POST("admin/orders/{id}/assign")
    suspend fun assign(@Path("id") id: String, @Body request: OpsAssignRequest): ApiEnvelope<OpsOrder>

    @POST("admin/orders/{id}/reassign")
    suspend fun reassign(@Path("id") id: String, @Body request: OpsReassignRequest): ApiEnvelope<OpsOrder>

    @POST("admin/orders/{id}/force-complete")
    suspend fun forceComplete(@Path("id") id: String, @Body request: OpsForceCompleteRequest): ApiEnvelope<OpsOrder>

    @POST("admin/orders/{id}/incidents")
    suspend fun reportIncident(@Path("id") id: String, @Body request: OpsIncidentRequest): ApiEnvelope<OpsIncidentTicket>

    @GET("admin/caregivers")
    suspend fun caregivers(
        @Query("countyId") countyId: String? = null,
        @Query("limit") limit: Int = 100,
    ): ApiEnvelope<OpsCaregiverPage>

    /** GET /api/v1/admin/incidents：事故工单列表（OPEN / INVESTIGATING / CLOSED）。 */
    @GET("admin/incidents")
    suspend fun incidents(
        @Query("status") status: String? = null,
        @Query("severity") severity: String? = null,
        @Query("limit") limit: Int = 50,
    ): ApiEnvelope<OpsIncidentPage>

    /** GET /api/v1/admin/compliance/expiring：证照与保险到期清单（days 由服务端钳到 1..180）。 */
    @GET("admin/compliance/expiring")
    suspend fun expiringCredentials(
        @Query("days") days: Int = 30,
        @Query("source") source: String? = null,
    ): ApiEnvelope<OpsExpiringResult>

    /** GET /api/v1/admin/refunds：退款单列表（PENDING → SUCCESS / FAILED）。 */
    @GET("admin/refunds")
    suspend fun refunds(
        @Query("status") status: String? = null,
        @Query("limit") limit: Int = 50,
    ): ApiEnvelope<OpsRefundPage>

    /** 公开配置（含 counties 县名映射）；后台用户表只有 countyId，县名靠这里补全。 */
    @GET("meta/config")
    suspend fun metaConfig(): ApiEnvelope<MetaConfig>
}
