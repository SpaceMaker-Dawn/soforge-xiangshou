package com.guardcare.customer

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.guardcare.customer.di.AppContainer
import com.guardcare.customer.navigation.CustomerApp
import com.guardcare.designsystem.GuardCareTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val container = (application as GuardCareCustomerApp).container
        setContent {
            GuardCareTheme {
                CustomerApp(container)
            }
        }
    }
}
