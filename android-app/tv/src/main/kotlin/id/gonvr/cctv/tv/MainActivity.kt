package id.gonvr.cctv.tv

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.tv.material3.LocalContentColor
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.darkColorScheme
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel

private val colors = darkColorScheme(
    primary = Cctv.Accent,
    onPrimary = androidx.compose.ui.graphics.Color.White,
    background = Cctv.Background,
    onBackground = Cctv.Text,
    surface = Cctv.Panel,
    onSurface = Cctv.Text,
)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MaterialTheme(colors) {
                // Di luar Surface, teks TV bawaannya hitam: tidak terbaca di latar gelap.
                CompositionLocalProvider(LocalContentColor provides Cctv.Text) {
                    Box(Modifier.fillMaxSize().background(Cctv.Background)) { App() }
                }
            }
        }
    }
}

@Composable
private fun App(vm: CctvViewModel = viewModel()) {
    if (vm.api == null) PairScreen(vm) else Home(vm)
}
