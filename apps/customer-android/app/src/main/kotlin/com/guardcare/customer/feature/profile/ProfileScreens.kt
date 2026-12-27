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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.ExitToApp
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material.icons.filled.Send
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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.customer.navigation.Routes
import com.guardcare.designsystem.AvatarTone
import com.guardcare.customer.ui.CustomerBottomBar
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.customer.ui.showToast
import com.guardcare.data.model.Patient
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import java.util.Calendar
import kotlinx.coroutines.launch

@Composable
fun ProfileScreen(
    repo: CustomerRepository,
    onOpenHome: () -> Unit,
    onOpenOrders: () -> Unit,
    onOpenPatient: () -> Unit,
    onOpenAddPatient: () -> Unit,
    onOpenContracts: () -> Unit,
    onOpenInvoice: () -> Unit,
    onOpenAfterSales: () -> Unit,
    onLogout: suspend () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val profile by repo.profile.collectAsState()
    val patients by repo.patients.collectAsState()
    val orders by repo.orders.collectAsState()
    val compliance by repo.compliance.collectAsState()
    val patient = patients.firstOrNull()
    // 快照一份可智能转换的引用（collectAsState 委托属性不能智能转换）。
    val me = profile

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CustomerBottomBar(Routes.PROFILE) { route ->
                when (route) {
                    Routes.HOME -> onOpenHome()
                    Routes.ORDERS -> onOpenOrders()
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
            // 深墨个人卡
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(c.ink)
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // 头像字：服务端 avatarText 优先，缺失时取姓名首字，再无则中性占位（不编造「燕」）。
                GuardAvatar(text = me?.avatarText?.ifBlank { me.name.take(1) } ?: "客", size = 48.dp, tone = AvatarTone.Amber)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(profile?.name ?: "未登录", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFF2F6F3))
                    Spacer(Modifier.height(2.dp))
                    // 服务端 /app/me 不下发常驻城市，cityLine 为空时该行只拼已有字段，不补演示文案。
                    Text(
                        listOf(
                            profile?.relationLabel,
                            profile?.cityLine,
                            profile?.phoneMasked?.ifBlank { profile?.emailMasked },
                        ).filterNotNull().filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "—" },
                        fontSize = 12.sp,
                        color = Color(0xFFA9C2B9),
                    )
                }
                Text("›", fontSize = 22.sp, color = Color(0xFF9FB8AF))
            }

            SectionHeader(title = "家人档案", actionText = "管理", onAction = onOpenPatient)
            if (patient != null) {
                GuardCard(
                    onClick = onOpenPatient,
                    contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 13.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        GuardAvatar(text = patient.name)
                        Spacer(Modifier.width(11.dp))
                        Column(Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.Bottom) {
                                Text(patient.name, fontSize = 14.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                                Spacer(Modifier.width(5.dp))
                                Text(
                                    listOf(patient.relation, patient.age.takeIf { it > 0 }?.let { "$it 岁" })
                                        .filterNotNull().filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "家人" },
                                    fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.muted,
                                )
                            }
                            Spacer(Modifier.height(2.dp))
                            // 列表接口不下发证件号脱敏值，留空比写死一串假号码更诚实。
                            Text("证件号 ${patient.idCardMasked.ifBlank { "未读取" }}", fontSize = 12.sp, color = c.muted)
                        }
                        // 代办授权状态服务端无按患者读取的端点（授权书按单签署），远程模式未知即不打标签。
                        if (patient.isDefault) {
                            StatusTag(text = "默认", tone = GuardTagTone.Teal, dot = false)
                        } else if (patient.authorized != null) {
                            StatusTag(text = if (patient.authorized == true) "已授权" else "未授权", tone = if (patient.authorized == true) GuardTagTone.Teal else GuardTagTone.Plain, dot = false)
                        }
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            GuardButton(
                text = "＋ 添加家人",
                onClick = onOpenAddPatient,
                modifier = Modifier.fillMaxWidth(),
                variant = GuardButtonVariant.Ghost,
            )

            Spacer(Modifier.height(14.dp))
            MenuCard {
                MenuRow(Icons.Default.List, "我的订单", value = "${orders.size} 单", onClick = onOpenOrders)
                MenuDivider()
                // 版本号取自 GET /app/compliance/consents/current，未读到前不显示，避免沿用设计稿里的 v2026-12。
                MenuRow(Icons.Default.Send, "合同与同意书", value = compliance.consentVersion.ifBlank { null }, onClick = onOpenContracts)
                MenuDivider()
                // 发票接口未在 /api/v1/app 开放，这里不宣称「N 单可开」。
                MenuRow(Icons.Default.Email, "发票与报销", onClick = onOpenInvoice)
                MenuDivider()
                MenuRow(Icons.Default.Send, "售后与投诉", onClick = onOpenAfterSales)
                MenuDivider()
                MenuRow(Icons.Default.Phone, "联系客服", value = "400-000-0000", onClick = {
                    showToast(context, "正在接通守伴客服 400-000-0000")
                })
                MenuDivider()
                MenuRow(Icons.Default.ExitToApp, "退出登录", danger = true, onClick = { scope.launch { onLogout() } })
            }

            Spacer(Modifier.height(14.dp))
            Text("守伴 GuardCare · 你不在场，我们替你在场。", fontSize = 11.5.sp, color = c.faint, modifier = Modifier.fillMaxWidth(), textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        }
    }
}

@Composable
fun MenuCard(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val c = GuardTheme.colors
    Column(
        modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, c.line, RoundedCornerShape(16.dp)),
    ) {
        content()
    }
}

@Composable
fun MenuDivider() {
    Box(Modifier.fillMaxWidth().padding(horizontal = 14.dp).height(1.dp).background(GuardTheme.colors.line))
}

@Composable
fun MenuRow(
    icon: ImageVector,
    title: String,
    value: String? = null,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val c = GuardTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onClick() }
            .padding(horizontal = 14.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = if (danger) c.danger else c.muted, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(11.dp))
        Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = if (danger) c.danger else c.ink, modifier = Modifier.weight(1f))
        if (value != null) {
            Text(value, fontSize = 12.sp, color = c.faint)
            Spacer(Modifier.width(6.dp))
        }
        Text("›", fontSize = 18.sp, color = c.faint)
    }
}

@Composable
fun PatientScreen(
    repo: CustomerRepository,
    patientId: String?,
    onBack: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val patients by repo.patients.collectAsState()
    val compliance by repo.compliance.collectAsState()
    // 授权书版本来自 GET /app/compliance/consents/current，未读到就直说，不写死 v2026-12。
    val authVersionText = compliance.authorizationVersion.ifBlank { "未读取" }
    val isNew = patientId == null
    val listed = if (isNew) null else (patients.firstOrNull { it.id == patientId } ?: patients.firstOrNull())
    // 列表只下发脱敏姓名与推算年龄，编辑必须等 GET /app/patients/{id} 的详情回填，
    // 否则保存会把「李**」和按年龄倒推的出生年写回档案。
    var detail by remember(patientId) { mutableStateOf<Patient?>(null) }
    var detailError by remember(patientId) { mutableStateOf<String?>(null) }
    LaunchedEffect(patientId) {
        if (patientId == null) return@LaunchedEffect
        detailError = null
        when (val r = repo.loadPatientDetail(patientId)) {
            is ApiResult.Success -> detail = r.data
            is ApiResult.Failure -> detailError = ErrorMessages.describe(r.error)
        }
    }
    val original = detail ?: listed
    // 详情到达后换 key 重建表单初值（两次的 id 相同，只按 id 记忆会停留在脱敏值上）。
    val formKey = if (isNew) "new" else detail?.id ?: "pending:$patientId"
    val maxBirthYear = Calendar.getInstance().get(Calendar.YEAR)
    var name by remember(formKey) { mutableStateOf(original?.name ?: "") }
    var relation by remember(formKey) { mutableStateOf(original?.relation ?: "") }
    var gender by remember(formKey) { mutableStateOf(original?.gender ?: "") }
    var birthYearText by remember(formKey) { mutableStateOf(original?.birthYear?.takeIf { it > 0 }?.toString().orEmpty()) }
    var note by remember(formKey) { mutableStateOf(original?.note ?: "") }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = if (isNew) "添加家人" else "家人档案", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = if (isNew) "保存并授权" else "保存档案",
                    // 详情没读回来之前不允许提交编辑：此时表单里可能还是列表的脱敏姓名。
                    enabled = isNew || detail != null,
                    onClick = {
                        if (name.isBlank() || relation.isBlank()) {
                            showToast(context, "请填写姓名与关系")
                            return@GuardButton
                        }
                        val birthYear = birthYearText.trim().toIntOrNull()
                        if (birthYear == null || birthYear !in 1900..maxBirthYear) {
                            showToast(context, "请填写正确的出生年份（1900–$maxBirthYear）")
                            return@GuardButton
                        }
                        val base = original ?: Patient(
                            id = "",
                            name = name.trim(),
                            relation = relation.trim(),
                            gender = gender,
                            birthYear = birthYear,
                            age = maxBirthYear - birthYear,
                            countyId = repo.profile.value?.countyId.orEmpty(),
                            countyName = repo.profile.value?.countyName.orEmpty(),
                            defaultHospital = repo.profile.value?.defaultHospitalName.orEmpty(),
                            note = note.trim(),
                            isDefault = patients.isEmpty(),
                        )
                        val toSave = base.copy(
                            name = name.trim(),
                            relation = relation.trim(),
                            gender = gender,
                            birthYear = birthYear,
                            age = maxBirthYear - birthYear,
                            note = note.trim(),
                        )
                        scope.launch {
                            when (val r = repo.savePatient(toSave)) {
                                is ApiResult.Success -> {
                                    if (isNew) {
                                        // 新增家人后自动设为当前预约草稿的就诊人
                                        val newest = repo.patients.value.lastOrNull()
                                        if (newest != null) repo.updateDraft { it.copy(patientId = newest.id) }
                                        showToast(context, "已保存 · 下单时可直接选择")
                                    } else {
                                        showToast(context, "已保存 · 修改敏感字段需重新授权")
                                    }
                                    onBack()
                                }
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
            if (isNew) {
                Spacer(Modifier.height(4.dp))
                GuardAlert(tone = GuardTagTone.Teal) {
                    Text("新增家人需填写基础信息并签署代办授权；证件号、病历摘要等敏感信息在后续版本单独上传并加密保存，查看会留痕。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                }
                Spacer(Modifier.height(14.dp))
            } else if (original != null) {
                GuardCard {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            GuardAvatar(text = original.name)
                            Spacer(Modifier.width(10.dp))
                            Column {
                                Text(original.name, fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                                Spacer(Modifier.height(2.dp))
                                Text("${original.relation} · ${if (original.isDefault) "默认就诊人" else "家人档案"}", fontSize = 12.sp, color = c.muted)
                            }
                        }
                        // 授权态服务端无按患者读取的端点：未知就不打标签，避免把「已授权」当成事实。
                        if (original.authorized != null) {
                            StatusTag(text = if (original.authorized == true) "已授权" else "未授权", tone = if (original.authorized == true) GuardTagTone.Teal else GuardTagTone.Plain, dot = false)
                        }
                    }
                }
                Spacer(Modifier.height(14.dp))
            }
            if (!isNew && detail == null) {
                GuardAlert(tone = GuardTagTone.Amber) {
                    Text(
                        detailError ?: "正在读取档案详情（姓名、出生年份以详情为准），读取完成前不能保存。",
                        fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp,
                    )
                }
                Spacer(Modifier.height(14.dp))
            }
            GuardTextField(value = name, onValueChange = { name = it }, label = "姓名")
            Spacer(Modifier.height(14.dp))
            GuardTextField(value = relation, onValueChange = { relation = it }, label = "与你的关系", placeholder = "例如：母亲 / 父亲 / 配偶")
            Spacer(Modifier.height(14.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text("性别", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted, modifier = Modifier.width(56.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                    listOf("女", "男").forEach { option ->
                        com.guardcare.designsystem.GuardChip(text = option, selected = gender == option, onClick = { gender = option })
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = birthYearText,
                onValueChange = { birthYearText = it.filter { ch -> ch.isDigit() }.take(4) },
                label = "出生年份",
                placeholder = "例如：1958",
                keyboardType = androidx.compose.ui.text.input.KeyboardType.Number,
            )
            val agePreview = birthYearText.toIntOrNull()?.takeIf { it in 1900..maxBirthYear }?.let { "当前 ${maxBirthYear - it} 岁" }
            if (agePreview != null) {
                Spacer(Modifier.height(6.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (gender.isNotBlank()) {
                        StatusTag(text = gender, tone = GuardTagTone.Plain, dot = false)
                    }
                    StatusTag(text = "${birthYearText} 年出生 · $agePreview", tone = GuardTagTone.Plain, dot = false)
                    // 县区取自 /app/me 或档案详情，没读到就不打标签而不是补一个「青禾县」。
                    val county = original?.countyName?.ifBlank { repo.profile.value?.countyName.orEmpty() }.orEmpty()
                    if (county.isNotBlank()) {
                        StatusTag(text = county, tone = GuardTagTone.Plain, dot = false)
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = note,
                onValueChange = { note = it },
                label = "给陪护员的备注",
                placeholder = "例如：耳背，请说方言；采血后按压 5 分钟",
                singleLine = false,
                minLines = 3,
            )
            Spacer(Modifier.height(14.dp))
            BoundCard {
                Text(
                    "敏感信息已加密保存\n病历摘要、过敏史、身份证号单独加密，仅本次服务授权范围内的陪护员与值班调度在服务期间可查看，查看会留痕。",
                    fontSize = 12.sp,
                    color = c.muted,
                    lineHeight = 20.sp,
                )
            }
            Spacer(Modifier.height(14.dp))
            BoundCard {
                Column {
                    if (original != null && !isNew) {
                        // 授权范围/有效期/证件号只在详情接口里；读不到就按「未下发」表述，不沿用演示稿的固定日期。
                        val validUntil = original.authorizationValidUntil.takeIf { it.isNotBlank() }
                        Text(
                            "授权范围：${original.authorizationScope.ifBlank { "按每单签署的授权书确定" }}${validUntil?.let { "（有效期至 $it）" } ?: ""}。",
                            fontSize = 12.sp, color = c.muted, lineHeight = 20.sp,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            listOfNotNull(
                                original.idCardMasked.takeIf { it.isNotBlank() }?.let { "证件号 $it" },
                                "敏感信息变更需重新授权并留痕",
                            ).joinToString(" · "),
                            fontSize = 11.5.sp, color = c.faint,
                        )
                    } else {
                        Text("代办授权范围：下单、取号、陪同检查、取药、取报告（授权书版本 $authVersionText，有效期由服务端按单确定）。", fontSize = 12.sp, color = c.muted, lineHeight = 20.sp)
                        Spacer(Modifier.height(6.dp))
                        Text("保存即视为签署《代办授权与取药取报告授权书》，授权书编号与签署时间由服务端存证。", fontSize = 11.5.sp, color = c.faint, lineHeight = 17.sp)
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
        }
    }
}

@Composable
fun BoundCard(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val c = GuardTheme.colors
    Box(
        modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(c.surfaceAlt)
            .border(1.dp, c.lineStrong.copy(alpha = 0.7f), RoundedCornerShape(14.dp))
            .padding(horizontal = 13.dp, vertical = 12.dp),
    ) {
        content()
    }
}
