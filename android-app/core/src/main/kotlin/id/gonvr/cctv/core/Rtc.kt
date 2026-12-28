package id.gonvr.cctv.core

import android.content.Context
import android.media.AudioAttributes
import android.view.Gravity
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.FrameLayout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import java.util.concurrent.atomic.AtomicLong
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlin.coroutines.suspendCoroutine
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeoutOrNull
import org.webrtc.AudioTrack
import org.webrtc.DataChannel
import org.webrtc.DefaultVideoDecoderFactory
import org.webrtc.EglBase
import org.webrtc.IceCandidate
import org.webrtc.MediaConstraints
import org.webrtc.MediaStream
import org.webrtc.MediaStreamTrack
import org.webrtc.PeerConnection
import org.webrtc.PeerConnectionFactory
import org.webrtc.RendererCommon
import org.webrtc.RtpReceiver
import org.webrtc.RtpTransceiver
import org.webrtc.SdpObserver
import org.webrtc.SessionDescription
import org.webrtc.SurfaceViewRenderer
import org.webrtc.VideoSink
import org.webrtc.VideoTrack
import org.webrtc.audio.JavaAudioDeviceModule

/** Satu pabrik WebRTC untuk seluruh aplikasi: pustaka aslinya dimuat saat pertama kali menonton. */
private object Rtc {
    val egl: EglBase by lazy { EglBase.create() }
    private var made: PeerConnectionFactory? = null

    fun factory(context: Context): PeerConnectionFactory = made ?: run {
        val app = context.applicationContext
        PeerConnectionFactory.initialize(PeerConnectionFactory.InitializationOptions.builder(app).createInitializationOptions())
        // Suara kamera diperlakukan sebagai media, bukan telepon: tombol volume TV yang mengaturnya.
        val audio = JavaAudioDeviceModule.builder(app)
            .setAudioAttributes(
                AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MOVIE).build(),
            )
            .createAudioDeviceModule()
        PeerConnectionFactory.builder()
            .setVideoDecoderFactory(DefaultVideoDecoderFactory(egl.eglBaseContext))
            .setAudioDeviceModule(audio)
            .createPeerConnectionFactory()
            .also { made = it }
    }
}

/** Satu sambungan WHEP ke server. Gambarnya datang langsung dari server lewat UDP. */
private class RtcSession(factory: PeerConnectionFactory, private val screen: VideoSink) {
    @Volatile var broken = false
        private set
    private val count = AtomicLong()
    private val gathered = CompletableDeferred<Unit>()

    @Volatile private var audio: AudioTrack? = null

    @Volatile var muted = true
        set(value) {
            field = value
            audio?.setEnabled(!value)
        }

    /** Jumlah gambar yang sudah sampai; null selagi belum ada. */
    val frames: Long? get() = count.get().takeIf { it > 0 }

    private val observer = object : PeerConnection.Observer {
        override fun onAddTrack(receiver: RtpReceiver, streams: Array<out MediaStream>) {
            when (val track = receiver.track()) {
                is VideoTrack -> track.addSink { frame ->
                    count.incrementAndGet()
                    screen.onFrame(frame)
                }
                is AudioTrack -> {
                    audio = track
                    track.setEnabled(!muted)
                }
            }
        }

        override fun onConnectionChange(state: PeerConnection.PeerConnectionState) {
            if (state == PeerConnection.PeerConnectionState.FAILED ||
                state == PeerConnection.PeerConnectionState.DISCONNECTED ||
                state == PeerConnection.PeerConnectionState.CLOSED
            ) {
                broken = true
            }
        }

        override fun onIceGatheringChange(state: PeerConnection.IceGatheringState) {
            if (state == PeerConnection.IceGatheringState.COMPLETE) gathered.complete(Unit)
        }

        override fun onSignalingChange(state: PeerConnection.SignalingState) {}
        override fun onIceConnectionChange(state: PeerConnection.IceConnectionState) {}
        override fun onIceConnectionReceivingChange(receiving: Boolean) {}
        override fun onIceCandidate(candidate: IceCandidate) {}
        override fun onIceCandidatesRemoved(candidates: Array<out IceCandidate>) {}
        override fun onAddStream(stream: MediaStream) {}
        override fun onRemoveStream(stream: MediaStream) {}
        override fun onDataChannel(channel: DataChannel) {}
        override fun onRenegotiationNeeded() {}
    }

    private val connection: PeerConnection = checkNotNull(
        factory.createPeerConnection(
            // STUN: perangkat dan server saling menyapa dari alamat luarnya, tanpa port masuk yang dibuka.
            PeerConnection.RTCConfiguration(listOf(PeerConnection.IceServer.builder("stun:stun.cloudflare.com:3478").createIceServer())),
            observer,
        ),
    )

    suspend fun connect(api: Api, url: String) {
        val receive = RtpTransceiver.RtpTransceiverInit(RtpTransceiver.RtpTransceiverDirection.RECV_ONLY)
        connection.addTransceiver(MediaStreamTrack.MediaType.MEDIA_TYPE_VIDEO, receive)
        connection.addTransceiver(MediaStreamTrack.MediaType.MEDIA_TYPE_AUDIO, receive)
        val offer = describe { connection.createOffer(it, MediaConstraints()) }
        describe { connection.setLocalDescription(it, offer) }
        // MediaMTX tidak memakai trickle ICE di sini: tunggu kandidat terkumpul, sebentar saja.
        withTimeoutOrNull(1000) { gathered.await() }
        val answer = SessionDescription(SessionDescription.Type.ANSWER, api.whep(url, connection.localDescription.description))
        describe { connection.setRemoteDescription(it, answer) }
    }

    fun close() = connection.dispose()

    /** Menjadikan panggilan balik SDP sebagai fungsi tunggu. Hasil "set" tidak membawa deskripsi. */
    private suspend fun describe(call: (SdpObserver) -> Unit): SessionDescription = suspendCoroutine { waiting ->
        call(object : SdpObserver {
            override fun onCreateSuccess(description: SessionDescription) = waiting.resume(description)
            override fun onSetSuccess() = waiting.resume(SessionDescription(SessionDescription.Type.OFFER, ""))
            override fun onCreateFailure(error: String) = waiting.resumeWithException(IllegalStateException(error))
            override fun onSetFailure(error: String) = waiting.resumeWithException(IllegalStateException(error))
        })
    }
}

/** Live satu kamera lewat WebRTC: gambar terlambat kurang dari satu detik. */
@Composable
internal fun RtcVideo(
    api: Api,
    url: String,
    muted: Boolean,
    onPlaying: () -> Unit,
    onEnd: suspend (played: Boolean) -> Unit,
) {
    val context = LocalContext.current
    val factory = remember { Rtc.factory(context) }
    val screen = remember {
        SurfaceViewRenderer(context).apply {
            init(Rtc.egl.eglBaseContext, null)
            setScalingType(RendererCommon.ScalingType.SCALE_ASPECT_FIT)
            keepScreenOn = true
        }
    }
    var session by remember { mutableStateOf<RtcSession?>(null) }

    DisposableEffect(screen) { onDispose { screen.release() } }
    LaunchedEffect(session, muted) { session?.muted = muted }
    LaunchedEffect(Unit) {
        val stall = Stall()
        val connection = RtcSession(factory, screen)
        try {
            session = connection
            connection.connect(api, url)
            while (!connection.broken) {
                delay(1000)
                val gaveUp = stall.tick(connection.frames)
                if (stall.played) onPlaying()
                if (gaveUp) break
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // Sumber ini tidak bisa dipakai (ditolak server atau tawaran gagal): coba berikutnya.
        } finally {
            session = null
            connection.close()
        }
        onEnd(stall.played)
    }
    AndroidView(
        modifier = Modifier.fillMaxSize(),
        factory = {
            // Dalam bingkai, pemutar mengukur diri mengikuti bentuk video; dipaksa sebesar kotaknya, ia memotong.
            FrameLayout(it).apply { addView(screen, FrameLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT, Gravity.CENTER)) }
        },
    )
}
