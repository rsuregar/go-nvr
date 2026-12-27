package id.gonvr.cctv.tv

import android.os.Build
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.tv.material3.Button
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.Text
import id.gonvr.cctv.core.Api
import id.gonvr.cctv.core.ApiException
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.Pairing
import id.gonvr.cctv.core.serverUrl
import kotlinx.coroutines.delay

@Composable
fun PairScreen(vm: CctvViewModel) {
    var server by rememberSaveable { mutableStateOf(vm.store.server) }
    var api by remember { mutableStateOf<Api?>(null) }
    var round by remember { mutableIntStateOf(0) }
    var pairing by remember { mutableStateOf<Pairing?>(null) }
    var error by remember { mutableStateOf<String?>(null) }

    fun connect() {
        val url = serverUrl(server, allowPlainHttp = BuildConfig.DEBUG)
        error = if (url == null) "Alamat server tidak benar." else null
        api = url?.let { Api(it) }
        round++
    }

    // Minta kode, lalu tanyakan sampai disetujui atau kedaluwarsa.
    LaunchedEffect(api, round) {
        val current = api ?: return@LaunchedEffect
        pairing = null
        try {
            val code = current.startPairing("${Build.MANUFACTURER} ${Build.MODEL}")
            pairing = code
            repeat(code.expiresIn / code.interval) {
                delay(code.interval * 1000L)
                if (current.pollPairing(code.deviceCode) != null) {
                    vm.signedIn(current)
                    return@LaunchedEffect
                }
            }
            error = "Kode sudah tidak berlaku."
            pairing = null
        } catch (e: ApiException) {
            error = e.message
            pairing = null
        }
    }

    Column(Modifier.fillMaxSize().padding(48.dp), Arrangement.spacedBy(20.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Text("Pasang TV ini", style = MaterialTheme.typography.headlineMedium)
        val code = pairing
        if (code == null) {
            Text("Alamat server")
            BasicTextField(
                server, { server = it },
                textStyle = TextStyle(color = Cctv.Text, fontSize = 22.sp),
                cursorBrush = SolidColor(Cctv.Accent),
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { connect() }),
                modifier = Modifier.width(520.dp).border(2.dp, Cctv.Dim).padding(14.dp).testTag("server"),
            )
            Button(onClick = ::connect, modifier = Modifier.testTag("connect")) { Text("Minta kode") }
        } else {
            Text("Di HP atau komputer, buka:")
            Text("${api?.base}pair", color = Cctv.Accent, style = MaterialTheme.typography.titleLarge)
            Text("Masuk, lalu ketik kode ini:")
            Text(code.userCode, style = MaterialTheme.typography.displayLarge, modifier = Modifier.testTag("user-code"))
            Button(onClick = { pairing = null; api = null }) { Text("Ganti alamat") }
        }
        (error ?: vm.message)?.let { Text(it, color = Cctv.Bad) }
    }
}
