package id.gonvr.cctv

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel
import id.gonvr.cctv.core.IDLE_CHOICES
import id.gonvr.cctv.core.idleLabel

@Composable
fun AkunScreen(vm: CctvViewModel) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp)) {
        vm.me?.let {
            Text(it.name, style = MaterialTheme.typography.titleLarge)
            Text(it.email, color = Cctv.Dim)
        }
        Text(vm.api?.base?.host.orEmpty(), color = Cctv.Dim)
        Text("Matikan live sesudah", Modifier.padding(top = 24.dp), style = MaterialTheme.typography.titleMedium)
        for (minutes in IDLE_CHOICES) {
            Row(
                Modifier.fillMaxWidth().selectable(vm.idleMinutes == minutes) { vm.changeIdle(minutes) }.padding(vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(vm.idleMinutes == minutes, onClick = null)
                Text(idleLabel(minutes), Modifier.padding(start = 8.dp))
            }
        }
        OutlinedButton(onClick = vm::logout, modifier = Modifier.padding(top = 24.dp).testTag("logout")) { Text("Keluar") }
    }
}
