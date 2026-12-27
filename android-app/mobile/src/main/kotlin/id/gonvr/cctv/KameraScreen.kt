package id.gonvr.cctv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import id.gonvr.cctv.core.CameraImage
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.Icons
import id.gonvr.cctv.core.NetraTile
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.filterSites
import id.gonvr.cctv.core.scopes

/** Beranda: pintasan, saringan gedung, dan kartu kamera bergambar. */
@Composable
fun KameraScreen(
    vm: CctvViewModel,
    scope: String,
    onScope: (String) -> Unit,
    onOpen: (Site) -> Unit,
    onRecordings: (Site?) -> Unit,
    onClip: () -> Unit,
    onMulti: () -> Unit,
) {
    var searching by rememberSaveable { mutableStateOf(false) }
    var query by rememberSaveable { mutableStateOf("") }
    var onlyStopped by rememberSaveable { mutableStateOf(false) }
    var columns by rememberSaveable { mutableStateOf(2) }
    val choices = scopes(vm.sites, vm.groups)
    val selected = if (choices.any { it.key == scope }) scope else ""
    val stopped = vm.sites.count { !it.camera.recording }
    val cards = filterSites(vm.sites, vm.groups, selected, query, onlyStopped && stopped > 0)

    LazyVerticalGrid(
        GridCells.Fixed(columns),
        Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color(0xFF121D3A), Cctv.Background), endY = 800f)),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 16.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(Modifier.padding(top = 16.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                    NetraTile(32.dp)
                    Text("NETRA", Modifier.weight(1f), fontSize = 26.sp, fontWeight = FontWeight.Bold)
                    IconTap(Icons.Search, "Cari kamera", { searching = !searching; query = "" }, background = Color(0x17FFFFFF))
                }
                if (searching) {
                    OutlinedTextField(
                        query, { query = it },
                        placeholder = { Text("Nama kamera") },
                        singleLine = true,
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth().testTag("search"),
                    )
                }
                Row(horizontalArrangement = Arrangement.spacedBy(9.dp)) {
                    Shortcut(
                        if (stopped == 0) "Semua merekam" else "$stopped tidak merekam",
                        if (stopped == 0) Icons.Ok else Icons.Warning,
                        if (stopped == 0) Cctv.Good else Cctv.Bad,
                        Modifier.weight(1f),
                        selected = onlyStopped && stopped > 0,
                    ) { onlyStopped = stopped > 0 && !onlyStopped }
                    Shortcut("Multi layar", Icons.Multi, Cctv.Link, Modifier.weight(1f).testTag("multi"), onClick = onMulti)
                    Shortcut("Rekaman", Icons.Records, Cctv.Link, Modifier.weight(1f)) { onRecordings(null) }
                    Shortcut("Unduh klip", Icons.Download, Cctv.Link, Modifier.weight(1f), onClick = onClip)
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Row(Modifier.weight(1f).horizontalScroll(rememberScrollState()), Arrangement.spacedBy(18.dp)) {
                        for (choice in choices) ScopeTab(choice.name, selected == choice.key) { onScope(choice.key) }
                    }
                    IconTap(Icons.Rows, if (columns == 2) "Tampilkan satu kolom" else "Tampilkan dua kolom", { columns = 3 - columns })
                }
            }
        }
        if (cards.isEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Empty(if (vm.sites.isEmpty()) "Belum ada kamera yang bisa Anda lihat." else "Tidak ada kamera yang cocok.", Modifier.fillMaxWidth())
            }
        }
        items(cards, key = { it.camera.id }) { site ->
            // Di kelompok, kamera dari gedung berbeda bisa bernama sama: tampilkan gedungnya.
            CameraCard(vm, site, selected.startsWith("g:"), if (columns == 2) 118 else 200, onOpen, onRecordings)
        }
    }
}

@Composable
private fun Shortcut(label: String, icon: ImageVector, tint: Color, modifier: Modifier, selected: Boolean = false, onClick: () -> Unit) {
    Column(
        modifier.height(86.dp).clip(RoundedCornerShape(18.dp)).background(if (selected) Cctv.Raised else Color(0x12FFFFFF))
            .clickable(role = Role.Button, onClick = onClick).padding(horizontal = 4.dp),
        Arrangement.spacedBy(8.dp, Alignment.CenterVertically),
        Alignment.CenterHorizontally,
    ) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(24.dp))
        Text(label, fontSize = 12.sp, lineHeight = 14.sp, color = Cctv.Soft, textAlign = TextAlign.Center, maxLines = 2)
    }
}

@Composable
private fun ScopeTab(name: String, selected: Boolean, onClick: () -> Unit) {
    Column(
        Modifier.height(44.dp).selectable(selected, role = Role.Tab, onClick = onClick),
        Arrangement.Center,
        Alignment.CenterHorizontally,
    ) {
        Text(name, fontSize = 16.sp, color = if (selected) Color.White else Cctv.Dim, fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium)
        Box(Modifier.padding(top = 4.dp).size(width = 24.dp, height = 3.dp).background(if (selected) Cctv.Link else Color.Transparent))
    }
}

@Composable
private fun CameraCard(vm: CctvViewModel, site: Site, showBuilding: Boolean, height: Int, onOpen: (Site) -> Unit, onRecordings: (Site?) -> Unit) {
    val api = vm.api ?: return
    var menu by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxWidth().height(height.dp).clip(RoundedCornerShape(16.dp)).background(Cctv.Panel)) {
        CameraImage(api, site.camera.id, Modifier.fillMaxSize().alpha(if (site.camera.recording) 1f else 0.4f))
        Box(
            Modifier.fillMaxSize().clickable(role = Role.Button, onClickLabel = "Buka live") { onOpen(site) }
                .testTag("camera-${site.camera.code}"),
            Alignment.BottomStart,
        ) {
            Column(
                Modifier.fillMaxWidth().background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xE0080A0E))))
                    .padding(start = 11.dp, end = 40.dp, top = 24.dp, bottom = 9.dp),
            ) {
                StatusLine(site.camera.recording)
                Text(site.camera.name, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (showBuilding) Text(site.workspace.name, fontSize = 12.sp, color = Cctv.Soft, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        Box(Modifier.align(Alignment.BottomEnd)) {
            IconTap(Icons.More, "Menu ${site.camera.name}", { menu = true }, size = 44.dp, tint = Color.White)
            DropdownMenu(menu, { menu = false }) {
                DropdownMenuItem(text = { Text("Buka live") }, onClick = { menu = false; onOpen(site) })
                DropdownMenuItem(text = { Text("Rekaman kamera ini") }, onClick = { menu = false; onRecordings(site) })
            }
        }
    }
}
