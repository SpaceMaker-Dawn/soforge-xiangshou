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
    val countyName: String = "青禾县",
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
    val countyName: String = "青禾县",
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
    // 演示展示字段（远程模式由凭证与状态推导）
    val title: String = "护理员",
    val detailLine: String = "",
    val credentialLine: String = "",
    val distanceKm: Double = 0.0,
    val careAideLevel: Boolean = true,
    val restHours: Int = 12,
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
    // 演示/派生指标
    val overdueDispatch: Int = 0,
    val todayAssigned: Int = 0,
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
