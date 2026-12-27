package com.guardcare.caregiver.di

import com.guardcare.caregiver.BuildConfig
import com.guardcare.core.GuardApiClient
import com.guardcare.core.RefreshAuthenticator
import com.guardcare.data.demo.DemoCaregiverRepository
import com.guardcare.data.remote.CaregiverApi
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.RemoteCaregiverRepository
import com.guardcare.data.remote.TokenRefreshBridge
import com.guardcare.data.repository.CaregiverRepository

/** 手写轻量依赖装配：演示模式走 DemoRepository，远程模式走 /api/v1/caregiver 接口。 */
class AppContainer {
    val isDemo: Boolean = BuildConfig.DEMO_MODE
    val caregiverRepository: CaregiverRepository

    init {
        caregiverRepository = if (isDemo) {
            DemoCaregiverRepository()
        } else {
            val tokens = InMemoryTokenProvider()
            // 访问令牌 15 分钟过期；401 时由 RefreshAuthenticator 经 POST /caregiver/auth/refresh 续期并重放一次，
            // 续期失败（20007 等）清空令牌，_profile 由 tokens.onExpired 置空，页面回落到登录流。
            val bridge = TokenRefreshBridge(
                baseUrl = BuildConfig.API_BASE_URL,
                refreshPath = "caregiver/auth/refresh",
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
            RemoteCaregiverRepository(retrofit.create(CaregiverApi::class.java), tokens)
        }
    }
}
