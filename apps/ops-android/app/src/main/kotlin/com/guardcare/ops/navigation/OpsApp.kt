package com.guardcare.ops.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.guardcare.ops.di.AppContainer
import com.guardcare.ops.feature.auth.OpsForgotScreen
import com.guardcare.ops.feature.auth.OpsLoginScreen
import com.guardcare.ops.feature.duty.DutyScreen
import com.guardcare.ops.feature.incident.IncidentScreen
import com.guardcare.ops.feature.messages.MessagesScreen
import com.guardcare.ops.feature.mine.MineScreen
import com.guardcare.ops.feature.timeline.TimelineScreen

@Composable
fun OpsApp(container: AppContainer) {
    val repo = container.opsRepository
    val navController = rememberNavController()
    val profile by repo.profile.collectAsState()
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
            popUpTo(Routes.DUTY) { inclusive = route == Routes.DUTY; saveState = true }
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
        startDestination = if (profile != null) Routes.DUTY else Routes.LOGIN,
    ) {
        composable(Routes.LOGIN) {
            OpsLoginScreen(
                repo = repo,
                onLoggedIn = { navigateCleared(Routes.DUTY) },
                onForgot = { navController.navigate(Routes.FORGOT) },
            )
        }
        composable(Routes.FORGOT) {
            OpsForgotScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onDone = { navigateCleared(Routes.LOGIN) },
            )
        }
        composable(Routes.DUTY) {
            DutyScreen(
                repo = repo,
                onOpenTimeline = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.TIMELINE)
                },
                onOpenMessages = { navigateTab(Routes.MESSAGES) },
                onOpenIncident = { navigateTab(Routes.INCIDENT) },
                onOpenMine = { navigateTab(Routes.MINE) },
            )
        }
        composable(Routes.TIMELINE) {
            TimelineScreen(
                repo = repo,
                orderId = selectedOrderId,
                onBack = { navController.popBackStack() },
            )
        }
        composable(Routes.MESSAGES) {
            MessagesScreen(
                repo = repo,
                onOpenTimeline = { id ->
                    selectedOrderId = id
                    navController.navigate(Routes.TIMELINE)
                },
                onOpenDuty = { navigateTab(Routes.DUTY) },
                onOpenIncident = { navigateTab(Routes.INCIDENT) },
                onOpenMine = { navigateTab(Routes.MINE) },
            )
        }
        composable(Routes.INCIDENT) {
            IncidentScreen(
                repo = repo,
                onOpenDuty = { navigateTab(Routes.DUTY) },
                onOpenMessages = { navigateTab(Routes.MESSAGES) },
                onOpenMine = { navigateTab(Routes.MINE) },
            )
        }
        composable(Routes.MINE) {
            MineScreen(
                repo = repo,
                onOpenDuty = { navigateTab(Routes.DUTY) },
                onOpenMessages = { navigateTab(Routes.MESSAGES) },
                onOpenIncident = { navigateTab(Routes.INCIDENT) },
            )
        }
    }
}
