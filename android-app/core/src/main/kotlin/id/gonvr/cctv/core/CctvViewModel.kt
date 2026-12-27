package id.gonvr.cctv.core

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Keadaan masuk dan daftar kamera, dipakai aplikasi HP dan TV. */
class CctvViewModel(app: Application) : AndroidViewModel(app) {
    val store = SessionStore(app)

    var api by mutableStateOf<Api?>(null)
        private set
    var me by mutableStateOf<Me?>(null)
        private set
    var sites by mutableStateOf<List<Site>>(emptyList())
        private set
    var groups by mutableStateOf<List<Group>>(emptyList())
        private set
    var message by mutableStateOf<String?>(null)
    var busy by mutableStateOf(false)
        private set
    var idleMinutes by mutableIntStateOf(store.idleMinutes)
        private set

    init {
        val url = serverUrl(store.server, allowPlainHttp = true)
        val token = store.token
        if (url != null && token != null) {
            api = Api(url, token)
            refresh()
        }
    }

    fun login(server: String, email: String, password: String, allowPlainHttp: Boolean, deviceName: String) {
        val url = serverUrl(server, allowPlainHttp)
        if (url == null) {
            message = "Alamat server tidak benar."
            return
        }
        if (busy) return
        busy = true
        message = null
        viewModelScope.launch {
            try {
                val next = Api(url)
                next.login(email.trim(), password, deviceName)
                signedIn(next)
            } catch (e: ApiException) {
                message = e.message
            } finally {
                busy = false
            }
        }
    }

    fun signedIn(next: Api) {
        store.server = next.base.toString()
        store.token = next.token
        api = next
        refresh()
    }

    fun refresh() = act {
        me = it.me()
        sites = it.sites()
        groups = it.groups()
    }

    fun logout() {
        val old = api ?: return
        clear(null)
        viewModelScope.launch { runCatching { old.logout() } }
    }

    fun changeIdle(minutes: Int) {
        store.idleMinutes = minutes
        idleMinutes = minutes
    }

    /**
     * Menjalankan permintaan; sesi yang habis mengembalikan ke layar masuk. Selalu kembali di thread
     * utama: pemanggilnya menyentuh pemutar video, dan dispatcher tes Compose tidak menjamin itu.
     */
    suspend fun <T> call(block: suspend (Api) -> T): T? = withContext(Dispatchers.Main.immediate) {
        val current = api ?: return@withContext null
        try {
            block(current)
        } catch (e: Unauthorized) {
            if (api === current) clear(e.message)
            null
        } catch (e: java.io.IOException) {
            message = e.message
            null
        }
    }

    fun act(block: suspend (Api) -> Unit) {
        viewModelScope.launch { call(block) }
    }

    private fun clear(reason: String?) {
        store.token = null
        api = null
        me = null
        sites = emptyList()
        groups = emptyList()
        message = reason
    }
}
