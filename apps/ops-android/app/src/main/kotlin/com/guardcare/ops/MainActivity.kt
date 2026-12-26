package com.guardcare.ops

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.guardcare.designsystem.GuardCareTheme
import com.guardcare.ops.navigation.OpsApp

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val container = (application as GuardCareOpsApp).container
        setContent {
            GuardCareTheme {
                OpsApp(container)
            }
        }
    }
}
