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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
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
 * Live satu kamera. Sumber dicoba berurutan; yang tidak bisa diputar perangkat ini dilewati.
 * Di latar belakang pemutar dibuang, jadi STB ikut berhenti menyiarkan.
 */
@Composable
fun LivePlayer(urls: List<String>, headers: Map<String, String>, muted: Boolean, modifier: Modifier = Modifier) {
    val state by LocalLifecycleOwner.current.lifecycle.currentStateAsState()
    Box(modifier.background(Color.Black)) {
        if (state.isAtLeast(Lifecycle.State.STARTED)) Live(urls, headers, muted)
    }
}

@Composable
private fun Live(urls: List<String>, headers: Map<String, String>, muted: Boolean) {
    val context = LocalContext.current
    val player = remember(urls, headers) { cctvPlayer(context, headers) }
    var source by remember(player) { mutableIntStateOf(0) }
    var attempt by remember(player) { mutableIntStateOf(0) }
    var phase by remember(player) { mutableStateOf(Phase.Loading) }
    var broken by remember(player) { mutableStateOf(false) }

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
    LaunchedEffect(player, attempt) {
        if (phase != Phase.Failed) phase = Phase.Loading
        broken = false
        player.setMediaItem(MediaItem.fromUri(urls[source]))
        player.prepare()
        player.play()
        var last = -1L
        var stalled = 0
        // Galat, atau gambar tidak bergerak: 20 detik saat menyambung, 10 detik saat sudah jalan.
        while (!broken && stalled < if (phase == Phase.Playing) 10 else 20) {
            delay(1000)
            val position = player.currentPosition
            if (player.isPlaying && position != last) {
                stalled = 0
                phase = Phase.Playing
            } else {
                stalled++
            }
            last = position
        }
        player.stop()
        source = (source + 1) % urls.size
        if (source == 0) {
            phase = Phase.Failed
            delay(5000)
        } else {
            phase = Phase.Loading
        }
        attempt++
    }

    Box(Modifier.fillMaxSize().testTag(phase.tag), contentAlignment = Alignment.Center) {
        VideoSurface(player, controls = false, Modifier.fillMaxSize())
        if (phase.text.isNotEmpty()) BasicText(phase.text, style = TextStyle(color = Cctv.Dim))
    }
}
