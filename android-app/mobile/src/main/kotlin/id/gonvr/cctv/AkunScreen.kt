package id.gonvr.cctv

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.IDLE_CHOICES
import id.gonvr.cctv.core.idleLabel

@Composable
fun AkunScreen(vm: CctvViewModel) {
    val card = Modifier.fillMaxWidth().background(Cctv.Panel, RoundedCornerShape(16.dp)).padding(14.dp)
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        ScreenHeader("Akun", onBack = null, subtitle = "Masuk sebagai")
        Column(Modifier.padding(horizontal = 16.dp), Arrangement.spacedBy(14.dp)) {
            Column(card) {
                Text(vm.me?.name ?: "...", fontWeight = FontWeight.Bold, fontSize = 16.sp)
                Text(vm.me?.email.orEmpty(), color = Cctv.Dim, fontSize = 12.sp)
                Text(vm.api?.base?.host.orEmpty(), color = Cctv.Dim, fontSize = 12.sp)
            }
            Column(card, Arrangement.spacedBy(8.dp)) {
                Text("Matikan live kalau diam", fontWeight = FontWeight.Bold)
                for (row in IDLE_CHOICES.chunked(2)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (minutes in row) {
                            Pill(idleLabel(minutes), vm.idleMinutes == minutes, { vm.changeIdle(minutes) }, Modifier.weight(1f))
                        }
                    }
                }
            }
            OutlinedButton(
                onClick = vm::logout,
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, Cctv.Edge),
                modifier = Modifier.fillMaxWidth().height(48.dp).testTag("logout"),
            ) { Text("Keluar", color = Cctv.Bad, fontWeight = FontWeight.SemiBold) }
        }
    }
}
