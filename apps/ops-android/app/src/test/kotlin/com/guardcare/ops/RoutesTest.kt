package com.guardcare.ops

import com.guardcare.ops.navigation.Routes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RoutesTest {
    @Test
    fun `bottom tabs cover duty messages incident mine`() {
        assertEquals(listOf(Routes.DUTY, Routes.MESSAGES, Routes.INCIDENT, Routes.MINE), Routes.tabs)
    }

    @Test
    fun `auth routes are not bottom tabs`() {
        assertTrue(Routes.authRoutes.contains(Routes.LOGIN))
        assertFalse(Routes.tabs.any { it in Routes.authRoutes })
    }
}
