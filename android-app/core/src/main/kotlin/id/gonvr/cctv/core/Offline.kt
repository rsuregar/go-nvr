package id.gonvr.cctv.core

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.vector.rememberVectorPainter
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

val Gone = Color(0xFF7A3530) // bagian tanpa rekaman dan bingkai kamera mati

/** Satu baris teks di panel kamera mati. */
data class Line(val text: String, val size: Int = 14, val color: Color = Cctv.Dim, val bold: Boolean = false)

/** Isi kotak untuk kamera yang tidak merekam: ikon dan keterangan, menutup pemutar yang masih mencoba. */
@Composable
fun CameraOff(lines: List<Line>, modifier: Modifier = Modifier, icon: Dp = 44.dp) {
    Column(
        modifier.fillMaxSize().background(Color(0xFF0B0D10)).padding(6.dp).testTag("camera-off"),
        Arrangement.spacedBy(3.dp, Alignment.CenterVertically),
        Alignment.CenterHorizontally,
    ) {
        if (icon > 0.dp) {
            Image(rememberVectorPainter(Icons.CameraOff), contentDescription = null, Modifier.size(icon), colorFilter = ColorFilter.tint(Cctv.Bad))
        }
        for (line in lines) {
            BasicText(
                line.text,
                style = TextStyle(line.color, line.size.sp, if (line.bold) FontWeight.Bold else FontWeight.Normal, textAlign = TextAlign.Center),
            )
        }
    }
}

/** Kotak kisi: bingkai merah, nama, dan sejak kapan. Di kotak pendek hanya nama dan keadaannya. */
@Composable
fun CameraOffTile(name: String, since: String, modifier: Modifier = Modifier, icon: Dp = 26.dp) {
    BoxWithConstraints(modifier.fillMaxSize().border(1.dp, Gone, RoundedCornerShape(2.dp)).padding(1.dp)) {
        val short = maxHeight < 100.dp
        val lines = listOf(Line(name, 12, Cctv.Text, bold = true), Line("Tidak merekam", 11, Cctv.Bad))
        CameraOff(if (short) lines else lines + Line(since, 11), icon = if (short) 0.dp else icon)
    }
}
