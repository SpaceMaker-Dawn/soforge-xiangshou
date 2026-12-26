package com.guardcare.caregiver

import com.guardcare.caregiver.navigation.Routes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RoutesTest {
    @Test
    fun `bottom tabs cover hall tasks earnings mine`() {
        assertEquals(listOf(Routes.HALL, Routes.TASKS, Routes.EARNINGS, Routes.MINE), Routes.tabs)
    }

    @Test
    fun `auth routes are not bottom tabs`() {
        assertTrue(Routes.authRoutes.contains(Routes.LOGIN))
        assertTrue(Routes.authRoutes.contains(Routes.ACTIVATE))
        assertFalse(Routes.tabs.any { it in Routes.authRoutes })
    }
}
