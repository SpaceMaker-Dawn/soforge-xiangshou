package com.guardcare.caregiver.feature.hall

import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.caregiver.ui.CaregiverBottomBar
import com.guardcare.caregiver.ui.EligibilityCard
import com.guardcare.caregiver.ui.JobCard
import com.guardcare.caregiver.ui.OfferCard
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.Offer
import com.guardcare.data.policy.EarningsSummary
import com.guardcare.data.policy.OfferFilter
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.LinkText
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.StatTile
import com.guardcare.designsystem.AvatarTone
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.util.Locale

@Composable
fun HallScreen(
    repo: CaregiverRepository,
    onOpenTasks: () -> Unit,
    onOpenEarnings: () -> Unit,
    onOpenMine: () -> Unit,
    onOpenCredentials: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val profile by repo.profile.collectAsState()
    val eligibility by repo.eligibility.collectAsState()
    val offers by repo.offers.collectAsState()
    val tasks by repo.tasks.collectAsState()
    val earnings by repo.earnings.collectAsState()
    var filter by remember { mutableStateOf(OfferFilter.ALL) }
    var sheetOffer by remember { mutableStateOf<Offer?>(null) }
    val activeTask = tasks.firstOrNull { !it.history && it.status == "IN_SERVICE" }
        ?: tasks.firstOrNull { !it.history && it.status in setOf("ACCEPTED", "EN_ROUTE", "PENDING_CONFIRM") }
    val monthIncome = EarningsSummary.from(earnings).settledCents
    val filteredOffers = offers.filter { OfferFilter.matches(filter, it.categoryFilter) }

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CaregiverBottomBar(Routes.HALL) { route ->
                when (route) {
                    Routes.TASKS -> onOpenTasks()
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
            // 大厅头部
            Row(
                Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column {
                    Text("${profile?.countyName ?: "青禾县"}站 · 陪护端", fontSize = 11.5.sp, fontWeight = FontWeight.Bold, color = c.muted, letterSpacing = 1.sp)
                    Spacer(Modifier.height(3.dp))
                    Text("下午好，${profile?.name?.drop(1) ?: "春梅"}", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                }
                GuardAvatar(text = profile?.avatarText ?: "梅", size = 42.dp, tone = AvatarTone.Ink)
            }

            EligibilityCard(
                title = if (eligibility?.canAccept != false) "资质全部有效，可接单" else "资质校验未通过，暂不可接单",
                subtitle = "健康证 ${eligibility?.healthCertExpiresOn ?: "2027-03-12"} 到期 · 保险本单已生效",
                trailing = { LinkText(text = "明细", onClick = onOpenCredentials) },
            )

            Spacer(Modifier.height(12.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                StatTile(
                    label = "今日进行中",
                    value = (if (activeTask != null) 1 else 0).toString(),
                    unit = "单",
                    modifier = Modifier.weight(1f),
                )
                StatTile(
                    label = "本月到手",
                    value = GuardMoney.yuanWithThousands(monthIncome),
                    modifier = Modifier.weight(1f),
                )
                StatTile(
                    label = "评分",
                    value = (profile?.rating ?: 4.9).toString(),
                    modifier = Modifier.weight(1f),
                )
            }

            if (activeTask != null) {
                SectionHeader(
                    title = "进行中的任务",
                    trailing = activeTask.checkinAt?.let { "${GuardTime.formatClock(it)} 已签到" } ?: activeTask.statusLabel,
                )
                JobCard(
                    task = activeTask,
                    onClick = onOpenTasks,
                    trailing = {
                        GuardButton(
                            text = "去任务",
                            onClick = onOpenTasks,
                            variant = GuardButtonVariant.Amber,
                            size = com.guardcare.designsystem.GuardButtonSize.Small,
                        )
                    },
                )
            }

            SectionHeader(
                title = "可抢单池",
                trailing = "${filteredOffers.size} 单可接",
                actionText = "刷新",
                onAction = {
                    scope.launch {
                        when (val r = repo.refreshOffers()) {
                            is ApiResult.Success -> showToast(context, "已刷新抢单池，邀约倒计时 90 秒")
                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                        }
                    }
                },
            )
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                OfferFilter.filters().forEach { item ->
                    GuardChip(text = item, selected = filter == item, onClick = { filter = item })
                }
            }
            if (filteredOffers.isEmpty()) {
                Spacer(Modifier.height(14.dp))
                Text("当前筛选下没有可接订单，试试切换筛选或点「刷新」。", fontSize = 12.5.sp, color = c.faint)
            } else {
                filteredOffers.forEach { offer ->
                    OfferCard(offer = offer, onOpen = { sheetOffer = offer })
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }

    sheetOffer?.let { offer ->
        OfferDetailSheet(
            offer = offer,
            onDismiss = { sheetOffer = null },
            onReject = {
                scope.launch {
                    when (val r = repo.rejectOffer(offer.id, "时间不合适")) {
                        is ApiResult.Success -> {
                            showToast(context, "已婉拒，该邀约已释放给其他陪护员")
                            sheetOffer = null
                        }
                        is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                    }
                }
            },
            onAccept = {
                scope.launch {
                    when (val r = repo.acceptOffer(offer.id)) {
                        is ApiResult.Success -> {
                            showToast(context, "接单成功，请按约定时间到岗")
                            sheetOffer = null
                            onOpenTasks()
                        }
                        is ApiResult.Failure -> {
                            showToast(context, ErrorMessages.describe(r.error))
                            sheetOffer = null
                        }
                    }
                }
            },
        )
    }
}

@Composable
private fun OfferDetailSheet(
    offer: Offer,
    onDismiss: () -> Unit,
    onReject: () -> Unit,
    onAccept: () -> Unit,
) {
    val c = GuardTheme.colors
    var nowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(offer.id) {
        while (true) {
            delay(500)
            nowMs = System.currentTimeMillis()
        }
    }
    val remainingSec = ((offer.expiresAtMs - nowMs) / 1000L).coerceAtLeast(0L)
    val expired = remainingSec <= 0L
    val countdown = String.format(Locale.US, "%02d:%02d", remainingSec / 60, remainingSec % 60)

    GuardSheet(onDismiss) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f)) {
                StatusTag(text = offer.categoryLabel, tone = GuardTagTone.Teal, dot = false)
                Spacer(Modifier.height(6.dp))
                Text(offer.title, fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 23.sp)
            }
            Spacer(Modifier.width(10.dp))
            Column(horizontalAlignment = Alignment.End) {
                Text("邀约剩余", fontSize = 11.5.sp, color = c.faint)
                Text(
                    if (expired) "已释放" else countdown,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = if (expired) c.faint else c.danger,
                    style = GuardNumberStyle,
                )
            }
        }
        Spacer(Modifier.height(12.dp))
        SheetKv("服务地点", offer.location)
        SheetKv("到手收益", GuardMoney.yuan(offer.payCents) + if (offer.payNote.isNotBlank()) " · ${offer.payNote}" else "")
        SheetKv("患者", offer.patientLine)
        SheetKv("服务要求", offer.requirementLine)
        Spacer(Modifier.height(12.dp))
        GuardAlert(tone = GuardTagTone.Info) {
            Text("接单前请确认时间与体力；接单后 90 秒内未响应会自动释放给其他陪护员。接受后请按约定时间到岗。", fontSize = 12.sp, color = c.info, lineHeight = 19.sp)
        }
        Spacer(Modifier.height(14.dp))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            GuardButton(
                text = "婉拒",
                onClick = onReject,
                modifier = Modifier.weight(1f),
                variant = GuardButtonVariant.Ghost,
                enabled = !expired,
            )
            GuardButton(
                text = if (expired) "邀约已释放" else "接受邀约",
                onClick = onAccept,
                modifier = Modifier.weight(1.4f),
                enabled = !expired,
            )
        }
    }
}

@Composable
private fun SheetKv(label: String, value: String) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier.fillMaxWidth().padding(vertical = 8.dp),
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(label, fontSize = 12.5.sp, color = c.muted)
            Spacer(Modifier.width(12.dp))
            Text(value, fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink, textAlign = androidx.compose.ui.text.style.TextAlign.End, modifier = Modifier.weight(1f))
        }
        Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.7f)))
    }
}
