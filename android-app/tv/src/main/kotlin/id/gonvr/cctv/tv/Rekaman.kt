package id.gonvr.cctv.tv

import androidx.compose.foundation.layout.Arrangement
import id.gonvr.cctv.core.dayLabel
import androidx.compose.ui.unit.sp
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.media3.common.MediaItem
import androidx.tv.material3.Text
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import id.gonvr.cctv.core.MonthCalendar
import id.gonvr.cctv.core.RecordingDays
import id.gonvr.cctv.core.gapText
import id.gonvr.cctv.core.gaps
import id.gonvr.cctv.core.horizon
import id.gonvr.cctv.core.pickedDayLabel
import java.time.YearMonth
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.Recording
import id.gonvr.cctv.core.Timeline
import id.gonvr.cctv.core.VideoSurface
import id.gonvr.cctv.core.cctvPlayer
import id.gonvr.cctv.core.clock
import id.gonvr.cctv.core.dayRange
import id.gonvr.cctv.core.seek
import id.gonvr.cctv.core.zoneOf
import java.time.Instant
import java.time.LocalDate
import kotlinx.coroutines.delay

/** Rekaman dikendalikan dengan tombol remote; TV tidak bisa mengunduh. */
@Composable
fun Rekaman(vm: CctvViewModel, start: Long = 0L, startAt: Instant? = null) {
    val api = vm.api ?: return
    var camera by rememberSaveable { mutableIntStateOf(vm.sites.indexOfFirst { it.camera.id == start }.coerceAtLeast(0)) }
    val site = vm.sites.getOrNull(camera)
    if (site == null) {
        Box(Modifier.fillMaxSize(), Alignment.Center) { Text("Belum ada kamera.", color = Cctv.Dim) }
        return
    }
    val zone = zoneOf(site.workspace.timezone)
    val today = LocalDate.now(zone)
    var day by rememberSaveable { mutableStateOf((startAt?.atZone(zone)?.toLocalDate() ?: today).toString()) }
    val date = LocalDate.parse(day)
    var picking by remember { mutableStateOf(false) }
    val (from, to) = dayRange(date, zone)
    var list by remember { mutableStateOf<List<Recording>?>(null) }
    var at by remember { mutableStateOf<Instant?>(null) }
    var speed by remember { mutableFloatStateOf(1f) }

    val context = LocalContext.current
    val player = remember(api) { cctvPlayer(context, api.headers()) }
    DisposableEffect(player) { onDispose { player.release() } }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { player.pause() }

    LaunchedEffect(site.camera.id, date) {
        list = null
        at = null
        player.clearMediaItems()
        val found = vm.call { it.recordings(site.camera.id, from, to) } ?: emptyList()
        list = found
        player.setMediaItems(found.map { MediaItem.fromUri(api.streamUrl(it.id)) })
        player.prepare()
        player.playWhenReady = found.isNotEmpty()
        // Dibuka dari kamera mati: ke saat terakhirnya.
        startAt?.takeIf { site.camera.id == start && it >= from && it < to }
            ?.let { time -> seek(found, time)?.let { (i, offset) -> player.seekTo(i, offset) } }
    }
    LaunchedEffect(speed) { player.setPlaybackSpeed(speed) }
    LaunchedEffect(player) {
        while (true) {
            at = list?.getOrNull(player.currentMediaItemIndex)?.let { Instant.parse(it.startedAt).plusMillis(player.currentPosition) }
            delay(500)
        }
    }

    fun go(time: Instant) {
        val (i, offset) = seek(list ?: return, time) ?: return
        player.seekTo(i, offset)
        player.play()
    }
    fun jump(minutes: Long) {
        go((at ?: from).plusSeconds(minutes * 60))
    }

    val first = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { first.requestFocus() } }

    Column(Modifier.fillMaxSize().padding(horizontal = 32.dp, vertical = 18.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("Rekaman", color = Cctv.Dim, fontSize = 12.sp)
                Text(site.title, fontSize = 20.sp, fontWeight = FontWeight.Bold, maxLines = 1)
            }
            TvButton("‹ Kamera", { camera = (camera + vm.sites.size - 1) % vm.sites.size })
            TvButton("Kamera ›", { camera = (camera + 1) % vm.sites.size })
            TvButton("‹ Hari", { day = date.minusDays(1).toString() })
            val recent = date == today || date == today.minusDays(1)
            TvButton("${if (recent) dayLabel(date, today) else pickedDayLabel(date)} ▾", { picking = true }, Modifier.testTag("pick-date"))
            TvButton("Hari ›", { day = date.plusDays(1).toString() }, enabled = date < today)
        }
        VideoSurface(player, controls = false, Modifier.weight(1f).fillMaxWidth().testTag("rec-video"))
        val holes = remember(list) { gaps(list.orEmpty(), from, horizon(list.orEmpty(), from, to, Instant.now())) }
        Timeline(list.orEmpty(), from, to, at, holes = holes, labelStep = 1, bubble = at?.let { clock(it, zone) } ?: "--:--:--", onPick = ::go)
        if (holes.isNotEmpty()) Text(gapText(holes, zone, to), color = Cctv.Bad, fontSize = 12.sp)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            TvButton("-10 mnt", { jump(-10) })
            TvButton("-1 mnt", { jump(-1) })
            TvButton("Putar / jeda", { if (player.isPlaying) player.pause() else player.play() }, Modifier.focusRequester(first), selected = true)
            TvButton("+1 mnt", { jump(1) })
            TvButton("+10 mnt", { jump(10) })
            TvButton("${speed.toInt()}x", { speed = if (speed >= 4f) 1f else speed * 2 })
            Text(at?.let { clock(it, zone) } ?: "--:--:--", Modifier.padding(start = 8.dp).testTag("rec-clock"), fontFamily = FontFamily.Monospace)
            when {
                list == null -> Text("Memuat...", color = Cctv.Dim)
                list!!.isEmpty() -> Text("Tidak ada rekaman pada tanggal ini.", color = Cctv.Dim)
            }
        }
    }

    if (picking) {
        var month by remember { mutableStateOf(YearMonth.from(date)) }
        var marks by remember(site.camera.id) { mutableStateOf<RecordingDays?>(null) }
        LaunchedEffect(site.camera.id) { marks = vm.call { it.recordingDays(site.camera.id) } }
        val focus = remember { FocusRequester() }
        // Kembali pada remote menutup dialog.
        Dialog(onDismissRequest = { picking = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
            Column(
                Modifier.width(400.dp).background(Cctv.Panel, RoundedCornerShape(20.dp)).padding(20.dp),
                Arrangement.spacedBy(8.dp),
            ) {
                MonthCalendar(
                    month, date, marks?.days?.map(LocalDate::parse)?.toSet(), today, marks?.retentionDays ?: 0,
                    onMonth = { month = it },
                    onPick = { day = it.toString(); picking = false },
                    cell = 34.dp,
                    focus = focus,
                )
                Text("Kembali: tutup", color = Cctv.Dim, fontSize = 12.sp)
            }
            LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }
        }
    }
}
