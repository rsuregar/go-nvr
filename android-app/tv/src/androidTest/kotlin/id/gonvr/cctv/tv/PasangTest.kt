package id.gonvr.cctv.tv

import android.os.ParcelFileDescriptor
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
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
        app.waitUntil(seconds * 1000L) { app.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty() }
    }

    private fun shot(name: String) {
        Thread.sleep(1500)
        val dir = File(instrumentation.targetContext.getExternalFilesDir(null), "shots").apply { mkdirs() }
        File(dir, "$name.png").outputStream().use {
            // screencap, bukan takeScreenshot(): yang itu mengembalikan null di emulator tanpa GPU.
            ParcelFileDescriptor.AutoCloseInputStream(instrumentation.uiAutomation.executeShellCommand("screencap -p"))
                .use { png -> png.copyTo(it) }
        }
    }

    @Test fun pasangLiveRekaman() {
        app.onNodeWithTag("server").performTextClearance()
        app.onNodeWithTag("server").performTextInput(arg("server"))
        app.onNodeWithTag("connect").performClick()
        await("user-code")
        shot("tv-1-kode")
        val code = app.onNodeWithTag("user-code").fetchSemanticsNode().config[SemanticsProperties.Text].first().text
        approve(code)

        await("camera-gerbang")
        await("live-playing", 90)
        shot("tv-2-pantau")
        app.onNodeWithTag("camera-gerbang").performClick()
        await("live-playing", 90)
        shot("tv-3-penuh")
        app.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }

        await("recordings")
        app.onNodeWithTag("recordings").performClick()
        await("rec-video")
        Thread.sleep(8000)
        shot("tv-4-rekaman")
    }
}
