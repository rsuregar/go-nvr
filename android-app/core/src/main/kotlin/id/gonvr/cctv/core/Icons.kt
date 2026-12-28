package id.gonvr.cctv.core

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.unit.dp

/** Ikon garis 24x24 dengan jalur yang sama seperti di rancangan; warnanya mengikuti tint pemakainya. */
private fun icon(vararg paths: String, filled: Boolean = false): ImageVector {
    val builder = ImageVector.Builder(defaultWidth = 24.dp, defaultHeight = 24.dp, viewportWidth = 24f, viewportHeight = 24f)
    for (path in paths) {
        builder.addPath(
            PathParser().parsePathString(path).toNodes(),
            fill = if (filled) SolidColor(Color.White) else null,
            stroke = if (filled) null else SolidColor(Color.White),
            strokeLineWidth = 2f,
            strokeLineCap = StrokeCap.Round,
            strokeLineJoin = StrokeJoin.Round,
        )
    }
    return builder.build()
}

object Icons {
    val Camera = icon("M4 8h11v9H4z", "M15 11l5-3v9l-5-3z")
    val CameraOff = icon("M3 7h11v10H3z", "M14 11l7-4v10l-7-4", "M3 3l18 18")
    val Calendar = icon("M4 6h16v15H4z", "M4 10h16", "M8 3v5", "M16 3v5")
    val Records = icon("M12 4a8 8 0 1 0 0 16a8 8 0 1 0 0-16z", "M12 8v4l3 2")
    val Account = icon("M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8z", "M5 20c1-4 4-6 7-6s6 2 7 6")
    val Multi = icon("M4 4h7v7H4z", "M13 4h7v7h-7z", "M4 13h7v7H4z", "M13 13h7v7h-7z")
    val Rows = icon("M4 5h16v5H4z", "M4 14h16v5H4z")
    val Search = icon("M11 4.5a6.5 6.5 0 1 0 0 13a6.5 6.5 0 1 0 0-13z", "M16 16l4.5 4.5")
    val Warning = icon("M12 4l9 16H3z", "M12 10v4", "M12 17v.5")
    val Ok = icon("M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18z", "M8 12l3 3 5-6")
    val Play = icon("M7 4l13 8-13 8z", filled = true)
    val Pause = icon("M7 5h4v14H7z", "M13 5h4v14h-4z", filled = true)
    val Download = icon("M12 4v11", "M7 11l5 5 5-5", "M5 20h14")
    val SoundOn = icon("M4 9h4l5-4v14l-5-4H4z", "M16 8c2 2 2 6 0 8", "M19 5c4 4 4 10 0 14")
    val SoundOff = icon("M4 9h4l5-4v14l-5-4H4z", "M16 9l5 6", "M21 9l-5 6")
    val FullScreen = icon("M4 9V4h5", "M15 4h5v5", "M20 15v5h-5", "M9 20H4v-5")
    val Back = icon("M15 5l-7 7 7 7")
    val Previous = icon("M15 5l-7 7 7 7")
    val Next = icon("M9 5l7 7-7 7")
    val More = icon("M12 3.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z", "M12 10.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z", "M12 17.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z", filled = true)
}
