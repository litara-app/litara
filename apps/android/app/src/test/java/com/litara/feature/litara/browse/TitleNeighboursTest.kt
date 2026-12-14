package com.litara.feature.litara.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** The previous and next arrows on a title page step through the list it was opened from (ADR-0184). */
class TitleNeighboursTest {
    @Test fun `the arrows follow the list the title was opened from`() {
        TitleNeighbours.remember(listOf("a", "b", "c"))
        assertEquals(null to "b", TitleNeighbours.around("a"))
        assertEquals("a" to "c", TitleNeighbours.around("b"))
        assertEquals("b" to null, TitleNeighbours.around("c"))
        assertNull(TitleNeighbours.around("z"))
    }

    @Test fun `a list of one title gives no arrows`() {
        TitleNeighbours.remember(listOf("a", "a"))
        assertNull(TitleNeighbours.around("a"))
    }
}
