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
        assertEquals(listOf("live/g1/a/index.m3u8", "live/g1/a_h264/index.m3u8"),
            liveUrls(api, sites[0]).map { it.removePrefix(server.url("/").toString()) })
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
