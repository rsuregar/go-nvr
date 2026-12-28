package id.gonvr.cctv

import android.provider.DocumentsContract
import id.gonvr.cctv.core.dayLabel
import id.gonvr.cctv.core.Icons
import androidx.compose.ui.unit.sp
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.background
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
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.core.view.WindowCompat
import androidx.compose.ui.window.DialogWindowProvider
import androidx.compose.ui.platform.LocalView
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.mutableFloatStateOf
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
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.delay
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextAlign
import id.gonvr.cctv.core.Gone
import id.gonvr.cctv.core.HourGroup
import id.gonvr.cctv.core.MonthCalendar
import id.gonvr.cctv.core.RecordingDays
import id.gonvr.cctv.core.Slot
import id.gonvr.cctv.core.gapText
import id.gonvr.cctv.core.gaps
import id.gonvr.cctv.core.horizon
import id.gonvr.cctv.core.hourGroups
import id.gonvr.cctv.core.pickedDayLabel
import java.time.YearMonth
import java.time.ZoneId

private val CLIP_LENGTHS = listOf(30 to "30 dtk", 60 to "1 menit", 120 to "2 menit", 300 to "5 menit")
private val HOUR_NAME = DateTimeFormatter.ofPattern("HH.00")
private val SLOT_NAME = DateTimeFormatter.ofPattern("HH.mm")
private val STAMP = DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss")

/** Rekaman satu kamera: pilih hari di kalender, lalu jam di garis waktu atau daftar per jam. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RekamanScreen(vm: CctvViewModel, camera: Long, onCamera: (Long) -> Unit, startAt: Instant?) {
    val api = vm.api ?: return
    val site = vm.sites.find { it.camera.id == camera } ?: vm.sites.firstOrNull()
    if (site == null) {
        Box(Modifier.fillMaxSize(), Alignment.Center) { Text("Belum ada kamera.", color = Cctv.Dim) }
        return
    }
    val zone = zoneOf(site.workspace.timezone)
    val today = LocalDate.now(zone)
    var day by rememberSaveable { mutableStateOf((startAt?.atZone(zone)?.toLocalDate() ?: today).toString()) }
    val date = LocalDate.parse(day)
    val (from, to) = dayRange(date, zone)

    var list by remember { mutableStateOf<List<Recording>?>(null) }
    var index by remember { mutableStateOf(0) }
    var at by remember { mutableStateOf<Instant?>(null) }
    var speed by remember { mutableFloatStateOf(1f) }
    var playing by remember { mutableStateOf(false) }
    var empty by remember { mutableStateOf<Instant?>(null) } // jam kosong yang dibuka di daftar

    var picking by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val player = remember(api) { cctvPlayer(context, api.headers()) }
    DisposableEffect(player) { onDispose { player.release() } }
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { player.pause() }

    val end = remember(list) { horizon(list.orEmpty(), from, to, Instant.now()) }
    val holes = remember(list) { gaps(list.orEmpty(), from, end) }
    val hours = remember(list) { hourGroups(list.orEmpty(), from, end) }

    fun go(time: Instant) {
        val (i, offset) = seek(list ?: return, time) ?: return
        empty = null
        at = time
        player.seekTo(i, offset)
        player.play()
    }

    // Ke potongan pertama yang direkam di jam itu; jam kosong hanya dibuka.
    fun pickHour(group: HourGroup) {
        val slot = group.slots.indexOf(Slot.RECORDED)
        if (slot < 0) empty = group.start else go(group.start.plusSeconds(slot * 300L))
    }

    LaunchedEffect(site.camera.id, date) {
        list = null
        at = null
        empty = null
        player.clearMediaItems()
        val found = vm.call { it.recordings(site.camera.id, from, to) } ?: emptyList()
        list = found
        player.setMediaItems(found.map { MediaItem.fromUri(api.streamUrl(it.id)) })
        player.prepare()
        player.playWhenReady = found.isNotEmpty()
        // Dibuka dari rekaman tertentu: ke jam itu. Hari ini tanpa pilihan: ke jam terakhir.
        val target = startAt?.takeIf { it >= from && it < to }
            ?: if (date == today) hourGroups(found, from, horizon(found, from, to, Instant.now())).firstOrNull()?.start else null
        target?.let { time -> seek(found, time)?.let { (i, offset) -> player.seekTo(i, offset) } }
    }
    LaunchedEffect(speed) { player.setPlaybackSpeed(speed) }
    LaunchedEffect(player) {
        while (true) {
            index = player.currentMediaItemIndex
            val current = list?.getOrNull(index)
            at = current?.let { Instant.parse(it.startedAt).plusMillis(player.currentPosition) }
            playing = player.playWhenReady && player.playbackState != Player.STATE_ENDED
            delay(500)
        }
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

    var clipAt by remember { mutableStateOf<String?>(null) }
    val current = list?.getOrNull(index)
    // Potongan pertama bisa mulai sebelum tengah malam: tetap dihitung di jam pertama.
    val shown = empty ?: at?.let { maxOf(it, from) }
    val open = shown?.let { time -> hours.find { time >= it.start && time < it.start.plusSeconds(3600) } }
    val rows = rememberLazyListState()
    LaunchedEffect(open?.start) {
        val row = hours.indexOfFirst { it.start == open?.start }
        if (row >= 0) rows.animateScrollToItem(row)
    }

    Column(Modifier.fillMaxSize()) {
        ScreenHeader("Rekaman", onBack = null, subtitle = site.title)
        Row(
            Modifier.padding(start = 12.dp, end = 12.dp, bottom = 10.dp).horizontalScroll(rememberScrollState()),
            Arrangement.spacedBy(6.dp),
            Alignment.CenterVertically,
        ) {
            var menu by remember { mutableStateOf(false) }
            Box {
                Pill("${site.camera.name} ▾", false, { menu = true }, Modifier.testTag("camera-picker"))
                DropdownMenu(menu, { menu = false }) {
                    for (s in vm.sites) DropdownMenuItem(text = { Text(s.title) }, onClick = { onCamera(s.camera.id); menu = false })
                }
            }
            for (d in listOf(today, today.minusDays(1))) Pill(dayLabel(d, today), date == d, { day = d.toString() })
            val other = date != today && date != today.minusDays(1)
            Pill(if (other) pickedDayLabel(date) else "Tanggal", other, { picking = true }, Modifier.testTag("pick-date"), Icons.Calendar)
        }
        Box(Modifier.fillMaxWidth().aspectRatio(16f / 9f)) {
            VideoSurface(player, controls = false, Modifier.fillMaxSize().testTag("rec-video"))
            IconTap(
                if (playing) Icons.Pause else Icons.Play,
                if (playing) "Jeda" else "Putar",
                {
                    if (player.playbackState == Player.STATE_ENDED) player.seekTo(0, 0)
                    player.playWhenReady = !playing
                    playing = !playing
                },
                Modifier.align(Alignment.BottomStart).padding(8.dp),
                Color(0xBF0A0C0F),
                enabled = !list.isNullOrEmpty(),
            )
        }
        Row(Modifier.padding(horizontal = 16.dp, vertical = 6.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
            Text(
                at?.let { clock(it, zone) } ?: "--:--:--",
                Modifier.weight(1f).testTag("rec-clock"),
                fontSize = 22.sp,
                fontFamily = FontFamily.Monospace,
            )
            Pill("${speed.toInt()}x", false, { speed = if (speed >= 4f) 1f else speed * 2 }, Modifier.testTag("speed"))
            if (site.camera.canDownload) {
                Button(
                    onClick = { clipAt = clock(at ?: from, zone) },
                    enabled = !list.isNullOrEmpty() && !saving,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.heightIn(min = 44.dp),
                ) { Text(if (saving) "Mengunduh..." else "Unduh klip") }
            }
        }
        Timeline(list.orEmpty(), from, to, at, Modifier.padding(horizontal = 16.dp), holes) { time ->
            hours.find { time >= it.start && time < it.start.plusSeconds(3600) }?.let(::pickHour)
        }
        val note = listOf(gapText(holes, zone, to), if (current?.timeUncertain == true) "Jam STB belum pasti." else "").filter { it.isNotEmpty() }
        if (note.isNotEmpty()) Text(note.joinToString(" · "), Modifier.padding(horizontal = 16.dp, vertical = 2.dp), color = Cctv.Bad, fontSize = 12.sp)
        when {
            list == null -> Text("Memuat...", Modifier.padding(16.dp), color = Cctv.Dim)
            hours.isEmpty() -> Text("Tidak ada rekaman pada tanggal ini.", Modifier.padding(16.dp), color = Cctv.Dim)
            else -> LazyColumn(
                Modifier.weight(1f).padding(top = 6.dp),
                rows,
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                itemsIndexed(hours, key = { _, h -> h.start.toEpochMilli() }) { i, hour ->
                    HourRow(hour, zone, i, expanded = hour.start == open?.start, at = at, onPick = { pickHour(hour) }, onSlot = ::go)
                }
            }
        }
    }

    if (picking) {
        var month by remember { mutableStateOf(YearMonth.from(date)) }
        var marks by remember(site.camera.id) { mutableStateOf<RecordingDays?>(null) }
        LaunchedEffect(site.camera.id) { marks = vm.call { it.recordingDays(site.camera.id) } }
        ModalBottomSheet(
            onDismissRequest = { picking = false },
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
            containerColor = Cctv.Panel,
        ) {
            // Lembar ini punya jendela sendiri yang mengikuti tema HP; aplikasi ini selalu gelap.
            val view = LocalView.current
            SideEffect {
                val window = (view.parent as? DialogWindowProvider)?.window ?: return@SideEffect
                WindowCompat.getInsetsController(window, view).isAppearanceLightNavigationBars = false
            }
            MonthCalendar(
                month, date, marks?.days?.map(LocalDate::parse)?.toSet(), today, marks?.retentionDays ?: 0,
                onMonth = { month = it },
                onPick = { day = it.toString(); picking = false },
                modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 20.dp),
            )
        }
    }
    clipAt?.let { initial ->
        val segment = current?.let {
            {
                clipAt = null
                download(api.downloadPath(it.id), "${site.camera.code}-${STAMP.format(Instant.parse(it.startedAt).atZone(zone))}.mp4")
            }
        }
        ClipDialog(initial, onDismiss = { clipAt = null }, onSegment = segment) { time, seconds ->
            clipAt = null
            val start = date.atTime(time).atZone(zone).toInstant()
            download(
                "api/cameras/${site.camera.id}/clip",
                "${site.camera.code}-${STAMP.format(start.atZone(zone))}-klip.mp4",
                listOf("start" to start.toString(), "duration" to seconds.toString()),
            )
        }
    }
}

/** Satu jam: ringkasan 12 potong lima menit; bila dibuka, tiap potong bisa diketuk. */
@Composable
private fun HourRow(
    hour: HourGroup,
    zone: ZoneId,
    position: Int,
    expanded: Boolean,
    at: Instant?,
    onPick: () -> Unit,
    onSlot: (Instant) -> Unit,
) {
    val name = hour.start.atZone(zone)
    val empty = hour.slots.all { it != Slot.RECORDED }
    val info = when {
        empty -> "kosong"
        hour.gapMinutes > 0 -> "putus ${hour.gapMinutes} mnt"
        else -> "${hour.count} rekaman"
    }
    Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(Cctv.Panel)) {
        Row(
            Modifier.fillMaxWidth().height(52.dp).clickable(role = Role.Button, onClick = onPick).padding(horizontal = 12.dp).testTag("hour-$position"),
            Arrangement.spacedBy(12.dp),
            Alignment.CenterVertically,
        ) {
            Text(HOUR_NAME.format(name), fontFamily = FontFamily.Monospace, fontSize = 16.sp)
            Row(Modifier.weight(1f).height(10.dp), Arrangement.spacedBy(2.dp)) {
                for (slot in hour.slots) {
                    val color = when (slot) { Slot.RECORDED -> Cctv.Accent; Slot.GAP -> Gone; Slot.LATER -> Cctv.Raised }
                    Box(Modifier.weight(1f).fillMaxHeight().background(color, RoundedCornerShape(2.dp)))
                }
            }
            Text(info, Modifier.width(88.dp), color = if (empty || hour.gapMinutes > 0) Cctv.Bad else Cctv.Dim, fontSize = 12.sp, textAlign = TextAlign.End)
        }
        if (!expanded) return@Column
        val slots = hour.slots.mapIndexed { i, slot -> hour.start.plusSeconds(i * 300L) to slot }.filter { it.second != Slot.LATER }
        Column(Modifier.padding(start = 10.dp, end = 10.dp, bottom = 10.dp), Arrangement.spacedBy(6.dp)) {
            for (line in slots.chunked(4)) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    for ((start, slot) in line) {
                        val gap = slot == Slot.GAP
                        val on = !gap && at != null && at >= start && at < start.plusSeconds(300)
                        val shape = RoundedCornerShape(10.dp)
                        Box(
                            Modifier.weight(1f).height(44.dp)
                                .then(if (gap) Modifier.border(1.dp, Gone, shape) else Modifier.background(if (on) Cctv.Accent else Cctv.Raised, shape))
                                .clip(shape).selectable(on, enabled = !gap, role = Role.Button) { onSlot(start) },
                            Alignment.Center,
                        ) {
                            Text(
                                if (gap) "putus" else SLOT_NAME.format(start.atZone(zone)),
                                color = if (gap) Cctv.Bad else if (on) Color.White else Cctv.Text,
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace,
                            )
                        }
                    }
                    repeat(4 - line.size) { Box(Modifier.weight(1f)) }
                }
            }
        }
    }
}

@Composable
private fun ClipDialog(initial: String, onDismiss: () -> Unit, onSegment: (() -> Unit)?, onSave: (LocalTime, Int) -> Unit) {
    var text by remember { mutableStateOf(initial) }
    var seconds by remember { mutableStateOf(60) }
    val time = runCatching { LocalTime.parse(text.trim()) }.getOrNull()
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Unduh klip") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(text, { text = it }, label = { Text("Jam mulai (jj:mm:dd)") }, singleLine = true, isError = time == null)
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    for ((value, label) in CLIP_LENGTHS) FilterChip(seconds == value, { seconds = value }, { Text(label) })
                }
                if (onSegment != null) TextButton(onClick = onSegment) { Text("Atau unduh potongan 5 menit yang sedang diputar") }
            }
        },
        confirmButton = { TextButton(onClick = { onSave(time!!, seconds) }, enabled = time != null) { Text("Unduh") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Batal") } },
    )
}
