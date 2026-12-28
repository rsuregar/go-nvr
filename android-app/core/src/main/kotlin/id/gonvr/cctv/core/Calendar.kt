package id.gonvr.cctv.core

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import java.time.YearMonth
import java.time.format.DateTimeFormatter
import java.util.Locale

private val DAY_NAMES = listOf("Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min")
private val SPOKEN = DateTimeFormatter.ofPattern("d MMMM", Locale.forLanguageTag("id-ID"))
private val Recorded = Color(0xFF24447F)
private val EmptyEdge = Color(0xFF5C6773)
private val EmptyText = Color(0xFF8B96A2)

private fun text(size: Int = 14, color: Color = Cctv.Text, weight: FontWeight = FontWeight.Normal) =
    TextStyle(color = color, fontSize = size.sp, fontWeight = weight, textAlign = TextAlign.Center)

/** Bisa diketuk dan difokus remote; bingkai tampil saat difokus. */
@Composable
private fun Modifier.tappable(enabled: Boolean, radius: Dp, onClick: () -> Unit): Modifier {
    var focused by remember { mutableStateOf(false) }
    return onFocusChanged { focused = it.isFocused }
        .border(2.dp, if (focused) Color.White else Color.Transparent, RoundedCornerShape(radius))
        .clickable(enabled = enabled, onClick = onClick)
}

/** Kalender rekaman satu bulan: hari yang ada rekamannya berwarna, yang tidak ada tidak bisa dipilih. */
@Composable
fun MonthCalendar(
    month: YearMonth,
    selected: LocalDate,
    days: Set<LocalDate>?,
    today: LocalDate,
    retention: Int,
    onMonth: (YearMonth) -> Unit,
    onPick: (LocalDate) -> Unit,
    modifier: Modifier = Modifier,
    cell: Dp = 46.dp,
    focus: FocusRequester? = null,
) {
    val oldest = days?.let { YearMonth.from(it.minOrNull() ?: today) }
    Column(modifier, Arrangement.spacedBy(6.dp)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Arrow("‹", "Bulan sebelumnya", oldest == null || month > oldest) { onMonth(month.minusMonths(1)) }
            BasicText(monthLabel(month), Modifier.weight(1f), text(17, weight = FontWeight.Bold))
            Arrow("›", "Bulan berikutnya", month < YearMonth.from(today)) { onMonth(month.plusMonths(1)) }
        }
        Row(Modifier.fillMaxWidth()) {
            for (name in DAY_NAMES) BasicText(name, Modifier.weight(1f), text(12, Cctv.Dim))
        }
        for (week in monthCells(month).chunked(7)) {
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(5.dp)) {
                for (date in week) {
                    if (date == null) {
                        Box(Modifier.weight(1f))
                    } else {
                        Day(date, date == selected, days, today, onPick, Modifier.weight(1f).height(cell), focus.takeIf { date == selected })
                    }
                }
                repeat(7 - week.size) { Box(Modifier.weight(1f)) }
            }
        }
        Row(Modifier.padding(top = 6.dp), Arrangement.spacedBy(18.dp), Alignment.CenterVertically) {
            Legend("Ada rekaman", Modifier.background(Recorded, RoundedCornerShape(5.dp)))
            Legend("Tidak ada", Modifier.dashed(5.dp))
        }
        if (retention > 0) BasicText("Rekaman disimpan $retention hari.", style = text(12, Cctv.Dim))
    }
}

@Composable
private fun Arrow(glyph: String, label: String, enabled: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.size(44.dp).alpha(if (enabled) 1f else 0.35f).background(Cctv.Raised, RoundedCornerShape(12.dp))
            .tappable(enabled, 12.dp, onClick).semantics { contentDescription = label },
        Alignment.Center,
    ) { BasicText(glyph, style = text(22)) }
}

@Composable
private fun Legend(label: String, mark: Modifier) {
    Row(Modifier, Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
        Box(mark.size(16.dp))
        BasicText(label, style = text(13, Cctv.Soft))
    }
}

private fun Modifier.dashed(radius: Dp) = drawBehind {
    val line = Stroke(1.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 3.dp.toPx())))
    drawRoundRect(EmptyEdge, cornerRadius = CornerRadius(radius.toPx()), style = line)
}

@Composable
private fun Day(
    date: LocalDate,
    chosen: Boolean,
    days: Set<LocalDate>?,
    today: LocalDate,
    onPick: (LocalDate) -> Unit,
    modifier: Modifier,
    focus: FocusRequester?,
) {
    val state = dayState(date, days, today)
    val shape = RoundedCornerShape(12.dp)
    val look = when {
        chosen -> Modifier.background(Cctv.Accent, shape).border(2.dp, Color.White, shape)
        state == DayState.RECORDED -> Modifier.background(Recorded, shape)
        state == DayState.EMPTY -> Modifier.dashed(12.dp)
        state == DayState.UNKNOWN -> Modifier.border(1.dp, Cctv.Edge, shape)
        else -> Modifier
    }
    val color = when {
        chosen || state == DayState.RECORDED -> Color.White
        state == DayState.EMPTY -> EmptyText
        state == DayState.FUTURE -> EmptyEdge
        else -> Cctv.Text
    }
    val spoken = when (state) {
        DayState.RECORDED -> "ada rekaman"
        DayState.EMPTY -> "tidak ada rekaman"
        DayState.FUTURE -> "belum tiba"
        DayState.UNKNOWN -> "belum diketahui"
    }
    Box(
        modifier.then(if (focus != null) Modifier.focusRequester(focus) else Modifier).then(look)
            .tappable(canPick(date, days, today), 12.dp) { onPick(date) }
            .testTag("day-$date")
            .semantics { contentDescription = "${SPOKEN.format(date)}, $spoken"; selected = chosen },
        Alignment.Center,
    ) {
        BasicText(date.dayOfMonth.toString(), style = text(15, color, if (chosen || state == DayState.RECORDED) FontWeight.Bold else FontWeight.Medium))
    }
}
