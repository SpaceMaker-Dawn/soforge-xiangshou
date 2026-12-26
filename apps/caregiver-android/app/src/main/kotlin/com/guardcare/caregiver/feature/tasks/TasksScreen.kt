package com.guardcare.caregiver.feature.tasks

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
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Send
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.caregiver.ui.CaregiverBottomBar
import com.guardcare.caregiver.ui.FlowRowItem
import com.guardcare.caregiver.ui.JobCard
import com.guardcare.caregiver.ui.MenuList
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.TaskProgress
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag

@Composable
fun TasksScreen(
    repo: CaregiverRepository,
    onOpenHall: () -> Unit,
    onOpenEarnings: () -> Unit,
    onOpenMine: () -> Unit,
    onOpenCheck: (String) -> Unit,
    onOpenNav: (String) -> Unit,
    onOpenTaskList: (String) -> Unit,
    onOpenHandover: (String) -> Unit,
    onOpenIncident: (String) -> Unit,
    onOpenHistory: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val tasks by repo.tasks.collectAsState()
    val active = tasks.firstOrNull { !it.history && it.status in setOf(OrderStatus.ACCEPTED, OrderStatus.EN_ROUTE, OrderStatus.IN_SERVICE, OrderStatus.PENDING_CONFIRM) }
    val completed = tasks.filter { it.history || it.status == OrderStatus.COMPLETED }

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CaregiverBottomBar(Routes.TASKS) { route ->
                when (route) {
                    Routes.HALL -> onOpenHall()
                    Routes.EARNINGS -> onOpenEarnings()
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
            Row(
                Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 12.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column {
                    Text("我的任务", fontSize = 11.5.sp, fontWeight = FontWeight.Bold, color = c.muted, letterSpacing = 1.sp)
                    Spacer(Modifier.height(3.dp))
                    Text("今天这单，\n做到哪一步了", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 29.sp)
                }
                Row(
                    modifier = Modifier
                        .padding(top = 6.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(c.dangerSoft)
                        .clickable { onOpenIncident(active?.id ?: "") }
                        .padding(horizontal = 11.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("SOS", color = c.danger, fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
                }
            }

            if (active == null) {
                GuardEmptyState(
                    title = "当前没有进行中的任务",
                    description = "去接单大厅看看可抢单池，接受邀约后会出现在这里。",
                    actionText = "去接单大厅",
                    onAction = onOpenHall,
                )
            } else {
                JobCard(
                    task = active,
                    onClick = {
                        if (active.status == OrderStatus.IN_SERVICE || active.status == OrderStatus.PENDING_CONFIRM) onOpenTaskList(active.id) else onOpenNav(active.id)
                    },
                )
                Spacer(Modifier.height(12.dp))
                MenuList {
                    FlowRowItem(
                        icon = Icons.Default.CheckCircle,
                        title = "上岗检查",
                        subtitle = "6 项硬校验全部通过 · 保险已生效",
                        endText = "通过",
                        onClick = { onOpenCheck(active.id) },
                    )
                    FlowDivider()
                    FlowRowItem(
                        icon = Icons.Default.Send,
                        title = "前往医院并签到",
                        subtitle = active.checkinAt?.let { "${GuardTime.formatClock(it)} 已签到 · 距离服务地点 ${active.checkinDistanceM ?: 0}m" }
                            ?: "到达后 500m 围栏内签到",
                        endText = if (active.checkinAt != null) "已签到" else "去签到",
                        iconTone = GuardTagTone.Teal,
                        onClick = { onOpenNav(active.id) },
                    )
                    FlowDivider()
                    FlowRowItem(
                        icon = Icons.Default.List,
                        title = "服务任务清单",
                        subtitle = TaskProgress.hint(active),
                        endText = if (active.handoverSubmitted) "已提交" else "继续",
                        iconTone = if (active.status == OrderStatus.IN_SERVICE) GuardTagTone.Amber else GuardTagTone.Plain,
                        onClick = { onOpenTaskList(active.id) },
                    )
                    FlowDivider()
                    FlowRowItem(
                        icon = Icons.Default.Lock,
                        title = "提交交接单",
                        subtitle = if (active.handoverSubmitted) "已提交，等待家属确认" else "服务结束后提交，家属线上确认",
                        endText = if (active.handoverSubmitted) "查看" else "去提交",
                        iconTone = GuardTagTone.Plain,
                        onClick = { onOpenHandover(active.id) },
                    )
                }
                Spacer(Modifier.height(12.dp))
                GuardAlert(tone = GuardTagTone.Teal) {
                    Text("定位只在 已接单 / 前往 / 服务中 三个状态开启，页面顶部会有常驻提示；离开服务状态后自动停止上报。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                }
            }

            SectionHeader(title = "已完成", trailing = "近 7 天")
            if (completed.isEmpty()) {
                Text("暂无已完成任务", fontSize = 12.5.sp, color = c.faint)
            } else {
                completed.forEach { task ->
                    EarnLikeRow(task = task, onOpen = { onOpenHistory(task.id) })
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun FlowDivider() {
    Box(Modifier.fillMaxWidth().padding(horizontal = 13.dp).height(1.dp).background(GuardTheme.colors.line))
}

@Composable
private fun EarnLikeRow(task: CaregiverTask, onOpen: () -> Unit) {
    val c = GuardTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 9.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(c.surface)
            .clickable { onOpen() }
            .padding(horizontal = 13.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Column(Modifier.weight(1f)) {
            Text("${task.skuName}", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
            Spacer(Modifier.height(2.dp))
            Text("${task.orderNo} · ${task.timeLabel}", fontSize = 11.5.sp, color = c.faint)
        }
        Spacer(Modifier.width(10.dp))
        Column(horizontalAlignment = Alignment.End) {
            Text(GuardMoney.yuan(task.payCents), fontSize = 17.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
            Spacer(Modifier.height(3.dp))
            StatusTag(text = if (task.settlementStatus == "FROZEN") "已冻结" else "待结算", tone = if (task.settlementStatus == "FROZEN") GuardTagTone.Danger else GuardTagTone.Amber, dot = false)
            Spacer(Modifier.height(3.dp))
            Text("任务详情 ›", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.brand, modifier = Modifier.clickable { onOpen() })
        }
    }
}

@Composable
fun CheckScreen(
    repo: CaregiverRepository,
    onBack: () -> Unit,
    onOpenNav: () -> Unit,
) {
    val c = GuardTheme.colors
    val eligibility by repo.eligibility.collectAsState()
    val checks = eligibility?.checks ?: emptyList()

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "上岗检查",
                onBack = onBack,
                trailing = { StatusTag(text = if (eligibility?.canAccept != false) "全部通过" else "未通过", tone = if (eligibility?.canAccept != false) GuardTagTone.Teal else GuardTagTone.Danger, dot = false) },
            )
        },
        bottomBar = {
            GuardActionBar {
                GuardButton(text = "返回", onClick = onBack, variant = GuardButtonVariant.Ghost)
                GuardButton(text = "查看签到位置", onClick = onOpenNav, modifier = Modifier.weight(1f))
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
            Text("以下 6 项由服务端逐项校验，任一项失效都会自动停止派单与接单。", fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
            Spacer(Modifier.height(12.dp))
            MenuList {
                checks.forEachIndexed { index, item ->
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        Box(
                            Modifier.padding(top = 1.dp).size(22.dp).clip(CircleShape).background(if (item.passed) c.brand else c.danger),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(if (item.passed) "✓" else "!", color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
                        }
                        Spacer(Modifier.width(11.dp))
                        Column(Modifier.weight(1f)) {
                            Text(item.title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                            Spacer(Modifier.height(1.dp))
                            Text(item.detail, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp)
                        }
                        Spacer(Modifier.width(8.dp))
                        StatusTag(text = item.statusLabel, tone = if (item.passed) GuardTagTone.Teal else GuardTagTone.Danger, dot = false)
                    }
                    if (index < checks.lastIndex) FlowDivider()
                }
            }
            Spacer(Modifier.height(14.dp))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(c.brandSoft)
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("✓", color = c.brandDark, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold)
                Spacer(Modifier.width(7.dp))
                Text("全部通过，可以开始本单服务", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.brandDeep)
            }
            Spacer(Modifier.height(12.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("服务边界：只做流程协助与生活照护。不判读检查结果、不建议用药、不做吸痰导尿换药等医疗护理。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(14.dp))
        }
    }
}
