package id.gonvr.cctv

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import id.gonvr.cctv.core.Cctv
import id.gonvr.cctv.core.Icons
import id.gonvr.cctv.core.idleLabel

/** Tombol ikon; label dibacakan pembaca layar. */
@Composable
fun IconTap(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    background: Color = Color.Transparent,
    tint: Color = Cctv.Text,
    size: Dp = 46.dp,
    enabled: Boolean = true,
) {
    Box(
        modifier.size(size).clip(RoundedCornerShape(12.dp)).background(background).clickable(enabled = enabled, role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = label, tint = if (enabled) tint else tint.copy(alpha = 0.35f), modifier = Modifier.size(22.dp))
    }
}

@Composable
fun ScreenHeader(title: String, onBack: (() -> Unit)?, subtitle: String? = null, actions: @Composable () -> Unit = {}) {
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        if (onBack != null) IconTap(Icons.Back, "Kembali", onBack, Modifier.padding(end = 4.dp))
        Column(Modifier.weight(1f).padding(start = if (onBack == null) 8.dp else 0.dp)) {
            if (subtitle != null) Text(subtitle, color = Cctv.Dim, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(title, fontSize = 22.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        actions()
    }
}

@Composable
fun Pill(text: String, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier, icon: ImageVector? = null) {
    val shape = RoundedCornerShape(22.dp)
    Row(
        modifier.heightIn(min = 44.dp).clip(shape).background(if (selected) Cctv.Accent else Cctv.Panel)
            .border(1.dp, if (selected) Cctv.Accent else Cctv.Line, shape)
            .selectable(selected, role = Role.Tab, onClick = onClick).padding(horizontal = 11.dp),
        Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally),
        Alignment.CenterVertically,
    ) {
        if (icon != null) Icon(icon, contentDescription = null, tint = if (selected) Color.White else Cctv.Soft, modifier = Modifier.size(16.dp))
        Text(text, color = if (selected) Color.White else Cctv.Soft, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.Center)
    }
}

@Composable
fun StatusLine(recording: Boolean) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Box(Modifier.size(7.dp).background(if (recording) Cctv.Good else Cctv.Bad, CircleShape))
        Text(if (recording) "Merekam" else "Tidak merekam", fontSize = 11.sp, color = Cctv.Soft)
    }
}

@Composable
fun Stopped(minutes: Int, resume: () -> Unit) {
    Column(Modifier.fillMaxSize().padding(24.dp), Arrangement.Center, Alignment.CenterHorizontally) {
        Text("Live dihentikan: ${idleLabel(minutes)} tanpa sentuhan.", textAlign = TextAlign.Center)
        Button(onClick = resume, modifier = Modifier.padding(top = 12.dp)) { Text("Lanjut menonton") }
    }
}

@Composable
fun Empty(text: String, modifier: Modifier = Modifier.fillMaxSize()) {
    Box(modifier.padding(24.dp), Alignment.Center) { Text(text, color = Cctv.Dim, textAlign = TextAlign.Center) }
}
