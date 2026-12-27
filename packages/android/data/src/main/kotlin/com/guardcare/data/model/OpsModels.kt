package com.guardcare.data.model

import kotlinx.serialization.Serializable

// ---------------- 运营/客服端（ops-android） ----------------

@Serializable
data class OpsProfile(
    val id: String = "",
    val username: String = "",
    val name: String = "",
    val actorType: String = "STAFF",
    val roleCode: String = "dispatcher",
    val roleName: String = "运营调度",
    val countyId: String = "",
    // 服务端 UserDTO 只下发 countyId，县名由 GET meta/config 的 counties 映射补全（未命中即空串）。
    val countyName: String = "",
    val phoneMasked: String = "",
    val avatarText: String = "",
    val mfaEnabled: Boolean = true,
    val mustChangePassword: Boolean = false,
)

@Serializable
data class OpsCaptcha(
    val captchaId: String = "",
    val imageDataUrl: String = "",
    val expiresAt: Long = 0,
)

@Serializable
data class OpsLoginRequest(
    val username: String,
    val password: String,
    val captchaId: String = "",
    val captchaCode: String = "",
)

@Serializable
data class OpsLoginResult(
    val mfaRequired: Boolean = true,
    val mfaBindRequired: Boolean = false,
    val mfaToken: String = "",
    val expiresAt: Long = 0,
    val mfaSecret: String = "",
    val otpauthUri: String = "",
)

@Serializable
data class OpsMfaVerifyRequest(val mfaToken: String, val code: String)

@Serializable
data class OpsSession(
    val accessToken: String,
    val refreshToken: String,
    val accessExpiresAt: Long = 0,
    val refreshExpiresAt: Long = 0,
    val mustChangePassword: Boolean = false,
    val user: OpsProfile = OpsProfile(),
)

@Serializable
data class OpsRefreshRequest(val refreshToken: String)

@Serializable
data class OpsLogoutRequest(val refreshToken: String)

@Serializable
data class OpsForgotSendRequest(val username: String)

@Serializable
data class OpsForgotSendResult(
    val maskedPhone: String = "",
    val sent: Boolean = true,
    val devCode: String = "",
)

@Serializable
data class OpsForgotVerifyRequest(val username: String, val code: String)

@Serializable
data class OpsForgotVerifyResult(
    val resetToken: String = "",
    val expiresAt: Long = 0,
)

@Serializable
data class OpsForgotResetRequest(val resetToken: String, val newPassword: String)

@Serializable
data class OpsResetResult(val reset: Boolean = true)

/** POST /admin/auth/password/change 入参（服务端 ChangePasswordInput 只有这两枚字段）。 */
@Serializable
data class OpsChangePasswordRequest(val oldPassword: String, val newPassword: String)

/** 服务端成功体是 {changed:true}；缺字段即按「未确认改密成功」处理，故默认 false。 */
@Serializable
data class OpsChangePasswordResult(val changed: Boolean = false)

@Serializable
data class OpsPatientSnapshot(
    val patientId: String = "",
    val name: String = "",
    val gender: String = "",
    val birthYear: Int = 0,
    val riskLevel: String = "",
    val relation: String = "",
    val note: String = "",
)

@Serializable
data class OpsOrderItem(
    val skuCode: String = "",
    val name: String = "",
    val quantity: Int = 1,
    val unitPriceCents: Long = 0,
    val amountCents: Long = 0,
)

@Serializable
data class OpsAssignment(
    val id: String = "",
    val caregiverId: String = "",
    val caregiverName: String = "",
    val status: String = "",
    val offeredAt: Long = 0,
    val expiresAt: Long = 0,
    val acceptedAt: Long = 0,
    val createdAt: Long = 0,
)

@Serializable
data class OpsStatusLog(
    val id: String = "",
    val fromStatus: String = "",
    val toStatus: String = "",
    val operatorType: String = "",
    val operatorId: String = "",
    val operatorName: String = "",
    val channel: String = "",
    val reason: String = "",
    val requestId: String = "",
    val createdAt: Long = 0,
)

/**
 * 运营端订单模型：列表接口字段与详情接口字段合并（详情额外返回 patientSnapshot / items /
 * assignments / statusLogs）；演示数据额外带 customer/patient/hospital 展示字段。
 */
@Serializable
data class OpsOrder(
    val id: String,
    val orderNo: String,
    val countyId: String = "",
    // GET /admin/orders 的 OrderListItem 下发 countyName；默认空串，缺值时页面按县域降级展示。
    val countyName: String = "",
    val skuCode: String = "",
    val skuName: String = "",
    val category: String = "",
    val status: String = "",
    val paymentStatus: String = "",
    val totalCents: Long = 0,
    val paidCents: Long = 0,
    val refundedCents: Long = 0,
    val scheduledStartAt: Long = 0,
    val scheduledEndAt: Long = 0,
    val actualCheckinAt: Long = 0,
    val actualCheckoutAt: Long = 0,
    val createdAt: Long = 0,
    val updatedAt: Long = 0,
    val caregiverId: String = "",
    val caregiverName: String = "",
    val assignmentStatus: String = "",
    val assignmentExpiresAt: Long = 0,
    // 详情与演示展示字段
    val customerId: String = "",
    val customerName: String = "",
    val customerPhoneMasked: String = "",
    val patientName: String = "",
    val patientGender: String = "",
    val patientAge: Int = 0,
    val patientLine: String = "",
    val patientNote: String = "",
    val hospitalName: String = "",
    val campus: String = "",
    val addressLine: String = "",
    val remark: String = "",
    val caregiverPayCents: Long = 0,
    val version: Int = 0,
    val patientSnapshot: OpsPatientSnapshot? = null,
    val items: List<OpsOrderItem> = emptyList(),
    val assignments: List<OpsAssignment> = emptyList(),
    val statusLogs: List<OpsStatusLog> = emptyList(),
) {
    val displayPatientName: String
        get() = patientName.ifBlank { patientSnapshot?.name ?: "患者" }
}

@Serializable
data class OpsOrderPage(
    val items: List<OpsOrder> = emptyList(),
    val nextCursor: String? = null,
    val hasMore: Boolean = false,
)

@Serializable
data class OpsStatusLogsResult(val items: List<OpsStatusLog> = emptyList())

@Serializable
data class OpsAssignRequest(val caregiverId: String, val reason: String)

@Serializable
data class OpsReassignRequest(val caregiverId: String = "", val reason: String)

@Serializable
data class OpsForceCompleteRequest(val reason: String, val confirm: Boolean = true)

@Serializable
data class OpsIncidentRequest(
    val type: String,
    val level: String,
    val description: String,
)

@Serializable
data class OpsIncidentTicket(
    val id: String = "",
    val orderId: String = "",
    val orderNo: String = "",
    val type: String = "",
    val level: String = "",
    val description: String = "",
    val frozenCents: Long = 0,
    val createdAt: Long = 0,
)

/** GET /admin/incidents 的行（AdminIncidentItem）：与上报返回的 OpsIncidentTicket 字段口径不同。 */
@Serializable
data class OpsIncidentItem(
    val id: String = "",
    val orderId: String = "",
    val orderNo: String = "",
    val patientName: String = "",
    val skuName: String = "",
    val caregiverName: String = "",
    val type: String = "",
    val severity: String = "",
    val description: String = "",
    val status: String = "",
    val sos: Boolean = false,
    val frozenCents: Long = 0,
    val createdAt: Long = 0,
    val closedAt: Long = 0,
    val closeResult: String = "",
    val countyId: String = "",
)

@Serializable
data class OpsIncidentPage(
    val items: List<OpsIncidentItem> = emptyList(),
    val nextCursor: String? = null,
    val hasMore: Boolean = false,
)

/** GET /admin/compliance/expiring 的行（ExpiringItem）：source 取 CAREGIVER / PARTNER / VEHICLE。 */
@Serializable
data class OpsExpiringItem(
    val source: String = "",
    val ownerType: String = "",
    val ownerId: String = "",
    val ownerName: String = "",
    val countyId: String = "",
    val type: String = "",
    val expiresAt: Long = 0,
    val daysLeft: Int = 0,
    val expired: Boolean = false,
)

@Serializable
data class OpsExpiringResult(val items: List<OpsExpiringItem> = emptyList())

/** GET /admin/refunds 的行（RefundItem）：status PENDING → SUCCESS / FAILED。 */
@Serializable
data class OpsRefundItem(
    val id: String = "",
    val refundNo: String = "",
    val orderId: String = "",
    val orderNo: String = "",
    val channel: String = "",
    val amountCents: Long = 0,
    val reason: String = "",
    val status: String = "",
    val refundId: String = "",
    val refundedAt: Long = 0,
    val createdAt: Long = 0,
)

@Serializable
data class OpsRefundPage(
    val items: List<OpsRefundItem> = emptyList(),
    val nextCursor: String? = null,
    val hasMore: Boolean = false,
)

@Serializable
data class OpsCredential(
    val type: String = "",
    val verified: Boolean = false,
    val expiresAt: Long = 0,
)

@Serializable
data class OpsCaregiver(
    val id: String,
    val name: String,
    val countyId: String = "",
    val status: String = "ACTIVE",
    val rating: Int = 0,
    val completedOrders: Int = 0,
    val credentials: List<OpsCredential> = emptyList(),
    // 以下三项只服务演示稿；GET /admin/caregivers 不下发，远程模式留空由 OpsEligibility 按凭证推导。
    val title: String = "",
    val detailLine: String = "",
    val credentialLine: String = "",
    /** 距服务地点公里数：服务端无此字段，仅演示稿赋值。 */
    val distanceKm: Double = 0.0,
    /**
     * 距上次班次的休息小时数：服务端休息间隔校验只在派单时以 43001 拒绝，列表接口不下发该值，
     * 因此远程模式为 null（不做本地预判），演示稿显式赋值以复现「休息不足不可派单」的展示口径。
     */
    val restHours: Int? = null,
)

@Serializable
data class OpsCaregiverPage(
    val items: List<OpsCaregiver> = emptyList(),
    val nextCursor: String? = null,
    val hasMore: Boolean = false,
)

@Serializable
data class OpsOverview(
    val countyId: String = "",
    val date: String = "",
    val staffTotal: Int = 0,
    val staffActive: Int = 0,
    val systemActorCount: Int = 0,
    val caregiversActive: Int = 0,
    val pendingDispatch: Int = 0,
    val inServiceOrders: Int = 0,
    val openIncidents: Int = 0,
    val todayOrders: Int = 0,
    val todayGmvCents: Long = 0,
    val generatedAt: Long = 0,
    /** 待派超时数：GET /admin/dashboard/overview 不下发，由订单列表按 SlaRules 现算（两端同源）。 */
    val overdueDispatch: Int = 0,
    /** 今日已指派数：服务端无该指标；远程模式为 null（页面显示占位符），仅演示稿赋值。 */
    val todayAssigned: Int? = null,
)

@Serializable
data class OpsCandidate(
    val caregiverId: String,
    val name: String,
    val title: String,
    val ratingLabel: String,
    val detailLine: String,
    val credentialLine: String,
    val distanceKm: Double,
    val eligible: Boolean,
    val reason: String = "",
)

@Serializable
data class OpsMessage(
    val id: String,
    val title: String,
    val body: String,
    val timeLabel: String,
    val unread: Boolean = true,
    val tone: String = "amber", // amber / red / teal
    val target: String = "",
)

@Serializable
data class OpsPermissionItem(val allowed: Boolean, val text: String)
