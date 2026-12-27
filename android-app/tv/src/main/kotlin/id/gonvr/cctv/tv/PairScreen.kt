package id.gonvr.cctv.tv

import android.os.Build
import id.gonvr.cctv.core.NetraTile
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.background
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
    var typing by remember { mutableStateOf(false) }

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

    val serverField = remember { FocusRequester() }
    LaunchedEffect(pairing == null) { if (pairing == null) runCatching { serverField.requestFocus() } }

    val code = pairing
    // Saat mengetik alamat, isinya di atas: keyboard layar menutupi separuh bawah.
    val vertical = if (code == null) Alignment.Top else Alignment.CenterVertically
    Column(Modifier.fillMaxSize().padding(40.dp), Arrangement.spacedBy(14.dp, vertical), Alignment.CenterHorizontally) {
        NetraTile(44.dp)
        Text(if (code == null) "Pasang TV ini" else "Hubungkan TV ini", fontSize = 27.sp, fontWeight = FontWeight.Bold)
        if (code == null) {
            Text("Ketik alamat server NETRA.", color = Cctv.Soft)
            BasicTextField(
                server, { server = it },
                textStyle = TextStyle(color = Cctv.Text, fontSize = 18.sp),
                cursorBrush = SolidColor(Cctv.Accent),
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { connect() }),
                modifier = Modifier.width(420.dp).focusRequester(serverField).onFocusChanged { typing = it.isFocused }
                    .background(Cctv.Panel, RoundedCornerShape(10.dp))
                    .border(2.dp, if (typing) Color.White else Cctv.Edge, RoundedCornerShape(10.dp))
                    .padding(14.dp).testTag("server"),
            )
            TvButton("Minta kode", ::connect, Modifier.testTag("connect"), selected = true)
        } else {
            Text("Di HP atau komputer buka ${api?.base}pair, masuk, lalu ketik kode ini:", color = Cctv.Soft)
            Text(
                code.userCode,
                Modifier.background(Cctv.Panel, RoundedCornerShape(18.dp)).padding(horizontal = 36.dp, vertical = 14.dp).testTag("user-code"),
                fontSize = 64.sp, fontFamily = FontFamily.Monospace, letterSpacing = 8.sp,
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Box(Modifier.size(8.dp).background(Cctv.Accent, CircleShape))
                Text("Menunggu persetujuan · kode berlaku ${code.expiresIn / 60} menit", color = Cctv.Dim)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                TvButton("Buat kode baru", { pairing = null; round++ })
                TvButton("Ganti alamat", { pairing = null; api = null })
            }
        }
        (error ?: vm.message)?.let { Text(it, color = Cctv.Bad) }
    }
}
