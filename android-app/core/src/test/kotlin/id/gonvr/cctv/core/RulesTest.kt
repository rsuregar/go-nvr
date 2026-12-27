package id.gonvr.cctv.core

import java.time.Instant
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RulesTest {
    @Test fun idle() {
        assertFalse(isIdle(0, 300_000, 5))
        assertTrue(isIdle(0, 300_001, 5))
        assertFalse(isIdle(0, Long.MAX_VALUE / 2, 0))
        assertEquals(listOf("5 menit", "10 menit", "30 menit", "1 jam", "Nyala terus"), IDLE_CHOICES.map(::idleLabel))
    }

    @Test fun gridShapes() {
        for (size in GRID_SIZES) {
            val (cols, rows) = gridShape(size, portrait = false)
            assertEquals(size, cols * rows)
            assertEquals(rows to cols, gridShape(size, portrait = true))
        }
    }

    @Test fun dayFollowsBuildingClock() {
        val (from, to) = dayRange(LocalDate.parse("2026-12-27"), zoneOf("Asia/Jakarta"))
        assertEquals("2026-12-26T17:00:00Z", from.toString())
        assertEquals("2026-12-27T17:00:00Z", to.toString())
        assertEquals("00:00:00", clock(from, zoneOf("Asia/Jakarta")))
    }

    @Test fun seekAcrossGaps() {
        val list = listOf(
            Recording(1, "2026-12-27T00:00:00Z", 60_000),
            Recording(2, "2026-12-27T00:05:00Z", 60_000),
        )
        assertEquals(0 to 30_000L, seek(list, Instant.parse("2026-12-27T00:00:30Z")))
        assertEquals(1 to 0L, seek(list, Instant.parse("2026-12-27T00:02:00Z")))
        assertNull(seek(list, Instant.parse("2026-12-27T01:00:00Z")))
    }
}
