package com.litara.core.litara

import org.junit.Assert.assertEquals
import org.junit.Test

/** Authors without a photo get the same leather colour as on the web (ADR-0179, ADR-0184). */
class LeatherTest {
    @Test fun `the binding matches the web's leatherIndex`() {
        // Values from the web's leatherIndex in apps/web/src/ui/people.tsx.
        assertEquals(0, leatherIndex("Jim Butcher"))
        assertEquals(4, leatherIndex("Ursula K. Le Guin"))
        assertEquals(5, leatherIndex("  N. K. Jemisin "))
        assertEquals(4, leatherIndex("Brandon Sanderson"))
        assertEquals(3, leatherIndex("Émile Zola"))
        assertEquals(4, leatherIndex("李白"))
        assertEquals(leatherIndex("jim butcher"), leatherIndex("JIM BUTCHER"))
    }
}
