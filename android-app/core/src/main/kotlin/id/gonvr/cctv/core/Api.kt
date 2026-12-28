package id.gonvr.cctv.core

import java.io.IOException
import java.io.OutputStream
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

/** Galat yang pesannya boleh langsung ditampilkan. */
open class ApiException(val status: Int, message: String) : IOException(message)

/** Sesi habis atau dicabut: aplikasi kembali ke layar masuk. */
class Unauthorized : ApiException(401, "Sesi berakhir. Masuk lagi.")

/** Alamat server yang diketik pemakai, dirapikan. null bila tidak bisa dipakai. */
fun serverUrl(input: String, allowPlainHttp: Boolean): HttpUrl? {
    val text = input.trim().trimEnd('/')
    if (text.isEmpty()) return null
    val url = (if ("://" in text) text else "https://$text").toHttpUrlOrNull() ?: return null
    return if (url.isHttps || allowPlainHttp) url else null
}

class Api(val base: HttpUrl, var token: String? = null, client: OkHttpClient = OkHttpClient()) {
    private val json = Json { ignoreUnknownKeys = true }
    private val http = client.newBuilder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(2, TimeUnit.MINUTES) // klip disusun dulu di server
        .followSslRedirects(false)
        .build()

    @Serializable private data class Login(val email: String, val password: String, val client: String, val device_name: String)
    @Serializable private data class Token(val token: String)
    @Serializable private data class Device(val device_name: String)
    @Serializable private data class DeviceCode(val device_code: String)
    @Serializable private data class Problem(val error: String = "")

    suspend fun login(email: String, password: String, deviceName: String): String {
        val body = json.encodeToString(Login(email, password, "mobile", deviceName))
        val request = request("api/auth/login").post(body.toRequestBody("application/json".toMediaType())).build()
        val reply = run(request) { response ->
            when (response.code) {
                401 -> throw ApiException(401, "Email atau kata sandi salah.")
                429 -> throw ApiException(429, "Terlalu banyak percobaan. Coba lagi 15 menit lagi.")
            }
            check(response)
            json.decodeFromString<Token>(response.body!!.string())
        }
        token = reply.token
        return reply.token
    }

    /** Pemasangan TV: kode pendek diketik orang di halaman /pair, tanpa mengetik sandi di TV. */
    suspend fun startPairing(deviceName: String): Pairing {
        val body = json.encodeToString(Device(deviceName))
        val request = request("api/auth/device").post(body.toRequestBody("application/json".toMediaType())).build()
        return run(request) {
            if (it.code == 429) throw ApiException(429, "Terlalu banyak permintaan kode. Coba lagi nanti.")
            check(it)
            json.decodeFromString<Pairing>(it.body!!.string())
        }
    }

    /** null selagi belum disetujui; [ApiException] bila kodenya sudah tidak berlaku. */
    suspend fun pollPairing(deviceCode: String): String? {
        val body = json.encodeToString(DeviceCode(deviceCode))
        val request = request("api/auth/device/token").post(body.toRequestBody("application/json".toMediaType())).build()
        return run(request) {
            when (it.code) {
                202 -> null
                404 -> throw ApiException(404, "Kode sudah tidak berlaku.")
                else -> {
                    check(it)
                    json.decodeFromString<Token>(it.body!!.string()).token
                }
            }
        }.also { if (it != null) token = it }
    }

    suspend fun logout() {
        val request = request("api/auth/logout").post("".toRequestBody()).build()
        run(request) { check(it) }
        token = null
    }

    suspend fun me(): Me = get("api/me")
    suspend fun workspaces(): List<Workspace> = get("api/workspaces")
    suspend fun cameras(workspace: Long): List<Camera> = get("api/workspaces/$workspace/cameras")

    /** Semua kamera aktif yang boleh dilihat, urut gedung lalu nama. */
    suspend fun sites(): List<Site> = workspaces().flatMap { w -> cameras(w.id).filter { it.isActive }.map { Site(w, it) } }

    suspend fun groups(): List<Group> = get("api/groups")

    suspend fun recordings(camera: Long, from: Instant, to: Instant): List<Recording> =
        get("api/cameras/$camera/recordings", "from" to from.toString(), "to" to to.toString())

    suspend fun recordingDays(camera: Long): RecordingDays = get("api/cameras/$camera/recording-days")

    fun streamUrl(recording: Long): String = url("api/recordings/$recording/stream").toString()
    fun downloadPath(recording: Long): String = "api/recordings/$recording/download"

    suspend fun snapshot(camera: Long): ByteArray? = run(request("api/cameras/$camera/snapshot").build()) {
        if (it.code == 404) null else { check(it); it.body!!.bytes() }
    }

    /** Menyimpan unduhan ke out. Mengembalikan detik rekaman yang kosong di dalam klip. */
    suspend fun download(path: String, out: OutputStream, query: List<Pair<String, String>> = emptyList()): Int =
        run(request(path, *query.toTypedArray()).build()) {
            check(it)
            it.body!!.byteStream().copyTo(out)
            it.header("X-Clip-Gap-Seconds")?.toIntOrNull() ?: 0
        }

    suspend fun clip(camera: Long, start: Instant, seconds: Int, out: OutputStream): Int =
        download("api/cameras/$camera/clip", out, listOf("start" to start.toString(), "duration" to seconds.toString()))

    /** WebRTC: kirim tawaran pemutar, terima jawaban server. Server menunggu kameranya menyala dulu. */
    suspend fun whep(url: String, offer: String): String {
        // Isi dikirim sebagai byte: untuk String, OkHttp menambah charset yang ditolak MediaMTX.
        val builder = Request.Builder().url(url).post(offer.toByteArray().toRequestBody("application/sdp".toMediaType()))
        for ((name, value) in headers()) builder.header(name, value)
        return run(builder.build()) {
            check(it)
            it.body!!.string()
        }
    }

    /** Kepala yang juga dipakai pemutar video. */
    fun headers(): Map<String, String> = token?.let { mapOf("Authorization" to "Bearer $it") } ?: emptyMap()

    private fun url(path: String, vararg query: Pair<String, String>): HttpUrl {
        val builder = base.newBuilder().addPathSegments(path)
        for ((name, value) in query) builder.addQueryParameter(name, value)
        return builder.build()
    }

    private fun request(path: String, vararg query: Pair<String, String>): Request.Builder {
        val builder = Request.Builder().url(url(path, *query))
        for ((name, value) in headers()) builder.header(name, value)
        return builder
    }

    private suspend inline fun <reified T> get(path: String, vararg query: Pair<String, String>): T =
        run(request(path, *query).build()) {
            check(it)
            json.decodeFromString<T>(it.body!!.string())
        }

    private suspend fun <T> run(request: Request, read: (Response) -> T): T = withContext(Dispatchers.IO) {
        try {
            http.newCall(request).execute().use(read)
        } catch (e: ApiException) {
            throw e
        } catch (e: IOException) {
            throw ApiException(0, "Server tidak bisa dihubungi.")
        } catch (e: IllegalArgumentException) { // balasan bukan dari server CCTV
            throw ApiException(0, "Alamat itu bukan server NETRA.")
        }
    }

    private fun check(response: Response) {
        if (response.isSuccessful) return
        if (response.code == 401) throw Unauthorized()
        val kind = runCatching { json.decodeFromString<Problem>(response.peekBody(4096).string()).error }.getOrDefault("")
        throw ApiException(
            response.code,
            when (kind) {
                "forbidden" -> "Anda tidak berhak melakukan ini."
                "no_recording" -> "Tidak ada rekaman pada jam itu."
                "clip_busy" -> "Server sedang menyusun klip lain. Coba sebentar lagi."
                "not_found" -> "Data tidak ditemukan."
                else -> "Server bermasalah (${response.code})."
            },
        )
    }
}
