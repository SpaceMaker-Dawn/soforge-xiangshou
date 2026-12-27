package com.guardcare.customer.di

import com.guardcare.core.GuardApiClient
import com.guardcare.core.RefreshAuthenticator
import com.guardcare.customer.BuildConfig
import com.guardcare.data.demo.DemoCustomerRepository
import com.guardcare.data.remote.CustomerApi
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.RemoteCustomerRepository
import com.guardcare.data.remote.TokenRefreshBridge
import com.guardcare.data.repository.CustomerRepository

/** 手写轻量依赖装配：演示模式走 DemoRepository，远程模式走 /api/v1/app 接口。 */
class AppContainer {
    val isDemo: Boolean = BuildConfig.DEMO_MODE
    val customerRepository: CustomerRepository

    init {
        customerRepository = if (isDemo) {
            DemoCustomerRepository()
        } else {
            val tokens = InMemoryTokenProvider()
            // 访问令牌 15 分钟过期；401 时由 RefreshAuthenticator 经 POST /app/auth/refresh 续期并重放一次，
            // 续期失败（20007 等）则清空令牌，由页面侧回落到登录流。
            val bridge = TokenRefreshBridge(
                baseUrl = BuildConfig.API_BASE_URL,
                refreshPath = "app/auth/refresh",
                tokens = tokens,
                clientVersion = BuildConfig.VERSION_NAME,
                debugLogging = BuildConfig.DEBUG,
            )
            val retrofit = GuardApiClient.create(
                baseUrl = BuildConfig.API_BASE_URL,
                tokens = tokens,
                authenticator = RefreshAuthenticator(tokens, bridge::refresh),
                debugLogging = BuildConfig.DEBUG,
                clientVersion = BuildConfig.VERSION_NAME,
            )
            RemoteCustomerRepository(retrofit.create(CustomerApi::class.java), tokens)
        }
    }
}
