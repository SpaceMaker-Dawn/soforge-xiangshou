package com.guardcare.data

import com.guardcare.core.ApiEnvelope
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.data.model.ApiMessage
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OpsAssignRequest
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.model.OpsCaregiver
import com.guardcare.data.model.OpsCaregiverPage
import com.guardcare.data.model.OpsChangePasswordRequest
import com.guardcare.data.model.OpsChangePasswordResult
import com.guardcare.data.model.OpsCredential
import com.guardcare.data.model.OpsExpiringItem
import com.guardcare.data.model.OpsExpiringResult
import com.guardcare.data.model.OpsForceCompleteRequest
import com.guardcare.data.model.OpsForgotResetRequest
import com.guardcare.data.model.OpsForgotSendRequest
import com.guardcare.data.model.OpsForgotSendResult
import com.guardcare.data.model.OpsForgotVerifyRequest
import com.guardcare.data.model.OpsForgotVerifyResult
import com.guardcare.data.model.OpsIncidentItem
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
import com.guardcare.data.model.OpsRefundItem
import com.guardcare.data.model.OpsRefundPage
import com.guardcare.data.model.OpsResetResult
import com.guardcare.data.model.OpsSession
import com.guardcare.data.model.OpsStatusLogsResult
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.OpsEligibility
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.MetaConfig
import com.guardcare.data.remote.MetaCounty
import com.guardcare.data.remote.OpsApi
import com.guardcare.data.remote.RemoteOpsRepository
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val COUNTY_ID = "01SEED00000000000000000000"
private val fixedNow = 1798161120000L // 2026-12-25 09:12 +08:00

private class FakeOpsApi : OpsApi {
    var session: OpsSession = OpsSession(
        accessToken = "access-1",
        refreshToken = "refresh-1",
        user = OpsProfile(id = "u1", username = "lin.lan", name = "林岚", countyId = COUNTY_ID),
    )
    var counties: List<MetaCounty> = listOf(MetaCounty(id = COUNTY_ID, code = "QINGHE", name = "青禾县"))
    var metaConfigCalls = 0
    var logoutRequest: OpsLogoutRequest? = null
    var changePasswordRequest: OpsChangePasswordRequest? = null
    var changePasswordCalls = 0
    var changePasswordResponse: OpsChangePasswordResult = OpsChangePasswordResult(changed = true)
    var orders = OpsOrderPage()
    var caregivers = OpsCaregiverPage()
    var incidents = OpsIncidentPage()
    var expiring = OpsExpiringResult()
    var refunds = OpsRefundPage()
    var overview = OpsOverview(countyId = COUNTY_ID, pendingDispatch = 2)

    override suspend fun captcha(): ApiEnvelope<OpsCaptcha> = ApiEnvelope(body = OpsCaptcha())

    override suspend fun login(request: OpsLoginRequest): ApiEnvelope<OpsLoginResult> =
        ApiEnvelope(body = OpsLoginResult(mfaToken = "mfa-1"))

    override suspend fun verifyMfa(request: OpsMfaVerifyRequest): ApiEnvelope<OpsSession> = ApiEnvelope(body = session)

    override suspend fun refresh(request: OpsRefreshRequest): ApiEnvelope<OpsSession> = ApiEnvelope(body = session)

    override suspend fun logout(request: OpsLogoutRequest): ApiEnvelope<ApiMessage> {
        logoutRequest = request
        return ApiEnvelope(body = ApiMessage())
    }

    override suspend fun changePassword(request: OpsChangePasswordRequest): ApiEnvelope<OpsChangePasswordResult> {
        changePasswordCalls += 1
        changePasswordRequest = request
        return ApiEnvelope(body = changePasswordResponse)
    }

    override suspend fun forgotSend(request: OpsForgotSendRequest): ApiEnvelope<OpsForgotSendResult> =
        ApiEnvelope(body = OpsForgotSendResult())

    override suspend fun forgotVerify(request: OpsForgotVerifyRequest): ApiEnvelope<OpsForgotVerifyResult> =
        ApiEnvelope(body = OpsForgotVerifyResult())

    override suspend fun forgotReset(request: OpsForgotResetRequest): ApiEnvelope<OpsResetResult> =
        ApiEnvelope(body = OpsResetResult())

    override suspend fun me(): ApiEnvelope<OpsProfile> = ApiEnvelope(body = session.user)

    override suspend fun overview(countyId: String?): ApiEnvelope<OpsOverview> = ApiEnvelope(body = overview)

    override suspend fun orders(status: String?, overdue: String?, limit: Int): ApiEnvelope<OpsOrderPage> =
        ApiEnvelope(body = orders)

    override suspend fun order(id: String): ApiEnvelope<OpsOrder> =
        ApiEnvelope(body = orders.items.firstOrNull { it.id == id } ?: OpsOrder(id = id, orderNo = "GC1"))

    override suspend fun statusLogs(id: String): ApiEnvelope<OpsStatusLogsResult> =
        ApiEnvelope(body = OpsStatusLogsResult())

    override suspend fun assign(id: String, request: OpsAssignRequest): ApiEnvelope<OpsOrder> =
        ApiEnvelope(body = orders.items.first { it.id == id })

    override suspend fun reassign(id: String, request: OpsReassignRequest): ApiEnvelope<OpsOrder> =
        ApiEnvelope(body = orders.items.first { it.id == id })

    override suspend fun forceComplete(id: String, request: OpsForceCompleteRequest): ApiEnvelope<OpsOrder> =
        ApiEnvelope(body = orders.items.first { it.id == id })

    override suspend fun reportIncident(id: String, request: OpsIncidentRequest): ApiEnvelope<OpsIncidentTicket> {
        // 真实服务端：POST 建工单后 GET /admin/incidents 就能读到这条 OPEN 工单
        incidents = OpsIncidentPage(
            items = incidents.items + OpsIncidentItem(
                id = "inc-new", orderId = id, orderNo = "GC-SLA", type = request.type,
                severity = request.level, status = "OPEN", frozenCents = 9600, createdAt = fixedNow - 1_000L,
            ),
        )
        return ApiEnvelope(body = OpsIncidentTicket(id = "inc-new", orderId = id, orderNo = "GC-SLA", frozenCents = 9600))
    }

    override suspend fun caregivers(countyId: String?, limit: Int): ApiEnvelope<OpsCaregiverPage> =
        ApiEnvelope(body = caregivers)

    override suspend fun incidents(status: String?, severity: String?, limit: Int): ApiEnvelope<OpsIncidentPage> =
        ApiEnvelope(body = incidents)

    override suspend fun expiringCredentials(days: Int, source: String?): ApiEnvelope<OpsExpiringResult> =
        ApiEnvelope(body = expiring)

    override suspend fun refunds(status: String?, limit: Int): ApiEnvelope<OpsRefundPage> = ApiEnvelope(body = refunds)

    override suspend fun metaConfig(): ApiEnvelope<MetaConfig> {
        metaConfigCalls += 1
        return ApiEnvelope(body = MetaConfig(counties = counties))
    }
}

class RemoteOpsRepositoryTest {
    private fun <T> ApiResult<T>.ok(): T {
        assertTrue("expected success but was $this", this is ApiResult.Success)
        return (this as ApiResult.Success).data
    }

    @Test
    fun `mfa verify resolves county name from meta config and caches the lookup`() = runBlocking {
        val api = FakeOpsApi()
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }

        val profile = repo.verifyMfa("mfa-1", "123456").ok()

        assertEquals("青禾县", profile.countyName)
        assertEquals(COUNTY_ID, profile.countyId)
        assertEquals(1, api.metaConfigCalls)
        // refresh() 里还会再走一次映射，但映射已缓存，不再重复拉取公开配置
        repo.refresh()
        assertEquals(1, api.metaConfigCalls)
        // 动态码在仓库层先校验 6 位数字，本地即返回 20005（与后端同码），不把脏值发给服务端
        val bad = repo.verifyMfa("mfa-1", "12ab45")
        assertTrue(bad is ApiResult.Failure)
        assertEquals(ErrorCodes.MFA_CODE_INVALID, (bad as ApiResult.Failure).error.code)
    }

    @Test
    fun `mfa verify keeps county name empty when the id is not in meta config`() = runBlocking {
        val api = FakeOpsApi()
        api.session = api.session.copy(user = api.session.user.copy(countyId = "01OTHER000000000000000000"))
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }

        val profile = repo.verifyMfa("mfa-1", "123456").ok()

        assertEquals("", profile.countyName)
        assertEquals("运营调度（dispatcher）", OpsDisplay.roleTitle(profile))
    }

    @Test
    fun `refresh derives duty messages from the four open lists`() = runBlocking {
        val api = FakeOpsApi()
        api.orders = OpsOrderPage(
            items = listOf(
                // 超 5 分钟的待派单 + 待家属确认
                OpsOrder(id = "o1", orderNo = "GC-SLA", status = OrderStatus.DISPATCHING, createdAt = fixedNow - 400_000L),
                OpsOrder(id = "o2", orderNo = "GC-CONF", status = OrderStatus.PENDING_CONFIRM, actualCheckoutAt = fixedNow - 60_000L),
                // 未超时的待派单不应产生消息
                OpsOrder(id = "o3", orderNo = "GC-FRESH", status = OrderStatus.PAID, createdAt = fixedNow - 60_000L),
            ),
        )
        api.incidents = OpsIncidentPage(
            items = listOf(
                OpsIncidentItem(id = "i1", orderNo = "GC-INC", type = "患者跌倒", severity = "较大", status = "OPEN", frozenCents = 9600, createdAt = fixedNow - 120_000L),
                OpsIncidentItem(id = "i2", orderNo = "GC-DONE", status = "CLOSED", createdAt = fixedNow - 300_000L),
            ),
        )
        api.expiring = OpsExpiringResult(
            items = listOf(
                OpsExpiringItem(source = "CAREGIVER", ownerId = "c1", ownerName = "周春梅", type = "HEALTH_CERT", expiresAt = fixedNow + 5 * 86_400_000L, daysLeft = 5),
            ),
        )
        api.refunds = OpsRefundPage(
            items = listOf(
                OpsRefundItem(id = "r1", orderNo = "GC-REF", channel = "WECHAT", amountCents = 12800, status = "PENDING", createdAt = fixedNow - 30_000L),
                OpsRefundItem(id = "r2", orderNo = "GC-REF2", status = "SUCCESS", createdAt = fixedNow - 40_000L),
            ),
        )
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")

        val ids = repo.messages.value.map { it.id }
        // 到期提醒的展示时间是未来的 expiresAt，排序键被压到此刻，因此仍在最前；其后按发生时间倒序。
        // o3（未超时的待派单）、i2（CLOSED 工单）、r2（SUCCESS 退款）都不该产生消息。
        assertEquals(
            listOf("expiring:CAREGIVER:c1:HEALTH_CERT", "refund:r1", "confirm:o2", "incident:i1", "sla:o1"),
            ids,
        )
        assertEquals("GC-SLA", repo.messages.value.first { it.id == "sla:o1" }.target)
        assertTrue(repo.messages.value.all { it.unread })
        // 服务端不下发「今日已指派」：远程模式保持 null（页面显示占位符），超时数由订单列表现算
        assertNull(repo.overview.value?.todayAssigned)
        assertEquals(1, repo.overview.value?.overdueDispatch)
        assertEquals(2, repo.overview.value?.pendingDispatch)

        repo.markMessageRead("sla:o1")
        repo.refresh()
        assertFalse(repo.messages.value.first { it.id == "sla:o1" }.unread)
        assertEquals(4, repo.unreadMessageCount())
    }

    @Test
    fun `report incident refreshes from the server list instead of writing a local message`() = runBlocking {
        val api = FakeOpsApi()
        api.orders = OpsOrderPage(items = listOf(OpsOrder(id = "o1", orderNo = "GC-SLA", status = OrderStatus.IN_SERVICE)))
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")
        val before = repo.messages.value.map { it.id }

        val ticket = repo.reportIncident("o1", "患者跌倒", "较大 · 值班负责人牵头", "09:35 陪护员电话：患者头晕").ok()

        assertEquals("inc-new", ticket.id)
        // 上报前消息为空；上报后只有服务端 GET /admin/incidents 返回的这条 OPEN 工单，且不重复出现
        assertTrue(before.isEmpty())
        assertEquals(listOf("incident:inc-new"), repo.messages.value.map { it.id })
        assertTrue(repo.messages.value.none { it.id.startsWith("01") })
        assertTrue(repo.messages.value.single().body.contains("¥96.00"))
    }

    @Test
    fun `logout revokes the refresh token server side then clears local state`() = runBlocking {
        val api = FakeOpsApi()
        api.orders = OpsOrderPage(
            items = listOf(OpsOrder(id = "o1", orderNo = "GC-SLA", status = OrderStatus.DISPATCHING, createdAt = fixedNow - 400_000L)),
        )
        val tokens = InMemoryTokenProvider()
        val repo = RemoteOpsRepository(api, tokens) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")
        assertTrue(repo.orders.value.isNotEmpty())
        assertTrue(repo.messages.value.isNotEmpty())

        repo.logout()

        assertEquals(OpsLogoutRequest("refresh-1"), api.logoutRequest)
        assertNull(tokens.accessToken())
        assertNull(repo.profile.value)
        assertTrue(repo.messages.value.isEmpty())
    }

    @Test
    fun `change password posts the real pair and drops the local session`() = runBlocking {
        val api = FakeOpsApi()
        api.orders = OpsOrderPage(
            items = listOf(OpsOrder(id = "o1", orderNo = "GC-PW", status = OrderStatus.DISPATCHING, createdAt = fixedNow - 400_000L)),
        )
        val tokens = InMemoryTokenProvider()
        val repo = RemoteOpsRepository(api, tokens) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")
        assertTrue(repo.orders.value.isNotEmpty())

        val result = repo.changePassword("Init@12345", "GuardCare2026")

        assertTrue("expected success but was " + result, result is ApiResult.Success)
        assertEquals(OpsChangePasswordRequest("Init@12345", "GuardCare2026"), api.changePasswordRequest)
        // 28 位在服务端 8–64 区间内；端侧若误用注册表单的 8–20 规则，这一步会先被拦掉。
        val long = repo.changePassword("Init@12345", "GuardCare2026abcdefghijklmno")
        assertTrue("expected success but was " + long, long is ApiResult.Success)
        assertEquals(2, api.changePasswordCalls)
        // 服务端改密会撤销该账号全部刷新令牌（auth_service.go RevokeAllForSubject），本地必须同步退出。
        assertNull(tokens.accessToken())
        assertNull(tokens.refreshToken())
        assertNull(repo.profile.value)
        assertTrue(repo.orders.value.isEmpty())
    }

    @Test
    fun `change password is refused locally before hitting the backend`() = runBlocking {
        val api = FakeOpsApi()
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }

        // 空原密码走 42200；新密码不合规与新旧相同都走服务端策略码 20010，且都不发请求。
        assertEquals(ErrorCodes.VALIDATION, (repo.changePassword("", "GuardCare2026") as ApiResult.Failure).error.code)
        assertEquals(ErrorCodes.PASSWORD_RULE, (repo.changePassword("Init@12345", "short1") as ApiResult.Failure).error.code)
        assertEquals(ErrorCodes.PASSWORD_RULE, (repo.changePassword("GuardCare2026", "GuardCare2026") as ApiResult.Failure).error.code)
        // 上限按服务端的 64 位：66 位必被拒，且不需要一次往返。
        assertEquals(ErrorCodes.PASSWORD_RULE, (repo.changePassword("Init@12345", "a1" + "b".repeat(64)) as ApiResult.Failure).error.code)
        assertEquals(0, api.changePasswordCalls)
    }

    @Test
    fun `change password without a changed flag keeps the session`() = runBlocking {
        val api = FakeOpsApi()
        api.changePasswordResponse = OpsChangePasswordResult(changed = false)
        val tokens = InMemoryTokenProvider()
        val repo = RemoteOpsRepository(api, tokens) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")

        val result = repo.changePassword("Init@12345", "GuardCare2026")

        // 服务端没确认改成功就不清会话，否则用户被踢回登录页而密码其实还是旧的。
        assertTrue(result is ApiResult.Failure)
        assertEquals(ErrorCodes.INVALID_RESPONSE, (result as ApiResult.Failure).error.code)
        assertEquals("refresh-1", tokens.refreshToken())
    }

    @Test
    fun `candidates read eligibility from server credentials only`() = runBlocking {
        val api = FakeOpsApi()
        val valid = fixedNow + 90 * 86_400_000L
        val soon = fixedNow + 10 * 86_400_000L
        // caregivers 必须在 verifyMfa（内部 refresh）之前就位，否则仓库读到的是空列表
        api.caregivers = OpsCaregiverPage(
            items = listOf(
                // 远程模式无 restHours 字段：休息间隔不再由本地判定（服务端 43001 兜底）
                OpsCaregiver(
                    id = "c1", name = "可派", status = "ACTIVE", completedOrders = 8,
                    credentials = listOf(
                        OpsCredential("HEALTH_CERT", true, soon),
                        OpsCredential("TRAINING_PASS", true, valid),
                        OpsCredential("INSURANCE", true, valid),
                    ),
                ),
                OpsCaregiver(
                    id = "c2", name = "缺保险", status = "ACTIVE",
                    credentials = listOf(
                        OpsCredential("HEALTH_CERT", true, valid),
                        OpsCredential("TRAINING_PASS", true, valid),
                    ),
                ),
                OpsCaregiver(id = "c3", name = "已停用", status = "SUSPENDED", credentials = emptyList()),
            ),
        )
        val repo = RemoteOpsRepository(api, InMemoryTokenProvider()) { fixedNow }
        repo.verifyMfa("mfa-1", "123456")
        val order = OpsOrder(id = "o1", orderNo = "GC1", skuName = "半日陪诊", status = OrderStatus.DISPATCHING)

        val candidates = repo.candidatesFor(order)

        assertTrue(candidates.first { it.caregiverId == "c1" }.eligible)
        // 累计单量真实、距离不再凭空填充；30 天内到期的证照带上日期
        assertEquals("累计服务 8 单", candidates.first { it.caregiverId == "c1" }.detailLine)
        assertTrue(candidates.first { it.caregiverId == "c1" }.credentialLine.contains("健康证"))
        assertTrue(candidates.first { it.caregiverId == "c1" }.credentialLine.contains("到期"))
        assertFalse(candidates.first { it.caregiverId == "c2" }.eligible)
        assertTrue(candidates.first { it.caregiverId == "c2" }.reason.contains("保险"))
        assertTrue(candidates.first { it.caregiverId == "c3" }.reason.contains("账号已暂停"))
        // 无医疗护理员证 ⇒ 岗位通称
        assertEquals("陪护员", candidates.first { it.caregiverId == "c1" }.title)
    }

    @Test
    fun `caregiver title reflects a verified care aide credential`() {
        val aide = fixedNow + 90 * 86_400_000L
        val withAide = OpsCaregiver(
            id = "c1", name = "周春梅",
            credentials = listOf(OpsCredential("CARE_AIDE_LEVEL", true, aide)),
        )
        val expiredAide = withAide.copy(credentials = listOf(OpsCredential("CARE_AIDE_LEVEL", true, fixedNow - 1_000L)))

        assertEquals("医疗护理员", OpsEligibility.caregiverTitle(withAide, fixedNow))
        assertEquals("陪护员", OpsEligibility.caregiverTitle(expiredAide, fixedNow))
        assertEquals("陪护员", OpsEligibility.caregiverTitle(OpsCaregiver(id = "c2", name = "李春燕"), fixedNow))
    }
}
