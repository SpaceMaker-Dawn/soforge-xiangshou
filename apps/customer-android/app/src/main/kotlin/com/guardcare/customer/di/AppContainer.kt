package com.guardcare.customer.di

import com.guardcare.core.GuardApiClient
import com.guardcare.customer.BuildConfig
import com.guardcare.data.demo.DemoCustomerRepository
import com.guardcare.data.remote.CustomerApi
import com.guardcare.data.remote.InMemoryTokenProvider
import com.guardcare.data.remote.RemoteCustomerRepository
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
            val retrofit = GuardApiClient.create(
                baseUrl = BuildConfig.API_BASE_URL,
                tokens = tokens,
                debugLogging = BuildConfig.DEBUG,
                clientVersion = BuildConfig.VERSION_NAME,
            )
            RemoteCustomerRepository(retrofit.create(CustomerApi::class.java), tokens)
        }
    }
}
