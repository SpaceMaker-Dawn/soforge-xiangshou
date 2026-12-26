package com.guardcare.caregiver.navigation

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
import com.guardcare.caregiver.di.AppContainer
import com.guardcare.caregiver.feature.auth.ActivateAccountScreen
import com.guardcare.caregiver.feature.auth.CaregiverForgotScreen
import com.guardcare.caregiver.feature.auth.CaregiverLoginScreen
import com.guardcare.caregiver.feature.earnings.EarnDetailScreen
import com.guardcare.caregiver.feature.earnings.EarningsScreen
import com.guardcare.caregiver.feature.hall.HallScreen
import com.guardcare.caregiver.feature.mine.CredentialsScreen
import com.guardcare.caregiver.feature.mine.MineScreen
import com.guardcare.caregiver.feature.mine.ScheduleScreen
import com.guardcare.caregiver.feature.tasks.CaregiverHandoverScreen
import com.guardcare.caregiver.feature.tasks.CheckScreen
import com.guardcare.caregiver.feature.tasks.HistoryTaskScreen
import com.guardcare.caregiver.feature.tasks.IncidentScreen
import com.guardcare.caregiver.feature.tasks.NavScreen
import com.guardcare.caregiver.feature.tasks.SubmittedScreen
import com.guardcare.caregiver.feature.tasks.TaskListScreen
import com.guardcare.caregiver.feature.tasks.TasksScreen

@Composable
fun CaregiverApp(container: AppContainer) {
    val repo = container.caregiverRepository
    val navController = rememberNavController()
    val profile by repo.profile.collectAsState()
    val tasks by repo.tasks.collectAsState()
    val earnings by repo.earnings.collectAsState()
    var selectedTaskId by rememberSaveable { mutableStateOf("") }
    var selectedEarningId by rememberSaveable { mutableStateOf("") }
    val backStack by navController.currentBackStackEntryAsState()
    val currentRoute = backStack?.destination?.route ?: Routes.LOGIN

    fun navigateCleared(route: String) {
        navController.navigate(route) {
            popUpTo(0) { inclusive = true }
        }
    }

    fun navigateTab(route: String) {
        navController.navigate(route) {
            popUpTo(Routes.HALL) { inclusive = route == Routes.HALL; saveState = true }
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
        startDestination = if (profile != null) Routes.HALL else Routes.LOGIN,
    ) {
        composable(Routes.LOGIN) {
            CaregiverLoginScreen(
                repo = repo,
                onLoggedIn = { navigateCleared(Routes.HALL) },
                onActivate = { navController.navigate(Routes.ACTIVATE) },
                onForgot = { navController.navigate(Routes.FORGOT) },
            )
        }
        composable(Routes.ACTIVATE) {
            ActivateAccountScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onActivated = { navigateCleared(Routes.HALL) },
            )
        }
        composable(Routes.FORGOT) {
            CaregiverForgotScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onDone = { navigateCleared(Routes.LOGIN) },
            )
        }
        composable(Routes.HALL) {
            HallScreen(
                repo = repo,
                onOpenTasks = { navigateTab(Routes.TASKS) },
                onOpenEarnings = { navigateTab(Routes.EARNINGS) },
                onOpenMine = { navigateTab(Routes.MINE) },
                onOpenCredentials = { navController.navigate(Routes.CREDENTIALS) },
            )
        }
        composable(Routes.TASKS) {
            TasksScreen(
                repo = repo,
                onOpenHall = { navigateTab(Routes.HALL) },
                onOpenEarnings = { navigateTab(Routes.EARNINGS) },
                onOpenMine = { navigateTab(Routes.MINE) },
                onOpenCheck = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.CHECK)
                },
                onOpenNav = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.NAV)
                },
                onOpenTaskList = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.TASKLIST)
                },
                onOpenHandover = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.HANDOVER)
                },
                onOpenIncident = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.INCIDENT)
                },
                onOpenHistory = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.HISTORY)
                },
            )
        }
        composable(Routes.CHECK) {
            CheckScreen(
                repo = repo,
                onBack = { navController.popBackStack() },
                onOpenNav = { navController.navigate(Routes.NAV) },
            )
        }
        composable(Routes.NAV) {
            NavScreen(
                repo = repo,
                taskId = selectedTaskId,
                onBack = { navController.popBackStack() },
                onOpenTaskList = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.TASKLIST)
                },
            )
        }
        composable(Routes.TASKLIST) {
            TaskListScreen(
                repo = repo,
                taskId = selectedTaskId,
                onBack = { navController.popBackStack() },
                onOpenHandover = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.HANDOVER)
                },
                onOpenIncident = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.INCIDENT)
                },
            )
        }
        composable(Routes.HANDOVER) {
            CaregiverHandoverScreen(
                repo = repo,
                taskId = selectedTaskId,
                onBack = { navController.popBackStack() },
                onSubmitted = { id ->
                    selectedTaskId = id
                    navController.navigate(Routes.SUBMITTED)
                },
            )
        }
        composable(Routes.SUBMITTED) {
            SubmittedScreen(
                repo = repo,
                taskId = selectedTaskId,
                onOpenEarnings = { navigateTab(Routes.EARNINGS) },
                onOpenHall = { navigateTab(Routes.HALL) },
            )
        }
        composable(Routes.INCIDENT) {
            IncidentScreen(
                repo = repo,
                taskId = selectedTaskId,
                onBack = { navController.popBackStack() },
            )
        }
        composable(Routes.EARNINGS) {
            EarningsScreen(
                repo = repo,
                onOpenHall = { navigateTab(Routes.HALL) },
                onOpenTasks = { navigateTab(Routes.TASKS) },
                onOpenMine = { navigateTab(Routes.MINE) },
                onOpenEarnDetail = { id ->
                    selectedEarningId = id
                    navController.navigate(Routes.EARN_DETAIL)
                },
            )
        }
        composable(Routes.EARN_DETAIL) {
            EarnDetailScreen(
                repo = repo,
                earningId = selectedEarningId,
                onBack = { navController.popBackStack() },
            )
        }
        composable(Routes.MINE) {
            MineScreen(
                repo = repo,
                onOpenHall = { navigateTab(Routes.HALL) },
                onOpenTasks = { navigateTab(Routes.TASKS) },
                onOpenEarnings = { navigateTab(Routes.EARNINGS) },
                onOpenCredentials = { navController.navigate(Routes.CREDENTIALS) },
                onOpenSchedule = { navController.navigate(Routes.SCHEDULE) },
                onLogout = { repo.logout() },
            )
        }
        composable(Routes.CREDENTIALS) {
            CredentialsScreen(repo = repo, onBack = { navController.popBackStack() })
        }
        composable(Routes.SCHEDULE) {
            ScheduleScreen(repo = repo, onBack = { navController.popBackStack() })
        }
        composable(Routes.HISTORY) {
            HistoryTaskScreen(
                repo = repo,
                taskId = selectedTaskId,
                onBack = { navController.popBackStack() },
                onOpenEarnDetail = { earningId ->
                    val targetId = earningId.ifBlank {
                        val task = tasks.firstOrNull { it.id == selectedTaskId }
                        earnings.firstOrNull { it.orderNo == task?.orderNo }?.id ?: ""
                    }
                    if (targetId.isNotBlank()) {
                        selectedEarningId = targetId
                        navController.navigate(Routes.EARN_DETAIL)
                    }
                },
            )
        }
    }
}
