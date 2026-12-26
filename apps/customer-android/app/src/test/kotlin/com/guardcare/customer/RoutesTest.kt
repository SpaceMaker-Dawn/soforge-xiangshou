package com.guardcare.customer

import com.guardcare.customer.navigation.Routes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RoutesTest {
    @Test
    fun `bottom tabs cover home orders profile`() {
        assertEquals(listOf(Routes.HOME, Routes.ORDERS, Routes.PROFILE), Routes.tabs)
    }

    @Test
    fun `auth routes are not bottom tabs`() {
        assertTrue(Routes.authRoutes.contains(Routes.LOGIN))
        assertFalse(Routes.tabs.any { it in Routes.authRoutes })
    }
}
