package id.gonvr.cctv.core

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/** Satu cara memutar live: WebRTC (realtime, alamat WHEP) atau HLS (telat beberapa detik). */
data class LiveSource(val url: String, val webrtc: Boolean)

/** Dicoba berurutan, sama dengan web; versi _h264 diolah server hanya bila ada yang menonton. */
fun liveSources(api: Api, site: Site): List<LiveSource> = listOf("", "_h264").flatMap { suffix ->
    val path = "${site.workspace.slug}/${site.camera.code}$suffix"
    fun source(address: String, webrtc: Boolean) = LiveSource(api.base.newBuilder().addPathSegments(address).build().toString(), webrtc)
    listOf(source("webrtc/$path/whep", true), source("live/$path/index.m3u8", false))
}

/** Sumber sesudah yang ini gagal, sama dengan web; null berarti semuanya sudah dicoba. */
fun afterSource(index: Int, count: Int, played: Boolean): Int? = when {
    played -> 0 // tadinya jalan: mulai lagi dari WebRTC
    index + 1 < count -> index + 1
    else -> null
}

/** Kapan satu sumber dianggap gagal: gambar tidak maju 20 detik saat menyambung, 10 detik sesudah jalan. */
class Stall {
    var played = false
        private set
    private var last: Long? = null
    private var still = 0

    /** Dipanggil tiap detik dengan posisi atau jumlah gambar, null bila belum jalan. true berarti menyerah. */
    fun tick(progress: Long?): Boolean {
        if (progress != null && progress != last) {
            last = progress
            still = 0
            played = true
        } else {
            still++
        }
        return still >= if (played) 10 else 20
    }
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

/** Cakupan yang bisa dipilih: "" semua, "w:<id>" satu gedung, "g:<id>" satu kelompok. */
data class Scope(val key: String, val name: String)

fun scopes(sites: List<Site>, groups: List<Group>): List<Scope> {
    val buildings = sites.map { it.workspace }.distinctBy { it.id }
    val visible = sites.map { it.camera.id }.toSet()
    val used = groups.filter { group -> group.cameraIds.any { it in visible } }
    if (buildings.size < 2 && used.isEmpty()) return emptyList()
    return listOf(Scope("", "Semua")) + buildings.map { Scope("w:${it.id}", it.name) } + used.map { Scope("g:${it.id}", it.name) }
}

/** Kamera dalam satu cakupan. Gedung atau kelompok yang sudah hilang atau kosong berarti semua. */
fun inScope(sites: List<Site>, groups: List<Group>, scope: String): List<Site> {
    val id = scope.substringAfter(':', "").toLongOrNull() ?: return sites
    val members = if (scope.startsWith("g:")) groups.find { it.id == id }?.cameraIds.orEmpty().toSet() else null
    return sites.filter { if (members == null) it.workspace.id == id else it.camera.id in members }.ifEmpty { sites }
}

/** Daftar beranda: cakupan, potongan nama, dan hanya yang tidak merekam. */
fun filterSites(sites: List<Site>, groups: List<Group>, scope: String, query: String, onlyStopped: Boolean): List<Site> =
    inScope(sites, groups, scope).filter {
        it.camera.name.contains(query.trim(), ignoreCase = true) && (!onlyStopped || !it.camera.recording)
    }

/** Kamera sebelah (step -1 atau 1) di kelompok yang sedang dipilih, atau di gedungnya; null di ujung. */
fun neighbor(sites: List<Site>, groups: List<Group>, scope: String, camera: Long, step: Int): Site? {
    val current = sites.find { it.camera.id == camera } ?: return null
    val group = if (scope.startsWith("g:")) inScope(sites, groups, scope) else emptyList()
    val list = if (current in group) group else sites.filter { it.workspace.id == current.workspace.id }
    return list.getOrNull(list.indexOf(current) + step)
}

private val DAY = DateTimeFormatter.ofPattern("d MMM", Locale.forLanguageTag("id-ID"))
private val SHORT = DateTimeFormatter.ofPattern("HH.mm")

fun dayLabel(date: LocalDate, today: LocalDate): String = when (date) {
    today -> "Hari ini"
    today.minusDays(1) -> "Kemarin"
    else -> DAY.format(date)
}

fun timeRange(start: Instant, durationMs: Long, zone: ZoneId): String =
    "${SHORT.format(start.atZone(zone))} – ${SHORT.format(start.plusMillis(durationMs).atZone(zone))}"
