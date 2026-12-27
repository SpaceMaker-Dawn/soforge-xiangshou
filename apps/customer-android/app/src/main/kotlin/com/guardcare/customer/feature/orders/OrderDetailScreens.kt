package com.guardcare.customer.feature.orders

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
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.GuardSheet
import com.guardcare.customer.ui.KeyValueRow
import com.guardcare.designsystem.LinkText
import com.guardcare.customer.ui.PhotosSheet
import com.guardcare.customer.ui.showToast
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.HandoverSheet
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OrderTimelineItem
import com.guardcare.data.model.ServicePhoto
import com.guardcare.data.policy.OrderProgress
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.DutyBar
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardPhotoTile
import com.guardcare.designsystem.GuardStarRow
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState
import kotlinx.coroutines.launch

@Composable
fun OrderDetailScreen(
    repo: CustomerRepository,
    orderId: String,
    onBack: () -> Unit,
    onOpenHandover: (String) -> Unit,
    onOpenAfterSales: (String) -> Unit,
    onOpenHistory: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val orders by repo.orders.collectAsState()
    val order = orders.firstOrNull { it.id == orderId } ?: orders.firstOrNull { OrderStatus.isActive(it.status) }
    var showPhotos by remember { mutableStateOf(false) }

    if (order == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar(title = "订单详情", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("未找到订单", color = c.muted, modifier = Modifier.padding(32.dp))
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "订单详情",
                onBack = onBack,
                trailing = { Text(order.orderNo, fontSize = 11.5.sp, color = c.muted, style = GuardNumberStyle) },
            )
        },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "客服",
                    onClick = { showToast(context, "演示：正在接通守伴客服 400-000-0000") },
                    variant = GuardButtonVariant.Ghost,
                )
                GuardButton(
                    text = if (order.isCompleted) "查看评价 / 交接单" else "查看交接单",
                    onClick = { onOpenHandover(order.id) },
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
            if (!order.isCompleted) {
                DutyBar(
                    liveLabel = if (order.status == OrderStatus.PENDING_CONFIRM) "服务已完成 · 待你确认" else if (order.status == OrderStatus.IN_SERVICE) "值守中 · 陪诊进行中" else OrderStatus.label(order.status),
                    orderNo = order.orderNo,
                    title = order.dutyTitle ?: OrderStatus.label(order.status),
                    time = order.dutyTimeLabel ?: "",
                    meta = "${order.patientName} ${order.skuName} · 陪护员 ${order.caregiverName ?: "待指派"}",
                    foot = order.dutyFoot ?: "",
                    actionText = if (order.photos.isNotEmpty()) "记录照片" else null,
                    onAction = { showPhotos = true },
                )
            } else {
                DutyBar(
                    liveLabel = "已完成 · 家属已确认",
                    orderNo = order.orderNo,
                    title = "${order.skuName} · ${order.patientName}",
                    time = order.dutyTimeLabel ?: "",
                    meta = "${order.scheduledDateLabel} ${order.scheduledSlotLabel} · ${order.hospitalName}",
                    foot = "陪护员 ${order.caregiverName ?: "—"} · 实付 ${GuardMoney.yuan(order.paidCents)}",
                    actionText = if (order.photos.isNotEmpty()) "记录照片" else null,
                    onAction = { showPhotos = true },
                )
            }

            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 10.dp, vertical = 14.dp)) {
                OrderSteps(order = order)
            }

            val caregiverName = order.caregiverName
            if (caregiverName != null) {
                Spacer(Modifier.height(12.dp))
                GuardCard {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            GuardAvatar(text = caregiverName, size = 42.dp)
                            Spacer(Modifier.width(11.dp))
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.Bottom) {
                                    Text(caregiverName, fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                                    Spacer(Modifier.width(5.dp))
                                    Text(order.caregiverTitle ?: "陪护员", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
                                }
                                Spacer(Modifier.height(2.dp))
                                Text(order.caregiverStats ?: "", fontSize = 12.sp, color = c.muted)
                            }
                            IconButton(
                                onClick = { showToast(context, "演示：正在拨打 $caregiverName ${order.caregiverPhoneMasked ?: ""}") },
                                modifier = Modifier.size(36.dp).clip(CircleShape).border(1.dp, c.line, CircleShape),
                            ) {
                                Icon(Icons.Default.Phone, contentDescription = "联系陪护员", tint = c.ink, modifier = Modifier.size(18.dp))
                            }
                        }
                        if (order.caregiverTags.isNotEmpty()) {
                            Spacer(Modifier.height(10.dp))
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                order.caregiverTags.take(4).forEachIndexed { index, tag ->
                                    StatusTag(
                                        text = tag,
                                        tone = if (index < 2) GuardTagTone.Teal else GuardTagTone.Outline,
                                        dot = false,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            if (order.status == OrderStatus.PENDING_CONFIRM) {
                Spacer(Modifier.height(12.dp))
                GuardAlert(tone = GuardTagTone.Amber) {
                    Text("陪护员已提交交接单。请核对服务记录，24 小时内未确认将自动确认。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Text("交接记录", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(12.dp))
                    order.timeline.forEachIndexed { index, item ->
                        GuardTimelineItem(
                            time = item.timeLabel,
                            title = item.title,
                            desc = item.desc,
                            state = when {
                                item.current -> TimelineState.Current
                                item.done -> TimelineState.Done
                                else -> TimelineState.Todo
                            },
                            isLast = index == order.timeline.lastIndex,
                        )
                    }
                    if (order.photos.isNotEmpty()) {
                        Spacer(Modifier.height(8.dp))
                        LinkText(text = "查看服务记录（${order.photos.size} 张照片） ›", onClick = { showPhotos = true })
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Text("订单信息", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(4.dp))
                    KeyValueRow("服务", "${order.skuName}（${order.scheduledSlotLabel}）", divider = false)
                    // 年龄/关系可能未随快照下发（共享单只给脱敏姓名），缺字段就少拼一段而不是补假值。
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
                    KeyValueRow(
                        "合同 / 同意书",
                        order.contractVersion.takeIf { it.isNotBlank() }?.let { "$it 已签署" } ?: "订单未回传版本",
                    )
                    // 支付渠道由服务端支付单记录决定，客户端不臆断「微信支付」已到账。
                    KeyValueRow(
                        "实付",
                        "${GuardMoney.yuan(order.paidCents.takeIf { it > 0 } ?: order.totalCents)} · ${if (order.paymentStatus == "PAID") "已支付" else "支付状态 ${order.paymentStatus.ifBlank { "未回传" }}"}",
                    )
                }
            }

            Spacer(Modifier.height(10.dp))
            Text("陪诊员只做流程协助与记录，不判读检查结果、不建议用药、不替代家属签字。遇到异常，陪护员会先联系护士，再同步给你与运营。", fontSize = 11.5.sp, color = c.faint, lineHeight = 18.sp)
            Spacer(Modifier.height(10.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text("对服务有疑问？", fontSize = 11.5.sp, color = c.faint)
                LinkText(text = "申请售后 ›", onClick = { onOpenAfterSales(order.id) })
            }
            if (order.isCompleted) {
                Spacer(Modifier.height(8.dp))
                LinkText(text = "查看历史订单完整详情 ›", onClick = { onOpenHistory(order.id) })
            }
        }
    }

    if (showPhotos && order.photos.isNotEmpty()) {
        PhotosSheet(photos = order.photos, onDismiss = { showPhotos = false })
    }
}

@Composable
private fun OrderSteps(order: CustomerOrder) {
    val c = GuardTheme.colors
    val labels = OrderProgress.steps
    val doneCount = OrderProgress.doneCount(order.status)
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
        labels.forEachIndexed { index, label ->
            val done = index < doneCount
            val now = OrderProgress.currentIndex(order.status) == index
            Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
                Box(Modifier.fillMaxWidth().height(12.dp), contentAlignment = Alignment.Center) {
                    if (index > 0) {
                        Box(
                            Modifier
                                .fillMaxWidth()
                                .height(1.5.dp)
                                .background(if (done || now) c.brand else c.line)
                                .padding(start = 0.dp),
                        )
                    }
                    Box(
                        Modifier
                            .size(11.dp)
                            .clip(CircleShape)
                            .background(if (done) c.brand else if (now) c.amber else c.surface)
                            .border(1.5.dp, if (done) c.brand else if (now) c.amber else c.lineStrong, CircleShape),
                    )
                }
                Spacer(Modifier.height(5.dp))
                Text(
                    label,
                    fontSize = 10.5.sp,
                    fontWeight = if (now) FontWeight.ExtraBold else FontWeight.SemiBold,
                    color = if (now) c.amberInk else if (done) c.ink else c.faint,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
fun HandoverScreen(
    repo: CustomerRepository,
    orderId: String,
    onBack: () -> Unit,
    onConfirmed: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val order = orders.firstOrNull { it.id == orderId } ?: orders.firstOrNull { it.handover != null }
    val handover: HandoverSheet? = order?.handover

    if (order == null || handover == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar(title = "服务交接单", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("陪护员尚未提交交接单", color = c.muted)
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "服务交接单", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                if (order.isCompleted) {
                    GuardButton(text = "已确认完成", onClick = { onBack() }, modifier = Modifier.fillMaxWidth(), variant = GuardButtonVariant.Ghost)
                } else {
                    GuardButton(
                        text = "有异议",
                        onClick = {
                            scope.launch {
                                val r = repo.raiseObjection(order.id)
                                showToast(context, if (r is ApiResult.Success) "已记录异议，客服会在 10 分钟内联系你，结算已暂缓" else "提交失败，请稍后重试")
                            }
                        },
                        variant = GuardButtonVariant.Ghost,
                    )
                    GuardButton(
                        text = "确认完成",
                        onClick = {
                            scope.launch {
                                when (val r = repo.confirmComplete(order.id)) {
                                    is ApiResult.Success -> onConfirmed(order.id)
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                }
                            }
                        },
                        modifier = Modifier.weight(1f),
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
                .padding(bottom = 18.dp),
        ) {
            Row(Modifier.fillMaxWidth().padding(bottom = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text(if (order.isCompleted) "家属已确认 · 交接单已归档" else "陪护员已提交 · 请核对后确认", fontSize = 12.5.sp, color = c.muted)
                StatusTag(text = "留存 ${handover.retainYears} 年", tone = GuardTagTone.Teal, dot = false)
            }

            // 交接单纸面
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(6.dp))
                    .background(Color(0xFFFDFEFC))
                    .border(1.dp, c.line, RoundedCornerShape(6.dp))
                    .height(IntrinsicSize.Min),
            ) {
                Box(Modifier.width(4.dp).fillMaxHeight().background(c.brand))
                Column(Modifier.weight(1f).padding(start = 14.dp, end = 14.dp, top = 16.dp, bottom = 14.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.SpaceBetween) {
                        Column {
                            Text("守伴 · 服务交接单", fontSize = 16.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, letterSpacing = 0.3.sp)
                            Spacer(Modifier.height(2.dp))
                            Text("${handover.orderNo} / ${handover.dateLabel}", fontSize = 11.sp, color = c.muted, style = GuardNumberStyle)
                        }
                        StatusTag(text = handover.statusLabel, tone = if (handover.statusLabel == "已确认") GuardTagTone.Teal else GuardTagTone.Amber, dot = false)
                    }
                    Spacer(Modifier.height(10.dp))
                    Box(Modifier.fillMaxWidth().height(2.dp).background(c.ink))

                    PaperSection("服务信息") {
                        PaperKv("患者", handover.patientLine)
                        PaperKv("陪护员", handover.caregiverLine)
                        PaperKv("到院 / 结束", "${handover.timeRange}（${handover.durationLabel}）")
                    }
                    PaperSection("完成事项") {
                        handover.tasks.forEach { task ->
                            Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                                Box(
                                    Modifier.size(15.dp).clip(CircleShape).background(c.brandSoft),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text("✓", color = c.brand, fontSize = 9.sp, fontWeight = FontWeight.ExtraBold)
                                }
                                Spacer(Modifier.width(8.dp))
                                Text(task.name, fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink, modifier = Modifier.weight(1f))
                                Text(task.timeLabel, fontSize = 11.5.sp, color = c.muted, style = GuardNumberStyle)
                            }
                        }
                    }
                    PaperSection("服务记录") {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            handover.photos.take(3).forEachIndexed { index, photo ->
                                GuardPhotoTile(
                                    timeLabel = photo.timeLabel,
                                    label = photo.label,
                                    alt = index % 2 == 1,
                                    modifier = Modifier.weight(1f).height(86.dp),
                                )
                            }
                            repeat((3 - handover.photos.take(3).size).coerceAtLeast(0)) { Spacer(Modifier.weight(1f)) }
                        }
                    }
                    PaperSection("陪护员备注") {
                        Text(handover.note, fontSize = 12.5.sp, color = c.ink, lineHeight = 26.sp)
                    }
                    Spacer(Modifier.height(10.dp))
                    Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
                    Spacer(Modifier.height(10.dp))
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        Column {
                            Text("陪护员签字", fontSize = 11.sp, color = c.muted)
                            Text(
                                handover.signerName,
                                fontSize = 23.sp,
                                fontFamily = FontFamily.Serif,
                                fontWeight = FontWeight.SemiBold,
                                color = c.ink,
                                modifier = Modifier.rotate(-2f),
                            )
                        }
                        Text(
                            "${handover.signedAtLabel}\n${handover.locationLine}",
                            fontSize = 11.5.sp,
                            color = c.muted,
                            textAlign = TextAlign.End,
                            lineHeight = 17.sp,
                        )
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardAlert(tone = GuardTagTone.Teal) {
                Text("确认后订单完成，陪护员应得费用进入待结算（T+7 后可结算）。有异议请先联系客服，平台将暂缓结算并核实。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun PaperSection(title: String, content: @Composable () -> Unit) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth().padding(top = 12.dp)) {
        Text(title, fontSize = 11.sp, fontWeight = FontWeight.ExtraBold, color = c.muted, letterSpacing = 0.8.sp)
        Spacer(Modifier.height(5.dp))
        content()
    }
}

@Composable
private fun PaperKv(label: String, value: String) {
    val c = GuardTheme.colors
    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, fontSize = 12.sp, color = c.muted, modifier = Modifier.width(76.dp))
        Text(value, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, color = c.ink, textAlign = TextAlign.End, modifier = Modifier.weight(1f))
    }
}

@Composable
fun ReviewScreen(
    repo: CustomerRepository,
    orderId: String,
    onBack: () -> Unit,
    onSubmitted: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val order = orders.firstOrNull { it.id == orderId } ?: orders.firstOrNull { it.isCompleted }
    var stars by rememberSaveable { mutableIntStateOf(5) }
    var text by rememberSaveable { mutableStateOf("") }
    var selectedTags by remember { mutableStateOf(setOf("准时到院", "耐心细致", "记录清楚")) }
    val tagOptions = listOf("准时到院", "耐心细致", "沟通及时", "记录清楚", "熟悉医院")
    val rateLabel = when (stars) {
        5 -> "很放心，下次还找${order?.caregiverName?.take(1) ?: "他"}"
        4 -> "满意，服务到位"
        3 -> "一般，还可以更好"
        2 -> "不太满意"
        else -> "很不满意"
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "评价这次服务", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "提交评价",
                    onClick = {
                        val target = order ?: return@GuardButton
                        scope.launch {
                            when (val r = repo.submitReview(target.id, stars, selectedTags.toList(), text)) {
                                is ApiResult.Success -> onSubmitted()
                                is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    size = GuardButtonSize.Large,
                )
            }
        },
    ) { padding ->
        Column(
            Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp),
        ) {
            if (order != null) {
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp)) {
                    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                        GuardAvatar(text = order.caregiverName ?: "护", size = 42.dp)
                        Spacer(Modifier.height(8.dp))
                        Text("${order.caregiverName ?: "陪护员"} · ${order.skuName}", fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(2.dp))
                        Text("${order.scheduledDateLabel} ${order.scheduledSlotLabel} · ${order.hospitalName}", fontSize = 12.sp, color = c.muted)
                    }
                }
            }
            Spacer(Modifier.height(18.dp))
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                GuardStarRow(stars = stars, onSelect = { stars = it }, size = 38)
                Spacer(Modifier.height(8.dp))
                Text(rateLabel, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.brandDark)
            }
            Spacer(Modifier.height(14.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                tagOptions.take(3).forEach { tag ->
                    GuardChip(
                        text = tag,
                        selected = tag in selectedTags,
                        onClick = { selectedTags = if (tag in selectedTags) selectedTags - tag else selectedTags + tag },
                    )
                }
            }
            Spacer(Modifier.height(8.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                tagOptions.drop(3).forEach { tag ->
                    GuardChip(
                        text = tag,
                        selected = tag in selectedTags,
                        onClick = { selectedTags = if (tag in selectedTags) selectedTags - tag else selectedTags + tag },
                    )
                }
            }
            Spacer(Modifier.height(16.dp))
            GuardTextField(
                value = text,
                onValueChange = { text = it },
                label = "说两句（选填）",
                placeholder = "你的评价会帮到下一位在外地的子女",
                singleLine = false,
                minLines = 4,
            )
            Spacer(Modifier.height(10.dp))
            Text("评价将展示给其他家属，陪护员看不到你的手机号。", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(14.dp))
        }
    }
}

@Composable
fun DoneScreen(
    onOpenHandover: () -> Unit,
    onOpenHome: () -> Unit,
) {
    val c = GuardTheme.colors
    Scaffold(containerColor = c.canvas) { padding ->
        Column(
            Modifier.padding(padding).fillMaxSize().padding(horizontal = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Box(
                Modifier.size(72.dp).clip(CircleShape).background(c.brand),
                contentAlignment = Alignment.Center,
            ) {
                Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
            }
            Spacer(Modifier.height(18.dp))
            Text("这一单，妥了。", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(8.dp))
            Text("已完成确认，评价也已提交。\n陪护员的应得费用将在 T+7 后进入周结算。", fontSize = 13.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 21.sp)
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                GuardButton(text = "查看交接单", onClick = onOpenHandover, variant = GuardButtonVariant.Ghost)
                GuardButton(text = "返回首页", onClick = onOpenHome)
            }
        }
    }
}
