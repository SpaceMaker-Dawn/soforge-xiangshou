package com.guardcare.ops.di

import com.guardcare.core.GuardApiClient
import com.guardcare.data.demo.DemoOpsRepository
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.OpsApi
import com.guardcare.data.remote.RemoteOpsRepository
import com.guardcare.data.repository.OpsRepository
import com.guardcare.ops.BuildConfig

/** 手写轻量依赖装配：演示模式走 DemoOpsRepository，远程模式走 /api/v1/admin 真实接口。 */
class AppContainer {
    val isDemo: Boolean = BuildConfig.DEMO_MODE
    val opsRepository: OpsRepository

    init {
        opsRepository = if (isDemo) {
            DemoOpsRepository()
        } else {
            val tokens = InMemoryTokenProvider()
            val retrofit = GuardApiClient.create(
                baseUrl = BuildConfig.API_BASE_URL,
                tokens = tokens,
                debugLogging = BuildConfig.DEBUG,
                clientVersion = BuildConfig.VERSION_NAME,
            )
            RemoteOpsRepository(retrofit.create(OpsApi::class.java), tokens)
        }
    }
}
