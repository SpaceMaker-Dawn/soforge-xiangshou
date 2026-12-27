package com.guardcare.caregiver.feature.mine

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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DateRange
import androidx.compose.material.icons.filled.ExitToApp
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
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
import com.guardcare.caregiver.BuildConfig
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.caregiver.ui.CaregiverBottomBar
import com.guardcare.caregiver.ui.MenuDivider
import com.guardcare.caregiver.ui.MenuList
import com.guardcare.caregiver.ui.MenuRow
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.CaregiverSchedule
import com.guardcare.data.model.Credential
import com.guardcare.data.model.ScheduleDay
import com.guardcare.data.policy.ScheduleRules
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.AvatarTone
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState
import kotlinx.coroutines.launch

@Composable
fun MineScreen(
    repo: CaregiverRepository,
    onOpenHall: () -> Unit,
    onOpenTasks: () -> Unit,
    onOpenEarnings: () -> Unit,
    onOpenCredentials: () -> Unit,
    onOpenSchedule: () -> Unit,
    onLogout: suspend () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val profile by repo.profile.collectAsState()
    val credentials by repo.credentials.collectAsState()
    val earnings by repo.earnings.collectAsState()
    val schedule by repo.schedule.collectAsState()
    // 累计应得按 payableCents（计提 − 扣减）汇总，与收益页同口径，见 EarningsSummary。
    val accrued = earnings.filter { it.status == "ACCRUED" }.sumOf { it.payableCents }
    val ratingText = profile?.rating?.let { "%.1f".format(it) } ?: "未读取"
    val completedText = profile?.completedOrders?.toString() ?: "未读取"
    // 准时率 /caregiver/me 没有数据源，只有演示模式填充，远程模式这一格显示「未接入」。
    val onTimeText = profile?.onTimeRate?.toString() ?: "未接入"
    val identityLine = listOf(profile?.title.orEmpty(), profile?.locationLine.orEmpty()).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "岗位信息未读取" }
    val countyLine = profile?.countyName.orEmpty()
    val availableDays = schedule?.days?.count { ScheduleRules.isAvailable(it.value) } ?: 0

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CaregiverBottomBar(Routes.MINE) { route ->
                when (route) {
                    Routes.HALL -> onOpenHall()
                    Routes.TASKS -> onOpenTasks()
                    Routes.EARNINGS -> onOpenEarnings()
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
                .padding(top = 6.dp, bottom = 16.dp),
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.ink)
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // 头像字：服务端不下发 avatarText，取真实姓名首字，读不到时只给中性「护」。
                val avatar = profile?.avatarText.orEmpty().ifBlank { profile?.name.orEmpty().trim().take(1) }.ifBlank { "护" }
                GuardAvatar(text = avatar, size = 48.dp, tone = AvatarTone.Amber)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(profile?.name?.takeIf { it.isNotBlank() } ?: "未读取", fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFF2F6F3))
                    Spacer(Modifier.height(2.dp))
                    Text(
                        identityLine,
                        fontSize = 12.sp,
                        color = Color(0xFFA9C2B9),
                    )
                }
                Text("›", fontSize = 22.sp, color = Color(0xFF9FB8AF))
            }

            Spacer(Modifier.height(12.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                com.guardcare.designsystem.StatTile("评分", ratingText, modifier = Modifier.weight(1f))
                com.guardcare.designsystem.StatTile("累计服务", completedText, unit = if (completedText == "未读取") null else "单", modifier = Modifier.weight(1f))
                com.guardcare.designsystem.StatTile("准时率", onTimeText, unit = if (onTimeText == "未接入") null else "%", modifier = Modifier.weight(1f))
            }

            SectionHeader(title = "我的资质", trailing = "到期自动停派单")
            MenuList {
                credentials.forEachIndexed { index, cred ->
                    CredentialRow(cred)
                    if (index < credentials.lastIndex) MenuDivider()
                }
            }
            Spacer(Modifier.height(10.dp))
            GuardButton(
                text = "＋ 更新资质",
                onClick = onOpenCredentials,
                modifier = Modifier.fillMaxWidth(),
                variant = GuardButtonVariant.Ghost,
            )

            Spacer(Modifier.height(14.dp))
            MenuList {
                MenuRow(Icons.Default.Star, "我的收益", value = "待结算 ${GuardMoney.yuan(accrued)}", onClick = onOpenEarnings)
                MenuDivider()
                // 可接单时段没有读写接口（见 saveSchedule 说明），远程模式读不到时不显示「本周 0 天可接」。
                MenuRow(Icons.Default.DateRange, "可接单时段", value = if (schedule == null) null else "本周 $availableDays 天可接", onClick = onOpenSchedule)
                MenuDivider()
                // 培训与考试记录不在 /caregiver 契约内（无对应接口），值位留空，不写「已通过」。
                MenuRow(Icons.Default.List, "培训与考试", onClick = onOpenCredentials)
                MenuDivider()
                MenuRow(Icons.Default.Phone, "联系县站", onClick = {
                    showToast(context, "演示：正在接通${countyLine}县站值班电话（号码未在契约中下发）")
                })
                MenuDivider()
                MenuRow(Icons.Default.ExitToApp, "退出登录", danger = true, onClick = { scope.launch { onLogout() } })
            }
            Spacer(Modifier.height(14.dp))
            // 版本号取构建值，只在演示模式标注「演示」，远程模式不再自称演示端。
            Text(
                "守伴 GuardCare · 陪护接单端 v${BuildConfig.VERSION_NAME}${if (BuildConfig.DEMO_MODE) "（演示）" else ""}",
                fontSize = 11.5.sp,
                color = c.faint,
                modifier = Modifier.fillMaxWidth(),
                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            )
        }
    }
}

@Composable
fun CredentialRow(cred: Credential) {
    val c = GuardTheme.colors
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(cred.title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
            Spacer(Modifier.height(1.dp))
            Text(cred.detail, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp)
        }
        Spacer(Modifier.width(8.dp))
        StatusTag(
            text = cred.statusLabel,
            tone = if (cred.valid) GuardTagTone.Teal else GuardTagTone.Danger,
            dot = false,
        )
    }
}

@Composable
fun CredentialsScreen(
    repo: CaregiverRepository,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val credentials by repo.credentials.collectAsState()
    var showUpdate by remember { mutableStateOf(false) }
    var selectedType by remember { mutableStateOf(credentials.firstOrNull()?.type ?: "HEALTH_CERT") }
    var note by remember { mutableStateOf("") }

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "资质与证照",
                onBack = onBack,
                trailing = { StatusTag(text = "全部有效", tone = GuardTagTone.Teal, dot = false) },
            )
        },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "县站",
                    onClick = { showToast(context, "演示：正在接通青禾县站 400-000-0000 转 2") },
                    variant = GuardButtonVariant.Ghost,
                )
                GuardButton(text = "更新资质", onClick = { showUpdate = true }, modifier = Modifier.weight(1f))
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
            // 概览句按 GET /caregiver/credentials 的实际条数与有效数生成，不写死「四项全部有效」。
            GuardAlert(tone = if (credentials.isNotEmpty() && credentials.all { it.valid }) GuardTagTone.Teal else GuardTagTone.Amber) {
                Text(
                    if (credentials.isEmpty()) {
                        "资质记录未读取（接口无返回或尚未提交）。任一项过期，系统会自动停止派单与接单。"
                    } else {
                        "已读取 ${credentials.size} 项资质，其中 ${credentials.count { it.valid }} 项有效。"
                    },
                    fontSize = 12.sp,
                    color = c.brandDeep,
                    lineHeight = 19.sp,
                )
            }
            SectionHeader(title = "当前资质", trailing = "服务端硬校验")
            MenuList {
                credentials.forEachIndexed { index, cred ->
                    CredentialRow(cred)
                    if (index < credentials.lastIndex) MenuDivider()
                }
            }

            // 培训/复训没有查询接口（/caregiver 契约里只有 credential 记录），只展示 TRAINING_PASS 那条真实记录。
            val training = credentials.firstOrNull { it.type == "TRAINING_PASS" }
            SectionHeader(title = "培训与考核")
            MenuList {
                if (training == null) {
                    Text(
                        "暂无培训合格证记录；分数与复训计划由县站人工维护，端上不再展示演示值。",
                        fontSize = 12.sp,
                        color = c.faint,
                        lineHeight = 19.sp,
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 12.dp),
                    )
                } else {
                    CredentialRow(training)
                }
            }

            // 「最近更新」取资质的 submittedAt（Unix 毫秒）倒序前三条；服务端没返回时刻的记录不编日期。
            val recent = credentials.filter { it.submittedAt > 0 }.sortedByDescending { it.submittedAt }.take(3)
            SectionHeader(title = "最近更新")
            GuardCard {
                if (recent.isEmpty()) {
                    Text("暂无带提交时刻的资质更新记录", fontSize = 12.5.sp, color = c.faint)
                } else {
                    Column {
                        recent.forEachIndexed { index, cred ->
                            GuardTimelineItem(
                                GuardTime.formatMonthDay(cred.submittedAt),
                                "${cred.title} · ${cred.statusLabel}",
                                cred.detail.ifBlank { "县站人工核验" },
                                isLast = index == recent.lastIndex,
                            )
                        }
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            Text("证照原件仅县站审核角色可查看，你的手机号与证件号对家属端脱敏展示。", fontSize = 11.5.sp, color = c.faint, lineHeight = 18.sp)
            Spacer(Modifier.height(8.dp))
        }
    }

    if (showUpdate) {
        GuardSheet({ showUpdate = false }) {
            Text("更新资质", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(4.dp))
            Text("提交后进入人工审核，审核期间原有效资质仍按原有效期校验。", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(12.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                credentials.take(2).forEach { cred ->
                    GuardChip(text = cred.title, selected = selectedType == cred.type, onClick = { selectedType = cred.type })
                }
            }
            Spacer(Modifier.height(7.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                credentials.drop(2).forEach { cred ->
                    GuardChip(text = cred.title, selected = selectedType == cred.type, onClick = { selectedType = cred.type })
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = note,
                onValueChange = { note = it },
                label = "更新说明",
                placeholder = "例如：新健康证已上传，证号已脱敏",
                singleLine = false,
                minLines = 3,
            )
            Spacer(Modifier.height(14.dp))
            GuardButton(
                text = "提交更新",
                onClick = {
                    scope.launch {
                        when (val r = repo.updateCredential(selectedType, note)) {
                            is ApiResult.Success -> {
                                showToast(context, r.data)
                                showUpdate = false
                                note = ""
                            }
                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                        }
                    }
                },
                modifier = Modifier.fillMaxWidth(),
                size = GuardButtonSize.Large,
            )
        }
    }
}

@Composable
fun ScheduleScreen(
    repo: CaregiverRepository,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val stored by repo.schedule.collectAsState()
    var schedule by remember(stored) { mutableStateOf(stored ?: CaregiverSchedule(days = emptyList())) }
    val available = ScheduleRules.availableDayCount(schedule.days.map { it.value })

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("可接单时段", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "保存排班",
                    onClick = {
                        scope.launch {
                            when (repo.saveSchedule(schedule)) {
                                is ApiResult.Success -> showToast(context, "排班已保存，立即生效")
                                is ApiResult.Failure -> showToast(context, "保存失败，请稍后重试")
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
                .padding(horizontal = 16.dp)
                .padding(bottom = 16.dp),
        ) {
            Text("调度只会把你「可接单」的时段纳入推荐；24h 班后必须休息满 8 小时，系统会自动拦截不满足的派单。", fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
            Spacer(Modifier.height(12.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text("本周排班", fontSize = 11.5.sp, color = c.faint)
                StatusTag(text = "已选 $available 天可接单", tone = GuardTagTone.Teal, dot = false)
            }
            Spacer(Modifier.height(8.dp))
            MenuList {
                schedule.days.forEachIndexed { dayIndex, day ->
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Column {
                            Text(day.dayLabel, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                            Text(day.dateLabel, fontSize = 11.5.sp, color = c.faint)
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            ScheduleRules.options.forEach { (value, label) ->
                                val selected = day.value == value
                                Box(
                                    Modifier
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (selected) c.brand else Color.White)
                                        .border(1.dp, if (selected) c.brand else c.line, RoundedCornerShape(8.dp))
                                        .clickable {
                                            schedule = schedule.copy(
                                                days = schedule.days.mapIndexed { index, item ->
                                                    if (index == dayIndex) item.copy(value = value) else item
                                                },
                                            )
                                        }
                                        .padding(horizontal = 8.dp, vertical = 5.dp),
                                ) {
                                    Text(
                                        label,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = if (selected) Color.White else c.muted,
                                    )
                                }
                            }
                        }
                    }
                    if (dayIndex < schedule.days.lastIndex) MenuDivider()
                }
            }

            SectionHeader(title = "接单偏好", trailing = "随时可改")
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                GuardChip(
                    text = "可接夜班（持护理员证）",
                    selected = schedule.nightShiftAllowed,
                    onClick = { schedule = schedule.copy(nightShiftAllowed = true) },
                )
                GuardChip(
                    text = "只接白班",
                    selected = !schedule.nightShiftAllowed,
                    onClick = { schedule = schedule.copy(nightShiftAllowed = false) },
                )
            }

            SectionHeader(title = "新单提醒", trailing = "抢单池推送方式")
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                listOf("15 分钟前", "30 分钟前", "1 小时前").forEach { lead ->
                    GuardChip(
                        text = lead,
                        selected = schedule.notifyLead == lead,
                        onClick = { schedule = schedule.copy(notifyLead = lead) },
                    )
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardAlert(tone = GuardTagTone.Info) {
                Text("排班变更立即生效，已接受的订单不受影响；如需取消已接订单，请提前联系值班调度处理，不要私下转单。", fontSize = 12.sp, color = c.info, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(10.dp))
        }
    }
}
