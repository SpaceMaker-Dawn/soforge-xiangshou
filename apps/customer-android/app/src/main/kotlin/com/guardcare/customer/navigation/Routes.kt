package com.guardcare.customer.navigation

object Routes {
    const val LOGIN = "login"
    const val REGISTER = "register"
    const val FORGOT = "forgot"

    const val HOME = "home"
    const val ORDERS = "orders"
    const val ORDER_CREATE = "order_create"
    const val CONSENT = "consent"
    const val PAY = "pay"
    const val ORDER_DETAIL = "order_detail"
    const val ORDER_HISTORY = "order_history"
    const val HANDOVER = "handover"
    const val REVIEW = "review"
    const val DONE = "done"

    const val PROFILE = "profile"
    const val PATIENT = "patient"
    const val PATIENT_NEW = "patient_new"
    const val NOTIFICATIONS = "notifications"
    const val CONTRACTS = "contracts"
    const val INVOICE = "invoice"
    const val AFTER_SALES = "after_sales"

    val tabs = listOf(HOME, ORDERS, PROFILE)
    val authRoutes = setOf(LOGIN, REGISTER, FORGOT)
}
