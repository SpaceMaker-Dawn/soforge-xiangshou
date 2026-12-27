package com.guardcare.customer.feature.orders

import com.guardcare.designsystem.AvatarTone
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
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
import com.guardcare.core.GuardMoney
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.customer.ui.KeyValueRow
import com.guardcare.designsystem.LinkText
import com.guardcare.customer.ui.showToast
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState

@Composable
fun OrderHistoryScreen(
    repo: CustomerRepository,
    orderId: String,
    onBack: () -> Unit,
    onOpenInvoice: (String) -> Unit,
    onOpenHandover: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val orders by repo.orders.collectAsState()
    val order = orders.firstOrNull { it.id == orderId } ?: orders.firstOrNull { it.isCompleted }

    if (order == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar(title = "订单详情", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("未找到历史订单", color = c.muted)
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "订单详情", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "再次预约",
                    onClick = { showToast(context, "请在首页重新选择服务与时段下单") },
                    variant = GuardButtonVariant.Ghost,
                )
                GuardButton(
                    text = "申请开票",
                    onClick = { onOpenInvoice(order.id) },
                    modifier = Modifier.weight(1f),
                )
            }
        },
    ) { padding ->
        Column(
            Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(bottom = 18.dp),
        ) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.ink)
                    .padding(16.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    StatusTag(text = OrderStatus.label(order.status), tone = if (order.isCompleted) GuardTagTone.Teal else GuardTagTone.Info, dot = false)
                    Text(order.orderNo, fontSize = 11.5.sp, color = Color(0xFFC5D5CF), style = GuardNumberStyle)
                }
                Spacer(Modifier.height(10.dp))
                Text("${order.skuName} · ${order.patientMaskedName.ifBlank { order.patientName }}", fontSize = 19.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFF2F6F3))
                Spacer(Modifier.height(5.dp))
                Text(
                    listOf("${order.scheduledDateLabel} ${order.scheduledSlotLabel}".trim(), listOf(order.hospitalName, order.campus).filter { it.isNotBlank() }.joinToString(" ")).filter { it.isNotBlank() }.joinToString(" · "),
                    fontSize = 12.5.sp,
                    color = Color(0xFFC5D5CF),
                    style = GuardNumberStyle,
                )
                Spacer(Modifier.height(10.dp))
                Box(Modifier.fillMaxWidth().height(1.dp).background(Color.White.copy(alpha = 0.13f)))
                Spacer(Modifier.height(10.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    GuardAvatar(text = order.caregiverName ?: "护", size = 36.dp, tone = AvatarTone.Ink)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(
                            "实付 ${GuardMoney.yuan(order.paidCents)} · 平台自营收款",
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Bold,
                            color = Color(0xFFF2F6F3),
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            "陪护员 ${order.caregiverName ?: "—"}（${order.caregiverTitle ?: "陪护员"}）",
                            fontSize = 11.5.sp,
                            color = Color(0xFFA9C2B9),
                        )
                    }
                    if (order.reviewStars != null) {
                        Text("★ ${order.reviewStars}.0", color = c.amber, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold)
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Text("服务记录", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(10.dp))
                    order.timeline.forEachIndexed { index, item ->
                        GuardTimelineItem(
                            time = item.timeLabel,
                            title = item.title,
                            desc = item.desc,
                            state = if (item.current) TimelineState.Current else TimelineState.Done,
                            isLast = index == order.timeline.lastIndex,
                        )
                    }
                }
            }

            order.handover?.let { handover ->
                Spacer(Modifier.height(12.dp))
                GuardCard {
                    Column {
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                            Text("交接单快照", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                            LinkText(text = "查看交接单 ›", onClick = { onOpenHandover(order.id) })
                        }
                        Spacer(Modifier.height(8.dp))
                        handover.tasks.forEach { task ->
                            Row(Modifier.fillMaxWidth().padding(vertical = 5.dp), verticalAlignment = Alignment.CenterVertically) {
                                Box(Modifier.width(16.dp).height(16.dp).clip(RoundedCornerShape(50)).background(c.brandSoft), contentAlignment = Alignment.Center) {
                                    Text("✓", color = c.brand, fontSize = 9.sp, fontWeight = FontWeight.ExtraBold)
                                }
                                Spacer(Modifier.width(8.dp))
                                Text(task.name, fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink, modifier = Modifier.weight(1f))
                                Text(task.timeLabel, fontSize = 11.5.sp, color = c.muted, style = GuardNumberStyle)
                            }
                        }
                        Spacer(Modifier.height(6.dp))
                        Text(handover.note, fontSize = 12.sp, color = c.muted, lineHeight = 19.sp)
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Text("费用与合同", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(4.dp))
                    KeyValueRow("订单实付", GuardMoney.yuan(order.paidCents), divider = false)
                    KeyValueRow("平台服务费", "已包含")
                    KeyValueRow("合同版本", order.contractVersion.takeIf { it.isNotBlank() }?.let { "$it 已签署" } ?: "订单未回传版本")
                    KeyValueRow(
                        "患者",
                        listOf(
                            order.patientMaskedName.ifBlank { order.patientName },
                            listOfNotNull(
                                order.patientRelation.takeIf { it.isNotBlank() },
                                order.patientAge.takeIf { it > 0 }?.let { "$it 岁" },
                            ).joinToString(" · ").takeIf { it.isNotBlank() }?.let { "（$it）" },
                        ).joinToString("").ifBlank { "未记录" },
                    )
                    KeyValueRow("医院", listOf(order.hospitalName, order.campus).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "未记录" })
                }
            }

            val reviewStars = order.reviewStars
            val reviewText = order.reviewText ?: ""
            if (reviewStars != null) {
                Spacer(Modifier.height(12.dp))
                GuardCard {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("我的评价", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, modifier = Modifier.weight(1f))
                            Text("★".repeat(reviewStars), color = c.amber, fontSize = 15.sp)
                        }
                        if (order.reviewTags.isNotEmpty()) {
                            Spacer(Modifier.height(8.dp))
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                order.reviewTags.take(3).forEach { StatusTag(text = it, tone = GuardTagTone.Teal, dot = false) }
                            }
                        }
                        if (reviewText.isNotBlank()) {
                            Spacer(Modifier.height(8.dp))
                            Text(reviewText, fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
                        }
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            Text("如对历史订单有疑问，可在「我的 → 售后与投诉」提交工单，平台会核实处理。", fontSize = 11.5.sp, color = c.faint, lineHeight = 18.sp)
        }
    }
}

private typealias AvatarTone = com.guardcare.designsystem.AvatarTone
