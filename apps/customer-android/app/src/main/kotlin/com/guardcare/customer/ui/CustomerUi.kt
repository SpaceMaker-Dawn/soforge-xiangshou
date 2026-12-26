package com.guardcare.customer.ui

import com.guardcare.designsystem.GuardSheet
import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableIntState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.customer.navigation.Routes
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.ServicePhoto
import com.guardcare.designsystem.GuardBottomBar
import com.guardcare.designsystem.GuardColors
import com.guardcare.designsystem.GuardPhotoTile
import com.guardcare.designsystem.GuardTab
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import kotlinx.coroutines.delay

fun showToast(context: Context, message: String) {
    Toast.makeText(context, message, Toast.LENGTH_SHORT).show()
}

@Composable
fun CustomerBottomBar(currentRoute: String, onNavigate: (String) -> Unit) {
    GuardBottomBar(
        tabs = listOf(
            GuardTab(Routes.HOME, "首页", Icons.Default.Home),
            GuardTab(Routes.ORDERS, "订单", Icons.Default.List),
            GuardTab(Routes.PROFILE, "我的", Icons.Default.Person),
        ),
        currentRoute = currentRoute,
        onSelect = onNavigate,
    )
}

@Composable
fun KeyValueRow(label: String, value: String, modifier: Modifier = Modifier, divider: Boolean = true) {
    val c = GuardTheme.colors
    Column(modifier.fillMaxWidth()) {
        if (divider) {
            Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.8f)))
        }
        Row(
            modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.Top,
        ) {
            Text(label, fontSize = 12.5.sp, color = c.muted, modifier = Modifier.width(96.dp))
            Text(value, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, color = c.ink, textAlign = TextAlign.End, modifier = Modifier.weight(1f))
        }
    }
}

@Composable
fun DocSheet(doc: ContractDoc, onDismiss: () -> Unit) {
    val c = GuardTheme.colors
    GuardSheet(onDismiss) {
        Text("${doc.title}（摘录）", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
        Spacer(Modifier.height(4.dp))
        Text("版本 ${doc.version} · 仅作要点摘录，完整文本以合同与同意书页为准", fontSize = 11.5.sp, color = c.faint)
        Spacer(Modifier.height(12.dp))
        doc.sections.forEach { section ->
            Text(section.heading, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold, color = c.brandDeep)
            Spacer(Modifier.height(4.dp))
            Text(section.body, fontSize = 13.sp, color = c.muted, lineHeight = 21.sp)
            Spacer(Modifier.height(12.dp))
        }
    }
}

@Composable
fun PhotosSheet(photos: List<ServicePhoto>, onDismiss: () -> Unit) {
    val c = GuardTheme.colors
    GuardSheet(onDismiss) {
        Text("服务记录照片", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
        Spacer(Modifier.height(4.dp))
        Text("带时间水印 · 私有存储 · 仅本单家属与值班调度可见", fontSize = 11.5.sp, color = c.faint)
        Spacer(Modifier.height(12.dp))
        photos.chunked(3).forEachIndexed { rowIndex, row ->
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                row.forEachIndexed { index, photo ->
                    GuardPhotoTile(
                        timeLabel = photo.timeLabel,
                        label = photo.label,
                        alt = (rowIndex + index) % 2 == 1,
                        modifier = Modifier.weight(1f).height(104.dp),
                    )
                }
                repeat(3 - row.size) { Spacer(Modifier.weight(1f)) }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}
