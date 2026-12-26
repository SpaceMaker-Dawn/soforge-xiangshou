package com.guardcare.ops.navigation

object Routes {
    const val LOGIN = "login"
    const val FORGOT = "forgot"

    const val DUTY = "duty"
    const val TIMELINE = "timeline"
    const val MESSAGES = "messages"
    const val INCIDENT = "incident"
    const val MINE = "mine"

    val tabs = listOf(DUTY, MESSAGES, INCIDENT, MINE)
    val authRoutes = setOf(LOGIN, FORGOT)
}
