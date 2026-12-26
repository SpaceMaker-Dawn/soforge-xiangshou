package com.guardcare.caregiver

import android.app.Application
import com.guardcare.caregiver.di.AppContainer

class GuardCareCaregiverApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer()
    }
}
