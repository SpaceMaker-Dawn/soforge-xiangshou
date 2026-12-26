package com.guardcare.ops.feature.timeline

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
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.OpsOrder
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.SlaRules
import com.guardcare.data.repository.OpsRepository
import com.guardcare.designsystem.AvatarTone
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardCheckRow
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState
import com.guardcare.ops.feature.duty.AssignSheet
import com.guardcare.ops.ui.showToast
import kotlinx.coroutines.launch

@Composable
fun TimelineScreen(
    repo: OpsRepository,
    orderId: String,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val profile by repo.profile.collectAsState()
    var nowMs by remember { mutableStateOf(System.currentTimeMillis()) }
    var assignOpen by remember { mutableStateOf(false) }
    var forceOpen by remember { mutableStateOf(false) }
    val order = orders.firstOrNull { it.id == orderId } ?: orders.firstOrNull()

    LaunchedEffect(orderId) {
        if (orderId.isNotBlank()) repo.loadOrderDetail(orderId)
        nowMs = System.currentTimeMillis()
    }

    if (order == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("订单时间线", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
                GuardEmptyState(title = "未找到订单", description = "请返回待派台刷新后重试。")
            }
        }
        return
    }

    val canAssign = SlaRules.canAssign(order) || SlaRules.canReassign(order)
    val canForce = SlaRules.canForceComplete(order) && profile?.roleCode in setOf("county_manager", "platform_admin")
    val elapsed = SlaRules.elapsedSeconds(order.createdAt, nowMs)

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "订单时间线",
                onBack = onBack,
                trailing = { Text(order.orderNo, fontSize = 11.5.sp, color = c.muted, style = GuardNumberStyle) },
            )
        },
        bottomBar = {
            GuardActionBar {
                if (order.status == OrderStatus.COMPLETED) {
                    GuardButton(text = "返回待派", onClick = onBack, modifier = Modifier.fillMaxWidth(), variant = GuardButtonVariant.Ghost)
                } else {
                    GuardButton(
                        text = "记备注",
                        onClick = { showToast(context, "已记录备注：已电话联系家属，同意等派单（演示）") },
                        variant = GuardButtonVariant.Ghost,
                    )
                    if (canForce) {
                        GuardButton(
                            text = "强制完成",
                            onClick = { forceOpen = true },
                            variant = GuardButtonVariant.Soft,
                        )
                    }
                    GuardButton(
                        text = if (SlaRules.canReassign(order)) "改派" else "指派",
                        onClick = { assignOpen = true },
                        modifier = Modifier.weight(1f),
                        enabled = canAssign,
                    )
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
            // 深墨时间线头部
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(c.ink)
                    .padding(14.dp),
            ) {
                StatusTag(
                    text = when {
                        SlaRules.isPendingDispatch(order) -> "待派单 · 已等 ${SlaRules.elapsedClock(elapsed)}"
                        order.status == OrderStatus.ASSIGNED -> "已派单 · 等待 ${order.caregiverName.ifBlank { "陪护员" }} 接单"
                        order.status == OrderStatus.COMPLETED -> "已完成"
                        else -> OpsDisplay.statusLabel(order.status)
                    },
                    tone = if (order.status == OrderStatus.COMPLETED) GuardTagTone.Teal else GuardTagTone.Amber,
                    dot = order.status != OrderStatus.COMPLETED,
                )
                Spacer(Modifier.height(7.dp))
                Text(OpsDisplay.orderTitle(order), fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFF2F6F3), lineHeight = 23.sp)
                Spacer(Modifier.height(3.dp))
                Text(
                    "${OpsDisplay.scheduleLabel(order, nowMs)} · ${OpsDisplay.hospitalLine(order)} · ${GuardMoney.yuan(order.totalCents)}",
                    fontSize = 12.5.sp,
                    color = Color(0xFFB9CCC5),
                    lineHeight = 18.sp,
                )
            }

            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 12.dp)) {
                Column {
                    order.statusLogs.forEachIndexed { index, log ->
                        val isLastLog = index == order.statusLogs.lastIndex
                        val isCurrent = isLastLog && order.status != OrderStatus.COMPLETED && !SlaRules.isPendingDispatch(order)
                        GuardTimelineItem(
                            time = if (log.createdAt > 0) GuardTime.formatClock(log.createdAt) else "—",
                            title = log.reason.ifBlank { "${OpsDisplay.statusLabel(log.fromStatus)} → ${OpsDisplay.statusLabel(log.toStatus)}" },
                            desc = listOf(
                                log.operatorName.ifBlank { log.operatorType },
                                log.channel.ifBlank { "SYSTEM" },
                            ).joinToString(" · "),
                            state = if (isCurrent) TimelineState.Current else TimelineState.Done,
                            isLast = isLastLog && !SlaRules.isPendingDispatch(order),
                        )
                    }
                    if (SlaRules.isPendingDispatch(order)) {
                        if (order.statusLogs.isNotEmpty()) {
                            GuardTimelineItem(
                                time = GuardTime.formatClock(nowMs),
                                title = if (SlaRules.isOverdue(order.createdAt, nowMs)) "超过 5 分钟告警线" else "进入待派单",
                                desc = if (SlaRules.isOverdue(order.createdAt, nowMs)) {
                                    "已通知值班调度；${SlaRules.remainingLabel(order.createdAt, nowMs)}到 15 分钟改派 / 退款线"
                                } else {
                                    "距 5 分钟告警线还有 ${SlaRules.elapsedClock((SlaRules.WARN_SECONDS - elapsed).coerceAtLeast(0L))}"
                                },
                                state = TimelineState.Current,
                            )
                        }
                        GuardTimelineItem(
                            time = "待办",
                            title = "人工指派 → 陪护员接受",
                            desc = "邀约 90 秒未响应自动释放",
                            state = TimelineState.Todo,
                            isLast = true,
                        )
                    } else if (order.status == OrderStatus.ASSIGNED) {
                        GuardTimelineItem(
                            time = "待办",
                            title = "等待 ${order.caregiverName.ifBlank { "陪护员" }} 接受邀约",
                            desc = "邀约 90 秒未响应自动释放",
                            state = TimelineState.Todo,
                            isLast = true,
                        )
                    }
                }
            }

            SectionHeader(title = "联系人与现场", trailing = "仅本单服务期间可查看")
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    val customerName = order.customerName.ifBlank { "委托人" }
                    ContactRow(
                        avatar = customerName.take(1).ifBlank { "客" },
                        tone = AvatarTone.Teal,
                        title = if (order.customerName.isNotBlank()) "$customerName（委托人）" else "委托人 · 已脱敏",
                        sub = "${order.customerPhoneMasked.ifBlank { "手机号已脱敏" }} · 仅本单服务期间可查看",
                        trailing = {
                            GuardButton(
                                text = "拨打",
                                onClick = {
                                    showToast(
                                        context,
                                        if (order.customerPhoneMasked.isNotBlank()) "演示：正在拨打 $customerName ${order.customerPhoneMasked}"
                                        else "演示：已调起系统拨号（仅本单服务期间可用）",
                                    )
                                },
                                variant = GuardButtonVariant.Soft,
                                size = GuardButtonSize.Small,
                                leadingIcon = Icons.Default.Phone,
                            )
                        },
                    )
                    ContactDivider()
                    val patientName = order.displayPatientName
                    val patientGender = order.patientGender.ifBlank { order.patientSnapshot?.gender ?: "" }
                    val patientAge = if (order.patientAge > 0) order.patientAge else {
                        val birthYear = order.patientSnapshot?.birthYear ?: 0
                        if (birthYear > 0) (2026 - birthYear).coerceAtLeast(0) else 0
                    }
                    val patientTitle = buildString {
                        append(patientName)
                        append("（患者")
                        if (patientGender.isNotBlank()) append(" · $patientGender")
                        if (patientAge > 0) append(" $patientAge")
                        append("）")
                    }
                    val patientSub = order.patientNote.ifBlank {
                        if (order.patientLine.isNotBlank()) order.patientLine else "患者信息为脱敏快照，敏感字段不随订单明文展示"
                    }
                    ContactRow(
                        avatar = patientName.take(1),
                        tone = AvatarTone.Ink,
                        title = patientTitle,
                        sub = patientSub,
                        trailing = {
                            StatusTag(
                                text = if (order.patientNote.contains("陪护床")) "病房已确认" else "脱敏展示",
                                tone = GuardTagTone.Outline,
                                dot = false,
                            )
                        },
                    )
                    ContactDivider()
                    ContactRow(
                        avatar = "院",
                        tone = AvatarTone.Teal,
                        title = if (order.hospitalName.isNotBlank()) "${order.hospitalName} · ${order.campus}" else "${order.countyName} · 服务县域",
                        sub = order.addressLine.ifBlank { "医院与院区信息以服务端订单为准" },
                        trailing = null,
                    )
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text(
                    "指派时服务端会再次校验：健康证、培训、护理员证、保险、黑名单、24h 班后休息 ≥ 8h、医院准入。任一项不通过会拒绝指派（43001）。",
                    fontSize = 12.sp,
                    color = c.amberInk,
                    lineHeight = 19.sp,
                )
            }

            if (order.assignments.isNotEmpty()) {
                SectionHeader(title = "指派记录", trailing = "${order.assignments.size} 条")
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 8.dp)) {
                    Column {
                        order.assignments.forEachIndexed { index, item ->
                            Row(
                                Modifier.fillMaxWidth().padding(vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text("${item.caregiverName.ifBlank { item.caregiverId }} · ${assignmentLabel(item.status)}", fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                                    Spacer(Modifier.height(2.dp))
                                    Text(
                                        "发出 ${if (item.offeredAt > 0) GuardTime.formatClock(item.offeredAt) else "—"} · 到期 ${if (item.expiresAt > 0) GuardTime.formatClock(item.expiresAt) else "—"}" +
                                            if (item.acceptedAt > 0) " · 接受 ${GuardTime.formatClock(item.acceptedAt)}" else "",
                                        fontSize = 11.5.sp,
                                        color = c.faint,
                                    )
                                }
                                StatusTag(
                                    text = assignmentLabel(item.status),
                                    tone = when (item.status) {
                                        "ACCEPTED" -> GuardTagTone.Teal
                                        "OFFERED" -> GuardTagTone.Amber
                                        else -> GuardTagTone.Plain
                                    },
                                    dot = false,
                                )
                            }
                            if (index < order.assignments.lastIndex) {
                                Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.7f)))
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }

    if (assignOpen) {
        AssignSheet(
            order = order,
            repo = repo,
            nowMs = nowMs,
            onDismiss = { assignOpen = false },
            onAssigned = { assignOpen = false },
        )
    }
    if (forceOpen) {
        ForceCompleteSheet(
            order = order,
            repo = repo,
            onDismiss = { forceOpen = false },
            onDone = { forceOpen = false },
        )
    }
}

private fun assignmentLabel(status: String): String = when (status) {
    "OFFERED" -> "邀约中"
    "ACCEPTED" -> "已接受"
    "CANCELLED" -> "已取消"
    "EXPIRED" -> "已过期"
    else -> status
}

@Composable
private fun ContactRow(
    avatar: String,
    tone: AvatarTone,
    title: String,
    sub: String,
    trailing: (@Composable () -> Unit)?,
) {
    val c = GuardTheme.colors
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        GuardAvatar(text = avatar, size = 34.dp, tone = tone)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.ink, lineHeight = 18.sp)
            Spacer(Modifier.height(1.dp))
            Text(sub, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp)
        }
        if (trailing != null) {
            Spacer(Modifier.width(8.dp))
            trailing()
        }
    }
}

@Composable
private fun ContactDivider() {
    Box(Modifier.fillMaxWidth().height(1.dp).background(GuardTheme.colors.line))
}

@Composable
private fun ForceCompleteSheet(
    order: OpsOrder,
    repo: OpsRepository,
    onDismiss: () -> Unit,
    onDone: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var reason by remember { mutableStateOf("") }
    var confirmed by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }
    GuardSheet(onDismiss) {
        Text("强制完成订单", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
        Spacer(Modifier.height(4.dp))
        Text("${order.orderNo} · ${order.skuName} · ${OpsDisplay.statusLabel(order.status)}", fontSize = 11.5.sp, color = c.faint)
        Spacer(Modifier.height(12.dp))
        GuardAlert(tone = GuardTagTone.Amber) {
            Text("仅县站负责人 / 平台管理员可执行；需填写原因并二次确认，操作写入审计日志。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
        }
        Spacer(Modifier.height(12.dp))
        GuardTextField(
            value = reason,
            onValueChange = { reason = it },
            label = "强制完成原因",
            placeholder = "例如：家属电话确认已完成，陪护员未能提交交接单",
            singleLine = false,
            minLines = 3,
        )
        Spacer(Modifier.height(8.dp))
        GuardCheckRow(checked = confirmed, onCheckedChange = { confirmed = it }) {
            Text("我确认已核实服务情况，强制完成本单（不可撤销）", fontSize = 12.sp, color = c.muted, lineHeight = 18.sp)
        }
        if (error != null) {
            Spacer(Modifier.height(8.dp))
            GuardAlert(tone = GuardTagTone.Danger) { Text(error ?: "", fontSize = 11.5.sp, color = c.danger) }
        }
        Spacer(Modifier.height(12.dp))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            GuardButton(text = "取消", onClick = onDismiss, variant = GuardButtonVariant.Ghost)
            GuardButton(
                text = "确认强制完成",
                onClick = {
                    if (reason.trim().isEmpty()) {
                        error = "请填写强制完成原因"
                        return@GuardButton
                    }
                    if (!confirmed) {
                        error = "请先勾选确认"
                        return@GuardButton
                    }
                    error = null
                    loading = true
                    scope.launch {
                        val result = repo.forceComplete(order.id, reason)
                        loading = false
                        when (result) {
                            is ApiResult.Success -> {
                                showToast(context, "订单已强制完成，已写入审计日志")
                                onDone()
                            }
                            is ApiResult.Failure -> error = ErrorMessages.describe(result.error)
                        }
                    }
                },
                modifier = Modifier.weight(1f),
                variant = GuardButtonVariant.Danger,
                loading = loading,
            )
        }
    }
}
