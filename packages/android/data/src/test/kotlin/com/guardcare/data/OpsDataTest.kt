package com.guardcare.data

import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.data.demo.DemoOpsRepository
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.OpsEligibility
import com.guardcare.data.policy.OpsPermissions
import com.guardcare.data.policy.SlaRules
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class OpsDataTest {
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
    fun `sla rules compute elapsed overdue meter and remaining labels`() {
        val createdAt = fixedNow - 372_000L
        assertEquals(372L, SlaRules.elapsedSeconds(createdAt, fixedNow))
        assertEquals("6:12", SlaRules.elapsedClock(372))
        assertTrue(SlaRules.isOverdue(createdAt, fixedNow))
        assertFalse(SlaRules.isOverdue(fixedNow - 299_000L, fixedNow))
        assertTrue(SlaRules.isOverdue(fixedNow - 300_000L, fixedNow))
        assertEquals(41, SlaRules.meterPercent(createdAt, fixedNow))
        assertEquals(528L, SlaRules.remainingToBreachSeconds(createdAt, fixedNow))
        assertEquals("剩 8 分 48 秒", SlaRules.remainingLabel(createdAt, fixedNow))
        assertEquals("已超 1 分 40 秒", SlaRules.remainingLabel(fixedNow - 1_000_000L, fixedNow))
        assertEquals(100, SlaRules.meterPercent(fixedNow - 3_600_000L, fixedNow))
    }

    @Test
    fun `ops eligibility requires care aide credential for inpatient night orders`() {
        runBlocking {
            val repo = DemoOpsRepository(now = { fixedNow })
            repo.verifyMfa("demo-mfa-token", "123456")
            val night = repo.orders.value.first { it.orderNo == "GC2612250138" }
            val escort = repo.orders.value.first { it.orderNo == "GC2612250136" }
            assertTrue(OpsEligibility.requiresCareAide(night))
            assertFalse(OpsEligibility.requiresCareAide(escort))
            assertTrue(OpsEligibility.requiredCredentialTypes(night).contains("CARE_AIDE_LEVEL"))
            assertFalse(OpsEligibility.requiredCredentialTypes(escort).contains("CARE_AIDE_LEVEL"))

            val candidates = repo.candidatesFor(night)
            assertEquals(3, candidates.size)
            assertEquals(2, candidates.count { it.eligible })
            val liu = candidates.first { it.name == "刘芳" }
            assertFalse(liu.eligible)
            assertTrue(liu.reason.contains("休息间隔"))
        }
    }

    @Test
    fun `permissions list matches casbin role capabilities`() {
        val dispatcher = OpsPermissions.forRole("dispatcher")
        assertEquals(3, dispatcher.count { it.allowed })
        assertEquals(3, dispatcher.count { !it.allowed })
        val admin = OpsPermissions.forRole("platform_admin")
        assertEquals(5, admin.count { it.allowed })
        val finance = OpsPermissions.forRole("finance")
        assertTrue(finance.any { it.allowed && it.text.contains("退款") })
        assertFalse(finance.any { it.allowed && it.text.contains("指派") })
    }

    @Test
    fun `ops demo auth mfa forgot and dispatch flow`() = runBlocking {
        val repo = DemoOpsRepository(now = { fixedNow })
        assertFalse(repo.requiresCaptcha)
        assertEquals(ErrorCodes.VALIDATION, repo.login("", "").errorCode())
        assertEquals(20001, repo.login("lin.lan", "123").errorCode())
        val login = repo.login("lin.lan", "secret123").ok()
        assertTrue(login.mfaRequired)
        assertTrue(login.mfaToken.isNotBlank())
        assertEquals(20005, repo.verifyMfa(login.mfaToken, "12345").errorCode())
        val profile = repo.verifyMfa(login.mfaToken, "123456").ok()
        assertEquals("林岚", profile.name)
        assertEquals("dispatcher", profile.roleCode)
        assertEquals("运营调度（dispatcher）· 青禾县站", OpsDisplay.roleTitle(profile))

        // 概览：待派 3、超时 1、今日已指派 31
        val overview = repo.overview.value!!
        assertEquals(3, overview.pendingDispatch)
        assertEquals(1, overview.overdueDispatch)
        assertEquals(31, overview.todayAssigned)
        assertEquals(3, repo.orders.value.count { SlaRules.isPendingDispatch(it) })
        assertEquals(1, repo.orders.value.count { SlaRules.isPendingDispatch(it) && SlaRules.isOverdue(it.createdAt, fixedNow) })

        // 待派单 138 指派周春梅
        val night = repo.orders.value.first { it.orderNo == "GC2612250138" }
        assertEquals(ErrorCodes.CAREGIVER_INELIGIBLE, repo.assignOrder(night.id, "01J9Z5X8K3M2N7P4Q6R8S0T4C4", "夜班").errorCode())
        assertEquals(ErrorCodes.VALIDATION, repo.assignOrder(night.id, "01J9Z5X8K3M2N7P4Q6R8S0T4C1", "").errorCode())
        val assigned = repo.assignOrder(night.id, "01J9Z5X8K3M2N7P4Q6R8S0T4C1", "夜班需护理员证").ok()
        assertEquals(OrderStatus.ASSIGNED, assigned.status)
        assertEquals("周春梅", assigned.caregiverName)
        assertEquals("OFFERED", assigned.assignmentStatus)
        assertEquals(fixedNow + 90_000L, assigned.assignmentExpiresAt)
        assertTrue(assigned.statusLogs.last().reason.contains("人工指派"))
        assertEquals(2, repo.overview.value!!.pendingDispatch)
        // 已指派订单不可再次指派；可改派
        assertEquals(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, repo.assignOrder(night.id, "01J9Z5X8K3M2N7P4Q6R8S0T4C3", "重复").errorCode())
        val reassigned = repo.assignOrder(night.id, "01J9Z5X8K3M2N7P4Q6R8S0T4C3", "原陪护员时间冲突", reassign = true).ok()
        assertEquals("李春燕", reassigned.caregiverName)
        assertEquals(OrderStatus.ASSIGNED, reassigned.status)

        // 强制完成（仅服务中/待确认）
        val inService = repo.orders.value.first { it.orderNo == "GC2612250142" }
        assertEquals(OrderStatus.COMPLETED, repo.forceComplete(inService.id, "家属电话确认已完成").ok().status)
        assertEquals(ErrorCodes.ORDER_STATUS_NOT_ALLOWED, repo.forceComplete(night.id, "x").errorCode())

        // 事故上报：建工单 + 冻结应得 + 消息未读
        val ticket = repo.reportIncident(inService.id, "身体不适", "较大 · 值班负责人牵头", "09:35 接到陪护员电话：患者头晕，已请护士测量血压。").ok()
        assertTrue(ticket.id.startsWith("INC-"))
        assertEquals(9600L, ticket.frozenCents)
        assertEquals(ticket.id, repo.lastTicket.value?.id)
        assertEquals(6, repo.messages.value.size)
        assertTrue(repo.messages.value.first().unread)
        assertEquals(ErrorCodes.VALIDATION, repo.reportIncident(inService.id, "其他", "一般", "太短").errorCode())

        // 消息已读
        repo.markAllMessagesRead()
        assertEquals(0, repo.unreadMessageCount())

        // 找回密码 3 步
        val send = repo.forgotSend("lin.lan").ok()
        assertEquals("123456", send.devCode)
        assertEquals(20008, repo.forgotVerify("lin.lan", "000000").errorCode())
        val verify = repo.forgotVerify("lin.lan", "123456").ok()
        assertTrue(verify.resetToken.isNotBlank())
        assertEquals(ErrorCodes.PASSWORD_RULE, repo.forgotReset(verify.resetToken, "abc").errorCode())
        assertTrue(repo.forgotReset(verify.resetToken, "NewPass123").ok() is Unit)
    }

    @Test
    fun `ops display helpers format schedule title and rating`() {
        val order = OpsOrder(
            id = "o1",
            orderNo = "GC1",
            skuName = "半天陪诊",
            status = OrderStatus.DISPATCHING,
            totalCents = 12800,
            remark = "家属备注：行动缓慢，需轮椅协助",
            patientName = "张秀兰",
            patientGender = "女",
            patientAge = 72,
            createdAt = fixedNow - 125_000L,
        )
        assertEquals("半天陪诊｜张秀兰 女 72", OpsDisplay.orderTitle(order))
        assertEquals("¥128.00 · 家属备注：行动缓慢，需轮椅协助", OpsDisplay.feeLine(order))
        assertEquals("待派单", OpsDisplay.statusLabel(order.status))
        assertEquals("4.9", OpsDisplay.ratingLabel(49))
        assertEquals("4", OpsDisplay.ratingLabel(4))
        assertEquals("—", OpsDisplay.ratingLabel(0))
        assertNotNull(OpsDisplay.scheduleLabel(order.copy(scheduledStartAt = fixedNow, scheduledEndAt = fixedNow + 3_600_000L), fixedNow))
        assertTrue(OpsDisplay.scheduleLabel(order.copy(scheduledStartAt = fixedNow, scheduledEndAt = fixedNow + 3_600_000L), fixedNow).startsWith("今天"))
    }
}
