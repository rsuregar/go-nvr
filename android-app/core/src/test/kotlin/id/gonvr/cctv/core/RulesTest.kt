package id.gonvr.cctv.core

import java.time.ZoneId
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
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

    private val utc = ZoneId.of("UTC")
    private val dayStart = Instant.parse("2026-12-27T00:00:00Z")
    private val dayEnd = Instant.parse("2026-12-28T00:00:00Z")
    private fun rec(id: Long, start: String, seconds: Long) = Recording(id, start, seconds * 1000)
    private fun gap(from: String, to: String) = Gap(Instant.parse("2026-12-27T${from}Z"), Instant.parse("2026-12-27T${to}Z"))

    @Test fun gapsIgnoreSmallSeams() {
        val list = listOf(
            rec(1, "2026-12-27T00:00:00Z", 3600), rec(2, "2026-12-27T01:00:30Z", 3570), rec(3, "2026-12-27T03:00:00Z", 75600),
        )
        assertEquals(dayEnd, horizon(list, dayStart, dayEnd, Instant.parse("2026-12-29T00:00:00Z")))
        assertEquals(listOf(gap("02:00:00", "03:00:00")), gaps(list, dayStart, dayEnd))
    }

    @Test fun todayDoesNotBlameWhatIsNotUploadedYet() {
        val list = listOf(rec(1, "2026-12-27T00:00:00Z", 3600))
        assertEquals(Instant.parse("2026-12-27T01:00:00Z"), horizon(list, dayStart, dayEnd, Instant.parse("2026-12-27T01:10:00Z")))
        assertEquals(Instant.parse("2026-12-27T01:45:00Z"), horizon(list, dayStart, dayEnd, Instant.parse("2026-12-27T02:00:00Z")))
        // Tanpa rekaman sama sekali: tidak ada yang dirinci.
        assertEquals(dayStart, horizon(emptyList(), dayStart, dayEnd, Instant.parse("2026-12-29T00:00:00Z")))
    }

    @Test fun recordingsAreGroupedPerHourNewestFirst() {
        // 00.00-01.00 penuh, 01.00-01.10 kosong, 01.10-01.30 ada.
        val list = (0 until 12).map { rec(it.toLong(), "2026-12-27T00:%02d:00Z".format(it * 5), 300) } +
            (2 until 6).map { rec(100L + it, "2026-12-27T01:%02d:00Z".format(it * 5), 300) }
        val end = horizon(list, dayStart, dayEnd, Instant.parse("2026-12-27T01:32:00Z"))
        val groups = hourGroups(list, dayStart, end)
        assertEquals(listOf("2026-12-27T01:00:00Z", "2026-12-27T00:00:00Z"), groups.map { it.start.toString() })
        assertEquals(listOf(4, 12), groups.map { it.count })
        assertEquals(listOf(10L, 0L), groups.map { it.gapMinutes })
        assertEquals(List(2) { Slot.GAP } + List(4) { Slot.RECORDED } + List(6) { Slot.LATER }, groups[0].slots)
        assertEquals(List(12) { Slot.RECORDED }, groups[1].slots)
        assertEquals(emptyList<HourGroup>(), hourGroups(emptyList(), dayStart, dayStart))
    }

    @Test fun gapTextIsShort() {
        assertEquals("", gapText(emptyList(), utc, dayEnd))
        assertEquals("Terputus: 09.00–10.00", gapText(listOf(gap("02:00:00", "03:00:00")), ZoneId.of("Asia/Jakarta"), dayEnd))
        assertEquals(
            "Terputus: 02.00–03.00, 02.00–03.00, 02.00–03.00, dan 2 lagi",
            gapText(List(5) { gap("02:00:00", "03:00:00") }, utc, dayEnd),
        )
        assertEquals("Terputus: 23.00–24.00", gapText(listOf(Gap(Instant.parse("2026-12-27T23:00:00Z"), dayEnd)), utc, dayEnd))
    }

    @Test fun calendarMarksDaysWithRecordings() {
        val cells = monthCells(YearMonth.of(2026, 12)) // 1 Des 2026 hari Selasa
        assertEquals(listOf(null, LocalDate.of(2026, 12, 1)), cells.take(2))
        assertEquals(LocalDate.of(2026, 12, 31), cells.last())
        assertEquals(6, monthCells(YearMonth.of(2026, 11)).indexOf(LocalDate.of(2026, 11, 1)))
        assertEquals("Desember 2026", monthLabel(YearMonth.of(2026, 12)))

        val today = LocalDate.of(2026, 12, 28)
        val days = setOf(today.minusDays(1))
        assertEquals(DayState.RECORDED, dayState(today.minusDays(1), days, today))
        assertEquals(DayState.EMPTY, dayState(today.minusDays(2), days, today))
        assertEquals(DayState.FUTURE, dayState(today.plusDays(1), days, today))
        assertEquals(DayState.UNKNOWN, dayState(today.minusDays(2), null, today))
        assertTrue(canPick(today, days, today)) // hari ini selalu bisa dibuka
        assertFalse(canPick(today.minusDays(2), days, today))
        assertFalse(canPick(today.plusDays(1), days, today))
    }

    @Test fun deadCameraSaysWhatToCheck() {
        val now = Instant.parse("2026-12-27T05:00:00Z") // 12.00 WIB
        val cam = Camera(7, "lobi", "Lobi")
        fun help(ws: Workspace) = cameraHelp(Site(ws, cam), now)
        val off = help(smp.copy(canManage = true, node = Node(false, "2026-12-27T04:02:00Z")))
        assertEquals("STB gedung tidak tersambung", off.title)
        assertEquals("Sejak hari ini 11.02. Rekaman mungkin masih jalan di STB.", off.cause)
        assertEquals("STB gedung hidup. Masalahnya di kamera ini.", help(smp.copy(canManage = true, node = Node(true, "2026-12-27T05:00:00Z"))).cause)
        assertEquals("STB gedung belum pernah tersambung.", help(smp.copy(canManage = true)).cause)
        val viewer = help(smp)
        assertEquals("Kamera tidak merekam", viewer.title)
        assertEquals("Beri tahu admin gedung.", viewer.cause)
        assertEquals("Sebut nama kamera: SMP - Lobi.", viewer.steps.last())
    }

    @Test fun lastSeenIsRelative() {
        val zone = ZoneId.of("Asia/Jakarta")
        val now = Instant.parse("2026-12-27T05:00:00Z")
        assertEquals("hari ini 11.02", whenText(Instant.parse("2026-12-27T04:02:00Z"), now, zone))
        assertEquals("kemarin 23.59", whenText(Instant.parse("2026-12-26T16:59:00Z"), now, zone))
        assertEquals("3 Des 07.00", whenText(Instant.parse("2026-12-03T00:00:00Z"), now, zone))
    }

    @Test fun shortTextsForDaysAndDeadCameras() {
        assertEquals("Min, 29 Nov", pickedDayLabel(LocalDate.of(2026, 11, 29)))
        val zone = ZoneId.of("Asia/Jakarta")
        val now = Instant.parse("2026-12-27T05:00:00Z")
        assertEquals("Rekaman terakhir: hari ini 11.02", lastRecordingText("2026-12-27T04:02:00Z", now, zone))
        assertEquals("Belum ada rekaman", lastRecordingText(null, now, zone))
        assertEquals("sejak 11.02", sinceText("2026-12-27T04:02:00Z", now, zone))
        assertEquals("sejak kemarin 23.59", sinceText("2026-12-26T16:59:00Z", now, zone))
        assertEquals("belum pernah merekam", sinceText(null, now, zone))
    }
}
