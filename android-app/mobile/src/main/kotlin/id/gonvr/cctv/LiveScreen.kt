package id.gonvr.cctv

import android.app.Activity
import android.content.pm.ActivityInfo
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.ui.text.style.TextAlign
import id.gonvr.cctv.core.CameraOff
import id.gonvr.cctv.core.Line
import id.gonvr.cctv.core.cameraHelp
import id.gonvr.cctv.core.lastRecordingText
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.IdleGate
import id.gonvr.cctv.core.Icons
import id.gonvr.cctv.core.LivePlayer
import id.gonvr.cctv.core.Recording
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.dayRange
import id.gonvr.cctv.core.neighbor
import id.gonvr.cctv.core.timeRange
import id.gonvr.cctv.core.zoneOf
import java.time.Instant
import java.time.LocalDate

private val Scrim = Color(0x990A0C0F)

/** Satu kamera: live di atas, pintasan dan rekaman hari ini di bawahnya. Geser gambar untuk pindah kamera. */
@Composable
fun CameraScreen(
    vm: CctvViewModel,
    site: Site,
    scope: String,
    onBack: () -> Unit,
    onCamera: (Site) -> Unit,
    onFull: () -> Unit,
    onMulti: () -> Unit,
    onRecordings: (Instant?) -> Unit,
    onClip: () -> Unit,
) {
    IdleGate(vm.idleMinutes, Modifier.fillMaxSize(), stopped = { Stopped(vm.idleMinutes, it) }) {
        Column(Modifier.fillMaxSize()) {
            ScreenHeader(site.camera.name, onBack, subtitle = site.workspace.name)
            var playing by remember(site.camera.id) { mutableStateOf(false) }
            var paused by rememberSaveable(site.camera.id) { mutableStateOf(false) }
            var retries by remember(site.camera.id) { mutableIntStateOf(0) }
            // Dijeda bukan mati: tanpa ini pemutar akan dinyalakan lagi sendiri.
            val dead = !site.camera.recording && !playing && !paused
            LiveBox(vm, site, scope, onCamera, Modifier.fillMaxWidth().aspectRatio(16f / 9f), paused, { paused = it }, dead, retries, { playing = it }) {
                if (!dead) IconTap(Icons.FullScreen, "Layar penuh", onFull, Modifier.align(Alignment.BottomEnd).padding(8.dp).testTag("full"), Scrim)
            }
            if (dead) {
                Checks(site, retries > 0, onRecordings, onRetry = { retries++ }, Modifier.weight(1f))
                return@Column
            }
            Row(Modifier.fillMaxWidth().padding(vertical = 12.dp), Arrangement.SpaceEvenly) {
                Action("Multi layar", Icons.Multi, onMulti)
                Action("Rekaman", Icons.Records) { onRecordings(null) }
                Action("Unduh klip", Icons.Download, onClip)
                Action("Layar penuh", Icons.FullScreen, onFull)
            }
            Today(vm, site, onRecordings, Modifier.weight(1f))
        }
    }
}

/** Gambar live dengan lencana, jeda, dan suara. `extra` menaruh tombol lain di atas gambar. */
@Composable
private fun LiveBox(
    vm: CctvViewModel,
    site: Site,
    scope: String,
    onCamera: (Site) -> Unit,
    modifier: Modifier,
    paused: Boolean,
    onPause: (Boolean) -> Unit,
    dead: Boolean,
    retries: Int,
    onPlaying: (Boolean) -> Unit,
    extra: @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit,
) {
    val api = vm.api ?: return
    var muted by rememberSaveable { mutableStateOf(false) }
    Box(modifier.background(Color.Black).swipeCamera(vm, site, scope, onCamera)) {
        // Dijeda berarti pemutar dibuang: STB berhenti menyiarkan.
        if (paused) {
            Empty("Dijeda")
        } else {
            key(retries) { LivePlayer(api, site, muted, Modifier.fillMaxSize(), onPlaying) }
        }
        if (dead) {
            CameraOff(
                listOf(
                    Line("Kamera tidak merekam", 18, Cctv.Text, bold = true),
                    Line(lastRecordingText(site.camera.lastRecordingAt, Instant.now(), zoneOf(site.workspace.timezone))),
                ),
            )
        } else {
            if (!paused) LiveBadge(Modifier.align(Alignment.TopStart).padding(10.dp))
            Row(Modifier.align(Alignment.BottomStart).padding(8.dp), Arrangement.spacedBy(8.dp)) {
                IconTap(if (paused) Icons.Play else Icons.Pause, if (paused) "Lanjutkan" else "Jeda", { onPause(!paused) }, background = Scrim)
                IconTap(if (muted) Icons.SoundOff else Icons.SoundOn, if (muted) "Nyalakan suara" else "Matikan suara", { muted = !muted }, background = Scrim)
            }
        }
        extra()
    }
}

/** Saat kamera tidak merekam: apa yang perlu dicek, sesuai siapa yang melihat. */
@Composable
private fun Checks(site: Site, tried: Boolean, onRecordings: (Instant?) -> Unit, onRetry: () -> Unit, modifier: Modifier) {
    val help = cameraHelp(site, Instant.now())
    Column(modifier.verticalScroll(rememberScrollState()).padding(16.dp), Arrangement.spacedBy(12.dp)) {
        Column(Modifier.fillMaxWidth().background(Cctv.Panel, RoundedCornerShape(16.dp)).padding(16.dp), Arrangement.spacedBy(10.dp)) {
            Text("Yang perlu dicek", fontSize = 16.sp, fontWeight = FontWeight.Bold)
            Text(if (help.title == "Kamera tidak merekam") help.cause else "${help.title}. ${help.cause}", color = Cctv.Soft)
            help.steps.forEachIndexed { i, step ->
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Box(Modifier.size(24.dp).background(Cctv.Raised, CircleShape), Alignment.Center) {
                        Text("${i + 1}", fontSize = 12.sp, fontWeight = FontWeight.Bold)
                    }
                    Text(step, Modifier.weight(1f).padding(top = 2.dp))
                }
            }
        }
        val last = site.camera.lastRecordingAt
        if (last != null) {
            // Semenit sebelum ujungnya, supaya kejadian terakhir masih terlihat.
            Button(
                onClick = { onRecordings(Instant.parse(last).minusSeconds(60)) },
                modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp),
                shape = RoundedCornerShape(14.dp),
            ) { Text("Lihat rekaman terakhir") }
        }
        OutlinedButton(onClick = onRetry, modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp), shape = RoundedCornerShape(14.dp)) {
            Text("Coba sambung lagi", color = Cctv.Text)
        }
        Text(
            if (tried) "Belum tersambung. Dicoba lagi otomatis." else "Dicoba lagi otomatis.",
            Modifier.fillMaxWidth(), color = Cctv.Dim, fontSize = 12.sp, textAlign = TextAlign.Center,
        )
    }
}

@Composable
private fun LiveBadge(modifier: Modifier) {
    Row(
        modifier.background(Scrim, RoundedCornerShape(20.dp)).padding(horizontal = 10.dp, vertical = 3.dp),
        Arrangement.spacedBy(6.dp),
        Alignment.CenterVertically,
    ) {
        Box(Modifier.size(7.dp).background(Cctv.Live, CircleShape))
        Text("Live", fontSize = 12.sp)
    }
}

private fun Modifier.swipeCamera(vm: CctvViewModel, site: Site, scope: String, onCamera: (Site) -> Unit) =
    pointerInput(site.camera.id, vm.sites, vm.groups, scope) {
    var moved = 0f
    detectHorizontalDragGestures(
        onDragStart = { moved = 0f },
        onDragEnd = {
            if (kotlin.math.abs(moved) > 80) neighbor(vm.sites, vm.groups, scope, site.camera.id, if (moved < 0) 1 else -1)?.let(onCamera)
        },
    ) { _, amount -> moved += amount }
}

@Composable
private fun Action(label: String, icon: ImageVector, onClick: () -> Unit) {
    Column(
        Modifier.clip(RoundedCornerShape(16.dp)).clickable(role = Role.Button, onClick = onClick).padding(8.dp),
        Arrangement.spacedBy(6.dp),
        Alignment.CenterHorizontally,
    ) {
        Box(Modifier.size(48.dp).background(Cctv.Raised, CircleShape), Alignment.Center) {
            Icon(icon, contentDescription = null, modifier = Modifier.size(22.dp))
        }
        Text(label, fontSize = 11.sp, color = Cctv.Soft)
    }
}

@Composable
private fun Today(vm: CctvViewModel, site: Site, onRecordings: (Instant?) -> Unit, modifier: Modifier) {
    val zone = zoneOf(site.workspace.timezone)
    var list by remember(site.camera.id) { mutableStateOf<List<Recording>?>(null) }
    LaunchedEffect(site.camera.id) {
        val (from, to) = dayRange(LocalDate.now(zone), zone)
        list = vm.call { it.recordings(site.camera.id, from, to) }.orEmpty().reversed()
    }
    LazyColumn(modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        item { Text("Rekaman hari ini", fontSize = 15.sp, fontWeight = FontWeight.Bold) }
        val found = list
        when {
            found == null -> item { Text("Memuat...", color = Cctv.Dim) }
            found.isEmpty() -> item { Text("Belum ada rekaman hari ini.", color = Cctv.Dim) }
            else -> items(found, key = { it.id }) { r ->
                val start = Instant.parse(r.startedAt)
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 52.dp).clip(RoundedCornerShape(12.dp)).background(Cctv.Panel)
                        .clickable(role = Role.Button) { onRecordings(start) }.padding(horizontal = 14.dp, vertical = 8.dp),
                    Arrangement.SpaceBetween,
                    Alignment.CenterVertically,
                ) {
                    Text(timeRange(start, r.durationMs, zone), fontWeight = FontWeight.Bold)
                    Text(if (r.timeUncertain) "jam STB belum pasti" else "${r.durationMs / 1000} dtk", color = Cctv.Dim, fontSize = 12.sp)
                }
            }
        }
    }
}

/** Layar penuh mendatar; ketuk untuk menampilkan atau menyembunyikan tombol. */
@Composable
fun FullLive(vm: CctvViewModel, site: Site, scope: String, onBack: () -> Unit, onCamera: (Site) -> Unit) {
    val activity = LocalContext.current as Activity
    val view = LocalView.current
    DisposableEffect(Unit) {
        val bars = WindowCompat.getInsetsController(activity.window, view)
        bars.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        bars.hide(WindowInsetsCompat.Type.systemBars())
        activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        onDispose {
            bars.show(WindowInsetsCompat.Type.systemBars())
            activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        }
    }
    var controls by remember { mutableStateOf(true) }
    val api = vm.api ?: return
    var paused by rememberSaveable(site.camera.id) { mutableStateOf(false) }
    var muted by rememberSaveable { mutableStateOf(false) }
    IdleGate(vm.idleMinutes, Modifier.fillMaxSize().background(Color.Black), stopped = { Stopped(vm.idleMinutes, it) }) {
        Box(Modifier.fillMaxSize()) {
            if (paused) Empty("Dijeda") else LivePlayer(api, site, muted, Modifier.fillMaxSize())
            // Lapisan sentuh di atas video: pemutar tidak meneruskan ketukan.
            Box(
                Modifier.fillMaxSize().swipeCamera(vm, site, scope, onCamera)
                    .clickable(remember { MutableInteractionSource() }, indication = null, onClickLabel = "Tampilkan tombol") { controls = !controls },
            )
            if (controls) {
                Row(Modifier.align(Alignment.TopStart).fillMaxWidth().background(Color(0x99000000)).safeDrawingPadding()) {
                    ScreenHeader(site.camera.name, onBack, subtitle = site.workspace.name)
                }
                Row(Modifier.align(Alignment.BottomStart).safeDrawingPadding().padding(16.dp), Arrangement.spacedBy(8.dp)) {
                    IconTap(if (paused) Icons.Play else Icons.Pause, if (paused) "Lanjutkan" else "Jeda", { paused = !paused }, background = Scrim, size = 48.dp)
                    IconTap(if (muted) Icons.SoundOff else Icons.SoundOn, if (muted) "Nyalakan suara" else "Matikan suara", { muted = !muted }, background = Scrim, size = 48.dp)
                }
            }
        }
    }
}
