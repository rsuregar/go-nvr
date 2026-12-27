package id.gonvr.cctv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.rememberScrollState
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import id.gonvr.cctv.core.CameraImage
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.GRID_SIZES
import id.gonvr.cctv.core.gridShape
import id.gonvr.cctv.core.IdleGate
import id.gonvr.cctv.core.LivePlayer
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.idleLabel
import id.gonvr.cctv.core.liveUrls

/** 0 = daftar bergambar; selain itu jumlah kamera per halaman kisi live. */
private val LAYOUTS = listOf(0) + GRID_SIZES

@Composable
fun PantauScreen(vm: CctvViewModel, onOpen: (Site) -> Unit) {
    var layout by rememberSaveable { mutableIntStateOf(0) }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            for (size in LAYOUTS) {
                FilterChip(
                    selected = layout == size,
                    onClick = { layout = size },
                    label = { Text(if (size == 0) "Daftar" else "$size") },
                    modifier = Modifier.testTag("layout-$size"),
                )
            }
        }
        when {
            vm.sites.isEmpty() -> Box(Modifier.fillMaxSize(), Alignment.Center) { Text("Belum ada kamera.", color = Cctv.Dim) }
            layout == 0 -> CameraList(vm, onOpen)
            else -> LiveGrid(vm, layout, onOpen)
        }
    }
}

@Composable
private fun CameraList(vm: CctvViewModel, onOpen: (Site) -> Unit) {
    val api = vm.api ?: return
    LazyColumn(Modifier.fillMaxSize()) {
        items(vm.sites, key = { it.camera.id }) { site ->
            Row(
                Modifier.fillMaxWidth().clickable { onOpen(site) }.padding(12.dp).testTag("camera-${site.camera.code}"),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                CameraImage(api, site.camera.id, Modifier.width(112.dp).height(63.dp))
                Column {
                    Text(site.camera.name, style = MaterialTheme.typography.titleMedium)
                    Text(site.workspace.name, color = Cctv.Dim)
                    Status(site.camera.recording)
                }
            }
        }
    }
}

@Composable
private fun Status(recording: Boolean) {
    Text(if (recording) "● Merekam" else "● Tidak merekam", color = if (recording) Cctv.Good else Cctv.Bad)
}

@Composable
private fun Stopped(minutes: Int, resume: () -> Unit) {
    Column(Modifier.fillMaxSize(), Arrangement.Center, Alignment.CenterHorizontally) {
        Text("Live dihentikan: ${idleLabel(minutes)} tanpa sentuhan.")
        Button(onClick = resume, modifier = Modifier.padding(top = 12.dp)) { Text("Lanjut menonton") }
    }
}

@Composable
private fun LiveGrid(vm: CctvViewModel, size: Int, onOpen: (Site) -> Unit) {
    val api = vm.api ?: return
    val pages = vm.sites.chunked(size)
    val pager = rememberPagerState { pages.size }
    val config = LocalConfiguration.current
    val (columns, rows) = gridShape(size, config.screenHeightDp >= config.screenWidthDp)
    IdleGate(vm.idleMinutes, Modifier.fillMaxSize(), stopped = { Stopped(vm.idleMinutes, it) }) {
        Column(Modifier.fillMaxSize()) {
            HorizontalPager(pager, Modifier.weight(1f)) { page ->
                // Hanya halaman yang diam di layar yang memutar video.
                val showing = page == pager.settledPage
                Column(Modifier.fillMaxSize()) {
                    val tiles = pages.getOrElse(page) { emptyList() }
                    for (r in 0 until rows) {
                        Row(Modifier.weight(1f).fillMaxWidth()) {
                            for (c in 0 until columns) {
                                val site = tiles.getOrNull(r * columns + c)
                                if (site == null) {
                                    Spacer(Modifier.weight(1f))
                                    continue
                                }
                                Box(Modifier.weight(1f).fillMaxSize().padding(2.dp).background(Color.Black).clickable { onOpen(site) }) {
                                    if (showing) LivePlayer(liveUrls(api, site), api.headers(), muted = true, Modifier.fillMaxSize())
                                    Text(site.title, Modifier.background(Color(0x80000000)).padding(horizontal = 6.dp), style = MaterialTheme.typography.labelSmall)
                                }
                            }
                        }
                    }
                }
            }
            Text("Halaman ${pager.currentPage + 1} dari ${pages.size}", Modifier.align(Alignment.CenterHorizontally).padding(4.dp), color = Cctv.Dim)
        }
    }
}

@Composable
fun FullLive(vm: CctvViewModel, site: Site) {
    val api = vm.api ?: return
    IdleGate(vm.idleMinutes, Modifier.fillMaxSize().background(Color.Black), stopped = { Stopped(vm.idleMinutes, it) }) {
        LivePlayer(liveUrls(api, site), api.headers(), muted = false, Modifier.fillMaxSize())
        Text(site.title, Modifier.background(Color(0x80000000)).padding(8.dp))
    }
}
