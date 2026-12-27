package com.guardcare.caregiver.feature.earnings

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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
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
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.caregiver.ui.CaregiverBottomBar
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.GuardMoney
import com.guardcare.data.model.EarningItem
import com.guardcare.data.policy.EarningsSummary
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardSegmented
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTimelineItem
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LinkText
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.TimelineState

@Composable
fun EarningsScreen(
    repo: CaregiverRepository,
    onOpenHall: () -> Unit,
    onOpenTasks: () -> Unit,
    onOpenMine: () -> Unit,
    onOpenEarnDetail: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val earnings by repo.earnings.collectAsState()
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val statuses = listOf("ACCRUED", "FROZEN", "SETTLED")
    val accrued = earnings.filter { it.status == "ACCRUED" }
    val frozen = earnings.filter { it.status == "FROZEN" }
    val settled = earnings.filter { it.status == "SETTLED" }
    val summary = EarningsSummary.from(earnings)
    val total = summary.totalCents
    val shown = when (tab) {
        0 -> accrued
        1 -> frozen
        else -> settled
    }

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CaregiverBottomBar(Routes.EARNINGS) { route ->
                when (route) {
                    Routes.HALL -> onOpenHall()
                    Routes.TASKS -> onOpenTasks()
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
                    Text("我的收益", fontSize = 11.5.sp, fontWeight = FontWeight.Bold, color = c.muted, letterSpacing = 1.sp)
                    Spacer(Modifier.height(3.dp))
                    Text("累计收益，\n挣得明明白白", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 29.sp)
                }
                StatusTag(text = "T+7 结算", tone = GuardTagTone.Teal, dot = false, modifier = Modifier.padding(top = 6.dp))
            }

            // 深墨收益卡
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.ink)
                    .padding(16.dp),
            ) {
                // GET /caregiver/earnings 不带 period 时返回全量近 100 条账本行，故口径写「累计」而不是「本月」。
                Text("累计应得（元）", fontSize = 11.5.sp, color = Color(0xFFA9C2B9), fontWeight = FontWeight.SemiBold, letterSpacing = 0.5.sp)
                Spacer(Modifier.height(4.dp))
                Text(GuardMoney.yuan(total), fontSize = 38.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                Spacer(Modifier.height(13.dp))
                Box(Modifier.fillMaxWidth().height(1.dp).background(Color.White.copy(alpha = 0.13f)))
                Spacer(Modifier.height(12.dp))
                Row(Modifier.fillMaxWidth()) {
                    Column(Modifier.weight(1f)) {
                        Text("待结算 · ${accrued.size} 笔", fontSize = 11.sp, color = Color(0xFFA9C2B9))
                        Spacer(Modifier.height(1.dp))
                        Text(GuardMoney.yuan(summary.accruedCents), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                    }
                    Column(Modifier.weight(1f)) {
                        Text("已结算 · ${settled.size} 笔", fontSize = 11.sp, color = Color(0xFFA9C2B9))
                        Spacer(Modifier.height(1.dp))
                        Text(GuardMoney.yuan(summary.settledCents), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            Text("订单完成即计提；完成满 7 天后进入周结算批次，线下打款后登记回单。事故或投诉核实期间对应订单会冻结。", fontSize = 11.5.sp, color = c.faint, lineHeight = 18.sp)

            Spacer(Modifier.height(14.dp))
            GuardSegmented(listOf("待结算", "已冻结", "已结算"), tab, { tab = it })
            Spacer(Modifier.height(4.dp))
            if (shown.isEmpty()) {
                Text("该状态下暂无收益记录", fontSize = 12.5.sp, color = c.faint, modifier = Modifier.padding(vertical = 16.dp))
            } else {
                shown.forEach { item -> EarningRow(item = item, onOpen = { onOpenEarnDetail(item.id) }) }
            }
            if (tab == 1) {
                Spacer(Modifier.height(10.dp))
                GuardAlert(tone = GuardTagTone.Info) {
                    Text("冻结不影响你继续接单。核实结束后，无责会解冻并进入下一批结算；有责按处罚规则处理。", fontSize = 12.sp, color = c.info, lineHeight = 19.sp)
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun EarningRow(item: EarningItem, onOpen: () -> Unit) {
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
            Text(item.title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
            Spacer(Modifier.height(2.dp))
            val sub = when (item.status) {
                // 账本 SETTLED 可能是批次打款、扣满减结或后台直接结清；只有 paidOnLabel 非空才代表已打款。
                "SETTLED" -> "${item.orderNo} · ${item.dateLabel} · ${item.paidOnLabel?.let { "打款日 $it" } ?: "已结清"}"
                "FROZEN" -> "${item.orderNo} · ${item.dateLabel} · ${item.note.ifBlank { "核实中" }}"
                else -> "${item.orderNo} · ${item.dateLabel} · 可结算日 ${item.settleableOn}"
            }
            Text(sub, fontSize = 11.5.sp, color = c.faint, lineHeight = 17.sp)
        }
        Spacer(Modifier.width(10.dp))
        Column(horizontalAlignment = Alignment.End) {
            // amountCents 是计提基数（GrossCents），可支配的是扣服务费与扣减后的 payableCents。
            Text(GuardMoney.yuan(item.payableCents), fontSize = 17.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
            Spacer(Modifier.height(3.dp))
            StatusTag(
                text = when (item.status) {
                    "FROZEN" -> "已冻结"
                    "SETTLED" -> "已结算"
                    else -> "待结算"
                },
                tone = when (item.status) {
                    "FROZEN" -> GuardTagTone.Danger
                    "SETTLED" -> GuardTagTone.Teal
                    else -> GuardTagTone.Amber
                },
                dot = false,
            )
            Spacer(Modifier.height(3.dp))
            LinkText(text = "明细", onClick = onOpen)
        }
    }
}

@Composable
fun EarnDetailScreen(
    repo: CaregiverRepository,
    earningId: String,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val earnings by repo.earnings.collectAsState()
    val item = earnings.firstOrNull { it.id == earningId } ?: earnings.firstOrNull()

    if (item == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("收益明细", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("未找到收益记录", color = c.muted)
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("收益明细", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "查看结算规则",
                    onClick = { showToast(context, "演示：已打开结算规则说明（T+7、冻结与冲正）") },
                    variant = GuardButtonVariant.Ghost,
                    modifier = Modifier.fillMaxWidth(),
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
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.ink)
                    .padding(16.dp),
            ) {
                Text("${item.title} · ${item.orderNo}", fontSize = 11.5.sp, color = Color(0xFFA9C2B9), fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(4.dp))
                Text(GuardMoney.yuan(item.payableCents), fontSize = 38.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                Spacer(Modifier.height(13.dp))
                Box(Modifier.fillMaxWidth().height(1.dp).background(Color.White.copy(alpha = 0.13f)))
                Spacer(Modifier.height(12.dp))
                Row(Modifier.fillMaxWidth()) {
                    Column(Modifier.weight(1f)) {
                        Text("订单实付", fontSize = 11.sp, color = Color(0xFFA9C2B9))
                        Text(GuardMoney.yuan(item.orderPaidCents), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                    }
                    Column(Modifier.weight(1f)) {
                        Text("平台服务费", fontSize = 11.sp, color = Color(0xFFA9C2B9))
                        Text(GuardMoney.yuan(item.platformFeeCents), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color(0xFFF2F6F3), style = GuardNumberStyle)
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 8.dp)) {
                Column {
                    // PRE-38 起账本三态分离：计提基数 / 扣减 / 到手，端侧不再用 amountCents 冒充到手。
                    DetailKv("到手收益", GuardMoney.yuan(item.payableCents), valueColor = c.brand)
                    // 演示件的 amountCents 已是应得（与到手同值），此时不再重复一行；远程账本两者不同才并列展示。
                    if (item.amountCents != item.payableCents) {
                        DetailKv("计提基数", GuardMoney.yuan(item.amountCents))
                    }
                    if (item.deductedCents > 0) {
                        DetailKv("事故/客诉扣减", "-${GuardMoney.yuan(item.deductedCents)}", valueColor = c.danger)
                    }
                    DetailKvTag("计提状态", when (item.status) {
                        "FROZEN" -> "FROZEN · 已冻结"
                        "SETTLED" -> "SETTLED · 已结算"
                        else -> "ACCRUED · 待结算"
                    })
                    DetailKv("服务完成", item.dateLabel)
                    DetailKv("可结算日（T+7）", item.settleableOn.ifBlank { "—" })
                    DetailKv("预计批次", if (item.settleableOn.isBlank()) "—" else "${item.settleableOn} 周结算批次", divider = false)
                }
            }

            Spacer(Modifier.height(14.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text("结算进度", fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                Text("完成即计提 · T+7 后入批", fontSize = 11.5.sp, color = c.faint)
            }
            Spacer(Modifier.height(8.dp))
            GuardCard {
                Column {
                    item.timeline.forEachIndexed { index, tl ->
                        GuardTimelineItem(
                            time = tl.timeLabel,
                            title = tl.title,
                            desc = tl.desc,
                            state = when {
                                tl.current -> TimelineState.Current
                                tl.done -> TimelineState.Done
                                else -> TimelineState.Todo
                            },
                            isLast = index == item.timeline.lastIndex,
                        )
                    }
                }
            }

            // 账本口径由服务端 earningNote 说明（计提快照 / 扣减 / 批次成因），端侧只转述不试算。
            if (item.note.isNotBlank()) {
                Spacer(Modifier.height(12.dp))
                GuardAlert(tone = GuardTagTone.Teal) {
                    Text(item.note, fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                }
            }
            Spacer(Modifier.height(12.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("若本单发生投诉或事故，核实期间应得会转为 FROZEN 冻结；核实无责后解冻并顺延到下一批结算。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(10.dp))
            Text("金额以平台记账为准；如对计提有疑问，请在结算日前联系县站财务核对。", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(10.dp))
        }
    }
}

@Composable
private fun DetailKv(label: String, value: String, valueColor: Color = GuardTheme.colors.ink, divider: Boolean = true) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(label, fontSize = 12.5.sp, color = c.muted)
            Text(value, fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = valueColor, textAlign = TextAlign.End)
        }
        if (divider) Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.7f)))
    }
}

@Composable
private fun DetailKvTag(label: String, value: String) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            Text(label, fontSize = 12.5.sp, color = c.muted)
            StatusTag(text = value, tone = GuardTagTone.Amber, dot = false)
        }
        Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.7f)))
    }
}
