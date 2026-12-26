package com.guardcare.ops.feature.messages

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.data.model.OpsMessage
import com.guardcare.data.repository.OpsRepository
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LinkText
import com.guardcare.ops.navigation.Routes
import com.guardcare.ops.ui.OpsBottomBar
import com.guardcare.ops.ui.showToast

@Composable
fun MessagesScreen(
    repo: OpsRepository,
    onOpenTimeline: (String) -> Unit,
    onOpenDuty: () -> Unit,
    onOpenIncident: () -> Unit,
    onOpenMine: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val messages by repo.messages.collectAsState()
    val orders by repo.orders.collectAsState()
    val unread = messages.count { it.unread }

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "值班消息",
                trailing = {
                    LinkText(
                        text = "全部已读",
                        onClick = {
                            repo.markAllMessagesRead()
                            showToast(context, "全部消息已读")
                        },
                    )
                },
            )
        },
        bottomBar = {
            OpsBottomBar(Routes.MESSAGES, unread) { route ->
                when (route) {
                    Routes.DUTY -> onOpenDuty()
                    Routes.INCIDENT -> onOpenIncident()
                    Routes.MINE -> onOpenMine()
                }
            }
        },
    ) { padding ->
        Column(
            Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(bottom = 16.dp),
        ) {
            if (messages.isEmpty()) {
                GuardEmptyState(
                    title = "暂无值班消息",
                    description = "待派超时、证照到期、待确认、退款与事故进展会推送到这里。",
                )
            } else {
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                    Column {
                        messages.forEachIndexed { index, message ->
                            MessageRow(
                                message = message,
                                onClick = {
                                    repo.markMessageRead(message.id)
                                    if (message.target.isNotBlank()) {
                                        val order = orders.firstOrNull { it.orderNo == message.target }
                                        if (order != null) onOpenTimeline(order.id)
                                    }
                                },
                            )
                            if (index < messages.lastIndex) {
                                Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(12.dp))
            Text(
                "消息按值班职责推送：待派超时、证照到期、待确认、退款与事故进展。",
                fontSize = 11.5.sp,
                color = c.faint,
                lineHeight = 18.sp,
            )
        }
    }
}

@Composable
private fun MessageRow(message: OpsMessage, onClick: () -> Unit) {
    val c = GuardTheme.colors
    val bg = when (message.tone) {
        "red" -> c.dangerSoft
        "teal" -> c.brandSoft
        else -> c.amberSoft
    }
    val fg = when (message.tone) {
        "red" -> c.danger
        "teal" -> c.brand
        else -> c.amberInk
    }
    val icon = when (message.tone) {
        "red" -> Icons.Default.Warning
        "teal" -> Icons.Default.CheckCircle
        else -> Icons.Default.List
    }
    Row(
        Modifier
            .fillMaxWidth()
            .clickable { onClick() }
            .padding(horizontal = 14.dp, vertical = 13.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            Modifier.size(32.dp).clip(RoundedCornerShape(9.dp)).background(bg),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(16.dp))
        }
        Spacer(Modifier.width(11.dp))
        Column(Modifier.weight(1f)) {
            Text(
                message.title,
                fontSize = 13.sp,
                fontWeight = if (message.unread) FontWeight.Bold else FontWeight.SemiBold,
                color = if (message.unread) c.ink else c.muted,
                lineHeight = 19.sp,
            )
            Spacer(Modifier.height(2.dp))
            Text(message.body, fontSize = 11.5.sp, color = c.faint, lineHeight = 17.sp)
        }
        Spacer(Modifier.width(8.dp))
        Column(horizontalAlignment = Alignment.End) {
            Text(message.timeLabel, fontSize = 10.5.sp, color = c.faint, style = GuardNumberStyle)
            if (message.unread) {
                Spacer(Modifier.height(6.dp))
                Box(Modifier.size(7.dp).clip(CircleShape).background(c.amber))
            }
        }
    }
}
