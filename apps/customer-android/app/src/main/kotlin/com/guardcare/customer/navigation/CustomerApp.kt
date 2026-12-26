package com.guardcare.customer.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.guardcare.customer.di.AppContainer
import com.guardcare.customer.feature.auth.ForgotPasswordScreen
import com.guardcare.customer.feature.auth.LoginScreen
import com.guardcare.customer.feature.auth.RegisterScreen
import com.guardcare.customer.feature.home.HomeScreen
import com.guardcare.customer.feature.orders.ConsentScreen
import com.guardcare.customer.feature.orders.DoneScreen
import com.guardcare.customer.feature.orders.HandoverScreen
import com.guardcare.customer.feature.orders.OrderCreateScreen
import com.guardcare.customer.feature.orders.OrderDetailScreen
import com.guardcare.customer.feature.orders.OrderHistoryScreen
import com.guardcare.customer.feature.orders.OrdersScreen
import com.guardcare.customer.feature.orders.PayScreen
import com.guardcare.customer.feature.orders.ReviewScreen
import com.guardcare.customer.feature.profile.AfterSalesScreen
import com.guardcare.customer.feature.profile.ContractsScreen
import com.guardcare.customer.feature.profile.InvoiceScreen
import com.guardcare.customer.feature.profile.NotificationsScreen
import com.guardcare.customer.feature.profile.PatientScreen
import com.guardcare.customer.feature.profile.ProfileScreen
import com.guardcare.data.model.OrderStatus

@Composable
fun CustomerApp(container: AppContainer) {
    val repo = container.customerRepository
    val navController = rememberNavController()
    val profile by repo.profile.collectAsState()
    val orders by repo.orders.collectAsState()
    var selectedOrderId by rememberSaveable { mutableStateOf("") }
    val backStack by navController.currentBackStackEntryAsState()
    val currentRoute = backStack?.destination?.route ?: Routes.LOGIN

    fun navigateCleared(route: String) {
        navController.navigate(route) {
            popUpTo(0) { inclusive = true }
        }
    }

    fun navigateTab(route: String) {
        navController.navigate(route) {
            popUpTo(Routes.HOME) { inclusive = route == Routes.HOME; saveState = true }
            launchSingleTop = true
            restoreState = true
        }
    }

    LaunchedEffect(profile) {
        if (profile == null && currentRoute !in Routes.authRoutes) {
            navigateCleared(Routes.LOGIN)
        }
    }

    NavHost(
        navController = navController,
        startDestination = if (profile != null) Routes.HOME else Routes.LOGIN,
    ) {
        composable(Routes.LOGIN) {
            LoginScreen(
                repo = repo,
                onLoggedIn = { navigateCleared(Routes.HOME) },
                onRegister = { navController.navigate(Routes.REGISTER) },
                onForgot = { navController.navigate(Routes.FORGOT) },
            )
        }
        composable(Routes.REGISTER) {
            RegisterScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onRegistered = { navigateCleared(Routes.HOME) },
            )
        }
        composable(Routes.FORGOT) {
            ForgotPasswordScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onDone = { navigateCleared(Routes.LOGIN) },
            )
        }

        composable(Routes.HOME) {
            HomeScreen(
                repo = repo,
                onStartOrder = { skuCode ->
                    repo.startDraft(skuCode)
                    navController.navigate(Routes.ORDER_CREATE)
                },
                onOpenOrders = { navigateTab(Routes.ORDERS) },
                onOpenProfile = { navigateTab(Routes.PROFILE) },
                onOpenOrderDetail = {
                    selectedOrderId = repo.activeOrder()?.id ?: orders.firstOrNull()?.id ?: ""
                    if (selectedOrderId.isNotBlank()) navController.navigate(Routes.ORDER_DETAIL)
                },
                onOpenPatient = { navController.navigate(Routes.PATIENT) },
                onOpenNotifications = { navController.navigate(Routes.NOTIFICATIONS) },
            )
        }
        composable(Routes.ORDERS) {
            OrdersScreen(
                repo = repo,
                onOpenOrder = { id, completed ->
                    selectedOrderId = id
                    navController.navigate(if (completed) Routes.ORDER_HISTORY else Routes.ORDER_DETAIL)
                },
                onOpenHome = { navigateTab(Routes.HOME) },
                onOpenProfile = { navigateTab(Routes.PROFILE) },
            )
        }
        composable(Routes.ORDER_CREATE) {
            OrderCreateScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onNext = { navController.navigate(Routes.CONSENT) },
                onOpenAddPatient = { navController.navigate(Routes.PATIENT_NEW) },
            )
        }
        composable(Routes.CONSENT) {
            ConsentScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onCreated = { navController.navigate(Routes.PAY) },
            )
        }
        composable(Routes.PAY) {
            PayScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onPaid = { orderId ->
                    selectedOrderId = orderId
                    navController.navigate(Routes.ORDER_DETAIL) {
                        popUpTo(Routes.HOME) { inclusive = false }
                    }
                },
            )
        }
        composable(Routes.ORDER_DETAIL) {
            OrderDetailScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
                onOpenHandover = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.HANDOVER)
                },
                onOpenAfterSales = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.AFTER_SALES)
                },
                onOpenHistory = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.ORDER_HISTORY)
                },
            )
        }
        composable(Routes.ORDER_HISTORY) {
            OrderHistoryScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
                onOpenInvoice = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.INVOICE)
                },
                onOpenHandover = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.HANDOVER)
                },
            )
        }
        composable(Routes.HANDOVER) {
            HandoverScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
                onConfirmed = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.REVIEW)
                },
            )
        }
        composable(Routes.REVIEW) {
            ReviewScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
                onSubmitted = { navController.navigate(Routes.DONE) },
            )
        }
        composable(Routes.DONE) {
            DoneScreen(
                onOpenHandover = { navController.navigate(Routes.HANDOVER) },
                onOpenHome = { navigateCleared(Routes.HOME) },
            )
        }
        composable(Routes.PROFILE) {
            ProfileScreen(
                repo = repo,
                onOpenHome = { navigateTab(Routes.HOME) },
                onOpenOrders = { navigateTab(Routes.ORDERS) },
                onOpenPatient = { navController.navigate(Routes.PATIENT) },
                onOpenAddPatient = { navController.navigate(Routes.PATIENT_NEW) },
                onOpenContracts = { navController.navigate(Routes.CONTRACTS) },
                onOpenInvoice = {
                    selectedOrderId = orders.firstOrNull { it.isCompleted }?.id ?: ""
                    navController.navigate(Routes.INVOICE)
                },
                onOpenAfterSales = {
                    selectedOrderId = repo.activeOrder()?.id ?: ""
                    navController.navigate(Routes.AFTER_SALES)
                },
                onLogout = { repo.logout() },
            )
        }
        composable(Routes.PATIENT) {
            PatientScreen(
                repo = repo,
                patientId = repo.draft.value.patientId.ifBlank { repo.patients.value.firstOrNull()?.id },
                onBack = { navController.popBackStack() },
            )
        }
        composable(Routes.PATIENT_NEW) {
            PatientScreen(
                repo = repo,
                patientId = null,
                onBack = { navController.popBackStack() },
            )
        }
        composable(Routes.NOTIFICATIONS) {
            NotificationsScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onOpenTarget = { target ->
                    when (target) {
                        "order" -> {
                            val order = repo.activeOrder() ?: orders.firstOrNull { OrderStatus.isActive(it.status) }
                            selectedOrderId = order?.id ?: orders.firstOrNull()?.id ?: ""
                            navController.navigate(Routes.ORDER_DETAIL)
                        }
                        "order-history" -> {
                            selectedOrderId = orders.firstOrNull { it.isCompleted }?.id ?: ""
                            navController.navigate(Routes.ORDER_HISTORY)
                        }
                        "contracts" -> navController.navigate(Routes.CONTRACTS)
                        "profile" -> navigateTab(Routes.PROFILE)
                        else -> Unit
                    }
                },
            )
        }
        composable(Routes.CONTRACTS) {
            ContractsScreen(repo = repo, onBack = { navController.popBackStack() })
        }
        composable(Routes.INVOICE) {
            InvoiceScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onDone = { navigateTab(Routes.PROFILE) },
            )
        }
        composable(Routes.AFTER_SALES) {
            AfterSalesScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
                onOpenOrder = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.ORDER_DETAIL)
                },
                onOpenHome = { navigateTab(Routes.HOME) },
            )
        }
    }
}
