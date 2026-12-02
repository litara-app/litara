package com.litara.core.litara

import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** ADR-0124: what the app sends and reads for a yearly goal. */
class ReadingGoalTest {
    @Test fun `only goals the server takes can be typed in`() {
        assertEquals(24, typedGoal(" 24 "))
        assertEquals(1, typedGoal("1"))
        assertEquals(MAX_GOAL_BOOKS, typedGoal("10000"))
        listOf("", "0", "10001", "-3", "2.5", "twelve").forEach { assertNull(it, typedGoal(it)) }
    }

    @Test fun `removing a goal sends an explicit null, which the server requires`() {
        val json = LitaraJson.encodeToString(LReadingGoalWrite("op", "3", "2026-06-01T00:00:00Z", null))
        assertTrue(json, json.contains("\"books\":null"))
    }

    @Test fun `a goal is read with or without a target, and with fields this app does not know`() {
        val none = LitaraJson.decodeFromString<LReadingGoal>(
            """{"year":2026,"timeZone":"UTC","books":null,"completed":3,"revision":"0","changedAt":null}""")
        assertNull(none.books)
        assertEquals(3, none.completed)
        val set = LitaraJson.decodeFromString<LReadingGoal>(
            """{"year":2026,"timeZone":"UTC","books":24,"completed":5,"revision":"2","changedAt":"2026-06-01T00:00:00Z","later":true}""")
        assertEquals(24, set.books)
        assertEquals("2", set.revision)
    }
}
