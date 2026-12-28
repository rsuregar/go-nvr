package id.gonvr.cctv

import android.os.ParcelFileDescriptor
import android.view.View
import android.view.ViewGroup
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import kotlin.math.abs
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/** Alur utama terhadap server uji: masuk, live, rekaman. Argumen: server, email, password. */
@RunWith(AndroidJUnit4::class)
class AlurTest {
    @get:Rule val app = createAndroidComposeRule<MainActivity>()

    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val args = InstrumentationRegistry.getArguments()
    private fun arg(name: String) = requireNotNull(args.getString(name)) { "argumen $name wajib" }

    private fun await(matcher: SemanticsMatcher, seconds: Int = 60) {
        app.waitUntil(seconds * 1000L) { app.onAllNodes(matcher, useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty() }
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

    private fun renderers(view: View): List<View> = when {
        view.javaClass.name == "org.webrtc.SurfaceViewRenderer" -> listOf(view)
        view is ViewGroup -> (0 until view.childCount).flatMap { renderers(view.getChildAt(it)) }
        else -> emptyList()
    }

    /** Video WebRTC tidak boleh terpotong: bidang gambarnya sebentuk dengan videonya, juga di kotak jangkung. */
    private fun assertWholePicture(cameras: Int) {
        var shapes = emptyList<Float>()
        // Ditunggu: kamera H.265 bisa tersambung belakangan dari kamera lain di kisi yang sama.
        runCatching {
            app.waitUntil(90_000) {
                app.activityRule.scenario.onActivity { activity ->
                    shapes = renderers(activity.window.decorView).filter { it.height > 0 }.map { it.width.toFloat() / it.height }
                }
                // Kamera palsu 640x360 (16:9).
                shapes.count { abs(it - 16f / 9f) < 0.05f } >= cameras
            }
        }.onFailure { throw AssertionError("bentuk bidang video: $shapes", it) }
    }

    @Test fun masukLiveRekaman() {
        app.onNodeWithTag("server").performTextClearance()
        app.onNodeWithTag("server").performTextInput(arg("server"))
        app.onNodeWithTag("email").performTextInput(arg("email"))
        app.onNodeWithTag("password").performTextInput(arg("password"))
        shot("1-masuk")
        app.onNodeWithTag("login").performClick()

        await(hasTestTag("camera-gerbang"))
        shot("2-daftar")

        // H.264 lalu H.265: keduanya harus sampai menampilkan gambar (H.265 boleh lewat _h264).
        for (code in listOf("gerbang", "parkir")) {
            app.onNodeWithTag("camera-$code").performClick()
            await(hasTestTag("live-playing"), 90)
            shot("3-live-$code")
            app.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }
            await(hasTestTag("camera-gerbang"))
        }

        // Layar penuh, lalu kembali dua kali ke beranda.
        app.onNodeWithTag("camera-gerbang").performClick()
        app.onNodeWithTag("full").performClick()
        await(hasTestTag("live-playing"), 90)
        shot("3-live-penuh")
        repeat(2) { app.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }; app.waitForIdle() }
        await(hasTestTag("camera-gerbang"))

        // Kelompok "Parkiran" (dibuat skrip uji): satu kamera tiap gedung.
        app.onNodeWithText("Parkiran").performClick()
        await(hasTestTag("camera-lobi"))
        app.onNodeWithTag("camera-gerbang").assertDoesNotExist()
        shot("2-kelompok")

        // Kamera gedung-2 tidak punya STB di sini: halaman kameranya menjelaskan apa yang dicek.
        app.onNodeWithTag("camera-lobi").performClick()
        await(hasTestTag("camera-off"))
        await(hasText("Yang perlu dicek"))
        shot("2-kamera-mati")
        app.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }
        await(hasTestTag("camera-lobi"))
        app.onNodeWithText("Semua").performClick()
        await(hasTestTag("camera-gerbang"))

        app.onNodeWithTag("multi").performClick()
        app.onNodeWithTag("layout-4").performClick()
        await(hasTestTag("live-playing"), 90)
        shot("4-kisi")
        assertWholePicture(2)
        app.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }
        await(hasTestTag("nav-rekaman"))

        app.onNodeWithTag("nav-rekaman").performClick()
        await(hasTestTag("hour-0"), 120)
        await(
            SemanticsMatcher("jam putar tampil") { node ->
                node.config.getOrElseNullable(SemanticsProperties.TestTag) { null } == "rec-clock" &&
                    node.config.getOrElseNullable(SemanticsProperties.Text) { null }?.none { it.text.startsWith("--") } == true
            },
        )
        shot("5-rekaman")

        // Kalender: hari ini bertanda ada rekaman, dan memilihnya menutup kalender.
        app.onNodeWithTag("pick-date").performClick()
        val recorded = hasContentDescription(", ada rekaman", substring = true)
        await(recorded)
        shot("5-kalender")
        app.onNode(recorded).performClick()
        await(hasTestTag("hour-0"), 120)

        app.onNodeWithTag("nav-akun").performClick()
        shot("6-akun")
        app.onNodeWithTag("logout").performClick()
        await(hasTestTag("login"))
    }
}
