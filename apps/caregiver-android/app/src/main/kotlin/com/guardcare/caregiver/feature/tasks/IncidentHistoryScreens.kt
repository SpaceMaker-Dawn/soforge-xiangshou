package com.guardcare.caregiver.feature.tasks

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.ui.JobCard
import com.guardcare.caregiver.ui.TaskRow
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.data.model.IncidentRequest
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState
import kotlinx.coroutines.launch

@Composable
fun IncidentScreen(
    repo: CaregiverRepository,
    taskId: String,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by repo.tasks.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: tasks.firstOrNull { !it.history && it.status in setOf(OrderStatus.IN_SERVICE, OrderStatus.ACCEPTED, OrderStatus.EN_ROUTE) }
    var showSosConfirm by remember { mutableStateOf(false) }
    var type by rememberSaveable { mutableStateOf("患者身体不适") }
    var level by rememberSaveable { mutableStateOf("一般 · 可继续服务") }
    var description by rememberSaveable { mutableStateOf("") }
    val types = listOf("患者身体不适", "患者走失", "物品遗失", "与他人冲突", "其他")
    val levels = listOf("一般 · 可继续服务", "紧急 · 已暂停服务")

    if (task == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("异常与 SOS", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("当前没有可上报异常的订单", color = c.muted)
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("异常与 SOS", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "提交异常上报",
                    onClick = {
                        if (description.trim().length < 5) {
                            showToast(context, "请写清时间、地点、现状与已做的处理")
                            return@GuardButton
                        }
                        scope.launch {
                            val r = repo.reportIncident(IncidentRequest(task.id, type, level, description.trim(), sos = false))
                            when (r) {
                                is ApiResult.Success -> showToast(context, "异常已上报，本单结算已冻结，值班调度会跟进")
                                is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    size = GuardButtonSize.Large,
                    variant = GuardButtonVariant.Danger,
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
                .padding(bottom = 16.dp),
        ) {
            // SOS 面板
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.danger)
                    .padding(16.dp),
            ) {
                Text("SOS · 紧急求助", fontSize = 19.sp, fontWeight = FontWeight.ExtraBold, color = Color.White)
                Spacer(Modifier.height(5.dp))
                Text(
                    "遇到患者突发病情变化、走失、冲突等紧急情况：先找现场医护人员，再点这里。系统会同时通知值班调度与家属，并附带当前位置。",
                    fontSize = 12.5.sp,
                    color = Color(0xFFFBE4DE),
                    lineHeight = 20.sp,
                )
                Spacer(Modifier.height(13.dp))
                Row(
                    Modifier
                        .fillMaxWidth()
                        .height(54.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(Color.White)
                        .clickable { showSosConfirm = true },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center,
                ) {
                    Text("一键上报 SOS", color = c.danger, fontSize = 16.sp, fontWeight = FontWeight.ExtraBold)
                }
            }

            SectionHeader(title = "异常上报", trailing = "非紧急 · 2 小时内回复")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                types.take(3).forEach { item -> GuardChip(text = item, selected = type == item, onClick = { type = item }) }
            }
            Spacer(Modifier.height(7.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                types.drop(3).forEach { item -> GuardChip(text = item, selected = type == item, onClick = { type = item }) }
            }
            Spacer(Modifier.height(10.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                levels.forEach { item -> GuardChip(text = item, selected = level == item, onClick = { level = item }) }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = description,
                onValueChange = { description = it },
                label = "发生了什么",
                placeholder = "写清时间、地点、现状、已做的处理",
                singleLine = false,
                minLines = 4,
            )
            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("现场照片（选填）")
            Box(
                Modifier
                    .width(96.dp)
                    .height(96.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(c.surfaceAlt)
                    .border(1.dp, c.lineStrong, RoundedCornerShape(12.dp))
                    .clickable { showToast(context, "演示：已添加现场照片占位（仅经私有桶上传）") },
                contentAlignment = Alignment.Center,
            ) {
                Text("＋ 添加照片", fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
            }
            Spacer(Modifier.height(14.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("只要建了事故工单，系统会自动冻结本单结算，直到核实关闭；不要私下承诺赔偿或与家属争执。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(10.dp))
            Text("当前订单：${task.orderNo} · ${task.patientName} · ${task.skuName}", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(8.dp))
        }
    }

    if (showSosConfirm) {
        AlertDialog(
            onDismissRequest = { showSosConfirm = false },
            containerColor = c.surface,
            title = { Text("确认上报 SOS？", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink) },
            text = {
                Text("将同时通知值班调度与家属，并附带当前位置与订单信息（${task.orderNo}）；本单结算会自动冻结，直到核实关闭。", fontSize = 13.sp, color = c.muted, lineHeight = 20.sp)
            },
            confirmButton = {
                TextButton(onClick = {
                    showSosConfirm = false
                    scope.launch {
                        val r = repo.reportIncident(
                            IncidentRequest(
                                orderId = task.id,
                                type = "SOS 紧急求助",
                                level = "紧急 · 已暂停服务",
                                description = description.ifBlank { "SOS 紧急求助：请立即联系值班调度与家属" },
                                sos = true,
                            ),
                        )
                        when (r) {
                            is ApiResult.Success -> showToast(context, "SOS 已上报，值班调度与家属已收到通知；本单结算已冻结")
                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                        }
                    }
                }) {
                    Text("确认上报", color = c.danger, fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showSosConfirm = false }) {
                    Text("取消", color = c.muted)
                }
            },
        )
    }
}

@Composable
fun HistoryTaskScreen(
    repo: CaregiverRepository,
    taskId: String,
    onBack: () -> Unit,
    onOpenEarnDetail: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val tasks by repo.tasks.collectAsState()
    val earnings by repo.earnings.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: tasks.firstOrNull { it.history }
    if (task == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("任务详情", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("未找到历史任务", color = c.muted)
            }
        }
        return
    }
    val earning = earnings.firstOrNull { it.orderNo == task.orderNo }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("任务详情", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(text = "返回任务", onClick = onBack, variant = GuardButtonVariant.Ghost)
                GuardButton(
                    text = "看收益明细",
                    onClick = { onOpenEarnDetail(earning?.id ?: "") },
                    modifier = Modifier.weight(1f),
                    enabled = earning != null,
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
                .padding(bottom = 16.dp),
        ) {
            JobCard(task = task)

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Text("服务记录", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(10.dp))
                    task.timeline.forEachIndexed { index, item ->
                        GuardTimelineItem(
                            time = item.timeLabel,
                            title = item.title,
                            desc = item.desc,
                            state = if (item.current) TimelineState.Current else TimelineState.Done,
                            isLast = index == task.timeline.lastIndex,
                        )
                    }
                }
            }

            SectionHeader(title = "任务清单快照", trailing = "${task.doneCount} / ${task.totalCount} 完成")
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    task.tasks.forEachIndexed { index, item ->
                        TaskRow(
                            title = item.title,
                            hint = item.hint,
                            done = item.done,
                            timeLabel = item.doneAtLabel ?: "—",
                            showDivider = index < task.tasks.lastIndex,
                        )
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard {
                Column {
                    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("订单实付", fontSize = 12.5.sp, color = c.muted)
                        Text(GuardMoney.yuan(task.orderPaidCents), fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
                    }
                    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("平台服务费", fontSize = 12.5.sp, color = c.muted)
                        Text(GuardMoney.yuan(task.platformFeeCents), fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
                    }
                    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("到手收益", fontSize = 12.5.sp, color = c.muted)
                        Text(GuardMoney.yuan(task.payCents), fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.brand, style = GuardNumberStyle)
                    }
                    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("结算状态", fontSize = 12.5.sp, color = c.muted)
                        StatusTag(
                            text = if (task.settlementStatus == "FROZEN") "已冻结" else "待结算",
                            tone = if (task.settlementStatus == "FROZEN") GuardTagTone.Danger else GuardTagTone.Amber,
                            dot = false,
                        )
                    }
                }
            }

            task.reviewStars?.let { stars ->
                Spacer(Modifier.height(12.dp))
                GuardCard {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("家属评价", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, modifier = Modifier.weight(1f))
                            Text("★".repeat(stars), color = c.amber, fontSize = 15.sp)
                        }
                        task.reviewText?.takeIf { it.isNotBlank() }?.let { text ->
                            Spacer(Modifier.height(6.dp))
                            Text("“$text”", fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
                        }
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
        }
    }
}
