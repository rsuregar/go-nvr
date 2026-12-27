package id.gonvr.cctv

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.Site
import kotlinx.coroutines.delay

private val colors = darkColorScheme(
    primary = Cctv.Accent,
    onPrimary = Cctv.Background,
    secondaryContainer = Cctv.Accent,
    onSecondaryContainer = Cctv.Background,
    background = Cctv.Background,
    onBackground = Cctv.Text,
    surface = Cctv.Background,
    onSurface = Cctv.Text,
    surfaceContainer = Cctv.Panel,
    onSurfaceVariant = Cctv.Dim,
)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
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

@Composable
private fun Home(vm: CctvViewModel) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var full by remember { mutableStateOf<Site?>(null) }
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

    // Kamera yang izinnya dicabut ikut hilang dari layar penuh.
    val watched = full?.let { open -> vm.sites.find { it.camera.id == open.camera.id } }
    if (watched != null) {
        BackHandler { full = null }
        Box(Modifier.fillMaxSize().safeDrawingPadding()) { FullLive(vm, watched) }
        return
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbar) },
        bottomBar = {
            NavigationBar {
                listOf("Pantau" to Icons.Filled.Home, "Rekaman" to Icons.Filled.PlayArrow, "Akun" to Icons.Filled.AccountCircle)
                    .forEachIndexed { i, (label, icon) ->
                        NavigationBarItem(
                            selected = tab == i,
                            onClick = { tab = i },
                            icon = { Icon(icon, contentDescription = null) },
                            label = { Text(label) },
                        )
                    }
            }
        },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            when (tab) {
                0 -> PantauScreen(vm) { full = it }
                1 -> RekamanScreen(vm)
                else -> AkunScreen(vm)
            }
        }
    }
}
