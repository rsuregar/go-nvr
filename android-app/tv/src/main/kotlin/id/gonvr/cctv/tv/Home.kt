package id.gonvr.cctv.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.tv.material3.Icon
import androidx.tv.material3.Text
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.runtime.mutableLongStateOf
import id.gonvr.cctv.core.CameraOff
import id.gonvr.cctv.core.CameraOffTile
import id.gonvr.cctv.core.Line
import id.gonvr.cctv.core.cameraHelp
import id.gonvr.cctv.core.lastRecordingText
import id.gonvr.cctv.core.sinceText
import id.gonvr.cctv.core.zoneOf
import java.time.Instant
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.GRID_SIZES
import id.gonvr.cctv.core.IDLE_CHOICES
import id.gonvr.cctv.core.IdleGate
import id.gonvr.cctv.core.Icons
import id.gonvr.cctv.core.LivePlayer
import id.gonvr.cctv.core.NetraTile
import id.gonvr.cctv.core.Site
import id.gonvr.cctv.core.inScope
import id.gonvr.cctv.core.gridShape
import id.gonvr.cctv.core.idleLabel
import id.gonvr.cctv.core.scopes
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.delay

private const val MAIN = 0 // susunan "Pantau": satu besar dan dua kecil
private val NOW = DateTimeFormatter.ofPattern("EEE, d MMM yyyy · HH.mm", Locale.forLanguageTag("id-ID"))

@Composable
fun Home(vm: CctvViewModel) {
    var recordings by rememberSaveable { mutableStateOf(false) }
    var recordingsCamera by remember { mutableLongStateOf(0L) } // diisi saat dibuka dari kamera mati
    var recordingsAt by remember { mutableStateOf<Instant?>(null) }
    var account by rememberSaveable { mutableStateOf(false) }
    var size by rememberSaveable { mutableIntStateOf(MAIN) }
    var multiSize by rememberSaveable { mutableIntStateOf(4) }
    var scope by rememberSaveable { mutableStateOf("") } // gedung atau kelompok yang dipilih
    var page by rememberSaveable { mutableIntStateOf(0) }
    var full by remember { mutableStateOf<Site?>(null) }
    var focused by remember { mutableStateOf<Site?>(null) }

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
        Gate(vm) { Solo(vm, watched) { full = null } }
        return
    }
    if (recordings) {
        BackHandler { recordings = false }
        Rekaman(vm, recordingsCamera, recordingsAt)
        return
    }

    val choices = scopes(vm.sites, vm.groups)
    val selected = if (choices.any { it.key == scope }) scope else ""
    val sites = inScope(vm.sites, vm.groups, selected)
    val perPage = if (size == MAIN) 3 else size
    val pages = sites.chunked(perPage)
    val last = (pages.size - 1).coerceAtLeast(0)
    page = page.coerceIn(0, last)
    val tiles = pages.getOrElse(page) { emptyList() }
    val first = remember { FocusRequester() }
    LaunchedEffect(page, size, selected, sites.isEmpty()) { runCatching { first.requestFocus() } }

    fun show(next: Int) {
        size = next
        if (next != MAIN) multiSize = next
        page = 0
    }
    // Tombol Menu remote: ke multikamera, lalu ganti susunan.
    fun nextSize() = show(if (size == MAIN) multiSize else GRID_SIZES[(GRID_SIZES.indexOf(size) + 1) % GRID_SIZES.size])

    Row(
        Modifier.fillMaxSize().onPreviewKeyEvent {
            if (it.type == KeyEventType.KeyDown && it.key == Key.Menu) {
                nextSize()
                true
            } else {
                false
            }
        },
    ) {
        Column(
            Modifier.width(70.dp).fillMaxHeight().background(Cctv.Panel).padding(vertical = 20.dp),
            Arrangement.spacedBy(10.dp),
            Alignment.CenterHorizontally,
        ) {
            NetraTile(34.dp, Modifier.padding(bottom = 6.dp))
            Rail(Icons.Camera, "Pantau", size == MAIN && !account) { account = false; show(MAIN) }
            Rail(Icons.Records, "Rekaman", false, Modifier.testTag("recordings")) { recordingsCamera = 0L; recordingsAt = null; recordings = true }
            Rail(Icons.Multi, "Multikamera", size != MAIN && !account, Modifier.testTag("multi")) { account = false; show(multiSize) }
            Spacer(Modifier.weight(1f))
            Rail(Icons.Account, "Akun", account, Modifier.testTag("account")) { account = !account }
        }

        if (account) {
            BackHandler { account = false }
            Account(vm)
            return@Row
        }

        Column(Modifier.fillMaxSize().padding(start = 20.dp, top = 18.dp, end = 32.dp, bottom = 14.dp), Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Column(Modifier.widthIn(max = 300.dp)) {
                    val name = choices.find { it.key == selected && selected.isNotEmpty() }?.name ?: "Semua gedung"
                    Text(if (size == MAIN) name else "Multikamera · $name", fontSize = 20.sp, fontWeight = FontWeight.Bold, maxLines = 1)
                    Clock()
                }
                // Gedung dan kelompok bisa banyak: barisnya bergeser mengikuti fokus.
                Row(
                    Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                    Arrangement.spacedBy(6.dp, Alignment.End),
                ) {
                    for (choice in choices) TvButton(choice.name, { scope = choice.key; page = 0 }, selected = selected == choice.key)
                }
            }

            Box(Modifier.weight(1f)) {
                if (sites.isEmpty()) {
                    Box(Modifier.fillMaxSize(), Alignment.Center) { Text(vm.message ?: "Belum ada kamera.", color = Cctv.Dim) }
                } else {
                    Gate(vm) {
                        // Menekan kanan atau kiri di tepi kisi pindah halaman.
                        fun edge(left: Boolean, right: Boolean) = Modifier.onPreviewKeyEvent {
                            if (it.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                            when {
                                it.key == Key.DirectionRight && right && page < last -> { page++; true }
                                it.key == Key.DirectionLeft && left && page > 0 -> { page--; true }
                                else -> false
                            }
                        }

                        @Composable
                        fun tile(index: Int, modifier: Modifier, left: Boolean, right: Boolean, header: Boolean) {
                            val site = tiles.getOrNull(index) ?: return
                            // Di kelompok, kamera dari gedung berbeda bisa bernama sama.
                            Tile(
                                vm, site, if (selected.startsWith("g:")) site.title else site.camera.name, header,
                                modifier.testTag("camera-${site.camera.code}")
                                    .then(if (index == 0) Modifier.focusRequester(first) else Modifier)
                                    .onFocusChanged { if (it.hasFocus) focused = site }
                                    .then(edge(left, right)),
                            ) { dead ->
                                val last = site.camera.lastRecordingAt
                                if (dead && last != null) {
                                    recordingsCamera = site.camera.id
                                    // Semenit sebelum ujungnya, supaya kejadian terakhir masih terlihat.
                                    recordingsAt = Instant.parse(last).minusSeconds(60)
                                    recordings = true
                                } else {
                                    full = site
                                }
                            }
                        }

                        if (size == MAIN) {
                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                tile(0, Modifier.weight(2f).fillMaxHeight(), left = true, right = tiles.size == 1, header = false)
                                if (tiles.size > 1) {
                                    Column(Modifier.weight(1f), Arrangement.spacedBy(10.dp)) {
                                        tile(1, Modifier.weight(1f).fillMaxWidth(), left = false, right = true, header = false)
                                        if (tiles.size > 2) {
                                            tile(2, Modifier.weight(1f).fillMaxWidth(), left = false, right = true, header = false)
                                        } else {
                                            Spacer(Modifier.weight(1f))
                                        }
                                    }
                                }
                                Aside(sites)
                            }
                        } else {
                            val (columns, rows) = gridShape(size, portrait = false)
                            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                for (r in 0 until rows) {
                                    Row(Modifier.weight(1f).fillMaxWidth(), Arrangement.spacedBy(6.dp)) {
                                        for (c in 0 until columns) {
                                            val i = r * columns + c
                                            if (i >= tiles.size) {
                                                Spacer(Modifier.weight(1f))
                                            } else {
                                                tile(i, Modifier.weight(1f).fillMaxHeight(), left = c == 0, right = c == columns - 1 || i == tiles.lastIndex, header = true)
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            if (size != MAIN) {
                Row(
                    Modifier.fillMaxWidth().background(Cctv.Panel, RoundedCornerShape(12.dp)).padding(horizontal = 10.dp, vertical = 5.dp).testTag("grid-bar"),
                    Arrangement.spacedBy(4.dp),
                    Alignment.CenterVertically,
                ) {
                    // Fokus lama bisa milik kamera yang sudah tersaring keluar.
                    Text(tiles.find { it.camera.id == focused?.camera?.id }?.title.orEmpty(), Modifier.weight(1f), fontSize = 13.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    for (n in GRID_SIZES) TvButton("$n", { show(n) }, selected = n == size, padding = androidx.compose.foundation.layout.PaddingValues(horizontal = 9.dp))
                    Spacer(Modifier.width(6.dp))
                    TvButton("‹", { page-- }, enabled = page > 0)
                    Text("${page + 1} / ${last + 1}", Modifier.padding(horizontal = 6.dp), fontSize = 13.sp, color = Cctv.Soft)
                    TvButton("›", { page++ }, enabled = page < last)
                }
            }
            Text(
                "Panah: pilih, di tepi ganti halaman  ·  OK: layar penuh  ·  Menu: susunan" + if (size == MAIN && last > 0) "  ·  Halaman ${page + 1} dari ${last + 1}" else "",
                Modifier.align(Alignment.CenterHorizontally), color = Cctv.Dim, fontSize = 11.sp,
            )
        }
    }
}

@Composable
private fun Clock() {
    var now by remember { mutableStateOf(LocalDateTime.now()) }
    LaunchedEffect(Unit) {
        while (true) {
            now = LocalDateTime.now()
            delay(10_000)
        }
    }
    Text(NOW.format(now), color = Cctv.Dim, fontSize = 12.sp)
}

@Composable
private fun Rail(icon: ImageVector, label: String, selected: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    TvSurface(onClick, modifier.size(42.dp).semantics { contentDescription = label }, color = if (selected) Cctv.Raised else Cctv.Panel) {
        Box(Modifier.fillMaxSize(), Alignment.Center) {
            Icon(icon, contentDescription = null, tint = if (selected) Cctv.Text else Cctv.Dim, modifier = Modifier.size(22.dp))
        }
    }
}

@Composable
private fun Aside(sites: List<Site>) {
    val card = Modifier.fillMaxWidth().background(Cctv.Panel, RoundedCornerShape(12.dp)).padding(12.dp)
    val stopped = sites.filter { !it.camera.recording }
    Column(Modifier.width(190.dp), Arrangement.spacedBy(10.dp)) {
        Column(card) {
            Text("Kamera merekam", color = Cctv.Dim, fontSize = 12.sp)
            Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                Text("${sites.size - stopped.size}", fontSize = 27.sp, fontWeight = FontWeight.Bold)
                Text("dari ${sites.size}", color = Cctv.Dim, fontSize = 13.sp, modifier = Modifier.padding(bottom = 4.dp))
            }
        }
        Column(card, Arrangement.spacedBy(4.dp)) {
            if (stopped.isEmpty()) {
                Text("Semua kamera merekam", color = Cctv.Good, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
            } else {
                Text("${stopped.size} tidak merekam", color = Cctv.Bad, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                for (site in stopped.take(4)) Text(site.title, fontSize = 12.sp, color = Cctv.Soft, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (stopped.size > 4) Text("dan ${stopped.size - 4} lainnya", fontSize = 12.sp, color = Cctv.Dim)
            }
        }
    }
}

@Composable
private fun Tile(vm: CctvViewModel, site: Site, name: String, header: Boolean, modifier: Modifier, onClick: (dead: Boolean) -> Unit) {
    val api = vm.api ?: return
    var playing by remember(site.camera.id) { mutableStateOf(false) }
    val dead = !site.camera.recording && !playing
    TvSurface({ onClick(dead) }, modifier, color = if (header) Cctv.Panel else Color.Black, shape = RoundedCornerShape(10.dp)) {
        Column(Modifier.fillMaxSize()) {
            if (header) {
                Row(Modifier.height(20.dp).padding(horizontal = 8.dp), Arrangement.spacedBy(5.dp), Alignment.CenterVertically) {
                    Dot(site.camera.recording)
                    Text(name, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            Box(Modifier.weight(1f).fillMaxWidth().background(Color.Black)) {
                LivePlayer(api, site, muted = true, Modifier.fillMaxSize()) { playing = it }
                if (dead) {
                    Off(site, name)
                } else if (!header) {
                    Label(site, Modifier.align(Alignment.BottomStart).padding(7.dp))
                }
            }
        }
    }
}

/** Kamera tidak merekam: di kotak besar dijelaskan, di kotak kecil cukup sejak kapan. */
@Composable
private fun Off(site: Site, name: String) {
    val zone = zoneOf(site.workspace.timezone)
    val now = Instant.now()
    BoxWithConstraints(Modifier.fillMaxSize()) {
        if (maxHeight < 260.dp || maxWidth < 360.dp) {
            CameraOffTile(name, sinceText(site.camera.lastRecordingAt, now, zone))
            return@BoxWithConstraints
        }
        val help = cameraHelp(site, now)
        val last = site.camera.lastRecordingAt
        CameraOff(
            listOfNotNull(
                Line(help.title, 24, Cctv.Text, bold = true),
                Line("${site.title} · ${lastRecordingText(last, now, zone)}", 15, Cctv.Soft),
                Line("${help.cause} ${help.steps.first()}", 15, Cctv.Text),
                Line(if (last == null) "Dicoba lagi otomatis" else "OK: lihat rekaman terakhir · dicoba lagi otomatis", 12),
            ),
            icon = 60.dp,
        )
    }
}

@Composable
private fun Dot(recording: Boolean) {
    Box(Modifier.size(6.dp).background(if (recording) Cctv.Good else Cctv.Bad, CircleShape))
}

@Composable
private fun Label(site: Site, modifier: Modifier) {
    Row(
        modifier.clip(RoundedCornerShape(7.dp)).background(Color(0xC70A0C0F)).padding(horizontal = 8.dp, vertical = 3.dp),
        Arrangement.spacedBy(6.dp),
        Alignment.CenterVertically,
    ) {
        Dot(site.camera.recording)
        Text(site.title, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** Satu kamera memenuhi layar, dengan suara. */
@Composable
private fun Solo(vm: CctvViewModel, site: Site, onBack: () -> Unit) {
    val api = vm.api ?: return
    val back = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { back.requestFocus() } }
    Box(Modifier.fillMaxSize().background(Color.Black).testTag("solo")) {
        LivePlayer(api, site, muted = false, Modifier.fillMaxSize())
        Row(
            Modifier.align(Alignment.BottomCenter).padding(24.dp).fillMaxWidth()
                .background(Color(0xCC0A0C0F), RoundedCornerShape(12.dp)).padding(horizontal = 14.dp, vertical = 7.dp),
            Arrangement.spacedBy(12.dp),
            Alignment.CenterVertically,
        ) {
            Dot(site.camera.recording)
            Text(site.title, Modifier.weight(1f), fontWeight = FontWeight.Bold, fontSize = 14.sp, maxLines = 1)
            Text("Suara menyala", color = Cctv.Soft, fontSize = 12.sp)
            TvButton("Kembali", onBack, Modifier.focusRequester(back), selected = true)
        }
    }
}

@Composable
private fun ColumnScope.AccountBody(vm: CctvViewModel) {
    val first = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { first.requestFocus() } }
    Text("Akun", fontSize = 20.sp, fontWeight = FontWeight.Bold)
    Text(listOfNotNull(vm.me?.name, vm.me?.email).joinToString(" · "), color = Cctv.Dim, fontSize = 13.sp)
    Text("Matikan live kalau diam", Modifier.padding(top = 18.dp), fontSize = 14.sp, fontWeight = FontWeight.Bold)
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        IDLE_CHOICES.forEachIndexed { i, minutes ->
            TvButton(
                idleLabel(minutes), { vm.changeIdle(minutes) },
                if (i == 0) Modifier.focusRequester(first) else Modifier,
                selected = vm.idleMinutes == minutes,
            )
        }
    }
    TvButton("Keluar", vm::logout, Modifier.padding(top = 18.dp))
}

@Composable
private fun Account(vm: CctvViewModel) {
    Column(Modifier.fillMaxSize().padding(32.dp), Arrangement.spacedBy(8.dp)) { AccountBody(vm) }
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
                TvButton("Lanjut menonton", resume, Modifier.padding(top = 12.dp).focusRequester(button), selected = true)
            }
        },
        content = content,
    )
}
