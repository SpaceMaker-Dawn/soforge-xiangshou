package com.guardcare.caregiver.navigation

object Routes {
    const val LOGIN = "login"
    const val ACTIVATE = "activate"
    const val FORGOT = "forgot"

    const val HALL = "hall"
    const val TASKS = "tasks"
    const val CHECK = "check"
    const val NAV = "nav"
    const val TASKLIST = "tasklist"
    const val HANDOVER = "handover"
    const val SUBMITTED = "submitted"
    const val INCIDENT = "incident"
    const val EARNINGS = "earnings"
    const val EARN_DETAIL = "earn_detail"
    const val MINE = "mine"
    const val CREDENTIALS = "credentials"
    const val SCHEDULE = "schedule"
    const val HISTORY = "history"

    val tabs = listOf(HALL, TASKS, EARNINGS, MINE)
    val authRoutes = setOf(LOGIN, ACTIVATE, FORGOT)
}
