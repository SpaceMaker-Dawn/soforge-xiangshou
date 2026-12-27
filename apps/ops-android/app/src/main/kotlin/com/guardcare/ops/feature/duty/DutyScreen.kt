package com.guardcare.ops.feature.duty

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DateRange
import androidx.compose.material.icons.filled.Place
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.data.model.OpsCandidate
import com.guardcare.data.model.OpsOrder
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
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardRadioDot
import com.guardcare.designsystem.GuardSegmented
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.StatusTag
import com.guardcare.ops.navigation.Routes
import com.guardcare.ops.ui.OpsBottomBar
import com.guardcare.ops.ui.showToast
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun DutyScreen(
    repo: OpsRepository,
    onOpenTimeline: (String) -> Unit,
    onOpenMessages: () -> Unit,
    onOpenIncident: () -> Unit,
    onOpenMine: () -> Unit,
) {
    val c = GuardTheme.colors
    val profile by repo.profile.collectAsState()
    val orders by repo.orders.collectAsState()
    val overview by repo.overview.collectAsState()
    val messages by repo.messages.collectAsState()
    var filter by rememberSaveable { mutableIntStateOf(0) }
    var nowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var assignTarget by remember { mutableStateOf<OpsOrder?>(null) }

    LaunchedEffect(Unit) {
        while (true) {
            delay(1000)
            nowMs = System.currentTimeMillis()
        }
    }

    val pending = orders.filter { SlaRules.isPendingDispatch(it) }
    val overdue = pending.filter { SlaRules.isOverdue(it.createdAt, nowMs) }
    val normal = pending.filterNot { SlaRules.isOverdue(it.createdAt, nowMs) }
    val shown = when (filter) {
        1 -> overdue
        2 -> normal
        else -> pending
    }
    val unread = messages.count { it.unread }

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            OpsBottomBar(Routes.DUTY, unread) { route ->
                when (route) {
                    Routes.MESSAGES -> onOpenMessages()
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
                .verticalScroll(rememberScrollState()),
        ) {
            // 深墨调度台头部
            Box(Modifier.fillMaxWidth().background(c.ink)) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .offset(x = 50.dp, y = (-54).dp)
                        .size(190.dp)
                        .background(Brush.radialGradient(listOf(c.amber.copy(alpha = 0.24f), Color.Transparent))),
                )
                Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(top = 12.dp, bottom = 18.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        // 县名来自服务端（profile.countyName 或 meta/config 映射），取不到就只写端别，不预设县域。
                        val station = profile?.countyName.orEmpty()
                        Text(
                            if (station.isBlank()) "运营客服端" else "${station}站 · 运营客服端",
                            color = Color(0xFF9FB8AF),
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Bold,
                            letterSpacing = 0.8.sp,
                        )
                        GuardAvatar(
                            text = profile?.avatarText?.ifBlank { profile?.name?.take(1) ?: "" } ?: "",
                            size = 34.dp,
                            tone = AvatarTone.Amber,
                        )
                    }
                    Spacer(Modifier.height(5.dp))
                    Text(
                        "待派 ${pending.size} 单，\n先派超时那单。",
                        color = Color(0xFFF2F6F3),
                        fontSize = 22.sp,
                        fontWeight = FontWeight.ExtraBold,
                        lineHeight = 29.sp,
                    )
                    Spacer(Modifier.height(12.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(22.dp)) {
                        HeadCount("待派单", pending.size, hot = false)
                        HeadCount("超 5 分钟", overdue.size, hot = true)
                        HeadCount("今日已指派", overview?.todayAssigned, hot = false)
                    }
                }
            }

            Column(Modifier.padding(horizontal = 16.dp).padding(top = 14.dp, bottom = 18.dp)) {
                GuardSegmented(
                    options = listOf("待派 ${pending.size}", "超时 ${overdue.size}", "未超时 ${normal.size}"),
                    selectedIndex = filter,
                    onSelect = { filter = it },
                )
                Spacer(Modifier.height(2.dp))
                if (shown.isEmpty()) {
                    GuardEmptyState(
                        title = if (filter == 1) "当前没有超时订单" else "暂无待派单",
                        description = "新的已支付订单进入派单后会出现在这里。",
                    )
                } else {
                    shown.forEach { order ->
                        SlaCard(
                            order = order,
                            nowMs = nowMs,
                            candidates = repo.candidatesFor(order),
                            onOpenTimeline = { onOpenTimeline(order.id) },
                            onAssign = { assignTarget = order },
                        )
                    }
                }
                Spacer(Modifier.height(12.dp))
                Text(
                    "今天已到岗 6 人 · 可接单 ${overview?.caregiversActive ?: 4} 人 · 休息 1 人 · 暂停 1 人（健康证过期，自动停派单）。",
                    fontSize = 11.5.sp,
                    color = c.faint,
                    lineHeight = 18.sp,
                )
            }
        }
    }

    assignTarget?.let { order ->
        AssignSheet(
            order = order,
            repo = repo,
            nowMs = nowMs,
            onDismiss = { assignTarget = null },
            onAssigned = { name -> assignTarget = null },
        )
    }
}

@Composable
private fun HeadCount(label: String, value: Int?, hot: Boolean) {
    val c = GuardTheme.colors
    Column {
        Text(label, color = Color(0xFFA9C2B9), fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(2.dp))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(
                value?.toString() ?: "—",
                color = if (hot) c.amber else Color(0xFFF2F6F3),
                fontSize = 24.sp,
                fontWeight = FontWeight.Bold,
                style = GuardNumberStyle,
            )
            Spacer(Modifier.width(2.dp))
            Text("单", color = Color(0xFFA9C2B9), fontSize = 11.sp, modifier = Modifier.padding(bottom = 3.dp))
        }
    }
}

@Composable
private fun SlaCard(
    order: OpsOrder,
    nowMs: Long,
    candidates: List<OpsCandidate>,
    onOpenTimeline: () -> Unit,
    onAssign: () -> Unit,
) {
    val c = GuardTheme.colors
    val urgent = SlaRules.isOverdue(order.createdAt, nowMs)
    val elapsed = SlaRules.elapsedSeconds(order.createdAt, nowMs)
    val meter = SlaRules.meterPercent(order.createdAt, nowMs)
    val eligible = candidates.filter { it.eligible }
    val eligibleNames = eligible.map { it.name }

    Row(
        Modifier
            .fillMaxWidth()
            .padding(top = 10.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, if (urgent) Color(0xFFEBC3B9) else c.line, RoundedCornerShape(16.dp))
            .height(IntrinsicSize.Min),
    ) {
        if (urgent) {
            Box(Modifier.width(4.dp).fillMaxHeight().background(c.danger))
        }
        Column(Modifier.weight(1f).padding(horizontal = 14.dp, vertical = 14.dp)) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                StatusTag(
                    text = "已等 ${SlaRules.elapsedClock(elapsed)}" + if (urgent) " · 超时" else "",
                    tone = if (urgent) GuardTagTone.Danger else GuardTagTone.Amber,
                    dot = urgent,
                )
                Text(order.orderNo, fontSize = 11.sp, color = c.muted, style = GuardNumberStyle)
            }
            Spacer(Modifier.height(8.dp))
            Text(OpsDisplay.orderTitle(order), fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 21.sp)
            Spacer(Modifier.height(4.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Default.Place, contentDescription = null, tint = c.brand, modifier = Modifier.size(13.dp))
                Spacer(Modifier.width(5.dp))
                Text(
                    "${OpsDisplay.hospitalLine(order)} · ${OpsDisplay.scheduleLabel(order, nowMs)}",
                    fontSize = 12.sp,
                    color = c.muted,
                    lineHeight = 17.sp,
                )
            }
            Spacer(Modifier.height(4.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Default.DateRange, contentDescription = null, tint = c.brand, modifier = Modifier.size(13.dp))
                Spacer(Modifier.width(5.dp))
                Text(OpsDisplay.feeLine(order), fontSize = 12.sp, color = c.muted, lineHeight = 17.sp)
            }
            Spacer(Modifier.height(11.dp))
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(5.dp)
                    .clip(RoundedCornerShape(5.dp))
                    .background(c.wall2),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth((meter / 100f).coerceIn(0.02f, 1f))
                        .height(5.dp)
                        .clip(RoundedCornerShape(5.dp))
                        .background(if (urgent) c.danger else c.amber),
                )
            }
            Spacer(Modifier.height(6.dp))
            if (urgent) {
                Text(
                    buildAnnotatedString {
                        withStyle(SpanStyle(color = c.danger, fontWeight = FontWeight.Bold)) {
                            append(SlaRules.remainingLabel(order.createdAt, nowMs))
                        }
                        append(" 到 15 分钟改派 / 退款线；当前可派 ${candidates.size} 名陪护员，尚未指派")
                    },
                    fontSize = 11.5.sp,
                    color = c.muted,
                    lineHeight = 17.sp,
                )
            } else if (elapsed < 120) {
                val left = (SlaRules.WARN_SECONDS - elapsed).coerceAtLeast(0L)
                Text(
                    "可派 ${candidates.size} 人，尚未指派；距 5 分钟告警线还有 ${SlaRules.elapsedClock(left)}",
                    fontSize = 11.5.sp,
                    color = c.muted,
                    lineHeight = 17.sp,
                )
            } else {
                val expiringNote = eligible.firstOrNull { it.credentialLine.contains("到期") }?.credentialLine
                    ?.substringAfter("· ", "")
                Text(
                    "可派 ${eligible.size} 人：${eligibleNames.joinToString("、").ifBlank { "暂无" }}" +
                        if (expiringNote != null) "（$expiringNote）" else "",
                    fontSize = 11.5.sp,
                    color = c.muted,
                    lineHeight = 17.sp,
                )
            }
            Spacer(Modifier.height(11.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                GuardButton(
                    text = "时间线",
                    onClick = onOpenTimeline,
                    variant = GuardButtonVariant.Ghost,
                    size = GuardButtonSize.Small,
                )
                GuardButton(
                    text = "立即指派",
                    onClick = onAssign,
                    modifier = Modifier.weight(1f),
                    size = GuardButtonSize.Small,
                )
            }
        }
    }
}

/** 指派/改派弹层：候选人可派判断 + 原因（写入审计日志）。 */
@Composable
fun AssignSheet(
    order: OpsOrder,
    repo: OpsRepository,
    nowMs: Long,
    onDismiss: () -> Unit,
    onAssigned: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val reassign = SlaRules.canReassign(order)
    val candidates = remember(order.id, order.caregiverId) { repo.candidatesFor(order) }
    var selectedId by remember(order.id) {
        mutableStateOf(candidates.firstOrNull { it.eligible }?.caregiverId ?: "")
    }
    var reason by remember(order.id) {
        mutableStateOf(
            if (order.remark.contains("护理员证")) "夜班需护理员证；优先安排休息间隔充足的护理员。"
            else "按距离与资质匹配，优先派单。",
        )
    }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }
    val elapsed = SlaRules.elapsedSeconds(order.createdAt, nowMs)

    GuardSheet(onDismiss) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f)) {
                Text("指派陪护员", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                Spacer(Modifier.height(3.dp))
                Text(
                    "${order.orderNo} · ${order.skuName}" +
                        if (order.caregiverPayCents > 0) " · 到手 ${GuardMoney.yuan(order.caregiverPayCents)}" else "",
                    fontSize = 11.5.sp,
                    color = c.faint,
                )
            }
            Box(
                Modifier
                    .size(32.dp)
                    .clip(CircleShape)
                    .border(1.dp, c.line, CircleShape)
                    .clickable { onDismiss() },
                contentAlignment = Alignment.Center,
            ) {
                Text("×", fontSize = 18.sp, color = c.ink)
            }
        }
        Spacer(Modifier.height(12.dp))
        GuardAlert(tone = GuardTagTone.Amber) {
            Text(
                if (reassign) "改派会取消当前邀约并重新发起 90 秒邀约；改派原因写入审计日志。"
                else "发出邀约后 90 秒内未响应自动释放；当前已等 ${SlaRules.elapsedClock(elapsed)}，15 分钟未派出需改派或退款。",
                fontSize = 11.5.sp,
                color = c.amberInk,
                lineHeight = 18.sp,
            )
        }
        Spacer(Modifier.height(10.dp))
        candidates.forEach { cand ->
            val selected = cand.caregiverId == selectedId && cand.eligible
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 8.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(if (selected) c.brandSoft else if (cand.eligible) c.surface else c.surfaceAlt)
                    .border(
                        if (selected) 1.5.dp else 1.dp,
                        if (selected) c.brand else c.line,
                        RoundedCornerShape(12.dp),
                    )
                    .clickable(enabled = cand.eligible) { selectedId = cand.caregiverId }
                    .padding(horizontal = 11.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                if (cand.eligible) {
                    GuardAvatar(text = cand.name, size = 34.dp)
                } else {
                    Box(
                        Modifier.size(34.dp).clip(CircleShape).background(c.surfaceAlt),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(cand.name.take(1), color = c.faint, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold)
                    }
                }
                Spacer(Modifier.width(10.dp))
                Column(Modifier.weight(1f)) {
                    Text(
                        "${cand.name} · ${cand.title} · ${cand.ratingLabel}",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold,
                        color = if (cand.eligible) c.ink else c.muted,
                        lineHeight = 18.sp,
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(cand.detailLine, fontSize = 11.5.sp, color = c.muted, lineHeight = 16.sp)
                    Spacer(Modifier.height(2.dp))
                    Text(
                        cand.credentialLine,
                        fontSize = 11.5.sp,
                        fontWeight = if (cand.eligible) FontWeight.SemiBold else FontWeight.Bold,
                        color = if (cand.eligible) c.brand else c.danger,
                        lineHeight = 16.sp,
                    )
                }
                Spacer(Modifier.width(8.dp))
                if (cand.eligible) {
                    GuardRadioDot(selected = selected, modifier = Modifier.padding(top = 8.dp))
                } else {
                    StatusTag(text = "不可派", tone = GuardTagTone.Danger, dot = false)
                }
            }
        }
        Spacer(Modifier.height(12.dp))
        GuardTextField(
            value = reason,
            onValueChange = { reason = it },
            label = "指派原因（写入审计日志）",
            placeholder = "请填写指派原因",
            singleLine = false,
            minLines = 2,
        )
        if (error != null) {
            Spacer(Modifier.height(10.dp))
            GuardAlert(tone = GuardTagTone.Danger) { Text(error ?: "", fontSize = 11.5.sp, color = c.danger) }
        }
        Spacer(Modifier.height(12.dp))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            GuardButton(text = "取消", onClick = onDismiss, variant = GuardButtonVariant.Ghost)
            GuardButton(
                text = if (reassign) "确认改派并发起邀约" else "确认指派并发起邀约",
                onClick = {
                    val target = candidates.firstOrNull { it.caregiverId == selectedId && it.eligible }
                    if (target == null) {
                        error = "请选择一位可派单的陪护员"
                        return@GuardButton
                    }
                    if (reason.trim().isEmpty()) {
                        error = "请填写指派原因"
                        return@GuardButton
                    }
                    error = null
                    loading = true
                    scope.launch {
                        val result = repo.assignOrder(order.id, target.caregiverId, reason, reassign = reassign)
                        loading = false
                        when (result) {
                            is ApiResult.Success -> {
                                showToast(context, "已向 ${result.data.caregiverName} 发出邀约 · 90 秒内未响应自动释放")
                                onAssigned(result.data.caregiverName)
                            }
                            is ApiResult.Failure -> error = ErrorMessages.describe(result.error)
                        }
                    }
                },
                modifier = Modifier.weight(1f),
                loading = loading,
            )
        }
    }
}
