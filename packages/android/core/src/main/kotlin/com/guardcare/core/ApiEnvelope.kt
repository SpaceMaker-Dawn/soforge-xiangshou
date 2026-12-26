package com.guardcare.core

import kotlinx.serialization.Serializable

/**
 * 全项目统一响应信封：{ code, message, body }。
 * code == 0 表示成功，否则按错误码映射提示（见 ErrorMessages）。
 */
@Serializable
data class ApiEnvelope<T>(
    val code: Int = 0,
    val message: String = "",
    val body: T? = null,
)

@Serializable
data class FieldError(
    val field: String = "",
    val reason: String = "",
)

@Serializable
data class ApiErrorBody(
    val fields: List<FieldError> = emptyList(),
)

/** 业务/网络异常统一载体；httpStatus 与 requestId 用于排障，不直接展示给用户。 */
class ApiException(
    val code: Int,
    override val message: String = ErrorMessages.messageFor(code),
    val httpStatus: Int? = null,
    val requestId: String? = null,
) : RuntimeException(message)

sealed interface ApiResult<out T> {
    data class Success<T>(val data: T) : ApiResult<T>
    data class Failure(val error: ApiException) : ApiResult<Nothing>
}

fun <T> ApiResult<T>.getOrNull(): T? = when (this) {
    is ApiResult.Success -> data
    is ApiResult.Failure -> null
}

fun <T> ApiResult<T>.errorOrNull(): ApiException? = when (this) {
    is ApiResult.Success -> null
    is ApiResult.Failure -> error
}

inline fun <T> ApiResult<T>.onSuccess(action: (T) -> Unit): ApiResult<T> {
    if (this is ApiResult.Success) action(data)
    return this
}

inline fun <T> ApiResult<T>.onFailure(action: (ApiException) -> Unit): ApiResult<T> {
    if (this is ApiResult.Failure) action(error)
    return this
}
