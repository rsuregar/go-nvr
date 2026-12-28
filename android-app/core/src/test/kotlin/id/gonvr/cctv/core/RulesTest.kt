package id.gonvr.cctv.core

import java.time.ZoneId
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

    private val smp = Workspace(1, "smp", "SMP", "Asia/Jakarta")
    private val sd = Workspace(2, "sd", "SD", "Asia/Jakarta")
    private fun site(w: Workspace, id: Long, name: String, recording: Boolean = true) =
        Site(w, Camera(id, name.lowercase(), name, recording = recording))
    private val sites = listOf(site(smp, 1, "Gerbang"), site(smp, 2, "Parkir", recording = false), site(sd, 3, "Lobi"))

    private val groups = listOf(Group(7, "Parkir", listOf(3, 2)), Group(8, "Kosong", listOf(99)))

    @Test fun saringGedungKelompokNamaDanYangTidakMerekam() {
        fun ids(scope: String, query: String = "", onlyStopped: Boolean = false) =
            filterSites(sites, groups, scope, query, onlyStopped).map { it.camera.id }
        assertEquals(listOf(1L, 2L, 3L), ids(""))
        assertEquals(listOf(3L), ids("w:2"))
        assertEquals(listOf(2L, 3L), ids("g:7"))
        assertEquals(listOf(1L), ids("", "gerb"))
        assertEquals(listOf(2L), ids("w:1", onlyStopped = true))
        // Yang sudah hilang atau kosong berarti semua.
        assertEquals(listOf(1L, 2L, 3L), ids("g:8"))
        assertEquals(listOf(1L, 2L, 3L), ids("w:9"))
    }

    @Test fun pilihanCakupan() {
        assertEquals(listOf("" to "Semua", "w:1" to "SMP", "w:2" to "SD", "g:7" to "Parkir"), scopes(sites, groups).map { it.key to it.name })
        assertEquals(emptyList<Scope>(), scopes(sites.take(2), emptyList()))
        assertEquals(listOf("", "w:1", "g:7"), scopes(sites.take(2), groups).map { it.key })
    }

    @Test fun geserKameraTetapDiGedungAtauKelompoknya() {
        fun next(scope: String, camera: Long, step: Int) = neighbor(sites, groups, scope, camera, step)?.camera?.id
        assertEquals(2L, next("", 1, 1))
        assertEquals(1L, next("", 2, -1))
        assertNull(next("", 2, 1))
        assertNull(next("", 3, -1))
        assertNull(next("", 99, 1))
        assertEquals(3L, next("g:7", 2, 1)) // lintas gedung di dalam kelompok
        assertNull(next("g:7", 3, 1))
        assertEquals(2L, next("g:7", 1, 1)) // kamera di luar kelompok: ikut gedungnya
    }

    @Test fun namaHariDanRentangJam() {
        val today = LocalDate.parse("2026-12-28")
        assertEquals("Hari ini", dayLabel(today, today))
        assertEquals("Kemarin", dayLabel(today.minusDays(1), today))
        assertEquals("25 Des", dayLabel(LocalDate.parse("2026-12-25"), today))
        val start = Instant.parse("2026-12-28T04:10:00Z")
        assertEquals("11.10 – 11.15", timeRange(start, 300_000, ZoneId.of("Asia/Jakarta")))
    }

    @Test fun nextLiveSource() {
        assertEquals(2, afterSource(1, 4, played = false))
        assertNull(afterSource(3, 4, played = false)) // semua sudah dicoba
        assertEquals(0, afterSource(2, 4, played = true)) // yang tadinya jalan: mulai lagi dari WebRTC
    }

    @Test fun stallGivesUpAfterTwentySecondsWithoutPicture() {
        val stall = Stall()
        repeat(19) { assertFalse(stall.tick(null)) }
        assertTrue(stall.tick(null))
        assertFalse(stall.played)
    }

    @Test fun stallGivesUpAfterTenSecondsFrozen() {
        val stall = Stall()
        assertFalse(stall.tick(1))
        assertTrue(stall.played)
        assertFalse(stall.tick(2))
        repeat(9) { assertFalse(stall.tick(2)) }
        assertTrue(stall.tick(2))
    }

    @Test fun stallIgnoresPausesInPicture() {
        val stall = Stall()
        stall.tick(5)
        // Sedang menunggu data (tidak ada posisi) lalu lanjut di posisi yang sama: belum maju.
        repeat(9) { assertFalse(stall.tick(null)) }
        assertTrue(stall.tick(5))
    }
}
