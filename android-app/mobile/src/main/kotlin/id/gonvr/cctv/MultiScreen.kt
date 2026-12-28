package id.gonvr.cctv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.GRID_SIZES
import id.gonvr.cctv.core.IdleGate
import id.gonvr.cctv.core.Icons
import id.gonvr.cctv.core.LivePlayer
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.inScope
import id.gonvr.cctv.core.gridShape
import id.gonvr.cctv.core.scopes
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import id.gonvr.cctv.core.CameraOffTile
import id.gonvr.cctv.core.sinceText
import id.gonvr.cctv.core.zoneOf
import java.time.Instant
import kotlinx.coroutines.launch

/** Banyak kamera live dalam satu layar; geser untuk halaman berikutnya. */
@Composable
fun MultiScreen(vm: CctvViewModel, scope: String, onBack: () -> Unit, onOpen: (Site) -> Unit) {
    var size by rememberSaveable { mutableIntStateOf(4) }
    val sites = inScope(vm.sites, vm.groups, scope)
    val grouped = scope.startsWith("g:")
    val name = scopes(vm.sites, vm.groups).find { it.key == scope && scope.isNotEmpty() }?.name
        ?: sites.map { it.workspace.name }.distinct().singleOrNull() ?: "Semua gedung"
    Column(Modifier.fillMaxSize()) {
        ScreenHeader("Multi layar", onBack, subtitle = name)
        Row(
            Modifier.padding(horizontal = 12.dp).fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(Cctv.Panel).padding(3.dp),
            Arrangement.spacedBy(3.dp),
        ) {
            for (n in GRID_SIZES) {
                Box(
                    Modifier.weight(1f).height(40.dp).clip(RoundedCornerShape(9.dp))
                        .background(if (n == size) Cctv.Accent else Color.Transparent)
                        .selectable(n == size, role = Role.Tab) { size = n }.testTag("layout-$n"),
                    Alignment.Center,
                ) {
                    Text("$n", fontWeight = FontWeight.Bold, color = if (n == size) Color.White else Cctv.Soft)
                }
            }
        }
        if (sites.isEmpty()) Empty("Belum ada kamera.") else LiveGrid(vm, sites, size, grouped, onOpen)
    }
}

@Composable
private fun LiveGrid(vm: CctvViewModel, sites: List<Site>, size: Int, grouped: Boolean, onOpen: (Site) -> Unit) {
    val api = vm.api ?: return
    val pages = sites.chunked(size)
    val pager = rememberPagerState { pages.size }
    val coroutines = rememberCoroutineScope()
    val config = LocalConfiguration.current
    val (columns, rows) = gridShape(size, config.screenHeightDp >= config.screenWidthDp)
    IdleGate(vm.idleMinutes, Modifier.fillMaxSize(), stopped = { Stopped(vm.idleMinutes, it) }) {
        Column(Modifier.fillMaxSize()) {
            HorizontalPager(pager, Modifier.weight(1f).padding(horizontal = 8.dp, vertical = 8.dp)) { page ->
                // Hanya halaman yang diam di layar yang memutar video.
                val showing = page == pager.settledPage
                Column(Modifier.fillMaxSize(), Arrangement.spacedBy(4.dp)) {
                    val tiles = pages.getOrElse(page) { emptyList() }
                    for (r in 0 until rows) {
                        Row(Modifier.weight(1f).fillMaxWidth(), Arrangement.spacedBy(4.dp)) {
                            for (c in 0 until columns) {
                                val site = tiles.getOrNull(r * columns + c)
                                if (site == null) {
                                    Spacer(Modifier.weight(1f))
                                    continue
                                }
                                Box(Modifier.weight(1f).fillMaxSize().clip(RoundedCornerShape(8.dp)).background(Color.Black)) {
                                    var playing by remember(site.camera.id) { mutableStateOf(false) }
                                    if (showing) LivePlayer(api, site, muted = true, Modifier.fillMaxSize()) { playing = it }
                                    val dead = !site.camera.recording && !playing
                                    if (dead) {
                                        val since = sinceText(site.camera.lastRecordingAt, Instant.now(), zoneOf(site.workspace.timezone))
                                        CameraOffTile(if (grouped) site.title else site.camera.name, "$since · ketuk")
                                    }
                                    if (!dead) Text(
                                        if (grouped) site.title else site.camera.name,
                                        Modifier.padding(3.dp).background(Color(0xB80A0C0F), RoundedCornerShape(5.dp)).padding(horizontal = 5.dp, vertical = 1.dp),
                                        fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                    )
                                    // Lapisan sentuh di atas video.
                                    Box(Modifier.fillMaxSize().clickable(role = Role.Button, onClickLabel = "Buka ${site.title}") { onOpen(site) })
                                }
                            }
                        }
                    }
                }
            }
            Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), Arrangement.Center, Alignment.CenterVertically) {
                val page = pager.currentPage
                IconTap(Icons.Previous, "Halaman sebelumnya", { coroutines.launch { pager.animateScrollToPage(page - 1) } }, background = Cctv.Panel, enabled = page > 0)
                Text("Halaman ${page + 1} dari ${pages.size}", Modifier.padding(horizontal = 14.dp), color = Cctv.Soft, fontSize = 12.sp, textAlign = TextAlign.Center)
                IconTap(Icons.Next, "Halaman berikutnya", { coroutines.launch { pager.animateScrollToPage(page + 1) } }, background = Cctv.Panel, enabled = page < pages.size - 1)
            }
        }
    }
}
