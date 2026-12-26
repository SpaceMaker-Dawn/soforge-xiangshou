package com.guardcare.ops

import android.app.Application
import com.guardcare.ops.di.AppContainer

class GuardCareOpsApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer()
    }
}
