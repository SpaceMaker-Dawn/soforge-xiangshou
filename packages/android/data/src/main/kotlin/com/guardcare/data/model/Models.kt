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

/**
 * 委托人档案（GET /app/me → CustomerProfileDTO）。
 *
 * ISS-20：服务端对无 customer_profiles 记录的用户返回 `relationLabel="家属"`、`cityLine`/`defaultHospitalName`
 * 为空串，因此这里不再保留演示默认值——缺字段就是空串，由页面显式处理，不让演示值冒充生产数据。
 */
@Serializable
data class CustomerProfile(
    val id: String,
    val name: String,
    val phoneMasked: String,
    val emailMasked: String = "",
    /** 与患者的关系称谓；服务端无档案时给「家属」。 */
    val relationLabel: String = "",
    /** 服务端不下发常驻城市描述，空串表示无该信息。 */
    val cityLine: String = "",
    val countyId: String = "",
    val countyName: String = "",
    val defaultHospitalName: String = "",
    val avatarText: String = "",
)

/**
 * 被服务人档案。列表接口（GET /app/patients）只下发脱敏姓名与关系，
 * 敏感字段（证件号、默认医院名、授权状态）不在列表内，故不再给演示默认值。
 */
@Serializable
data class Patient(
    val id: String,
    /** 服务端列表给脱敏姓名（`nameMasked`），详情才给全名；本页展示以脱敏值为准。 */
    val name: String,
    /** 展示用关系文本（服务端 relationText = 自定义称谓优先，其次枚举中文名）。 */
    val relation: String,
    /** 关系枚举码（FATHER/MOTHER/SPOUSE/CHILD/…）：POST /app/patients 必填。 */
    val relationCode: String = "",
    val gender: String = "",
    val birthYear: Int = 0,
    val age: Int = 0,
    /** 县区 id：建档（POST /app/patients）必填，来自 /app/me，无档案县区时回落到 GET /app/meta/config 的县列表。 */
    val countyId: String = "",
    val countyName: String = "",
    /** 列表接口不下发默认医院名（只有 defaultHospitalId），空串由页面显示「未设置」。 */
    val defaultHospital: String = "",
    /** 默认医院 id：详情接口 `patient.defaultHospitalId` 下发，建档/编辑要回传该 id 而非医院名。 */
    val defaultHospitalId: String = "",
    val note: String = "",
    /** 证件号脱敏值只在详情 `sensitiveMasked.idCardMasked` 中，列表为空串。 */
    val idCardMasked: String = "",
    /**
     * 代办授权状态：服务端没有「按患者读授权态」的端点（授权书按单签署，§3.9.6），
     * 因此远程模式为 null=未知，仅演示稿显式赋值。
     */
    val authorized: Boolean? = null,
    val authorizationScope: String = "",
    val authorizationValidUntil: String = "",
    /** 服务端 `isDefault`：列表与详情都下发，未读到前不宣称「默认就诊人」。 */
    val isDefault: Boolean = false,
    /** OWNER / MEMBER（服务端 `myRole`）；空串表示未知。 */
    val myRole: String = "",
    /** 共享成员数（不含本人）。 */
    val sharedMemberCount: Int = 0,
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
    /** 院区/楼栋：`GET /app/catalog/hospitals` 不下发该字段，空串由页面省略。 */
    val campus: String = "",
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

/**
 * 订单（GET /app/orders、/app/orders/{id} → CustomerOrder）。
 *
 * ISS-20：`paymentStatus`/`campus`/`contractVersion` 原默认值是演示稿的脏值（一律 PAID、一律「门诊楼」、
 * 一律 v2026-12），服务端缺字段时会被 Kotlin 默认值冒充，现改为空串由页面显式处理。
 * 共享单可见性（§3.9.7）字段与服务端同名，服务端在每个订单载荷上都下发。
 */
@Serializable
data class CustomerOrder(
    val id: String,
    val orderNo: String,
    val skuCode: String,
    val skuName: String,
    val category: String = "ESCORT",
    val status: String,
    val paymentStatus: String = "",
    val patientId: String,
    val patientName: String,
    val patientRelation: String,
    val patientAge: Int,
    val patientGender: String = "女",
    val hospitalName: String,
    /** 下单必填的医院 id；改期（reschedule）也要回传，故随订单一并下发。 */
    val hospitalId: String = "",
    /** 医院所属县域 id：服务端据此校验县域边界，客户端只透传展示。 */
    val hospitalCountyId: String = "",
    val campus: String = "",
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
    val contractVersion: String = "",
    /** 假单主（共享患者的非下单人）看到该单为只读：不可支付、确认、评价、取消、改期。 */
    val isOwnOrder: Boolean = false,
    val readOnly: Boolean = false,
    /** 下单人脱敏信息（共享单场景展示「由 xx 下单」）；本人下单时服务端也可能省略。 */
    val orderedBy: OrderedByInfo? = null,
    /** 患者脱敏姓名：共享视图下以此为准展示，`patientName` 可能是全名。 */
    val patientMaskedName: String = "",
    val createdAt: Long,
    val updatedAt: Long,
) {
    val isCompleted: Boolean get() = status == OrderStatus.COMPLETED
}

/** 下单人信息（服务端 OrderedByInfo）。 */
@Serializable
data class OrderedByInfo(
    val nameMasked: String = "",
    val relationLabel: String = "",
)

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

/**
 * POST /app/orders 请求体（服务端 CreateCustomerOrderInput）。
 *
 * ISS-11：三个版本串（告知 / 合同 / 授权书）由服务端在下单时硬比对，来源是
 * `GET /app/compliance/consents/current`，因此这里不再写死 `*-2026-12` 默认值，
 * 由仓库层在下单前取到当前版本再填入（取不到版本就拒单，不发脏值）。
 */
@Serializable
data class CreateOrderRequest(
    val skuCode: String,
    val patientId: String,
    val hospitalId: String,
    val hospitalName: String,
    val scheduledStartAt: Long,
    val scheduledEndAt: Long,
    val remark: String,
    val consentVersion: String,
    val contractVersion: String,
    val authorizationVersion: String,
)

/**
 * 合规文书的当前版本（GET /app/compliance/consents/current）。
 * 授权书版本只在订单提交与改期时使用（服务端 ensureRescheduledAuthorization 续签窗口）。
 */
@Serializable
data class ComplianceVersions(
    val consentVersion: String = "",
    val contractVersion: String = "",
    val authorizationVersion: String = "",
)

@Serializable
data class ReviewRequest(val stars: Int, val tags: List<String> = emptyList(), val text: String = "")

// ---------------- 接单端（caregiver-android） ----------------

/**
 * 接单端档案（GET /caregiver/me）。字段默认值一律中性：服务端缺字段时页面显示「未读取」，
 * 不再把演示值（青禾县 / 4.9 / 128 / 99%）带进远程模式（ISS-20）。
 */
@Serializable
data class CaregiverProfile(
    val id: String,
    val name: String,
    val phoneMasked: String,
    /** 登录手机号脱敏值：/caregiver/me 只回 phoneMasked，该值由端侧按输入号码推导。 */
    val registeredPhoneMasked: String = "",
    val countyId: String = "",
    val countyName: String = "",
    /** 档案状态：ONBOARDING / ACTIVE / SUSPENDED / BLACKLISTED（服务端词表）。 */
    val status: String = "",
    /** 服务端下发的岗位名快照，无档案时为「陪诊员 · 护理员」。 */
    val title: String = "",
    /** 评分按 x10 存库、下发时 /10；0 分与「无评分」在服务端同形，故用可空区分演示与远程。 */
    val rating: Double? = null,
    val completedOrders: Int? = null,
    /** /caregiver/me 无「位置描述」与「准时率」数据源，仅演示模式填充。 */
    val locationLine: String = "",
    val onTimeRate: Int? = null,
    val avatarText: String = "",
    /** 服务端当前恒回空数组（self_profile.go），保留字段以便后续接入技能标签。 */
    val skills: List<String> = emptyList(),
    /** 建档时刻（Unix 毫秒，取 caregivers.created_at）。 */
    val joinedAt: Long = 0,
)

@Serializable
data class EligibilityCheck(
    val code: String,
    val title: String,
    val detail: String,
    val statusLabel: String,
    val passed: Boolean,
)

/**
 * 接单端资格自检（GET /caregiver/me/eligibility）。
 * 服务端只发 canAccept / missingReasons / insuranceEffective / healthCertExpiresOn / checks，
 * 休息间隔、医院准入、保单尾号没有服务端数据源（self_eligibility.go 明确省略），因此这些字段默认值取中性值，
 * 只在演示夹具里显式赋值（ISS-20）。
 */
@Serializable
data class Eligibility(
    val canAccept: Boolean,
    val missingReasons: List<String> = emptyList(),
    val insuranceEffective: Boolean = false,
    val insurancePolicyTail: String = "",
    val healthCertExpiresOn: String = "",
    val restHoursSinceLast24hShift: Int = 0,
    val restHoursRequired: Int = 0,
    val hospitalAdmissionValid: Boolean = false,
    val hospitalName: String = "",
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

/**
 * 接单端收益行（GET /caregiver/earnings）。`amountCents` 是账本 gross_cents＝计提基数，
 * 到手金额取 `payableCents`（＝ netCents - deductedCents，服务端算好），端侧不再自己减费率。
 */
@Serializable
data class EarningItem(
    val id: String,
    /** 账本行 ULID；订单标识由 orderId/orderNo 给出（PRE-28 起 id 不再等于订单 id）。 */
    val orderId: String = "",
    val orderNo: String,
    val title: String,
    val dateLabel: String,
    val status: String,
    val amountCents: Long,
    val orderPaidCents: Long,
    val platformFeeCents: Long,
    /** net_cents 快照（计提时点费率），费率调整不回溯。 */
    val netCents: Long = 0,
    /** 事故/退款扣减，SETTLED 前可能发生。 */
    val deductedCents: Long = 0,
    /** 到手应得＝netCents - deductedCents，由服务端给出。 */
    val payableCents: Long = 0,
    /** 可结算时刻（completed_at + holdDays），Unix 毫秒。 */
    val availableAt: Long = 0,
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
    /** 提交/更新时刻（Unix 毫秒，取 caregiver_credentials.created_at）；演示件显式赋值，远程缺值为 0。 */
    val submittedAt: Long = 0,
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
