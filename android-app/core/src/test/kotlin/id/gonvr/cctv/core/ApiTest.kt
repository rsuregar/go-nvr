package id.gonvr.cctv.core

import java.io.ByteArrayOutputStream
import java.time.Instant
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Test

class ApiTest {
    private val server = MockWebServer()
    private lateinit var api: Api

    @Before fun start() {
        server.start()
        api = Api(serverUrl(server.url("/").toString(), allowPlainHttp = true)!!)
    }

    @After fun stop() = server.shutdown()

    private fun reply(body: String, code: Int = 200) = server.enqueue(MockResponse().setResponseCode(code).setBody(body))

    @Test fun serverAddress() {
        assertEquals("https://cctv.contoh.id/", serverUrl(" cctv.contoh.id/ ", false).toString())
        assertNull(serverUrl("http://cctv.contoh.id", false))
        assertNull(serverUrl("", false))
        assertNull(serverUrl("https://ada spasi", false))
    }

    @Test fun loginKeepsTokenForLaterRequests() = runBlocking {
        reply("""{"token":"abc"}""")
        reply("""{"name":"A","email":"a@x.id","is_super_admin":false}""")
        assertEquals("abc", api.login("a@x.id", "rahasia", "HP"))
        assertEquals("A", api.me().name)
        assertEquals("""{"email":"a@x.id","password":"rahasia","client":"mobile","device_name":"HP"}""", server.takeRequest().body.readUtf8())
        assertEquals("Bearer abc", server.takeRequest().getHeader("Authorization"))
    }

    @Test fun recordingDaysAndStatusAreRead() = runBlocking {
        reply("""{"days":["2026-12-25","2026-12-27"],"retention_days":30}""")
        val days = api.recordingDays(7)
        assertEquals("/api/cameras/7/recording-days", server.takeRequest().path)
        assertEquals(listOf("2026-12-25", "2026-12-27"), days.days)
        assertEquals(30, days.retentionDays)

        reply("""[{"id":1,"slug":"smp","name":"SMP","timezone":"Asia/Jakarta","can_manage":true,
            "node":{"online":false,"last_seen_at":"2026-12-27T04:02:00Z","disk_free":1}}]""")
        val ws = api.workspaces().single()
        assertEquals(true, ws.canManage)
        assertEquals(false, ws.node?.online)
        reply("""[{"id":7,"code":"lobi","name":"Lobi","last_recording_at":"2026-12-27T04:02:00Z"}]""")
        assertEquals("2026-12-27T04:02:00Z", api.cameras(1).single().lastRecordingAt)
    }

    @Test fun errorsAreReadable() {
        reply("""{"error":"invalid_login"}""", 401)
        val wrong = assertThrows(ApiException::class.java) { runBlocking { api.login("a", "b", "HP") } }
        assertEquals("Email atau kata sandi salah.", wrong.message)
        reply("{}", 401)
        assertThrows(Unauthorized::class.java) { runBlocking { api.me() } }
        reply("<html>halaman lain</html>")
        val other = assertThrows(ApiException::class.java) { runBlocking { api.me() } }
        assertEquals("Alamat itu bukan server NETRA.", other.message)
    }

    @Test fun pairing() = runBlocking {
        reply("""{"device_code":"rahasia","user_code":"ABCD-EFGH","expires_in":600,"interval":5}""")
        reply("{}", 202)
        reply("""{"token":"tv-token"}""")
        reply("{}", 404)
        val code = api.startPairing("TV")
        assertEquals("ABCD-EFGH", code.userCode)
        assertNull(api.pollPairing(code.deviceCode))
        assertEquals("tv-token", api.pollPairing(code.deviceCode))
        assertEquals("tv-token", api.token)
        val gone = assertThrows(ApiException::class.java) { runBlocking { api.pollPairing(code.deviceCode) } }
        assertEquals("Kode sudah tidak berlaku.", gone.message)
    }

    @Test fun sitesSkipInactiveCameras() = runBlocking {
        reply("""[{"id":1,"slug":"g1","name":"SD","timezone":"Asia/Jakarta"}]""")
        reply("""[{"id":5,"code":"a","name":"Gerbang","is_active":true},{"id":6,"code":"b","name":"Lama","is_active":false}]""")
        val sites = api.sites()
        assertEquals(listOf("SD - Gerbang"), sites.map { it.title })
        assertEquals(
            listOf("webrtc/g1/a/whep", "live/g1/a/index.m3u8", "webrtc/g1/a_h264/whep", "live/g1/a_h264/index.m3u8"),
            liveSources(api, sites[0]).map { it.url.removePrefix(server.url("/").toString()) },
        )
        assertEquals(listOf(true, false, true, false), liveSources(api, sites[0]).map { it.webrtc })
    }

    @Test fun whepSendsOfferAndReturnsAnswer() = runBlocking {
        api.token = "abc"
        reply("v=0 jawaban", 201)
        assertEquals("v=0 jawaban", api.whep(server.url("webrtc/g1/a/whep").toString(), "v=0 tawaran"))
        val sent = server.takeRequest()
        assertEquals("POST", sent.method)
        assertEquals("/webrtc/g1/a/whep", sent.path)
        assertEquals("v=0 tawaran", sent.body.readUtf8())
        // MediaMTX menolak tipe isi yang diberi tambahan charset.
        assertEquals("application/sdp", sent.getHeader("Content-Type"))
        assertEquals("Bearer abc", sent.getHeader("Authorization"))
    }

    @Test fun whepFailures() {
        reply("{}", 503)
        val off = assertThrows(ApiException::class.java) { runBlocking { api.whep(server.url("x").toString(), "v=0") } }
        assertEquals(503, off.status)
        reply("{}", 401)
        assertThrows(Unauthorized::class.java) { runBlocking { api.whep(server.url("x").toString(), "v=0") } }
    }

    @Test fun groupsList() = runBlocking {
        reply("""[{"id":4,"name":"Parkir","camera_ids":[5,9]}]""")
        assertEquals(listOf(Group(4, "Parkir", listOf(5, 9))), api.groups())
        assertEquals("/api/groups", server.takeRequest().path)
    }

    @Test fun clipReportsGap() = runBlocking {
        server.enqueue(MockResponse().setBody("video").addHeader("X-Clip-Gap-Seconds", "12"))
        val out = ByteArrayOutputStream()
        assertEquals(12, api.clip(5, Instant.parse("2026-12-27T01:00:00Z"), 60, out))
        assertEquals("video", out.toString())
        assertEquals("/api/cameras/5/clip?start=2026-12-27T01%3A00%3A00Z&duration=60", server.takeRequest().path)
    }
}
