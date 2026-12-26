package com.guardcare.caregiver

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.guardcare.caregiver.navigation.CaregiverApp
import com.guardcare.designsystem.GuardCareTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val container = (application as GuardCareCaregiverApp).container
        setContent {
            GuardCareTheme {
                CaregiverApp(container)
            }
        }
    }
}
