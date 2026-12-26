package com.guardcare.data

import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.data.demo.DemoCaregiverRepository
import com.guardcare.data.demo.DemoCustomerRepository
import com.guardcare.data.demo.DraftPlanner
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.LocationPoint
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.CheckinGate
import com.guardcare.data.policy.EarningsSummary
import com.guardcare.data.policy.OrderProgress
import com.guardcare.data.policy.TaskProgress
import com.guardcare.data.policy.LocationPolicy
import com.guardcare.data.policy.OfferFilter
import com.guardcare.data.policy.ScheduleRules
import com.guardcare.data.validation.Validators
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DataTest {
    private val fixedNow = 1798161120000L // 2026-12-25 09:12 +08:00

    private fun <T> ApiResult<T>.ok(): T {
        assertTrue("expected success but was $this", this is ApiResult.Success)
        return (this as ApiResult.Success).data
    }

    private fun ApiResult<*>.errorCode(): Int {
        assertTrue("expected failure but was $this", this is ApiResult.Failure)
        return (this as ApiResult.Failure).error.code
    }

    @Test
    fun `validators cover phone code password email and consent`() {
        assertNull(Validators.phoneError("138 0013 6021"))
        assertNotNull(Validators.phoneError("12345"))
        assertNull(Validators.smsCodeError("123456"))
        assertNotNull(Validators.smsCodeError("12345"))
        assertNull(Validators.passwordError("abc12345"))
        assertNotNull(Validators.passwordError("short1"))
        assertNotNull(Validators.passwordError("abcdefgh"))
        assertNull(Validators.confirmPasswordError("abc12345", "abc12345"))
        assertNotNull(Validators.confirmPasswordError("abc12345", "abc12346"))
        assertNull(Validators.emailError("a@b.com"))
        assertNotNull(Validators.emailError("a@b"))
        assertNotNull(Validators.loginAgreementError(false))
        assertNull(Validators.consentCountError(true, 0))
        assertEquals("还需勾选 2 项告知与同意", Validators.consentCountError(false, 2))
    }

    @Test
    fun `location policy only collects in service window and enforces 500m geofence`() {
        assertFalse(LocationPolicy.shouldCollect(OrderStatus.DISPATCHING))
        assertFalse(LocationPolicy.shouldCollect(OrderStatus.COMPLETED))
        assertFalse(LocationPolicy.shouldCollect(OrderStatus.PENDING_CONFIRM))
        assertTrue(LocationPolicy.shouldCollect(OrderStatus.ACCEPTED))
        assertTrue(LocationPolicy.shouldCollect(OrderStatus.EN_ROUTE))
        assertTrue(LocationPolicy.shouldCollect(OrderStatus.IN_SERVICE))
        assertNull(LocationPolicy.disclosure(OrderStatus.COMPLETED))
        assertNotNull(LocationPolicy.disclosure(OrderStatus.EN_ROUTE))

        assertEquals(CheckinGate.Allowed, LocationPolicy.evaluateCheckin(OrderStatus.ACCEPTED, 500))
        val out = LocationPolicy.evaluateCheckin(OrderStatus.EN_ROUTE, 812)
        assertTrue(out is CheckinGate.OutOfGeofence)
        assertEquals(500, (out as CheckinGate.OutOfGeofence).limitM)
        assertEquals(812, out.distanceM)
        assertTrue(LocationPolicy.evaluateCheckin(OrderStatus.PENDING_CONFIRM, 10) is CheckinGate.StatusNotAllowed)
    }

    @Test
    fun `draft planner computes date and slot options`() {
        val dates = DraftPlanner.dateOptions(fixedNow)
        assertEquals(3, dates.size)
        assertTrue(dates[0].label.startsWith("今天"))
        assertTrue(dates[1].label.startsWith("明天"))
        assertEquals(2, DraftPlanner.slotOptions().size)
        val draft = DraftPlanner.withDateAndSlot(com.guardcare.data.model.OrderDraft(), 1, 1, fixedNow)
        assertTrue(draft.slotLabel.contains("14:00"))
        assertTrue(draft.scheduledEndAt > draft.scheduledStartAt)
    }

    @Test
    fun `customer demo flow login quote order pay confirm review`() = runBlocking {
        val repo = DemoCustomerRepository(now = { fixedNow })
        assertEquals(ErrorCodes.VALIDATION, repo.sendSmsCode("123").errorCode())
        assertEquals("123456", repo.sendSmsCode("13800136021").ok().devCode)
        assertEquals(20008, repo.loginBySms("13800136021", "000000").errorCode())
        val profile = repo.loginBySms("13800136021", "123456").ok()
        assertEquals("陈晓燕", profile.name)
        assertEquals("138****6021", profile.phoneMasked)

        // 邮箱登录：校验邮箱与密码规则，返回脱敏邮箱
        assertEquals(ErrorCodes.VALIDATION, repo.loginByEmail("bad-email", "abc12345").errorCode())
        assertEquals(20001, repo.loginByEmail("chen.xiaoyan@example.com", "short").errorCode())
        val emailProfile = repo.loginByEmail("chen.xiaoyan@example.com", "abc12345").ok()
        assertEquals("陈晓燕", emailProfile.name)
        assertEquals("", emailProfile.phoneMasked)
        assertEquals("ch***@example.com", emailProfile.emailMasked)
        // 重新用手机号登录回到手机号身份
        repo.loginBySms("13800136021", "123456").ok()

        // 首页种子：进行中订单
        val active = repo.activeOrder()
        assertNotNull(active)
        assertEquals("GC2612250142", active!!.orderNo)
        assertEquals(OrderStatus.IN_SERVICE, active.status)

        // 预约草稿：未勾选同意不能创建订单
        repo.startDraft("escort_half")
        val draft0 = repo.draft.value
        assertFalse(draft0.consentsReady())
        assertEquals(ErrorCodes.VALIDATION, repo.createOrder().errorCode())
        val quote = repo.createQuote().ok()
        assertEquals(12800L, quote.totalCents)

        repo.updateDraft {
            it.copy(
                consentRisk = true,
                consentPrivacy = true,
                consentContract = true,
                remark = "老人耳背，请说方言",
            )
        }
        val order = repo.createOrder().ok()
        assertEquals(OrderStatus.PENDING_PAY, order.status)
        assertEquals(12800L, order.totalCents)
        assertEquals(0L, order.paidCents)

        val paid = repo.payOrder(order.id).ok()
        assertEquals(OrderStatus.DISPATCHING, paid.status)
        assertEquals("PAID", paid.paymentStatus)
        assertEquals(12800L, paid.paidCents)
        // 重复支付被状态机拒绝
        assertEquals(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, repo.payOrder(order.id).errorCode())

        // 进行中订单确认完成 → 评价
        val completed = repo.confirmComplete(active.id).ok()
        assertEquals(OrderStatus.COMPLETED, completed.status)
        assertEquals("已确认", completed.handover?.statusLabel)
        assertEquals(ErrorCodes.VALIDATION, repo.submitReview(active.id, 0, emptyList(), "").errorCode())
        val reviewed = repo.submitReview(active.id, 5, listOf("准时到院"), "很放心").ok()
        assertEquals(5, reviewed.reviewStars)
        assertEquals("很放心", reviewed.reviewText)

        // 异议 / 通知 / 发票 / 售后
        assertTrue(repo.raiseObjection(order.id) is ApiResult.Success)
        val beforeUnread = repo.unreadNotificationCount()
        repo.markAllNotificationsRead()
        assertEquals(0, repo.unreadNotificationCount())
        assertTrue(beforeUnread > 0)
        assertTrue(repo.submitInvoice(InvoiceRequest(order.id, "个人", email = "a@b.com")) is ApiResult.Failure)
        assertTrue(repo.submitInvoice(InvoiceRequest(active.id, "个人", email = "a@b.com")) is ApiResult.Success)
        assertTrue(repo.submitAfterSales(AfterSalesRequest(order.id, "服务记录缺失", "取号后没有看到凭证照片")) is ApiResult.Success)
        assertEquals(ErrorCodes.VALIDATION, repo.submitAfterSales(AfterSalesRequest(order.id, "其他", "太短")).errorCode())

        // 家人档案保存与新增
        val patient = repo.patients.value.first()
        assertTrue(repo.savePatient(patient.copy(note = "耳背，请说方言；采血后按压 5 分钟")) is ApiResult.Success)
        assertTrue(repo.patients.value.first().note.contains("按压"))
        assertTrue(repo.savePatient(patient.copy(id = "", name = "李建国", relation = "父亲", note = "腿脚不便")) is ApiResult.Success)
        assertEquals(2, repo.patients.value.size)
        val added = repo.patients.value.last()
        assertTrue(com.guardcare.core.Ulid.isValid(added.id))
        assertFalse(added.isDefault)
        repo.updateDraft { it.copy(patientId = added.id) }
        assertEquals(added.id, repo.draft.value.patientId)
    }

    @Test
    fun `caregiver demo flow offer accept checkin tasks handover earnings incident`() = runBlocking {
        var clock = fixedNow
        val repo = DemoCaregiverRepository(now = { clock })
        assertEquals(3, repo.offers.value.size)
        assertEquals("123456", repo.sendSmsCode("13905138842").ok().devCode)
        assertEquals("周春梅", repo.loginBySms("13905138842", "123456").ok().name)
        assertTrue(repo.eligibility.value!!.canAccept)

        // 接单池筛选
        assertEquals(1, repo.offers.value.count { OfferFilter.matches("陪诊", it.categoryFilter) })
        assertEquals(3, repo.offers.value.count { OfferFilter.matches(OfferFilter.ALL, it.categoryFilter) })

        // 拒单需原因
        val rejectTarget = repo.offers.value.first()
        assertEquals(ErrorCodes.VALIDATION, repo.rejectOffer(rejectTarget.id, "").errorCode())
        assertTrue(repo.rejectOffer(rejectTarget.id, "时间冲突") is ApiResult.Success)
        assertEquals(2, repo.offers.value.size)

        // 接单：生成 ACCEPTED 任务
        val offer = repo.offers.value.first { it.categoryFilter == "陪诊" }
        val accepted = repo.acceptOffer(offer.id).ok()
        assertEquals(OrderStatus.ACCEPTED, accepted.status)
        assertEquals(9600L, accepted.payCents)
        assertEquals(7, accepted.tasks.size)
        assertEquals(1, repo.offers.value.size)

        // 超出 500m 围栏 → 43010
        assertEquals(ErrorCodes.CHECKIN_OUT_OF_GEOFENCE, repo.checkin(accepted.id, 812).errorCode())
        val checkedIn = repo.checkin(accepted.id, 42).ok()
        assertEquals(OrderStatus.IN_SERVICE, checkedIn.status)
        assertEquals(42, checkedIn.checkinDistanceM)
        // 定位窗口：服务中允许上报，完成后不允许
        assertTrue(repo.submitLocations(accepted.id, listOf(LocationPoint(30.0, 120.0, fixedNow))) is ApiResult.Success)

        // 任务清单勾选
        val firstTask = checkedIn.tasks.first()
        val toggled = repo.toggleTaskItem(accepted.id, firstTask.id).ok()
        assertTrue(toggled.tasks.first { it.id == firstTask.id }.done)
        assertEquals(1, toggled.doneCount)

        // 记录照片 + 交接单提交 → PENDING_CONFIRM + 新增待结算
        val withPhoto = repo.addPhoto(accepted.id, "检验科").ok()
        assertEquals(1, withPhoto.photos.size)
        val earningsBefore = repo.earnings.value.size
        val submitted = repo.submitHandover(accepted.id, "已向家属汇报，老人状态平稳。", "已电话汇报").ok()
        assertEquals(OrderStatus.PENDING_CONFIRM, submitted.status)
        assertTrue(submitted.handoverSubmitted)
        assertEquals(earningsBefore + 1, repo.earnings.value.size)
        assertEquals("ACCRUED", repo.earnings.value.first().status)

        // 已提交交接单后不再接受定位上报（不在服务窗口）
        assertEquals(ErrorCodes.FORBIDDEN, repo.submitLocations(accepted.id, listOf(LocationPoint(30.0, 120.0, fixedNow))).errorCode())

        // 异常上报 → 冻结该单结算
        val ticket = repo.reportIncident(IncidentRequest(accepted.id, "患者身体不适", "一般 · 可继续服务", "10:20 老人头晕，已扶坐并叫护士。")).ok()
        assertTrue(ticket.frozen)
        assertEquals("FROZEN", repo.earnings.value.first { it.orderNo == accepted.orderNo }.status)

        // 资质更新进入审核中；排班保存
        val msg = repo.updateCredential("HEALTH_CERT", "新证已上传").ok()
        assertTrue(msg.contains("核验"))
        assertEquals("审核中", repo.credentialByType("HEALTH_CERT")!!.statusLabel)
        val schedule = repo.schedule.value!!.copy(nightShiftAllowed = false)
        assertTrue(repo.saveSchedule(schedule) is ApiResult.Success)
        assertFalse(repo.schedule.value!!.nightShiftAllowed)
        assertEquals(4, ScheduleRules.availableDayCount(repo.schedule.value!!.days.map { it.value }))
    }

    @Test
    fun `order progress maps statuses to steps and labels`() {
        assertEquals(0, OrderProgress.doneCount(OrderStatus.PENDING_PAY))
        assertEquals(1, OrderProgress.doneCount(OrderStatus.PAID))
        assertEquals(1, OrderProgress.doneCount(OrderStatus.DISPATCHING))
        assertEquals(2, OrderProgress.doneCount(OrderStatus.ASSIGNED))
        assertEquals(3, OrderProgress.doneCount(OrderStatus.EN_ROUTE))
        assertEquals(4, OrderProgress.doneCount(OrderStatus.IN_SERVICE))
        assertEquals(5, OrderProgress.doneCount(OrderStatus.PENDING_CONFIRM))
        assertEquals(6, OrderProgress.doneCount(OrderStatus.COMPLETED))
        assertEquals(4, OrderProgress.currentIndex(OrderStatus.IN_SERVICE))
        assertEquals(5, OrderProgress.currentIndex(OrderStatus.PENDING_CONFIRM))
        assertNull(OrderProgress.currentIndex(OrderStatus.COMPLETED))
        assertNull(OrderProgress.currentIndex(OrderStatus.CANCELLED))

        val base = com.guardcare.data.demo.DemoCustomerRepository(now = { fixedNow })
        runBlocking { base.loginBySms("13800136021", "123456") }
        val active = base.activeOrder()!!
        assertEquals("陪诊进行中", OrderProgress.displayLabel(active))
        assertEquals("已完成", OrderProgress.displayLabel(active.copy(status = OrderStatus.COMPLETED)))
        assertEquals("已支付 · 待派单", OrderProgress.displayLabel(active.copy(status = OrderStatus.DISPATCHING)))
    }

    @Test
    fun `task progress and earnings summary follow design rules`() = runBlocking {
        val repo = DemoCaregiverRepository(now = { fixedNow })
        val task = repo.tasks.value.first { it.status == OrderStatus.IN_SERVICE }
        assertEquals(3, task.doneCount)
        assertEquals(7, task.totalCount)
        assertEquals(4, TaskProgress.remainingTitles(task).size)
        assertTrue(TaskProgress.hint(task).startsWith("已完成 3 / 7 项"))
        assertTrue(TaskProgress.hasCheckedIn(task))
        assertFalse(TaskProgress.canCheckin(task))

        val summary = EarningsSummary.from(repo.earnings.value)
        assertEquals(33600L, summary.accruedCents)
        assertEquals(2600L, summary.frozenCents)
        assertEquals(31600L, summary.settledCents)
        assertEquals(65200L, summary.totalCents)
    }

    @Test
    fun `expired offer cannot be accepted and returns 43002`() = runBlocking {
        var clock = fixedNow
        val repo = DemoCaregiverRepository(now = { clock })
        val offer = repo.offers.value.first()
        clock += 91_000L
        assertEquals(ErrorCodes.OFFER_EXPIRED, repo.acceptOffer(offer.id).errorCode())
        assertTrue(repo.offers.value.none { it.id == offer.id })
        repo.refreshOffers()
        assertEquals(3, repo.offers.value.size)
    }
}
