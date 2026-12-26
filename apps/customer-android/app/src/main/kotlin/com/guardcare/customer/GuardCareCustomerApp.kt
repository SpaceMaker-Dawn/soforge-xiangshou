package com.guardcare.customer

import android.app.Application
import com.guardcare.customer.di.AppContainer

class GuardCareCustomerApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer()
    }
}
