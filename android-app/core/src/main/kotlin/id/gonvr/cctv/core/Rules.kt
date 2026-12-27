package id.gonvr.cctv.core

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/** Live dicoba berurutan; versi _h264 diolah server hanya bila ada yang menonton. */
fun liveUrls(api: Api, site: Site): List<String> = listOf("", "_h264").map { suffix ->
    api.base.newBuilder()
        .addPathSegments("live/${site.workspace.slug}/${site.camera.code}$suffix/index.m3u8")
        .build().toString()
}

/** Jumlah kamera per halaman (PRD 8.1). */
val GRID_SIZES = listOf(1, 2, 4, 6, 9, 12, 16)

/** Kolom dan baris, sama dengan halaman web. */
fun gridShape(size: Int, portrait: Boolean): Pair<Int, Int> {
    val wide = when (size) {
        1 -> 1 to 1
        2 -> 2 to 1
        4 -> 2 to 2
        6 -> 3 to 2
        9 -> 3 to 3
        12 -> 4 to 3
        else -> 4 to 4
    }
    return if (portrait) wide.second to wide.first else wide
}

/** Pilihan waktu idle dalam menit; 0 berarti nyala terus. */
val IDLE_CHOICES = listOf(5, 10, 30, 60, 0)

fun idleLabel(minutes: Int): String = when {
    minutes == 0 -> "Nyala terus"
    minutes % 60 == 0 -> "${minutes / 60} jam"
    else -> "$minutes menit"
}

fun isIdle(touched: Long, now: Long, minutes: Int): Boolean = minutes > 0 && now - touched > minutes * 60_000L

fun zoneOf(name: String): ZoneId = runCatching { ZoneId.of(name) }.getOrDefault(ZoneId.of("UTC"))

/** Awal dan akhir satu tanggal menurut jam gedung. */
fun dayRange(date: LocalDate, zone: ZoneId): Pair<Instant, Instant> =
    date.atStartOfDay(zone).toInstant() to date.plusDays(1).atStartOfDay(zone).toInstant()

private val CLOCK = DateTimeFormatter.ofPattern("HH:mm:ss")

fun clock(at: Instant, zone: ZoneId): String = CLOCK.format(at.atZone(zone))

/** Potongan yang memuat waktu itu, beserta posisinya; bila kosong, awal potongan sesudahnya. */
fun seek(list: List<Recording>, at: Instant): Pair<Int, Long>? {
    list.forEachIndexed { index, r ->
        val start = Instant.parse(r.startedAt)
        if (at < start) return index to 0L
        val offset = at.toEpochMilli() - start.toEpochMilli()
        if (offset < r.durationMs) return index to offset
    }
    return null
}
