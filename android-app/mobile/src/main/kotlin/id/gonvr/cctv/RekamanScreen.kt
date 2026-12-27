package id.gonvr.cctv

import android.provider.DocumentsContract
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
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
import androidx.media3.common.Player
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
import java.time.LocalTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.delay

private val CLIP_LENGTHS = listOf(30 to "30 dtk", 60 to "1 menit", 120 to "2 menit", 300 to "5 menit")

@Composable
fun RekamanScreen(vm: CctvViewModel) {
    val api = vm.api ?: return
    var camera by rememberSaveable { mutableLongStateOf(0L) }
    val site = vm.sites.find { it.camera.id == camera } ?: vm.sites.firstOrNull()
    if (site == null) {
        Box(Modifier.fillMaxSize(), Alignment.Center) { Text("Belum ada kamera.", color = Cctv.Dim) }
        return
    }
    val zone = zoneOf(site.workspace.timezone)
    var day by rememberSaveable { mutableStateOf(LocalDate.now(zone).toString()) }
    val date = LocalDate.parse(day)
    val (from, to) = dayRange(date, zone)

    var list by remember { mutableStateOf<List<Recording>?>(null) }
    var index by remember { mutableStateOf(0) }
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
    }
    LaunchedEffect(speed) { player.setPlaybackSpeed(speed) }
    LaunchedEffect(player) {
        while (true) {
            index = player.currentMediaItemIndex
            val current = list?.getOrNull(index)
            at = current?.let { Instant.parse(it.startedAt).plusMillis(player.currentPosition) }
            delay(500)
        }
    }

    fun go(time: Instant) {
        val (i, offset) = seek(list ?: return, time) ?: return
        player.seekTo(i, offset)
        player.play()
    }

    // Unduhan: pemakai memilih tempat simpan, lalu isinya ditulis ke sana.
    var pending by remember { mutableStateOf<Pair<String, List<Pair<String, String>>>?>(null) }
    var saving by remember { mutableStateOf(false) }
    val save = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("video/mp4")) { uri ->
        val (path, query) = pending ?: return@rememberLauncherForActivityResult
        pending = null
        if (uri == null) return@rememberLauncherForActivityResult
        saving = true
        vm.act { client ->
            var done = false
            try {
                val gap = context.contentResolver.openOutputStream(uri)!!.use { client.download(path, it, query) }
                done = true
                vm.message = if (gap > 0) "Tersimpan. $gap detik tidak ada rekamannya." else "Tersimpan."
            } finally {
                saving = false
                // Berkas setengah jadi lebih menyesatkan daripada tidak ada.
                if (!done) runCatching { DocumentsContract.deleteDocument(context.contentResolver, uri) }
            }
        }
    }
    fun download(path: String, name: String, query: List<Pair<String, String>> = emptyList()) {
        pending = path to query
        save.launch(name)
    }
    val stamp = DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss")

    var picking by remember { mutableStateOf(false) }
    var clipAt by remember { mutableStateOf<String?>(null) }

    Column(Modifier.fillMaxSize()) {
        Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            var open by remember { mutableStateOf(false) }
            Box(Modifier.weight(1f)) {
                OutlinedButton(onClick = { open = true }, modifier = Modifier.fillMaxWidth().testTag("camera-picker")) {
                    Text(site.title, maxLines = 1)
                }
                DropdownMenu(open, { open = false }) {
                    for (s in vm.sites) DropdownMenuItem(text = { Text(s.title) }, onClick = { camera = s.camera.id; open = false })
                }
            }
            TextButton(onClick = { day = date.minusDays(1).toString() }) { Text("‹") }
            TextButton(onClick = { picking = true }) { Text(DateTimeFormatter.ofPattern("d MMM").format(date)) }
            TextButton(onClick = { day = date.plusDays(1).toString() }, enabled = date < LocalDate.now(zone)) { Text("›") }
        }
        VideoSurface(player, controls = true, Modifier.fillMaxWidth().aspectRatio(16f / 9f).testTag("rec-video"))
        Timeline(list ?: emptyList(), from, to, at, Modifier.padding(horizontal = 12.dp, vertical = 8.dp), ::go)
        Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            Text(at?.let { clock(it, zone) } ?: "--:--:--", Modifier.weight(1f).testTag("rec-clock"))
            for (s in listOf(1f, 2f, 4f)) FilterChip(speed == s, { speed = s }, { Text("${s.toInt()}x") })
        }
        if (site.camera.canDownload) {
            val current = list?.getOrNull(index)
            Row(Modifier.padding(horizontal = 12.dp), Arrangement.spacedBy(8.dp)) {
                OutlinedButton(
                    onClick = {
                        current?.let {
                            download(api.downloadPath(it.id), "${site.camera.code}-${stamp.format(Instant.parse(it.startedAt).atZone(zone))}.mp4")
                        }
                    },
                    enabled = current != null && !saving,
                ) { Text("Unduh potongan ini") }
                Button(onClick = { clipAt = clock(at ?: from, zone) }, enabled = !list.isNullOrEmpty() && !saving) {
                    Text(if (saving) "Mengunduh..." else "Buat klip")
                }
            }
        }
        val found = list
        when {
            found == null -> Text("Memuat...", Modifier.padding(12.dp), color = Cctv.Dim)
            found.isEmpty() -> Text("Tidak ada rekaman pada tanggal ini.", Modifier.padding(12.dp), color = Cctv.Dim)
            else -> LazyColumn(Modifier.weight(1f)) {
                itemsIndexed(found, key = { _, r -> r.id }) { i, r ->
                    val start = Instant.parse(r.startedAt)
                    Row(
                        Modifier.fillMaxWidth().clickable { player.seekTo(i, 0); player.play() }.padding(horizontal = 12.dp, vertical = 8.dp).testTag("segment-$i"),
                        Arrangement.SpaceBetween,
                    ) {
                        Text(clock(start, zone) + if (r.timeUncertain) " (jam STB belum pasti)" else "", color = if (i == index) Cctv.Accent else Cctv.Text)
                        Text("${r.durationMs / 1000} dtk", color = Cctv.Dim)
                    }
                }
            }
        }
    }

    if (picking) DayPicker(date, onDismiss = { picking = false }) { day = it.toString(); picking = false }
    clipAt?.let { initial ->
        ClipDialog(initial, onDismiss = { clipAt = null }) { time, seconds ->
            clipAt = null
            val start = date.atTime(time).atZone(zone).toInstant()
            download(
                "api/cameras/${site.camera.id}/clip",
                "${site.camera.code}-${stamp.format(start.atZone(zone))}-klip.mp4",
                listOf("start" to start.toString(), "duration" to seconds.toString()),
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DayPicker(date: LocalDate, onDismiss: () -> Unit, onPick: (LocalDate) -> Unit) {
    val state = rememberDatePickerState(initialSelectedDateMillis = date.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli())
    DatePickerDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            TextButton(onClick = {
                state.selectedDateMillis?.let { onPick(Instant.ofEpochMilli(it).atZone(ZoneOffset.UTC).toLocalDate()) }
            }) { Text("Pilih") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Batal") } },
    ) { DatePicker(state) }
}

@Composable
private fun ClipDialog(initial: String, onDismiss: () -> Unit, onSave: (LocalTime, Int) -> Unit) {
    var text by remember { mutableStateOf(initial) }
    var seconds by remember { mutableStateOf(60) }
    val time = runCatching { LocalTime.parse(text.trim()) }.getOrNull()
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Buat klip") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(text, { text = it }, label = { Text("Jam mulai (jj:mm:dd)") }, singleLine = true, isError = time == null)
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    for ((value, label) in CLIP_LENGTHS) FilterChip(seconds == value, { seconds = value }, { Text(label) })
                }
            }
        },
        confirmButton = { TextButton(onClick = { onSave(time!!, seconds) }, enabled = time != null) { Text("Unduh") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Batal") } },
    )
}
