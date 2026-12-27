package com.guardcare.data.remote

import com.guardcare.core.ErrorCodes
import com.guardcare.core.GuardApiClient
import com.guardcare.core.TokenPair
import com.guardcare.core.TokenProvider
import com.guardcare.data.model.RefreshRequest
import kotlinx.serialization.Serializable
import retrofit2.Call
import retrofit2.http.Body
import retrofit2.http.POST
import retrofit2.http.Url

/** 三端 auth/refresh 的请求体同形（`{refreshToken}`），响应里客户端只关心这两枚令牌。 */
@Serializable
private data class RefreshTokens(
    val accessToken: String = "",
    val refreshToken: String = "",
)

private interface TokenRefreshApi {
    /** 用 `@Url` 逐端指定刷新路径，避免为三端各写一个挂起接口（响应按 ApiEnvelope 解）。 */
    @POST
    fun refresh(@Url url: String, @Body request: RefreshRequest): Call<EnvelopeWithTokens>
}

@Serializable
private data class EnvelopeWithTokens(
    val code: Int = ErrorCodes.OK,
    val message: String = "",
    val body: RefreshTokens? = null,
)

/**
 * 401 续期桥：把服务端 `POST <channel>/auth/refresh` 适配成 `RefreshAuthenticator` 需要的同步函数。
 *
 * 两个刻意的设计：
 * 1. 同步 `execute()` 而非挂起调用 —— Authenticator 由 OkHttp 在 Dispatcher 线程回调，挂起版会再
 *    enqueue 一个请求去抢同一 Dispatcher 的 per-host 配额（默认 5），并发 401 时有自锁风险；
 *    同步 execute() 跑在当前线程，不受 Dispatcher 配额限制。
 * 2. 服务端刷新令牌是一次性轮换的（重放会按 20007 撤销整条会话链），因此并发 401 只能有一个真的
 *    去换令牌：整段在锁内完成并先落盘新令牌，后进来的线程发现手里的令牌已被替换，直接复用新令牌。
 *
 * 刷新请求用不带 authenticator、也不注入 Authorization 的独立客户端，防止 401 递归。
 */
class TokenRefreshBridge(
    baseUrl: String,
    private val refreshPath: String,
    private val tokens: TokenProvider,
    clientVersion: String,
    debugLogging: Boolean = false,
) {
    private val url = GuardApiClient.normalizeBaseUrl(baseUrl) + refreshPath
    private val api = GuardApiClient
        .create(baseUrl = baseUrl, tokens = null, clientVersion = clientVersion, debugLogging = debugLogging)
        .create(TokenRefreshApi::class.java)

    private var last: TokenPair? = null

    @Synchronized
    fun refresh(refreshToken: String): TokenPair? {
        val cached = last
        if (cached != null && cached.refreshToken != refreshToken && tokens.refreshToken() == cached.refreshToken) {
            return cached
        }
        val envelope = runCatching { api.refresh(url, RefreshRequest(refreshToken)).execute().body() }.getOrNull()
        val pair = if (envelope == null || envelope.code != ErrorCodes.OK) {
            null
        } else {
            envelope.body?.takeIf { it.accessToken.isNotBlank() && it.refreshToken.isNotBlank() }
                ?.let { TokenPair(it.accessToken, it.refreshToken) }
        }
        if (pair == null) {
            last = null
            return null
        }
        // 先写回令牌容器再返回：锁内可见即对其他 401 线程可见，轮换出的旧令牌不会被二次重放。
        tokens.onTokensRefreshed(pair.accessToken, pair.refreshToken)
        last = pair
        return pair
    }
}
