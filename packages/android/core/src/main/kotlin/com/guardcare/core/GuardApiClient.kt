package com.guardcare.core

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import okhttp3.Authenticator
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.Route
import okhttp3.logging.HttpLoggingInterceptor
import retrofit2.HttpException
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.io.IOException
import java.util.UUID
import java.util.concurrent.TimeUnit

/** 统一 JSON 配置：忽略未知字段，兼容后端字段只增不删。 */
object GuardJson {
    val instance: Json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        explicitNulls = false
        coerceInputValues = true
    }
}

interface TokenProvider {
    fun accessToken(): String?
    fun refreshToken(): String?
    fun onTokensRefreshed(accessToken: String, refreshToken: String) {}
    fun onSessionExpired() {}
}

data class TokenPair(
    val accessToken: String,
    val refreshToken: String,
)

/** 附加 Bearer、X-Request-Id、X-Client-Version；不打印 token 与敏感字段。 */
class GuardHeaderInterceptor(
    private val tokens: TokenProvider?,
    private val clientVersion: String,
) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val builder = original.newBuilder()
        val token = tokens?.accessToken()
        if (!token.isNullOrBlank() && original.header("Authorization") == null) {
            builder.header("Authorization", "Bearer $token")
        }
        if (original.header("X-Request-Id") == null) {
            builder.header("X-Request-Id", UUID.randomUUID().toString())
        }
        if (original.header("X-Client-Version") == null) {
            builder.header("X-Client-Version", clientVersion)
        }
        return chain.proceed(builder.build())
    }
}

/** 401 时尝试用 refreshToken 换取新 token 并重放一次；失败则通知登出。 */
class RefreshAuthenticator(
    private val tokens: TokenProvider,
    private val refresh: (String) -> TokenPair?,
) : Authenticator {
    override fun authenticate(route: Route?, response: Response): Request? {
        if (responseCount(response) >= 2) {
            tokens.onSessionExpired()
            return null
        }
        val refreshToken = tokens.refreshToken()
        if (refreshToken.isNullOrBlank()) {
            tokens.onSessionExpired()
            return null
        }
        val pair = runCatching { refresh(refreshToken) }.getOrNull()
        if (pair == null) {
            tokens.onSessionExpired()
            return null
        }
        tokens.onTokensRefreshed(pair.accessToken, pair.refreshToken)
        return response.request.newBuilder()
            .header("Authorization", "Bearer ${pair.accessToken}")
            .build()
    }

    private fun responseCount(response: Response): Int {
        var count = 1
        var prior = response.priorResponse
        while (prior != null) {
            count++
            prior = prior.priorResponse
        }
        return count
    }
}

/** Retrofit/OkHttp 工厂：baseUrl 由构建期 config.yaml 的 clients.apiBaseUrl 注入。 */
object GuardApiClient {
    fun create(
        baseUrl: String,
        tokens: TokenProvider? = null,
        authenticator: Authenticator? = null,
        debugLogging: Boolean = false,
        clientVersion: String = "1.0.0",
    ): Retrofit {
        val builder = OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(20, TimeUnit.SECONDS)
            .writeTimeout(20, TimeUnit.SECONDS)
            .addInterceptor(GuardHeaderInterceptor(tokens, clientVersion))
        if (authenticator != null) {
            builder.authenticator(authenticator)
        }
        if (debugLogging) {
            builder.addInterceptor(
                HttpLoggingInterceptor().apply { level = HttpLoggingInterceptor.Level.BASIC },
            )
        }
        return Retrofit.Builder()
            .baseUrl(normalizeBaseUrl(baseUrl))
            .client(builder.build())
            .addConverterFactory(GuardJson.instance.asConverterFactory("application/json".toMediaType()))
            .build()
    }

    fun normalizeBaseUrl(baseUrl: String): String = if (baseUrl.endsWith("/")) baseUrl else "$baseUrl/"
}

/** 统一解析 Envelope：code==0 取 body，否则抛 ApiException(code, message, httpStatus, requestId)。 */
suspend fun <T> safeApiCall(block: suspend () -> ApiEnvelope<T>): ApiResult<T> {
    return try {
        val envelope = block()
        if (envelope.code == ErrorCodes.OK) {
            @Suppress("UNCHECKED_CAST")
            val body = envelope.body ?: (Unit as T)
            ApiResult.Success(body)
        } else {
            ApiResult.Failure(
                ApiException(
                    code = envelope.code,
                    message = envelope.message.ifBlank { ErrorMessages.messageFor(envelope.code) },
                ),
            )
        }
    } catch (e: HttpException) {
        ApiResult.Failure(parseHttpException(e))
    } catch (e: IOException) {
        ApiResult.Failure(ApiException(ErrorCodes.NETWORK, ErrorMessages.messageFor(ErrorCodes.NETWORK)))
    } catch (e: ApiException) {
        ApiResult.Failure(e)
    } catch (e: Exception) {
        ApiResult.Failure(ApiException(ErrorCodes.INVALID_RESPONSE, ErrorMessages.messageFor(ErrorCodes.INVALID_RESPONSE)))
    }
}

private fun parseHttpException(e: HttpException): ApiException {
    val httpStatus = e.code()
    val requestId = e.response()?.headers()?.get("X-Request-Id")
    val raw = runCatching { e.response()?.errorBody()?.string() }.getOrNull()
    if (!raw.isNullOrBlank()) {
        val parsed = runCatching {
            GuardJson.instance.decodeFromString(ApiEnvelope.serializer(JsonElement.serializer()), raw)
        }.getOrNull()
        if (parsed != null && parsed.code != ErrorCodes.OK) {
            return ApiException(
                code = parsed.code,
                message = parsed.message.ifBlank { ErrorMessages.messageFor(parsed.code) },
                httpStatus = httpStatus,
                requestId = requestId,
            )
        }
    }
    val fallbackCode = when (httpStatus) {
        401 -> ErrorCodes.UNAUTHORIZED
        403 -> ErrorCodes.FORBIDDEN
        404 -> ErrorCodes.NOT_FOUND
        409 -> ErrorCodes.CONFLICT
        422 -> ErrorCodes.VALIDATION
        else -> ErrorCodes.INVALID_RESPONSE
    }
    return ApiException(fallbackCode, ErrorMessages.messageFor(fallbackCode), httpStatus, requestId)
}
