package com.guardcare.caregiver.di

import com.guardcare.caregiver.BuildConfig
import com.guardcare.core.GuardApiClient
import com.guardcare.data.demo.DemoCaregiverRepository
import com.guardcare.data.remote.CaregiverApi
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.RemoteCaregiverRepository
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
            val retrofit = GuardApiClient.create(
                baseUrl = BuildConfig.API_BASE_URL,
                tokens = tokens,
                debugLogging = BuildConfig.DEBUG,
                clientVersion = BuildConfig.VERSION_NAME,
            )
            RemoteCaregiverRepository(retrofit.create(CaregiverApi::class.java), tokens)
        }
    }
}
