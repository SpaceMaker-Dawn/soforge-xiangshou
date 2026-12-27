package com.guardcare.customer.feature.profile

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
import androidx.compose.runtime.LaunchedEffect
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.customer.ui.DocSheet
import com.guardcare.customer.ui.KeyValueRow
import com.guardcare.designsystem.LinkText
import com.guardcare.customer.ui.showToast
import com.guardcare.data.model.AfterSalesRequest
import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.InvoiceRequest
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.data.validation.Validators
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardOptionCard
import com.guardcare.designsystem.GuardRadioDot
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import kotlinx.coroutines.launch

@Composable
fun NotificationsScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onOpenTarget: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val scope = rememberCoroutineScope()
    val notifications by repo.notifications.collectAsState()
    // 消息中心是服务端真接口（GET /app/notifications），进页面先回查一次。
    LaunchedEffect(Unit) { repo.loadNotifications() }
    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "消息中心",
                onBack = onBack,
                trailing = { LinkText(text = "全部已读", onClick = { scope.launch { repo.markAllNotificationsRead() } }) },
            )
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
            if (notifications.isEmpty()) {
                GuardEmptyState(title = "暂无消息", description = "订单进度、交接单与合同签署通知会出现在这里。")
            } else {
                MenuCard {
                    notifications.forEachIndexed { index, item ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clickable {
                                    scope.launch { repo.markNotificationRead(item.id) }
                                    if (item.target.isNotBlank()) onOpenTarget(item.target)
                                }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.Top,
                        ) {
                            Box(
                                Modifier
                                    .padding(top = 6.dp)
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(if (item.read) Color.Transparent else c.amber),
                            )
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(item.title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = if (item.read) c.muted else c.ink, modifier = Modifier.weight(1f))
                                    Text(item.timeLabel, fontSize = 11.sp, color = c.faint)
                                }
                                Spacer(Modifier.height(3.dp))
                                Text(item.body, fontSize = 12.sp, color = c.muted, lineHeight = 18.sp)
                            }
                        }
                        if (index < notifications.lastIndex) MenuDivider()
                    }
                }
            }
        }
    }
}

@Composable
fun ContractsScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val contracts by repo.contracts.collectAsState()
    val orders by repo.orders.collectAsState()
    val profile by repo.profile.collectAsState()
    val compliance by repo.compliance.collectAsState()
    var sheetDoc by remember { mutableStateOf<ContractDoc?>(null) }
    val latestOrder = orders.firstOrNull()

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "合同与同意书", onBack = onBack) },
    ) { padding ->
        Column(
            Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(bottom = 16.dp),
        ) {
            SectionHeader(title = "当前生效文书", trailing = latestOrder?.orderNo ?: "—")
            if (contracts.isEmpty()) {
                // 清单来自 GET /app/compliance/consents/current 的已发布模板；未发布时直说，不沿用演示稿的四份文书。
                Text("服务端尚未发布可展示的告知 / 合同文书，下单前请先联系县站确认。", fontSize = 12.sp, color = c.muted, lineHeight = 19.sp)
            } else {
                MenuCard {
                    contracts.forEachIndexed { index, doc ->
                        // 服务端无「按订单读我已签文书」的接口，这里只报版本，不断言签署态。
                        MenuRow(
                            icon = if (doc.id == "auth") com.guardcare.designsystem.GuardIcons.Doc else com.guardcare.designsystem.GuardIcons.Shield,
                            title = doc.title,
                            value = doc.version.ifBlank { "版本未读取" },
                            onClick = { sheetDoc = doc },
                        )
                        if (index < contracts.lastIndex) MenuDivider()
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardCard {
                Column {
                    Text("签署留痕", fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(4.dp))
                    KeyValueRow("签署人", profile?.name?.takeIf { it.isNotBlank() } ?: "当前账号", divider = false)
                    KeyValueRow("签署方式", "App 内逐份勾选，服务端留存版本与时间")
                    KeyValueRow(
                        "版本留存",
                        listOfNotNull(
                            compliance.contractVersion.takeIf { it.isNotBlank() }?.let { "合同 $it" },
                            compliance.consentVersion.takeIf { it.isNotBlank() }?.let { "告知 $it" },
                            compliance.authorizationVersion.takeIf { it.isNotBlank() }?.let { "授权书 $it" },
                        ).joinToString(" / ").ifBlank { "版本读取中" },
                    )
                }
            }
            Spacer(Modifier.height(10.dp))
            Text("下单确认时逐份勾选；文书版本与签署时间由服务端留存，可在订单详情中查看。", fontSize = 11.5.sp, color = c.faint, lineHeight = 18.sp)
        }
    }
    sheetDoc?.let { doc -> DocSheet(doc = doc, onDismiss = { sheetDoc = null }) }
}

@Composable
fun InvoiceScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onDone: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val invoiceable = orders.filter { it.status == OrderStatus.COMPLETED }
    var selectedOrderId by rememberSaveable { mutableStateOf(invoiceable.firstOrNull()?.id ?: "") }
    var invoiceType by rememberSaveable { mutableIntStateOf(0) }
    var title by rememberSaveable { mutableStateOf("") }
    var taxNo by rememberSaveable { mutableStateOf("") }
    var email by rememberSaveable { mutableStateOf("") }
    var note by rememberSaveable { mutableStateOf("") }
    var submitted by rememberSaveable { mutableStateOf(false) }
    var loading by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "发票申请", onBack = onBack) },
        bottomBar = {
            if (!submitted) {
                GuardActionBar {
                    GuardButton(
                        text = "提交开票申请",
                        onClick = {
                            val orderId = selectedOrderId
                            if (orderId.isBlank()) {
                                showToast(context, "请选择可开票订单")
                                return@GuardButton
                            }
                            val err = Validators.requiredError(title, "发票抬头")
                                ?: if (invoiceType == 1) Validators.requiredError(taxNo, "单位税号") else null
                                ?: Validators.emailError(email)
                            if (err != null) {
                                showToast(context, err)
                                return@GuardButton
                            }
                            loading = true
                            scope.launch {
                                val r = repo.submitInvoice(InvoiceRequest(orderId, title.trim(), taxNo.trim(), email.trim(), note.trim()))
                                loading = false
                                when (r) {
                                    is ApiResult.Success -> submitted = true
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                        size = GuardButtonSize.Large,
                        loading = loading,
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
            if (submitted) {
                Column(Modifier.fillMaxWidth().padding(top = 40.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Box(Modifier.size(72.dp).clip(CircleShape).background(c.brand), contentAlignment = Alignment.Center) {
                        Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
                    }
                    Spacer(Modifier.height(18.dp))
                    Text("开票申请已提交", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(8.dp))
                    Text("电子普通发票将在 3 个工作日内发送至 ${email.ifBlank { "你的邮箱" }}。\n平台自营收款并开具发票，不设可提现余额。", fontSize = 13.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 21.sp)
                    Spacer(Modifier.height(20.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        GuardButton(text = "重新填写", onClick = { submitted = false }, variant = GuardButtonVariant.Ghost)
                        GuardButton(text = "返回我的", onClick = onDone)
                    }
                }
                return@Column
            }
            SectionHeader(title = "可开票订单", trailing = "已完成")
            if (invoiceable.isEmpty()) {
                GuardEmptyState(title = "暂无可开票订单", description = "订单完成后可申请电子普通发票。")
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    invoiceable.forEach { order ->
                        val selected = order.id == selectedOrderId
                        GuardOptionCard(selected = selected, onClick = { selectedOrderId = order.id }) {
                            GuardRadioDot(selected = selected, modifier = Modifier.padding(top = 2.dp))
                            Column(Modifier.weight(1f)) {
                                Text("${order.skuName} · ${order.patientName}", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                                Spacer(Modifier.height(2.dp))
                                Text("${order.orderNo} · ${order.scheduledDateLabel} · 实付 ${GuardMoney.yuan(order.paidCents)}", fontSize = 11.5.sp, color = c.muted)
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
            Text("发票类型", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted)
            Spacer(Modifier.height(7.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                GuardChip("个人 · 电子普通发票", invoiceType == 0, { invoiceType = 0 })
                GuardChip("单位 · 电子普通发票", invoiceType == 1, { invoiceType = 1 })
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(value = title, onValueChange = { title = it }, label = if (invoiceType == 0) "发票抬头（个人姓名）" else "发票抬头（单位名称）", placeholder = if (invoiceType == 0) "例如：陈晓燕" else "例如：杭州某某科技有限公司")
            if (invoiceType == 1) {
                Spacer(Modifier.height(14.dp))
                GuardTextField(value = taxNo, onValueChange = { taxNo = it }, label = "单位税号", placeholder = "统一社会信用代码 / 纳税人识别号")
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(value = email, onValueChange = { email = it }, label = "接收邮箱", placeholder = "用于接收电子发票", keyboardType = androidx.compose.ui.text.input.KeyboardType.Email)
            Spacer(Modifier.height(14.dp))
            GuardTextField(value = note, onValueChange = { note = it }, label = "备注（选填）", placeholder = "例如：单位报销需要备注项目名称", singleLine = false, minLines = 2)
            Spacer(Modifier.height(12.dp))
            Text("发票金额以订单实付为准；退款订单按实际退款后的金额开具。", fontSize = 11.5.sp, color = c.faint)
        }
    }
}

@Composable
fun AfterSalesScreen(
    repo: CustomerRepository,
    orderId: String,
    onBack: () -> Unit,
    onOpenOrder: (String) -> Unit,
    onOpenHome: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val orders by repo.orders.collectAsState()
    val candidates = orders.filter { OrderStatus.isActive(it.status) || it.isCompleted }.take(3)
    var selectedOrderId by rememberSaveable { mutableStateOf(orderId.ifBlank { candidates.firstOrNull()?.id ?: "" }) }
    val typeOptions = listOf("未按时到院", "服务记录缺失", "费用争议", "服务态度", "其他")
    var selectedType by rememberSaveable { mutableStateOf("服务记录缺失") }
    var description by rememberSaveable { mutableStateOf("") }
    var submitted by rememberSaveable { mutableStateOf(false) }
    var loading by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "售后与客服", onBack = onBack) },
        bottomBar = {
            if (!submitted) {
                GuardActionBar {
                    GuardButton(
                        text = "提交售后申请",
                        onClick = {
                            val target = selectedOrderId
                            if (target.isBlank()) {
                                showToast(context, "请选择关联订单")
                                return@GuardButton
                            }
                            if (description.trim().length < 5) {
                                showToast(context, "请写清时间、发生了什么与希望的处理方式")
                                return@GuardButton
                            }
                            loading = true
                            scope.launch {
                                val r = repo.submitAfterSales(AfterSalesRequest(target, selectedType, description.trim()))
                                loading = false
                                when (r) {
                                    is ApiResult.Success -> submitted = true
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                        size = GuardButtonSize.Large,
                        loading = loading,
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
            if (submitted) {
                Column(Modifier.fillMaxWidth().padding(top = 40.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Box(Modifier.size(72.dp).clip(CircleShape).background(c.brand), contentAlignment = Alignment.Center) {
                        Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
                    }
                    Spacer(Modifier.height(18.dp))
                    Text("售后工单已建立", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(8.dp))
                    Text("客服会在 2 小时内联系你。核实期间本单结算已暂缓，核实完成后恢复或按责任处理。", fontSize = 13.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 21.sp)
                    Spacer(Modifier.height(14.dp))
                    GuardAlert(tone = GuardTagTone.Amber) {
                        Text("工单编号已生成并写入订单时间线；如需补充凭证，可在客服联系时提供。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
                    }
                    Spacer(Modifier.height(18.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        GuardButton(text = "查看订单", onClick = { onOpenOrder(selectedOrderId) }, variant = GuardButtonVariant.Ghost)
                        GuardButton(text = "返回首页", onClick = onOpenHome)
                    }
                }
                return@Column
            }
            Text("出了问题，\n先别急，交给我们处理。", fontSize = 21.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 29.sp)
            Spacer(Modifier.height(6.dp))
            Text("提交后客服会在 2 小时内回复；涉及事故或投诉的订单，结算会自动暂缓到核实完成。", fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
            Spacer(Modifier.height(14.dp))
            Text("关联订单", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted)
            Spacer(Modifier.height(7.dp))
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                candidates.forEach { order ->
                    val selected = order.id == selectedOrderId
                    GuardOptionCard(selected = selected, onClick = { selectedOrderId = order.id }) {
                        GuardRadioDot(selected = selected, modifier = Modifier.padding(top = 2.dp))
                        Column(Modifier.weight(1f)) {
                            Text("${order.skuName} · ${order.patientName}", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                            Spacer(Modifier.height(2.dp))
                            Text("${order.orderNo} · ${order.scheduledDateLabel} · ${StatusTagLabel(order.status)}", fontSize = 11.5.sp, color = c.muted)
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
            Text("问题类型", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted)
            Spacer(Modifier.height(7.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                typeOptions.take(3).forEach { option -> GuardChip(option, selectedType == option, { selectedType = option }) }
            }
            Spacer(Modifier.height(7.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                typeOptions.drop(3).forEach { option -> GuardChip(option, selectedType == option, { selectedType = option }) }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = description,
                onValueChange = { description = it },
                label = "发生了什么",
                placeholder = "写清时间、发生了什么、你希望怎么处理",
                singleLine = false,
                minLines = 4,
            )
            Spacer(Modifier.height(14.dp))
            Box(
                Modifier
                    .width(96.dp)
                    .height(96.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(c.surfaceAlt)
                    .border(1.dp, c.lineStrong, RoundedCornerShape(12.dp))
                    .clickable { showToast(context, "演示：已添加凭证占位（照片/视频仅经私有桶上传）") },
                contentAlignment = Alignment.Center,
            ) {
                Text("＋ 添加凭证", fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
            }
            Spacer(Modifier.height(14.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("只要建了售后或事故工单，系统会自动暂缓本单结算，直到核实关闭；请如实描述，不要私下承诺或争执。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(14.dp))
        }
    }
}

private fun StatusTagLabel(status: String): String = OrderStatus.label(status)
