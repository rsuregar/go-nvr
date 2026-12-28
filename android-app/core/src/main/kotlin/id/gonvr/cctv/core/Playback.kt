package id.gonvr.cctv.core

import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

// Aturan halaman rekaman (jam, bagian terputus, kalender) dan pesan kamera mati. Tanpa Android, supaya bisa dites.

private const val GAP_MIN_MS = 60_000L
private val UPLOAD_GRACE = Duration.ofMinutes(15)
private val HOUR = Duration.ofHours(1)
private val SLOT = Duration.ofMinutes(5)

/** Bagian satu hari tanpa rekaman. */
data class Gap(val start: Instant, val end: Instant)

private fun Recording.start(): Instant = Instant.parse(startedAt)
private fun Recording.end(): Instant = start().plusMillis(durationMs)

private fun overlapMs(from: Instant, to: Instant, start: Instant, end: Instant): Long =
    (minOf(to, end).toEpochMilli() - maxOf(from, start).toEpochMilli()).coerceAtLeast(0)

/**
 * Sampai kapan sebuah hari bisa dinilai. Segmen baru terunggah beberapa menit sesudah selesai, jadi
 * ujung hari ini yang baru lewat tidak dituduh putus. Tanpa rekaman sama sekali: awal hari.
 */
fun horizon(list: List<Recording>, from: Instant, to: Instant, now: Instant): Instant {
    val lastEnd = list.maxOfOrNull { it.end() } ?: return from
    return maxOf(from, minOf(to, now, maxOf(lastEnd, now - UPLOAD_GRACE)))
}

/** Sela di bawah satu menit adalah sambungan antarsegmen, bukan putus. */
fun gaps(list: List<Recording>, from: Instant, end: Instant): List<Gap> {
    val found = mutableListOf<Gap>()
    var covered = from
    fun add(until: Instant) {
        if (until.toEpochMilli() - covered.toEpochMilli() >= GAP_MIN_MS) found += Gap(covered, until)
    }
    for (r in list) {
        add(minOf(r.start(), end))
        covered = maxOf(covered, r.end())
    }
    add(end)
    return found
}

private val SHORT = DateTimeFormatter.ofPattern("HH.mm")
private val DAY = DateTimeFormatter.ofPattern("d MMM", Locale.forLanguageTag("id-ID"))
private val MONTH = DateTimeFormatter.ofPattern("MMMM yyyy", Locale.forLanguageTag("id-ID"))

fun gapText(list: List<Gap>, zone: ZoneId, dayEnd: Instant): String {
    if (list.isEmpty()) return ""
    fun show(at: Instant) = if (at == dayEnd) "24.00" else SHORT.format(at.atZone(zone))
    val parts = list.take(3).map { "${show(it.start)}–${show(it.end)}" }
    val more = if (list.size > 3) listOf("dan ${list.size - 3} lagi") else emptyList()
    return "Terputus: ${(parts + more).joinToString(", ")}"
}

/** Keadaan satu potong lima menit. */
enum class Slot { RECORDED, GAP, LATER }

data class HourGroup(val start: Instant, val count: Int, val gapMinutes: Long, val slots: List<Slot>)

/** Rekaman per jam, terbaru lebih dulu. Jam yang belum bisa dinilai tidak ditampilkan. */
fun hourGroups(list: List<Recording>, from: Instant, end: Instant): List<HourGroup> {
    val holes = gaps(list, from, end)
    return generateSequence(from) { it + HOUR }.takeWhile { it < end }.map { hour ->
        val next = hour + HOUR
        HourGroup(
            start = hour,
            // Rekaman yang mulai sebelum tengah malam dihitung di jam pertama.
            count = list.count { maxOf(it.start(), from).let { at -> at >= hour && at < next } },
            gapMinutes = holes.sumOf { overlapMs(hour, next, it.start, it.end) } / 60_000,
            slots = List(12) { i ->
                val start = hour + SLOT.multipliedBy(i.toLong())
                val stop = minOf(start + SLOT, end)
                when {
                    start >= end -> Slot.LATER
                    list.sumOf { overlapMs(start, stop, it.start(), it.end()) } * 2 >= stop.toEpochMilli() - start.toEpochMilli() -> Slot.RECORDED
                    else -> Slot.GAP
                }
            },
        )
    }.toList().asReversed()
}

/** Kotak satu bulan, Senin lebih dulu; null adalah kotak kosong di depan. */
fun monthCells(month: YearMonth): List<LocalDate?> =
    List<LocalDate?>(month.atDay(1).dayOfWeek.value - 1) { null } + (1..month.lengthOfMonth()).map(month::atDay)

fun monthLabel(month: YearMonth): String = MONTH.format(month.atDay(1))

enum class DayState { RECORDED, UNKNOWN, EMPTY, FUTURE }

/** days null berarti daftarnya belum atau tidak bisa dimuat. */
fun dayState(date: LocalDate, days: Set<LocalDate>?, today: LocalDate): DayState = when {
    date > today -> DayState.FUTURE
    days == null -> DayState.UNKNOWN
    date in days -> DayState.RECORDED
    else -> DayState.EMPTY
}

/** Hari ini selalu bisa dibuka: rekaman pertamanya mungkin belum terunggah. */
fun canPick(date: LocalDate, days: Set<LocalDate>?, today: LocalDate): Boolean =
    date == today || dayState(date, days, today).let { it == DayState.RECORDED || it == DayState.UNKNOWN }

/** "hari ini 11.02", "kemarin 23.59", atau "3 Des 07.00". */
fun whenText(at: Instant, now: Instant, zone: ZoneId): String {
    val date = at.atZone(zone).toLocalDate()
    val today = now.atZone(zone).toLocalDate()
    val day = when (date) {
        today -> "hari ini"
        today.minusDays(1) -> "kemarin"
        else -> DAY.format(date)
    }
    return "$day ${SHORT.format(at.atZone(zone))}"
}

data class Help(val title: String, val cause: String, val steps: List<String>)

/** Apa yang perlu dicek saat kamera tidak merekam. Penonton biasa tidak menerima keadaan STB. */
fun cameraHelp(site: Site, now: Instant): Help {
    val workspace = site.workspace
    val node = workspace.node
    val camera = listOf("Cek listrik dan lampu kamera.", "Cek Wi-Fi atau kabel kamera.")
    return when {
        !workspace.canManage -> Help(
            "Kamera tidak merekam", "Beri tahu admin gedung.",
            listOf("Bila dekat, cek apakah kamera menyala.", "Sebut nama kamera: ${site.title}."),
        )
        node == null -> Help("Kamera tidak merekam", "STB gedung belum pernah tersambung.", listOf("Cek STB gedung sudah dipasang dan hidup."))
        !node.online -> Help(
            "STB gedung tidak tersambung",
            "Sejak ${whenText(Instant.parse(node.lastSeenAt), now, zoneOf(workspace.timezone))}. Rekaman mungkin masih jalan di STB.",
            listOf("Cek listrik STB.", "Cek internet gedung."),
        )
        else -> Help("Kamera tidak merekam", "STB gedung hidup. Masalahnya di kamera ini.", camera)
    }
}

private val PICKED = DateTimeFormatter.ofPattern("EEE, d MMM", Locale.forLanguageTag("id-ID"))

/** Label tombol tanggal saat hari lain dipilih: "Min, 29 Nov". */
fun pickedDayLabel(date: LocalDate): String = PICKED.format(date)

fun lastRecordingText(last: String?, now: Instant, zone: ZoneId): String =
    if (last == null) "Belum ada rekaman" else "Rekaman terakhir: ${whenText(Instant.parse(last), now, zone)}"

/** Untuk kotak kecil: "sejak 11.02", dengan harinya bila bukan hari ini. */
fun sinceText(last: String?, now: Instant, zone: ZoneId): String =
    if (last == null) "belum pernah merekam" else "sejak ${whenText(Instant.parse(last), now, zone).removePrefix("hari ini ")}"
