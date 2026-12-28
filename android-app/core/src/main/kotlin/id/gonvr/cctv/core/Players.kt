package id.gonvr.cctv.core

import android.content.Context
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.currentStateAsState
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.PlayerView
import kotlinx.coroutines.delay

/** Pemutar yang menyertakan token di setiap permintaan videonya. */
@OptIn(UnstableApi::class)
fun cctvPlayer(context: Context, headers: Map<String, String>): ExoPlayer = ExoPlayer.Builder(context)
    .setMediaSourceFactory(DefaultMediaSourceFactory(DefaultHttpDataSource.Factory().setDefaultRequestProperties(headers)))
    .build()

/** Tampilan video. Kendali bawaan hanya untuk rekaman. */
@Composable
fun VideoSurface(player: Player, controls: Boolean, modifier: Modifier = Modifier) {
    AndroidView(
        modifier = modifier,
        factory = { PlayerView(it).apply { useController = controls; keepScreenOn = true } },
        update = { it.player = player },
    )
}

private enum class Phase(val tag: String, val text: String) {
    Loading("live-loading", "Menyambung..."),
    Playing("live-playing", ""),
    Failed("live-failed", "Kamera tidak bisa disambung. Mencoba lagi..."),
}

/**
 * Live satu kamera. Sumber dicoba berurutan: WebRTC (realtime) lebih dulu, lalu HLS yang telat
 * beberapa detik. Di latar belakang pemutar dibuang, jadi STB ikut berhenti menyiarkan.
 */
@Composable
fun LivePlayer(api: Api, site: Site, muted: Boolean, modifier: Modifier = Modifier, onPlaying: (Boolean) -> Unit = {}) {
    val state by LocalLifecycleOwner.current.lifecycle.currentStateAsState()
    val sources = remember(api, site.workspace.slug, site.camera.code) { liveSources(api, site) }
    Box(modifier.background(Color.Black)) {
        if (state.isAtLeast(Lifecycle.State.STARTED)) Live(api, sources, muted, onPlaying)
    }
}

@Composable
private fun Live(api: Api, sources: List<LiveSource>, muted: Boolean, onPlaying: (Boolean) -> Unit) {
    var index by remember(sources) { mutableIntStateOf(0) }
    var round by remember(sources) { mutableIntStateOf(0) } // tiap percobaan memakai pemutar baru
    var phase by remember(sources) { mutableStateOf(Phase.Loading) }

    val report by rememberUpdatedState(onPlaying)
    LaunchedEffect(phase) { report(phase == Phase.Playing) }
    DisposableEffect(Unit) { onDispose { report(false) } }

    Box(Modifier.fillMaxSize().testTag(phase.tag), contentAlignment = Alignment.Center) {
        key(sources, round) {
            val source = sources[index]
            val playing = { phase = Phase.Playing }
            val ended: suspend (Boolean) -> Unit = { played ->
                val next = afterSource(index, sources.size, played)
                if (next == null) phase = Phase.Failed else if (phase != Phase.Failed) phase = Phase.Loading
                if (played) delay(1000) else if (next == null) delay(5000)
                index = next ?: 0
                round++
            }
            if (source.webrtc) RtcVideo(api, source.url, muted, playing, ended)
            else HlsVideo(source.url, api.headers(), muted, playing, ended)
        }
        if (phase.text.isNotEmpty()) BasicText(phase.text, style = TextStyle(color = Cctv.Dim))
    }
}

@Composable
private fun HlsVideo(
    url: String,
    headers: Map<String, String>,
    muted: Boolean,
    onPlaying: () -> Unit,
    onEnd: suspend (played: Boolean) -> Unit,
) {
    val context = LocalContext.current
    val player = remember { cctvPlayer(context, headers) }
    var broken by remember { mutableStateOf(false) }

    DisposableEffect(player) {
        val listener = object : Player.Listener {
            override fun onPlayerError(error: PlaybackException) {
                broken = true
            }

            // Video yang tidak bisa didekode (misalnya H.265) tidak memicu galat: hanya suaranya yang jalan.
            override fun onTracksChanged(tracks: Tracks) {
                if (tracks.containsType(C.TRACK_TYPE_VIDEO) && !tracks.isTypeSupported(C.TRACK_TYPE_VIDEO)) broken = true
            }
        }
        player.addListener(listener)
        onDispose { player.release() }
    }
    LaunchedEffect(player, muted) { player.volume = if (muted) 0f else 1f }
    LaunchedEffect(player) {
        player.setMediaItem(MediaItem.fromUri(url))
        player.prepare()
        player.play()
        val stall = Stall()
        while (!broken) {
            delay(1000)
            val gaveUp = stall.tick(if (player.isPlaying) player.currentPosition else null)
            if (stall.played) onPlaying()
            if (gaveUp) break
        }
        player.stop()
        onEnd(stall.played)
    }
    VideoSurface(player, controls = false, Modifier.fillMaxSize())
}
