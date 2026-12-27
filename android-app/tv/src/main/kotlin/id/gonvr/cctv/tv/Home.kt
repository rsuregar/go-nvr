package id.gonvr.cctv.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.tv.material3.Border
import androidx.tv.material3.Button
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.Surface
import androidx.tv.material3.Text
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.GRID_SIZES
import id.gonvr.cctv.core.IDLE_CHOICES
import id.gonvr.cctv.core.IdleGate
import id.gonvr.cctv.core.LivePlayer
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.gridShape
import id.gonvr.cctv.core.idleLabel
import id.gonvr.cctv.core.liveUrls
import kotlinx.coroutines.delay

@Composable
fun Home(vm: CctvViewModel) {
    var recordings by rememberSaveable { mutableStateOf(false) }
    var size by rememberSaveable { mutableIntStateOf(4) }
    var page by rememberSaveable { mutableIntStateOf(0) }
    var full by remember { mutableStateOf<Site?>(null) }

    val owner = LocalLifecycleOwner.current
    LaunchedEffect(owner) {
        owner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                vm.refresh()
                delay(30_000)
            }
        }
    }

    // Kamera yang izinnya dicabut ikut hilang dari layar penuh.
    val watched = full?.let { open -> vm.sites.find { it.camera.id == open.camera.id } }
    if (watched != null) {
        BackHandler { full = null }
        Gate(vm) { Live(vm, watched, muted = false, Modifier.fillMaxSize()) }
        return
    }
    if (recordings) {
        BackHandler { recordings = false }
        Rekaman(vm)
        return
    }

    val pages = vm.sites.chunked(size)
    page = page.coerceIn(0, (pages.size - 1).coerceAtLeast(0))
    val first = remember { FocusRequester() }
    LaunchedEffect(page, size, vm.sites.isEmpty()) { runCatching { first.requestFocus() } }

    Column(Modifier.fillMaxSize().padding(24.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            Button(onClick = { recordings = true }, modifier = Modifier.testTag("recordings")) { Text("Rekaman") }
            Button(onClick = { size = GRID_SIZES[(GRID_SIZES.indexOf(size) + 1) % GRID_SIZES.size]; page = 0 }) {
                Text("$size kamera")
            }
            Button(onClick = { vm.changeIdle(IDLE_CHOICES[(IDLE_CHOICES.indexOf(vm.idleMinutes) + 1) % IDLE_CHOICES.size]) }) {
                Text("Mati: ${idleLabel(vm.idleMinutes)}")
            }
            Spacer(Modifier.weight(1f))
            Button(onClick = { page-- }, enabled = page > 0) { Text("◀") }
            Text("${page + 1}/${pages.size.coerceAtLeast(1)}")
            Button(onClick = { page++ }, enabled = page < pages.size - 1) { Text("▶") }
            Button(onClick = vm::logout) { Text("Keluar") }
        }
        if (vm.sites.isEmpty()) {
            Box(Modifier.fillMaxSize(), Alignment.Center) { Text(vm.message ?: "Belum ada kamera.", color = Cctv.Dim) }
            return@Column
        }
        val (columns, rows) = gridShape(size, portrait = false)
        val tiles = pages.getOrElse(page) { emptyList() }
        Gate(vm) {
            Column(Modifier.fillMaxSize().padding(top = 8.dp)) {
                for (r in 0 until rows) {
                    Row(Modifier.weight(1f).fillMaxWidth()) {
                        for (c in 0 until columns) {
                            val site = tiles.getOrNull(r * columns + c)
                            if (site == null) {
                                Spacer(Modifier.weight(1f))
                                continue
                            }
                            Surface(
                                onClick = { full = site },
                                colors = ClickableSurfaceDefaults.colors(containerColor = Color.Black, focusedContainerColor = Color.Black),
                                scale = ClickableSurfaceDefaults.scale(focusedScale = 1f),
                                border = ClickableSurfaceDefaults.border(
                                    focusedBorder = Border(androidx.compose.foundation.BorderStroke(3.dp, Cctv.Accent)),
                                ),
                                modifier = Modifier.weight(1f).fillMaxSize().padding(3.dp)
                                    .testTag("camera-${site.camera.code}")
                                    .then(if (r == 0 && c == 0) Modifier.focusRequester(first) else Modifier)
                                    // Menekan kanan atau kiri di tepi kisi pindah halaman.
                                    .onPreviewKeyEvent {
                                        if (it.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                                        val last = c == columns - 1 || r * columns + c == tiles.lastIndex
                                        when {
                                            it.key == Key.DirectionRight && last && page < pages.size - 1 -> { page++; true }
                                            it.key == Key.DirectionLeft && c == 0 && page > 0 -> { page--; true }
                                            else -> false
                                        }
                                    },
                            ) {
                                Live(vm, site, muted = true, Modifier.fillMaxSize())
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun Gate(vm: CctvViewModel, content: @Composable () -> Unit) {
    IdleGate(
        vm.idleMinutes,
        Modifier.fillMaxSize(),
        stopped = { resume ->
            val button = remember { FocusRequester() }
            LaunchedEffect(Unit) { runCatching { button.requestFocus() } }
            Column(Modifier.fillMaxSize(), Arrangement.Center, Alignment.CenterHorizontally) {
                Text("Live dihentikan: ${idleLabel(vm.idleMinutes)} tanpa tombol remote.")
                Button(onClick = resume, modifier = Modifier.padding(top = 12.dp).focusRequester(button)) { Text("Lanjut menonton") }
            }
        },
        content = content,
    )
}

@Composable
private fun Live(vm: CctvViewModel, site: Site, muted: Boolean, modifier: Modifier) {
    val api = vm.api ?: return
    Box(modifier) {
        LivePlayer(liveUrls(api, site), api.headers(), muted, Modifier.fillMaxSize())
        Text(site.title, Modifier.background(Color(0x80000000)).padding(horizontal = 8.dp), style = MaterialTheme.typography.labelMedium)
    }
}
