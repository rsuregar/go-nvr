package id.gonvr.cctv.tv

import android.os.ParcelFileDescriptor
import android.view.KeyEvent
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/** Pasang TV dengan kode, disetujui dari "komputer" (tes ini sendiri), lalu live dan rekaman. */
@RunWith(AndroidJUnit4::class)
class PasangTest {
    @get:Rule val app = createAndroidComposeRule<MainActivity>()

    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val args = InstrumentationRegistry.getArguments()
    private fun arg(name: String) = requireNotNull(args.getString(name)) { "argumen $name wajib" }
    private val http = OkHttpClient()

    private fun post(path: String, body: JSONObject, token: String? = null): Pair<Int, String> {
        val request = Request.Builder().url("${arg("server")}$path")
            .post(body.toString().toRequestBody("application/json".toMediaType()))
        token?.let { request.header("Authorization", "Bearer $it") }
        return http.newCall(request.build()).execute().use { it.code to it.body!!.string() }
    }

    private fun approve(code: String) {
        val login = JSONObject()
            .put("email", arg("email")).put("password", arg("password"))
            .put("client", "mobile").put("device_name", "tes")
        val token = JSONObject(post("/api/auth/login", login).second).getString("token")
        assertEquals(204, post("/api/auth/device/approve", JSONObject().put("user_code", code), token).first)
    }

    private fun await(tag: String, seconds: Int = 60) {
        app.waitUntil(seconds * 1000L) { app.onAllNodes(hasTestTag(tag), useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty() }
    }

    private fun shot(name: String) {
        // Gambar dari server dimuat di thread latar; layar tes baru digambar ulang saat ditunggu.
        Thread.sleep(1500)
        app.waitForIdle()
        Thread.sleep(500)
        val dir = File(instrumentation.targetContext.getExternalFilesDir(null), "shots").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use {
            // screencap, bukan takeScreenshot(): yang itu mengembalikan null di emulator tanpa GPU.
            ParcelFileDescriptor.AutoCloseInputStream(instrumentation.uiAutomation.executeShellCommand("screencap -p"))
                .use { png -> png.copyTo(it) }
        }
    }

    /** Tombol TV tidak menanggapi sentuhan, jadi yang dipanggil aksinya. */
    private fun press(tag: String) {
        app.onNodeWithTag(tag).performSemanticsAction(SemanticsActions.OnClick)
    }

    /** Tombol remote sungguhan: membuktikan fokus ada di tempat yang benar. */
    private fun remote(key: Int) {
        app.waitForIdle()
        instrumentation.sendKeyDownUpSync(key)
    }

    @Test fun pasangLiveRekaman() {
        app.onNodeWithTag("server").performTextClearance()
        app.onNodeWithTag("server").performTextInput(arg("server"))
        press("connect")
        await("user-code")
        shot("tv-1-kode")
        val code = app.onNodeWithTag("user-code").fetchSemanticsNode().config[SemanticsProperties.Text].first().text
        approve(code)

        await("camera-gerbang")
        await("live-playing", 90)
        shot("tv-2-pantau")

        // OK pada remote membuka kamera yang difokus; Kembali menutupnya.
        remote(KeyEvent.KEYCODE_DPAD_CENTER)
        await("solo")
        await("live-playing", 90)
        shot("tv-3-penuh")
        remote(KeyEvent.KEYCODE_BACK)
        await("camera-gerbang")

        // Kamera gedung-2 tidak punya STB di sini: di kotak besar dijelaskan apa yang dicek.
        app.onNodeWithText("gedung-2").performSemanticsAction(SemanticsActions.OnClick)
        await("camera-off")
        shot("tv-2-mati")
        app.onNodeWithText("Semua").performSemanticsAction(SemanticsActions.OnClick)
        await("camera-gerbang")

        // Tombol Menu: ke multikamera.
        remote(KeyEvent.KEYCODE_MENU)
        await("grid-bar")
        await("live-playing", 90)
        shot("tv-4-multi")

        // Kelompok "Parkiran" (dibuat skrip uji): satu kamera tiap gedung.
        app.onNodeWithText("Parkiran").performSemanticsAction(SemanticsActions.OnClick)
        await("camera-lobi")
        app.onNodeWithTag("camera-gerbang").assertDoesNotExist()
        shot("tv-4-kelompok")

        press("account")
        shot("tv-5-akun")

        press("recordings")
        await("rec-video")
        // Jam berjalan berarti rekaman benar-benar diputar.
        app.waitUntil(120_000) {
            app.onAllNodes(hasTestTag("rec-clock"), useUnmergedTree = true).fetchSemanticsNodes().any { node ->
                node.config.getOrElseNullable(SemanticsProperties.Text) { null }?.none { it.text.startsWith("--") } == true
            }
        }
        shot("tv-6-rekaman")

        press("pick-date")
        app.waitUntil(30_000) {
            app.onAllNodes(hasContentDescription(", ada rekaman", substring = true), useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
        }
        shot("tv-7-kalender")
        // Kembali pada remote menutup kalender, bukan halaman rekamannya.
        remote(KeyEvent.KEYCODE_BACK)
        await("rec-video")
        app.onNode(hasContentDescription(", ada rekaman", substring = true)).assertDoesNotExist()
    }
}
