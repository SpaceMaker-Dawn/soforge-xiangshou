package com.guardcare.ops.feature.incident

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.data.model.OpsIncidentTicket
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.repository.OpsRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.LinkText
import com.guardcare.designsystem.StatusTag
import com.guardcare.ops.navigation.Routes
import com.guardcare.ops.ui.OpsBottomBar
import com.guardcare.ops.ui.showToast
import kotlinx.coroutines.launch

@Composable
fun IncidentScreen(
    repo: OpsRepository,
    onOpenDuty: () -> Unit,
    onOpenMessages: () -> Unit,
    onOpenMine: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val messages by repo.messages.collectAsState()
    var selectedOrderId by rememberSaveable { mutableStateOf("") }
    var pickerOpen by remember { mutableStateOf(false) }
    var type by rememberSaveable { mutableStateOf("身体不适") }
    var level by rememberSaveable { mutableStateOf("较大 · 值班负责人牵头") }
    var description by rememberSaveable { mutableStateOf("") }
    var submitted by rememberSaveable { mutableStateOf(false) }
    var ticket by remember { mutableStateOf<OpsIncidentTicket?>(null) }
    var loading by remember { mutableStateOf(false) }

    val defaultOrder = orders.firstOrNull { it.status == OrderStatus.IN_SERVICE } ?: orders.firstOrNull()
    val order = orders.firstOrNull { it.id == selectedOrderId } ?: defaultOrder
    val types = listOf("患者跌倒", "身体不适", "走失", "冲突", "投诉", "其他")
    val levels = listOf("一般 · 客服跟进", "较大 · 值班负责人牵头", "重大 · 立即上报平台")
    val unread = messages.count { it.unread }
    val frozen = order?.let { it.totalCents * 3 / 4 } ?: 0L

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "事故上报",
                trailing = { StatusTag(text = "立案即冻结结算", tone = GuardTagTone.Danger, dot = false) },
            )
        },
        bottomBar = {
            Column {
                if (!submitted && order != null) {
                    GuardActionBar {
                        GuardButton(
                            text = "提交并建事故工单",
                            onClick = {
                                if (description.trim().length < 5) {
                                    showToast(context, "请写清时间、经过与现状")
                                    return@GuardButton
                                }
                                loading = true
                                scope.launch {
                                    val result = repo.reportIncident(order.id, type, level, description.trim())
                                    loading = false
                                    when (result) {
                                        is ApiResult.Success -> {
                                            ticket = result.data
                                            submitted = true
                                        }
                                        is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            size = GuardButtonSize.Large,
                            variant = GuardButtonVariant.Danger,
                            loading = loading,
                        )
                    }
                }
                OpsBottomBar(Routes.INCIDENT, unread) { route ->
                    when (route) {
                        Routes.DUTY -> onOpenDuty()
                        Routes.MESSAGES -> onOpenMessages()
                        Routes.MINE -> onOpenMine()
                    }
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
            if (submitted && ticket != null) {
                Spacer(Modifier.height(16.dp))
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 20.dp)) {
                    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(
                            Modifier.size(54.dp).clip(CircleShape).background(c.brand),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text("✓", color = Color.White, fontSize = 24.sp, fontWeight = FontWeight.ExtraBold)
                        }
                        Spacer(Modifier.height(12.dp))
                        Text("已建立事故工单 ${ticket?.id ?: ""}", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, textAlign = TextAlign.Center)
                        Spacer(Modifier.height(6.dp))
                        Text(
                            "本单应得 ${GuardMoney.yuan(ticket?.frozenCents ?: 0L)} 已冻结；值班负责人与客服已收到通知。请继续跟进家属与陪护员，处理记录会同步到桌面工作台。",
                            fontSize = 12.5.sp,
                            color = c.muted,
                            textAlign = TextAlign.Center,
                            lineHeight = 20.sp,
                        )
                        Spacer(Modifier.height(16.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            GuardButton(
                                text = "再报一起",
                                onClick = {
                                    submitted = false
                                    ticket = null
                                    description = ""
                                },
                                variant = GuardButtonVariant.Ghost,
                                size = GuardButtonSize.Small,
                            )
                            GuardButton(
                                text = "返回待派",
                                onClick = onOpenDuty,
                                size = GuardButtonSize.Small,
                            )
                        }
                    }
                }
                return@Column
            }

            if (order == null) {
                Spacer(Modifier.height(24.dp))
                Text("暂无可关联的订单", color = c.muted)
                return@Column
            }

            Spacer(Modifier.height(4.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(1f)) { LabeledFieldLabel("关联订单") }
                LinkText(text = "更换", onClick = { pickerOpen = true }, modifier = Modifier.padding(bottom = 4.dp))
            }
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 13.dp)) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("${order.orderNo} · ${order.skuName}", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.ink)
                        Spacer(Modifier.height(2.dp))
                        Text(
                            "${order.displayPatientName} ${order.patientGender} ${order.patientAge} · 陪护员 ${order.caregiverName.ifBlank { "待指派" }} · ${OpsDisplay.statusLabel(order.status)}",
                            fontSize = 11.5.sp,
                            color = c.faint,
                            lineHeight = 17.sp,
                        )
                    }
                    Spacer(Modifier.width(8.dp))
                    StatusTag(
                        text = if (order.status == OrderStatus.IN_SERVICE) "进行中" else OpsDisplay.statusLabel(order.status),
                        tone = if (order.status == OrderStatus.IN_SERVICE) GuardTagTone.Amber else GuardTagTone.Plain,
                        dot = false,
                    )
                }
            }

            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("事故类型")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                types.take(3).forEach { item -> GuardChip(item, type == item, { type = item }) }
            }
            Spacer(Modifier.height(7.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                types.drop(3).forEach { item -> GuardChip(item, type == item, { type = item }) }
            }

            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("严重程度")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                levels.take(2).forEach { item -> GuardChip(item, level == item, { level = item }) }
            }
            Spacer(Modifier.height(7.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                levels.drop(2).forEach { item -> GuardChip(item, level == item, { level = item }) }
            }

            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = description,
                onValueChange = { description = it },
                label = "经过与现状",
                placeholder = "写清时间、地点、现状、已做的处理与家属知晓情况",
                singleLine = false,
                minLines = 4,
            )

            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("现场照片 / 通话记录（选填）")
            Box(
                Modifier
                    .width(96.dp)
                    .height(96.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(c.surfaceAlt)
                    .border(1.dp, c.lineStrong, RoundedCornerShape(12.dp))
                    .clickable { showToast(context, "演示：调起相机，照片带时间水印上传") },
                contentAlignment = Alignment.Center,
            ) {
                Text("＋ 添加照片", fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
            }

            Spacer(Modifier.height(14.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text(
                    "提交后立即建立事故工单，冻结本单陪护员应得 ${GuardMoney.yuan(frozen)}，并通知县站负责人、客服与平台值班。不私下承诺赔偿。",
                    fontSize = 12.sp,
                    color = c.amberInk,
                    lineHeight = 19.sp,
                )
            }
            Spacer(Modifier.height(10.dp))
        }
    }

    if (pickerOpen) {
        GuardSheet({ pickerOpen = false }) {
            Text("选择关联订单", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(4.dp))
            Text("事故工单将冻结所选订单的陪护员应得", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(10.dp))
            orders.forEach { item ->
                val selected = item.id == order?.id
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(top = 8.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .background(if (selected) c.brandSoft else c.surface)
                        .border(if (selected) 1.5.dp else 1.dp, if (selected) c.brand else c.line, RoundedCornerShape(12.dp))
                        .clickable {
                            selectedOrderId = item.id
                            pickerOpen = false
                        }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f)) {
                        Text("${item.orderNo} · ${item.skuName}", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.ink)
                        Spacer(Modifier.height(2.dp))
                        Text("${item.displayPatientName} · ${OpsDisplay.statusLabel(item.status)}", fontSize = 11.5.sp, color = c.faint)
                    }
                    StatusTag(text = OpsDisplay.statusLabel(item.status), tone = GuardTagTone.Outline, dot = false)
                }
            }
            Spacer(Modifier.height(10.dp))
        }
    }
}
