package com.guardcare.core

import kotlinx.coroutines.runBlocking
import kotlinx.serialization.Serializable
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneId

class CoreTest {
    @Serializable
    private data class Sample(val id: String, val amountCents: Long)

    @Test
    fun `envelope parses success body and ignores unknown fields`() {
        val json = """{"code":0,"message":"ok","body":{"id":"01J9Z5X8K3M2N7P4Q6R8S0T2X1","amountCents":12800,"extra":true},"trace":"x"}"""
        val env = GuardJson.instance.decodeFromString(ApiEnvelope.serializer(Sample.serializer()), json)
        assertEquals(0, env.code)
        assertEquals("ok", env.message)
        assertEquals("01J9Z5X8K3M2N7P4Q6R8S0T2X1", env.body?.id)
        assertEquals(12800L, env.body?.amountCents)
    }

    @Test
    fun `envelope parses business error code and message`() {
        val json = """{"code":43010,"message":"签到位置距离服务地点超过 500 米","body":{"distanceM":812,"limitM":500}}"""
        val env = GuardJson.instance.decodeFromString(ApiEnvelope.serializer(kotlinx.serialization.json.JsonElement.serializer()), json)
        assertEquals(ErrorCodes.CHECKIN_OUT_OF_GEOFENCE, env.code)
        assertTrue(env.message.contains("500"))
    }

    @Test
    fun `safeApiCall returns success only when code is zero`() = runBlocking {
        val ok = safeApiCall { ApiEnvelope(code = 0, message = "ok", body = Sample("01J9Z5X8K3M2N7P4Q6R8S0T2X1", 12800)) }
        assertTrue(ok is ApiResult.Success)
        assertEquals(12800L, (ok as ApiResult.Success).data.amountCents)

        val fail = safeApiCall { ApiEnvelope<Sample>(code = 43002, message = "") }
        assertTrue(fail is ApiResult.Failure)
        assertEquals(ErrorCodes.OFFER_EXPIRED, (fail as ApiResult.Failure).error.code)
        assertEquals(ErrorMessages.messageFor(ErrorCodes.OFFER_EXPIRED), fail.error.message)
    }

    @Test
    fun `error messages map documented codes`() {
        assertTrue(ErrorMessages.messageFor(ErrorCodes.CHECKIN_OUT_OF_GEOFENCE).contains("500 米"))
        assertTrue(ErrorMessages.messageFor(ErrorCodes.CAREGIVER_INELIGIBLE).contains("资格"))
        assertTrue(ErrorMessages.messageFor(ErrorCodes.OFFER_EXPIRED).contains("过期"))
        assertEquals("操作失败，请稍后重试", ErrorMessages.messageFor(99999))
    }

    @Test
    fun `ulid validates format and decodes timestamp`() {
        assertTrue(Ulid.isValid("01J9Z5X8K3M2N7P4Q6R8S0T2W5"))
        assertFalse(Ulid.isValid("01J9Z5X8K3M2N7P4Q6R8S0T2W")) // 25 chars
        assertFalse(Ulid.isValid("01J9Z5X8K3M2N7P4Q6R8S0T2WI")) // I not in alphabet
        assertNull(Ulid.timestampMillis("bad"))
        val ts = Ulid.timestampMillis("01ARZ3NDEKTSV4RRFFQ69G5FAV")
        assertEquals(1469922850259L, ts)
    }

    @Test
    fun `money formats cents and parses yuan input`() {
        assertEquals("¥128.00", GuardMoney.yuan(12800))
        assertEquals("¥0.05", GuardMoney.yuan(5))
        assertEquals("¥2,496.00", GuardMoney.yuanWithThousands(249600))
        assertEquals(12800L, GuardMoney.parseYuanToCents("128"))
        assertEquals(12850L, GuardMoney.parseYuanToCents("128.50"))
        assertNull(GuardMoney.parseYuanToCents("-1"))
        assertNull(GuardMoney.parseYuanToCents("12.345"))
        assertNull(GuardMoney.parseYuanToCents("abc"))
    }

    @Test
    fun `time formats in asia shanghai and computes duration`() {
        // 2026-12-25 09:12:00 +08:00
        val millis = 1798161120000L
        assertEquals("2026-12-25 09:12", GuardTime.formatDateTime(millis))
        assertEquals("09:12", GuardTime.formatClock(millis))
        assertEquals("12-25", GuardTime.formatMonthDay(millis))
        assertEquals("2026-12-25", GuardTime.formatDate(millis))
        assertEquals("2 小时 58 分", GuardTime.durationLabel(millis, millis + 178 * 60_000L))
        assertEquals("45 分钟", GuardTime.durationLabel(millis, millis + 45 * 60_000L))
        assertEquals("不足 1 分钟", GuardTime.durationLabel(millis, millis + 10_000L))
        // 同一毫秒在不同时区展示不同
        assertEquals("01:12", GuardTime.formatClock(millis, ZoneId.of("UTC")))
    }

    @Test
    fun `masking hides sensitive digits and names`() {
        assertEquals("138****6021", GuardMask.phone("138 0013 6021"))
        assertTrue(GuardMask.isValidPhone("13800136021"))
        assertFalse(GuardMask.isValidPhone("12345"))
        assertEquals("330825********2418", GuardMask.idCard("330825196001012418"))
        assertEquals("李**", GuardMask.name("李桂兰"))
        assertEquals("李", GuardMask.name("李"))
        assertEquals("ch***@example.com", GuardMask.email("chen.xiaoyan@example.com"))
        assertEquals("a***@b.com", GuardMask.email("a@b.com"))
        assertEquals("invalid", GuardMask.email("invalid"))
    }

    @Test
    fun `base url normalization appends trailing slash`() {
        assertEquals("http://localhost:8080/api/v1/", GuardApiClient.normalizeBaseUrl("http://localhost:8080/api/v1"))
        assertEquals("http://localhost:8080/api/v1/", GuardApiClient.normalizeBaseUrl("http://localhost:8080/api/v1/"))
        assertNotNull(Idempotency.newKey())
    }
}
