package id.gonvr.cctv.core

import android.graphics.BitmapFactory
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.Alignment
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import java.time.Instant
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/** Warna rancangan canvas yang disetujui pemilik; sama dengan web. */
object Cctv {
    val Background = Color(0xFF0F1216)
    val Panel = Color(0xFF171B21)
    val Raised = Color(0xFF232932)
    val Line = Color(0xFF2A313A)
    val Edge = Color(0xFF343D48)
    val Accent = Color(0xFF2F6BEF)
    val Link = Color(0xFF7FAAFF)
    val Text = Color(0xFFEEF1F4)
    val Soft = Color(0xFFC3CBD4)
    val Dim = Color(0xFF9AA5B1)
    val Good = Color(0xFF3BD49C)
    val Bad = Color(0xFFFF9A90)
    val Rec = Color(0xFFFF5C7A)
    val Live = Color(0xFFFF4D4D)
}

/**
 * Menghentikan isinya sesudah tidak ada sentuhan atau tombol remote selama waktu idle.
 * Isi benar-benar dibuang, jadi pemutar berhenti dan STB berhenti menyiarkan.
 */
@Composable
fun IdleGate(
    minutes: Int,
    modifier: Modifier = Modifier,
    stopped: @Composable (resume: () -> Unit) -> Unit,
    content: @Composable () -> Unit,
) {
    var touched by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var idle by remember { mutableStateOf(false) }
    LaunchedEffect(minutes) {
        while (true) {
            if (isIdle(touched, System.currentTimeMillis(), minutes)) idle = true
            delay(1000)
        }
    }
    val watched = modifier
        .pointerInput(Unit) {
            awaitPointerEventScope {
                while (true) {
                    awaitPointerEvent(PointerEventPass.Initial)
                    touched = System.currentTimeMillis()
                }
            }
        }
        .onPreviewKeyEvent {
            touched = System.currentTimeMillis()
            false
        }
    Box(watched) {
        if (idle) {
            stopped {
                touched = System.currentTimeMillis()
                idle = false
            }
        } else {
            content()
        }
    }
}

/** Gambar terakhir kamera. Kosong bila belum ada rekaman. */
@Composable
fun CameraImage(api: Api, camera: Long, modifier: Modifier = Modifier) {
    var image by remember(camera) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(api, camera) {
        image = withContext(Dispatchers.IO) {
            runCatching { api.snapshot(camera)?.let { BitmapFactory.decodeByteArray(it, 0, it.size)?.asImageBitmap() } }.getOrNull()
        }
    }
    Box(modifier.background(Color.Black)) {
        image?.let { Image(it, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.matchParentSize()) }
    }
}

/** Garis waktu satu hari: bagian terisi adalah rekaman. */
@Composable
fun Timeline(list: List<Recording>, from: Instant, to: Instant, at: Instant?, modifier: Modifier = Modifier, onPick: (Instant) -> Unit) {
    val whole = (to.toEpochMilli() - from.toEpochMilli()).toFloat()
    fun fraction(time: Instant) = ((time.toEpochMilli() - from.toEpochMilli()) / whole).coerceIn(0f, 1f)
    Canvas(
        modifier.fillMaxWidth().height(40.dp).background(Cctv.Panel).testTag("timeline")
            .pointerInput(from, list) {
                detectTapGestures { onPick(from.plusMillis((it.x / size.width * whole).toLong())) }
            },
    ) {
        for (r in list) {
            val start = Instant.parse(r.startedAt)
            val x = fraction(start) * size.width
            val width = (fraction(start.plusMillis(r.durationMs)) * size.width - x).coerceAtLeast(2f)
            drawRect(Cctv.Accent, Offset(x, size.height * 0.25f), Size(width, size.height * 0.5f))
        }
        if (at != null) drawRect(Cctv.Rec, Offset(fraction(at) * size.width - 1f, 0f), Size(3f, size.height))
    }
}

/** Logo NETRA: mata berlensa di ubin biru. */
@Composable
fun NetraTile(size: Dp, modifier: Modifier = Modifier) {
    Box(modifier.size(size).background(Cctv.Accent, RoundedCornerShape(size * 0.29f)), contentAlignment = Alignment.Center) {
        Image(painterResource(R.drawable.netra_mark), contentDescription = null, modifier = Modifier.size(size * 0.66f))
    }
}
