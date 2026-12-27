package id.gonvr.cctv

import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.text.font.FontWeight
import id.gonvr.cctv.core.NetraTile
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.CctvViewModel

@Composable
fun LoginScreen(vm: CctvViewModel) {
    var server by rememberSaveable { mutableStateOf(vm.store.server) }
    var email by rememberSaveable { mutableStateOf("") }
    var password by remember { mutableStateOf("") } // tidak disimpan di keadaan layar
    val submit = { vm.login(server, email, password, BuildConfig.DEBUG, Build.MODEL) }

    Column(
        Modifier.fillMaxSize().safeDrawingPadding().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp, androidx.compose.ui.Alignment.CenterVertically),
    ) {
        NetraTile(56.dp)
        Column {
            Text("NETRA", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
            Text("See to Protect.", color = Cctv.Soft)
            Text("Masuk pakai akun yang dibuatkan admin.", color = Cctv.Dim)
        }
        OutlinedTextField(
            server, { server = it },
            label = { Text("Alamat server") },
            placeholder = { Text("cctv.sekolah.sch.id") },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next),
            modifier = Modifier.fillMaxWidth().testTag("server"),
        )
        OutlinedTextField(
            email, { email = it },
            label = { Text("Email") },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email, imeAction = ImeAction.Next),
            modifier = Modifier.fillMaxWidth().testTag("email"),
        )
        OutlinedTextField(
            password, { password = it },
            label = { Text("Kata sandi") },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            visualTransformation = PasswordVisualTransformation(),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { submit() }),
            modifier = Modifier.fillMaxWidth().testTag("password"),
        )
        vm.message?.let { Text(it, color = Cctv.Bad) }
        Button(onClick = submit, enabled = !vm.busy, shape = RoundedCornerShape(14.dp), modifier = Modifier.fillMaxWidth().height(50.dp).testTag("login")) {
            Text(if (vm.busy) "Menghubungi server..." else "Masuk")
        }
    }
}
