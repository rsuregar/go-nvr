package id.gonvr.cctv

import android.graphics.Color.TRANSPARENT
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.Icons
import java.time.Instant
import kotlinx.coroutines.delay

private val colors = darkColorScheme(
    primary = Cctv.Accent,
    onPrimary = Color.White,
    secondaryContainer = Cctv.Accent,
    onSecondaryContainer = Color.White,
    background = Cctv.Background,
    onBackground = Cctv.Text,
    surface = Cctv.Background,
    onSurface = Cctv.Text,
    surfaceContainer = Cctv.Panel,
    surfaceContainerHigh = Cctv.Panel,
    onSurfaceVariant = Cctv.Dim,
    outline = Cctv.Edge,
    error = Cctv.Bad,
)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Selalu gelap, apa pun tema HP-nya.
        enableEdgeToEdge(SystemBarStyle.dark(TRANSPARENT), SystemBarStyle.dark(TRANSPARENT))
        setContent {
            MaterialTheme(colors) {
                Surface(Modifier.fillMaxSize()) { App() }
            }
        }
    }
}

@Composable
private fun App(vm: CctvViewModel = viewModel()) {
    if (vm.api == null) {
        LoginScreen(vm)
    } else {
        Home(vm)
    }
}

private val TABS = listOf(
    Triple("Kamera", "nav-kamera", Icons.Camera),
    Triple("Rekaman", "nav-rekaman", Icons.Records),
    Triple("Akun", "nav-akun", Icons.Account),
)

@Composable
private fun Home(vm: CctvViewModel) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var scope by rememberSaveable { mutableStateOf("") } // gedung atau kelompok yang dipilih
    var open by rememberSaveable { mutableLongStateOf(0L) } // kamera yang sedang dibuka; 0 = tidak ada
    var multi by rememberSaveable { mutableStateOf(false) }
    var full by rememberSaveable { mutableStateOf(false) }
    var recordingsCamera by rememberSaveable { mutableLongStateOf(0L) }
    var recordingsAt by remember { mutableStateOf<Instant?>(null) }
    val snackbar = remember { SnackbarHostState() }

    // Status kamera dan izin bisa berubah: segarkan selagi aplikasi terlihat.
    val owner = LocalLifecycleOwner.current
    LaunchedEffect(owner) {
        owner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                vm.refresh()
                delay(30_000)
            }
        }
    }
    LaunchedEffect(vm.message) {
        val text = vm.message ?: return@LaunchedEffect
        vm.message = null
        snackbar.showSnackbar(text)
    }

    fun recordings(camera: Long, at: Instant? = null) {
        if (camera != 0L) recordingsCamera = camera
        recordingsAt = at
        open = 0L
        multi = false
        full = false
        tab = 1
    }
    fun clip(camera: Long) {
        recordings(camera)
        vm.message = "Pilih jam di garis waktu, lalu Buat klip."
    }

    // Kamera yang izinnya dicabut ikut hilang dari layar.
    val watched = vm.sites.find { it.camera.id == open }
    Box(Modifier.fillMaxSize()) {
        when {
            watched != null && full -> {
                BackHandler { full = false }
                FullLive(vm, watched, scope, onBack = { full = false }, onCamera = { open = it.camera.id })
            }
            watched != null -> {
                BackHandler { open = 0L }
                Box(Modifier.safeDrawingPadding()) {
                    CameraScreen(
                        vm, watched, scope,
                        onBack = { open = 0L },
                        onCamera = { open = it.camera.id },
                        onFull = { full = true },
                        onMulti = { open = 0L; multi = true },
                        onRecordings = { recordings(watched.camera.id, it) },
                        onClip = { clip(watched.camera.id) },
                    )
                }
            }
            multi -> {
                BackHandler { multi = false }
                Box(Modifier.safeDrawingPadding()) {
                    MultiScreen(vm, scope, onBack = { multi = false }, onOpen = { open = it.camera.id })
                }
            }
            else -> Column(Modifier.fillMaxSize().safeDrawingPadding()) {
                Box(Modifier.weight(1f)) {
                    when (tab) {
                        0 -> KameraScreen(
                            vm, scope,
                            onScope = { scope = it },
                            onOpen = { open = it.camera.id },
                            onRecordings = { recordings(it?.camera?.id ?: 0L) },
                            onClip = { clip(0L) },
                            onMulti = { multi = true },
                        )
                        1 -> RekamanScreen(vm, recordingsCamera, { recordingsCamera = it; recordingsAt = null }, recordingsAt)
                        else -> AkunScreen(vm)
                    }
                }
                BottomBar(tab) { tab = it; recordingsAt = null }
            }
        }
        SnackbarHost(snackbar, Modifier.align(Alignment.BottomCenter).safeDrawingPadding().padding(bottom = 80.dp))
    }
}

@Composable
private fun BottomBar(tab: Int, onTab: (Int) -> Unit) {
    val shape = RoundedCornerShape(36.dp)
    Row(
        Modifier.padding(horizontal = 32.dp, vertical = 8.dp).fillMaxWidth().clip(shape)
            .background(Color(0xFF1B1F26)).border(1.dp, Cctv.Line, shape).padding(5.dp),
        Arrangement.spacedBy(4.dp),
    ) {
        TABS.forEachIndexed { i, (label, tag, icon) ->
            val selected = tab == i
            val color = if (selected) Cctv.Link else Cctv.Soft
            Column(
                Modifier.weight(1f).height(56.dp).clip(RoundedCornerShape(30.dp))
                    .background(if (selected) Color(0xFF2B323D) else Color.Transparent)
                    .selectable(selected, role = Role.Tab) { onTab(i) }.testTag(tag),
                Arrangement.Center,
                Alignment.CenterHorizontally,
            ) {
                Icon(icon, contentDescription = null, tint = color)
                Text(label, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = color)
            }
        }
    }
}
