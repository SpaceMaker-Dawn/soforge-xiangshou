package com.guardcare.data.model

import kotlinx.serialization.Serializable

/** 订单状态枚举：与 docs/工程规范与约定.md、服务端状态机一致，客户端只展示不重写规则。 */
object OrderStatus {
    const val DRAFT = "DRAFT"
    const val PENDING_PAY = "PENDING_PAY"
    const val PAID = "PAID"
    const val DISPATCHING = "DISPATCHING"
    const val ASSIGNED = "ASSIGNED"
    const val ACCEPTED = "ACCEPTED"
    const val EN_ROUTE = "EN_ROUTE"
    const val IN_SERVICE = "IN_SERVICE"
    const val PENDING_CONFIRM = "PENDING_CONFIRM"
    const val COMPLETED = "COMPLETED"
    const val CANCELLED = "CANCELLED"
    const val REFUNDING = "REFUNDING"
    const val REFUNDED = "REFUNDED"
    const val AFTER_SALES = "AFTER_SALES"

    fun label(status: String): String = when (status) {
        DRAFT -> "草稿"
        PENDING_PAY -> "待支付"
        PAID -> "已支付 · 待派单"
        DISPATCHING -> "已支付 · 待派单"
        ASSIGNED -> "已派单 · 待接单"
        ACCEPTED -> "已接单"
        EN_ROUTE -> "前往中"
        IN_SERVICE -> "服务中"
        PENDING_CONFIRM -> "待家属确认"
        COMPLETED -> "已完成"
        CANCELLED -> "已取消"
        REFUNDING -> "退款中"
        REFUNDED -> "已退款"
        AFTER_SALES -> "售后处理中"
        else -> status
    }

    fun isActive(status: String): Boolean = status in setOf(
        PAID, DISPATCHING, ASSIGNED, ACCEPTED, EN_ROUTE, IN_SERVICE, PENDING_CONFIRM, AFTER_SALES,
    )
}

@Serializable
data class SmsCodeResult(
    val sent: Boolean = true,
    val devCode: String? = null,
    val retryAfterSeconds: Int = 60,
)

@Serializable
data class AuthSession(
    val accessToken: String,
    val refreshToken: String,
    val accessExpiresAt: Long,
    val refreshExpiresAt: Long,
)

@Serializable
data class SendSmsRequest(val phone: String)

@Serializable
data class SmsVerifyRequest(val phone: String, val code: String)

@Serializable
data class RefreshRequest(val refreshToken: String)

@Serializable
data class EmailLoginRequest(val email: String, val password: String)

// ---------------- 委托人端（customer-android） ----------------

@Serializable
data class CustomerProfile(
    val id: String,
    val name: String,
    val phoneMasked: String,
    val emailMasked: String = "",
    val relationLabel: String = "女儿",
    val cityLine: String = "在杭州工作",
    val countyId: String = "",
    val countyName: String = "青禾县",
    val defaultHospitalName: String = "青禾县人民医院",
    val avatarText: String = "燕",
)

@Serializable
data class Patient(
    val id: String,
    val name: String,
    val relation: String,
    val gender: String = "女",
    val birthYear: Int = 1958,
    val age: Int = 68,
    val countyName: String = "青禾县",
    val defaultHospital: String = "青禾县人民医院",
    val note: String = "",
    val idCardMasked: String = "",
    val authorized: Boolean = true,
    val authorizationScope: String = "下单、取号、陪同检查、取药、取报告",
    val authorizationValidUntil: String = "2027-06-30",
    val isDefault: Boolean = true,
)

@Serializable
data class ServiceSku(
    val code: String,
    val name: String,
    val categoryLabel: String,
    val shortDesc: String,
    val priceCents: Long,
    val priceSuffix: String,
    val includes: String,
    val excludes: String,
    val unitLabel: String = "次",
)

@Serializable
data class Hospital(
    val id: String,
    val name: String,
    val campus: String = "门诊楼",
)

@Serializable
data class QuoteLine(val code: String, val label: String, val amountCents: Long)

@Serializable
data class Quote(
    val quoteId: String,
    val skuCode: String,
    val skuName: String,
    val lines: List<QuoteLine>,
    val totalCents: Long,
    val expiresAt: Long,
)

@Serializable
data class OrderDraft(
    val skuCode: String = "escort_half",
    val patientId: String = "",
    val hospitalName: String = "青禾县人民医院",
    val dateLabel: String = "",
    val slotLabel: String = "",
    val scheduledStartAt: Long = 0L,
    val scheduledEndAt: Long = 0L,
    val remark: String = "",
    val consentRisk: Boolean = false,
    val consentPrivacy: Boolean = false,
    val consentContract: Boolean = false,
) {
    fun consentsReady(): Boolean = consentRisk && consentPrivacy && consentContract
}

@Serializable
data class OrderTimelineItem(
    val timeLabel: String,
    val title: String,
    val desc: String,
    val done: Boolean = true,
    val current: Boolean = false,
)

@Serializable
data class HandoverTask(val name: String, val timeLabel: String, val done: Boolean = true)

@Serializable
data class ServicePhoto(val timeLabel: String, val label: String)

@Serializable
data class HandoverSheet(
    val orderNo: String,
    val dateLabel: String,
    val patientLine: String,
    val caregiverLine: String,
    val timeRange: String,
    val durationLabel: String,
    val tasks: List<HandoverTask>,
    val photos: List<ServicePhoto>,
    val note: String,
    val signerName: String,
    val signedAtLabel: String,
    val locationLine: String,
    val statusLabel: String = "待家属确认",
    val retainYears: Int = 5,
)

@Serializable
data class CustomerOrder(
    val id: String,
    val orderNo: String,
    val skuCode: String,
    val skuName: String,
    val category: String = "ESCORT",
    val status: String,
    val paymentStatus: String = "PAID",
    val patientId: String,
    val patientName: String,
    val patientRelation: String,
    val patientAge: Int,
    val patientGender: String = "女",
    val hospitalName: String,
    val campus: String = "门诊楼",
    val scheduledDateLabel: String,
    val scheduledSlotLabel: String,
    val scheduledStartAt: Long,
    val scheduledEndAt: Long,
    val totalCents: Long,
    val paidCents: Long,
    val remark: String = "",
    val caregiverId: String? = null,
    val caregiverName: String? = null,
    val caregiverTitle: String? = null,
    val caregiverStats: String? = null,
    val caregiverPhoneMasked: String? = null,
    val caregiverTags: List<String> = emptyList(),
    val checkinAt: Long? = null,
    val checkinDistanceM: Int? = null,
    val dutyTitle: String? = null,
    val dutyFoot: String? = null,
    val dutyTimeLabel: String? = null,
    val timeline: List<OrderTimelineItem> = emptyList(),
    val handover: HandoverSheet? = null,
    val photos: List<ServicePhoto> = emptyList(),
    val reviewStars: Int? = null,
    val reviewText: String? = null,
    val reviewTags: List<String> = emptyList(),
    val contractVersion: String = "v2026-12",
    val createdAt: Long,
    val updatedAt: Long,
) {
    val isCompleted: Boolean get() = status == OrderStatus.COMPLETED
}

@Serializable
data class CustomerNotification(
    val id: String,
    val title: String,
    val body: String,
    val timeLabel: String,
    val read: Boolean = false,
    val target: String = "",
)

@Serializable
data class ContractSection(val heading: String, val body: String)

@Serializable
data class ContractDoc(
    val id: String,
    val title: String,
    val version: String,
    val summary: String,
    val sections: List<ContractSection>,
)

@Serializable
data class InvoiceRequest(
    val orderId: String,
    val title: String,
    val taxNo: String = "",
    val email: String,
    val note: String = "",
)

@Serializable
data class AfterSalesRequest(
    val orderId: String,
    val type: String,
    val description: String,
)

@Serializable
data class CreateOrderRequest(
    val skuCode: String,
    val patientId: String,
    val hospitalName: String,
    val scheduledStartAt: Long,
    val scheduledEndAt: Long,
    val remark: String,
    val consentVersion: String = "consent-2026-12",
    val contractVersion: String = "contract-2026-12",
)

@Serializable
data class ReviewRequest(val stars: Int, val tags: List<String> = emptyList(), val text: String = "")

// ---------------- 接单端（caregiver-android） ----------------

@Serializable
data class CaregiverProfile(
    val id: String,
    val name: String,
    val phoneMasked: String,
    val registeredPhoneMasked: String = "",
    val countyName: String = "青禾县",
    val title: String = "陪诊员 · 护理员",
    val locationLine: String = "青禾县本地",
    val rating: Double = 4.9,
    val completedOrders: Int = 128,
    val onTimeRate: Int = 99,
    val avatarText: String = "梅",
)

@Serializable
data class EligibilityCheck(
    val code: String,
    val title: String,
    val detail: String,
    val statusLabel: String,
    val passed: Boolean,
)

@Serializable
data class Eligibility(
    val canAccept: Boolean,
    val missingReasons: List<String> = emptyList(),
    val insuranceEffective: Boolean = true,
    val insurancePolicyTail: String = "7726",
    val healthCertExpiresOn: String = "2027-03-12",
    val restHoursSinceLast24hShift: Int = 16,
    val restHoursRequired: Int = 8,
    val hospitalAdmissionValid: Boolean = true,
    val hospitalName: String = "青禾县人民医院",
    val checks: List<EligibilityCheck> = emptyList(),
)

@Serializable
data class Offer(
    val id: String,
    val categoryLabel: String,
    val categoryFilter: String,
    val title: String,
    val timeLabel: String,
    val location: String,
    val distanceKm: Double,
    val tags: List<String> = emptyList(),
    val urgentTag: String? = null,
    val payCents: Long,
    val payNote: String = "",
    val patientName: String = "",
    val patientLine: String,
    val requirementLine: String,
    val expiresAtMs: Long,
    val skuName: String = "",
    val durationHours: Int = 4,
    val requiresCareAide: Boolean = false,
    val orderPaidCents: Long = 0,
    val platformFeeCents: Long = 0,
)

@Serializable
data class CaregiverTaskItem(
    val id: String,
    val title: String,
    val hint: String,
    val done: Boolean = false,
    val doneAtLabel: String? = null,
)

@Serializable
data class CaregiverTask(
    val id: String,
    val orderNo: String,
    val skuName: String,
    val patientName: String,
    val patientLine: String,
    val patientNote: String,
    val familyLine: String,
    val familyPhoneMasked: String,
    val hospitalName: String,
    val campus: String,
    val addressLine: String,
    val timeLabel: String,
    val scheduledStartAt: Long,
    val scheduledEndAt: Long,
    val status: String,
    val statusLabel: String,
    val payCents: Long,
    val orderPaidCents: Long,
    val platformFeeCents: Long,
    val checkinAt: Long? = null,
    val checkinDistanceM: Int? = null,
    val tasks: List<CaregiverTaskItem> = emptyList(),
    val photos: List<ServicePhoto> = emptyList(),
    val note: String = "",
    val notifyWay: String = "已电话汇报",
    val handoverNote: String = "",
    val signedAtLabel: String = "",
    val handoverSubmitted: Boolean = false,
    val reviewStars: Int? = null,
    val reviewText: String? = null,
    val history: Boolean = false,
    val settlementStatus: String = "ACCRUED",
    val timeline: List<OrderTimelineItem> = emptyList(),
    val locationLine: String = "青禾县人民医院 · 门诊楼 1F",
    val distanceM: Int = 186,
) {
    val doneCount: Int get() = tasks.count { it.done }
    val totalCount: Int get() = tasks.size
}

@Serializable
data class EarningItem(
    val id: String,
    val orderNo: String,
    val title: String,
    val dateLabel: String,
    val status: String,
    val amountCents: Long,
    val orderPaidCents: Long,
    val platformFeeCents: Long,
    val settleableOn: String = "",
    val paidOnLabel: String? = null,
    val note: String = "",
    val timeline: List<OrderTimelineItem> = emptyList(),
)

@Serializable
data class Credential(
    val id: String,
    val type: String,
    val title: String,
    val detail: String,
    val statusLabel: String,
    val valid: Boolean,
    val expiresOn: String? = null,
)

@Serializable
data class ScheduleDay(
    val dayLabel: String,
    val dateLabel: String,
    val value: String, // FULL / AM / PM / OFF
)

@Serializable
data class CaregiverSchedule(
    val days: List<ScheduleDay>,
    val nightShiftAllowed: Boolean = true,
    val notifyLead: String = "30 分钟前",
)

@Serializable
data class IncidentTicket(
    val id: String,
    val orderId: String,
    val orderNo: String,
    val type: String,
    val level: String,
    val description: String,
    val createdAt: Long,
    val frozen: Boolean = true,
)

@Serializable
data class IncidentRequest(
    val orderId: String,
    val type: String,
    val level: String,
    val description: String,
    val sos: Boolean = false,
)

@Serializable
data class CheckinRequest(
    val orderId: String,
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    val accuracyM: Int = 0,
    val distanceM: Int = 0,
    val photoFileId: String? = null,
)

@Serializable
data class HandoverRequest(
    val orderId: String,
    val note: String,
    val notifyWay: String,
)

@Serializable
data class LocationPoint(
    val lat: Double,
    val lng: Double,
    val atMs: Long,
    val accuracyM: Int = 0,
)

/** 资质提交体：fileId 由 files/presign → PUT → files/complete 三段式拿到，服务端拒绝空值（42200）。 */
@Serializable
data class CredentialUpdateRequest(
    val type: String,
    val note: String = "",
    val fileId: String = "",
)

@Serializable
data class ApiMessage(val message: String = "ok")
