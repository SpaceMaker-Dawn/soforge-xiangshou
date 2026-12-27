package com.guardcare.caregiver.ui

import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.core.GuardMoney
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.Offer
import com.guardcare.data.model.OrderStatus
import com.guardcare.designsystem.GuardBottomBar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTab
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.StatusTag

fun showToast(context: Context, message: String) {
    Toast.makeText(context, message, Toast.LENGTH_SHORT).show()
}

@Composable
fun CaregiverBottomBar(currentRoute: String, onNavigate: (String) -> Unit) {
    GuardBottomBar(
        tabs = listOf(
            GuardTab(Routes.HALL, "接单", Icons.Default.Home),
            GuardTab(Routes.TASKS, "任务", Icons.Default.List),
            GuardTab(Routes.EARNINGS, "收益", Icons.Default.Star),
            GuardTab(Routes.MINE, "我的", Icons.Default.Person),
        ),
        currentRoute = currentRoute,
        onSelect = onNavigate,
    )
}

/** 深墨任务卡：值守条同源视觉（对齐设计稿 .job-card）。 */
@Composable
fun JobCard(
    task: CaregiverTask,
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    trailing: (@Composable () -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Box(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(18.dp))
            .background(c.ink)
            .let { if (onClick != null) it.clickable { onClick() } else it },
    ) {
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .offset(x = 30.dp, y = (-36).dp)
                .size(150.dp)
                .background(Brush.radialGradient(colors = listOf(c.amber.copy(alpha = 0.24f), Color.Transparent))),
        )
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 15.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                val live = task.status == OrderStatus.IN_SERVICE
                StatusTag(
                    text = task.statusLabel,
                    tone = if (live) GuardTagTone.Amber else GuardTagTone.Teal,
                    dot = live,
                )
                Text(task.orderNo, fontSize = 12.sp, color = Color(0xFFC5D5CF), style = GuardNumberStyle)
            }
            Spacer(Modifier.height(10.dp))
            Text(
                "${task.patientName} · ${task.skuName}",
                fontSize = 19.sp,
                fontWeight = FontWeight.ExtraBold,
                color = Color(0xFFF2F6F3),
                lineHeight = 25.sp,
            )
            Spacer(Modifier.height(5.dp))
            Text(
                "${task.timeLabel} · ${task.hospitalName} ${task.campus}",
                fontSize = 12.5.sp,
                color = Color(0xFFC5D5CF),
                style = GuardNumberStyle,
            )
            Spacer(Modifier.height(11.dp))
            Box(Modifier.fillMaxWidth().height(1.dp).background(Color.White.copy(alpha = 0.13f)))
            Spacer(Modifier.height(10.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(
                        when {
                            task.history -> "到手 ${GuardMoney.yuan(task.payCents)} · ${if (task.settlementStatus == "FROZEN") "已冻结" else "待结算"}"
                            task.status == OrderStatus.IN_SERVICE -> "已到院 ${task.checkinDistanceM ?: 0}m · 完成 ${task.doneCount} / ${task.totalCount} 项"
                            else -> "到手 ${GuardMoney.yuan(task.payCents)} · ${task.statusLabel}"
                        },
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold,
                        color = Color(0xFFF2F6F3),
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(
                        "${task.familyLine} · ${task.familyPhoneMasked}",
                        fontSize = 11.5.sp,
                        color = Color(0xFFA9C2B9),
                    )
                }
                if (trailing != null) trailing()
            }
        }
    }
}

@Composable
fun OfferCard(offer: Offer, onOpen: () -> Unit, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 10.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, c.line, RoundedCornerShape(16.dp))
            .padding(14.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            StatusTag(text = offer.categoryLabel, tone = GuardTagTone.Teal, dot = false)
            if (offer.requiresCareAide) StatusTag(text = "需护理员证", tone = GuardTagTone.Plain, dot = false)
            else if (offer.categoryFilter == "接送") StatusTag(text = "仅交接，不驾车", tone = GuardTagTone.Plain, dot = false)
            else StatusTag(text = "已投保", tone = GuardTagTone.Plain, dot = false)
        }
        Spacer(Modifier.height(8.dp))
        Text(offer.title, fontSize = 15.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 21.sp)
        Spacer(Modifier.height(4.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Default.Place, contentDescription = null, tint = c.brand, modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(4.dp))
            Text(offer.location, fontSize = 12.5.sp, color = c.muted)
        }
        Spacer(Modifier.height(9.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
            // distanceKm 服务端恒 0（caregiver_service.go 的 offer DTO 写死），没有真实距离就不显示「距你 x km」。
            if (offer.distanceKm > 0) {
                StatusTag(text = "距你 ${offer.distanceKm} km", tone = GuardTagTone.Outline, dot = false)
            }
            offer.tags.firstOrNull()?.let { StatusTag(text = it, tone = GuardTagTone.Outline, dot = false) }
            offer.urgentTag?.let { StatusTag(text = it, tone = GuardTagTone.Amber, dot = false) }
        }
        Spacer(Modifier.height(11.dp))
        Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.75f)))
        Spacer(Modifier.height(11.dp))
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text("到手 ", fontSize = 11.5.sp, color = c.muted, modifier = Modifier.padding(bottom = 2.dp))
                Text(GuardMoney.yuan(offer.payCents), fontSize = 19.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
                if (offer.payNote.isNotBlank()) {
                    Text(" · ${offer.payNote}", fontSize = 11.sp, color = c.muted, modifier = Modifier.padding(bottom = 2.dp))
                }
            }
            GuardButton(
                text = "查看并接单",
                onClick = onOpen,
                size = GuardButtonSize.Small,
            )
        }
    }
}

@Composable
fun EligibilityCard(
    title: String,
    subtitle: String,
    modifier: Modifier = Modifier,
    trailing: (@Composable () -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(c.brandSoft)
            .border(1.dp, Color(0xFFCFE4DC), RoundedCornerShape(14.dp))
            .padding(horizontal = 12.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(34.dp).clip(RoundedCornerShape(10.dp)).background(c.brand),
            contentAlignment = Alignment.Center,
        ) {
            Icon(Icons.Default.CheckCircle, contentDescription = null, tint = Color.White, modifier = Modifier.size(19.dp))
        }
        Spacer(Modifier.width(11.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(1.dp))
            Text(subtitle, fontSize = 11.5.sp, color = c.brandDeep.copy(alpha = 0.85f))
        }
        if (trailing != null) trailing()
    }
}

@Composable
fun FlowRowItem(
    icon: ImageVector,
    title: String,
    subtitle: String,
    endText: String,
    iconTone: GuardTagTone = GuardTagTone.Teal,
    onClick: () -> Unit,
) {
    val c = GuardTheme.colors
    val bg = when (iconTone) {
        GuardTagTone.Amber -> c.amberSoft
        GuardTagTone.Plain -> c.surfaceAlt
        else -> c.brandSoft
    }
    val fg = when (iconTone) {
        GuardTagTone.Amber -> c.amberInk
        GuardTagTone.Plain -> c.faint
        else -> c.brand
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onClick() }
            .padding(horizontal = 13.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(32.dp).clip(RoundedCornerShape(10.dp)).background(bg), contentAlignment = Alignment.Center) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(17.dp))
        }
        Spacer(Modifier.width(11.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
            Spacer(Modifier.height(1.dp))
            Text(subtitle, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.width(6.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(endText, fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.width(3.dp))
            Text("›", fontSize = 16.sp, color = c.faint)
        }
    }
}

@Composable
fun MenuList(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val c = GuardTheme.colors
    Column(
        modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, c.line, RoundedCornerShape(16.dp)),
    ) {
        content()
    }
}

@Composable
fun MenuRow(
    icon: ImageVector,
    title: String,
    value: String? = null,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val c = GuardTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().clickable { onClick() }.padding(horizontal = 14.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = if (danger) c.danger else c.muted, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(11.dp))
        Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = if (danger) c.danger else c.ink, modifier = Modifier.weight(1f))
        if (value != null) {
            Text(value, fontSize = 12.sp, color = c.faint)
            Spacer(Modifier.width(6.dp))
        }
        Text("›", fontSize = 18.sp, color = c.faint)
    }
}

@Composable
fun MenuDivider() {
    Box(Modifier.fillMaxWidth().padding(horizontal = 14.dp).height(1.dp).background(GuardTheme.colors.line))
}

@Composable
fun TaskRow(
    title: String,
    hint: String,
    done: Boolean,
    timeLabel: String,
    onClick: (() -> Unit)? = null,
    showDivider: Boolean = true,
) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .let { if (onClick != null) it.clickable { onClick() } else it }
                .padding(horizontal = 13.dp, vertical = 12.dp),
            verticalAlignment = Alignment.Top,
        ) {
            Box(
                Modifier
                    .padding(top = 1.dp)
                    .size(22.dp)
                    .clip(RoundedCornerShape(7.dp))
                    .background(if (done) c.brand else c.surface)
                    .border(1.5.dp, if (done) c.brand else c.lineStrong, RoundedCornerShape(7.dp)),
                contentAlignment = Alignment.Center,
            ) {
                if (done) Text("✓", color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
            }
            Spacer(Modifier.width(11.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    title,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = if (done) c.muted else c.ink,
                    lineHeight = 19.sp,
                )
                Spacer(Modifier.height(1.dp))
                Text(hint, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp)
            }
            Spacer(Modifier.width(6.dp))
            Text(
                timeLabel,
                fontSize = 12.sp,
                color = if (done) c.brand else c.faint,
                style = GuardNumberStyle,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
        if (showDivider) Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
    }
}
