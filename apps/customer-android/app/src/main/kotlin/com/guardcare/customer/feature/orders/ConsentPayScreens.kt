package com.guardcare.customer.feature.orders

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
import com.guardcare.customer.ui.DocSheet
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.LinkText
import com.guardcare.designsystem.PriceText
import com.guardcare.customer.ui.showToast
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardCheckRow
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardRadioDot
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusTag
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun ConsentScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onCreated: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val draft by repo.draft.collectAsState()
    val skus by repo.skus.collectAsState()
    val patients by repo.patients.collectAsState()
    val contracts by repo.contracts.collectAsState()
    val sku = skus.firstOrNull { it.code == draft.skuCode }
    val patient = patients.firstOrNull { it.id == draft.patientId }
    val profile by repo.profile.collectAsState()
    // 告知 / 合同 / 授权书版本取自 GET /app/compliance/consents/current，下单时服务端逐字比对这三个值。
    val compliance by repo.compliance.collectAsState()
    val consentVer = compliance.consentVersion.ifBlank { "版本读取中" }
    val contractVer = compliance.contractVersion.ifBlank { "版本读取中" }
    var sheetDoc by remember { mutableStateOf<ContractDoc?>(null) }
    var loading by remember { mutableStateOf(false) }
    val remaining = listOf(draft.consentRisk, draft.consentPrivacy, draft.consentContract).count { !it }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "告知与签署", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                Column(Modifier.weight(1f)) {
                    Text(
                        if (remaining > 0) "还需勾选 $remaining 项" else "已勾选 3 项，可去支付",
                        fontSize = 11.sp,
                        color = if (remaining > 0) c.muted else c.brand,
                        fontWeight = FontWeight.SemiBold,
                    )
                    PriceText(cents = sku?.priceCents ?: 0L, fontSize = 20)
                }
                GuardButton(
                    text = "同意并去支付",
                    onClick = {
                        loading = true
                        scope.launch {
                            val result = repo.createOrder()
                            loading = false
                            when (result) {
                                is ApiResult.Success -> onCreated()
                                is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
                            }
                        }
                    },
                    modifier = Modifier.width(168.dp),
                    enabled = draft.consentsReady(),
                    loading = loading,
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
            Text("签之前，\n把边界说清楚。", fontSize = 21.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 29.sp)
            Spacer(Modifier.height(6.dp))
            Text("版本 $consentVer · 每次签署留存版本与时间，订单里随时可查。", fontSize = 12.5.sp, color = c.muted)
            Spacer(Modifier.height(14.dp))

            ConsentCard(
                checked = draft.consentRisk,
                onCheckedChange = { repo.updateDraft { d -> d.copy(consentRisk = it) } },
                version = consentVer,
                title = "风险告知与应急预案",
                desc = "老人跌倒、病情变化、物品遗失等情况的处置流程与联系人。",
                linkText = "查看《风险告知书》摘录 ›",
                onLink = { sheetDoc = contracts.firstOrNull { it.id == "risk" } },
            )
            Spacer(Modifier.height(10.dp))
            ConsentCard(
                checked = draft.consentPrivacy,
                onCheckedChange = { repo.updateDraft { d -> d.copy(consentPrivacy = it) } },
                version = consentVer,
                title = "隐私政策与敏感个人信息单独同意",
                desc = "健康信息、行踪轨迹属敏感个人信息，仅用于本次服务，单独同意。",
                linkText = "查看敏感信息处理规则 ›",
                onLink = { sheetDoc = contracts.firstOrNull { it.id == "privacy" } },
            )
            Spacer(Modifier.height(10.dp))
            ConsentCard(
                checked = draft.consentContract,
                onCheckedChange = { repo.updateDraft { d -> d.copy(consentContract = it) } },
                version = contractVer,
                title = "服务合同",
                desc = "${sku?.name ?: "半天陪诊"} · ${patient?.name ?: "患者"} · ${draft.dateLabel} ${draft.slotLabel.take(2)} · ${GuardMoney.yuan(sku?.priceCents ?: 0L)}，含取消与退款规则。",
                linkText = "查看合同要点 ›",
                onLink = { sheetDoc = contracts.firstOrNull { it.id == "contract" } },
            )

            Spacer(Modifier.height(10.dp))
            GuardCard {
                Column {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Text("代办授权与签名", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, modifier = Modifier.weight(1f))
                        // 签署人取自 /app/me；关系称谓服务端可能为空，此时只显示姓名。
                        StatusTag(
                            text = listOfNotNull(profile?.name?.takeIf { it.isNotBlank() }, profile?.relationLabel?.takeIf { it.isNotBlank() }).joinToString(" · ").ifBlank { "当前账号" },
                            tone = GuardTagTone.Plain, dot = false,
                        )
                    }
                    Spacer(Modifier.height(12.dp))
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(Color(0xFFFCFDFB))
                            .border(1.dp, c.lineStrong.copy(alpha = 0.7f), RoundedCornerShape(14.dp))
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Column {
                            Text("签署人", fontSize = 11.5.sp, color = c.faint)
                            Text(
                                profile?.name?.takeIf { it.isNotBlank() } ?: "确认后为当前账号",
                                fontSize = 25.sp,
                                fontFamily = FontFamily.Serif,
                                fontWeight = FontWeight.SemiBold,
                                color = c.ink,
                                modifier = Modifier.rotate(-3f),
                            )
                        }
                        // 这一页在签署之前，不能显示一个不存在的时间戳，也不能宣称短信存证。
                        Text("勾选同意并提交后签署\n版本与时间由服务端留存", fontSize = 11.5.sp, color = c.faint, textAlign = TextAlign.End, lineHeight = 17.sp)
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            Text("陪诊员只做流程协助、生活照护与记录，不判读检查结果、不建议用药、不替代家属签字。", fontSize = 11.5.sp, color = c.faint, lineHeight = 17.sp)
        }
    }

    sheetDoc?.let { doc -> DocSheet(doc = doc, onDismiss = { sheetDoc = null }) }
}

@Composable
private fun ConsentCard(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    version: String,
    title: String,
    desc: String,
    linkText: String,
    onLink: () -> Unit,
) {
    val c = GuardTheme.colors
    GuardCard {
        Column {
            GuardCheckRow(checked = checked, onCheckedChange = onCheckedChange) {
                Text(
                    "${title}（$version）\n$desc",
                    fontSize = 12.5.sp,
                    color = c.muted,
                    lineHeight = 19.sp,
                )
            }
            Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.75f)))
            Spacer(Modifier.height(8.dp))
            LinkText(text = linkText, onClick = onLink)
        }
    }
}

@Composable
fun PayScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onPaid: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val order = orders.firstOrNull { it.status == OrderStatus.PENDING_PAY } ?: orders.firstOrNull { it.status == OrderStatus.DRAFT }
    var paying by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "确认支付", onBack = onBack) },
        bottomBar = {
            if (order != null) {
                GuardActionBar {
                    GuardButton(
                        text = if (paying) "支付确认中…" else "确认支付 ${GuardMoney.yuan(order.totalCents)}",
                        onClick = {
                            if (paying) return@GuardButton
                            paying = true
                            scope.launch {
                                delay(650)
                                val result = repo.payOrder(order.id)
                                paying = false
                                when (result) {
                                    is ApiResult.Success -> {
                                        // 远程模式下支付结果以渠道回调为准，订单此时可能仍是待支付状态。
                                        if (result.data.paymentStatus != "PAID") {
                                            showToast(context, "支付单已创建，请在支付渠道完成付款；支付结果以渠道回调为准")
                                        }
                                        onPaid(result.data.id)
                                    }
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                        size = GuardButtonSize.Large,
                        loading = paying,
                    )
                }
            }
        },
    ) { padding ->
        if (order == null) {
            Column(Modifier.padding(padding).fillMaxSize(), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
                GuardEmptyState(
                    title = "没有待支付订单",
                    description = "请返回首页重新选择服务并完成告知与签署。",
                    actionText = "返回首页",
                    onAction = onBack,
                )
            }
        } else {
            Column(
                Modifier
                    .padding(padding)
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp),
            ) {
                Column(
                    Modifier.fillMaxWidth().padding(top = 18.dp, bottom = 6.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        "${order.skuName} · ${order.patientName} · ${order.scheduledDateLabel} ${order.scheduledSlotLabel.take(2)}",
                        fontSize = 12.5.sp,
                        color = c.muted,
                    )
                    Spacer(Modifier.height(6.dp))
                    PriceText(cents = order.totalCents, fontSize = 44)
                    Spacer(Modifier.height(6.dp))
                    Text("订单将在支付后进入派单", fontSize = 12.5.sp, color = c.muted)
                }

                Spacer(Modifier.height(14.dp))
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                    Column {
                        Row(
                            Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Box(
                                Modifier.size(26.dp).clip(RoundedCornerShape(8.dp)).background(Color(0xFF1AAD19)),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("微", color = Color.White, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold)
                            }
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text("微信支付", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                                // 服务端建单即 PENDING，置 PAID 只由渠道回调写入，客户端无支付 SDK 可拉起。
                                Text("支付结果以渠道回调为准，本页会自动回查", fontSize = 11.5.sp, color = c.faint)
                            }
                            GuardRadioDot(selected = true)
                        }
                        PayRow(label = "服务明细", value = GuardMoney.yuan(order.totalCents), valueMono = true)
                        PayRow(label = "平台服务费", value = "已包含")
                        // 收款主体没有 app 侧可读来源（配置在运营端），不写死一个公司名。
                        PayRow(label = "收款方", value = "平台自营收款", last = true)
                    }
                }

                Spacer(Modifier.height(14.dp))
                GuardAlert(tone = GuardTagTone.Teal) {
                    Text("陪诊为全额预付，平台自营收款并开具发票；款项不进入个人账户，也不设可提现余额。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                }

                Spacer(Modifier.height(12.dp))
                GuardCard {
                    Column {
                        Text("取消与退款", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(6.dp))
                        Text("服务开始前按合同约定试算退款，退款只走退款单原路退回；若运营在 15 分钟内仍未成功派单，可选择改派或全额退款。", fontSize = 12.5.sp, color = c.muted, lineHeight = 20.sp)
                    }
                }
                Spacer(Modifier.height(12.dp))
            }
        }
    }
}

@Composable
private fun PayRow(label: String, value: String, valueMono: Boolean = false, last: Boolean = false) {
    val c = GuardTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(label, fontSize = 13.sp, color = c.muted)
            Text(
                value,
                fontSize = 13.sp,
                fontWeight = FontWeight.Bold,
                color = c.ink,
                style = if (valueMono) GuardNumberStyle else androidx.compose.ui.text.TextStyle.Default,
                textAlign = TextAlign.End,
            )
        }
    }
}
