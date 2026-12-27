package com.guardcare.customer.feature.orders

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.GuardMoney
import com.guardcare.designsystem.AvatarTone
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.PriceText
import com.guardcare.data.demo.DraftPlanner
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardOptionCard
import com.guardcare.designsystem.GuardRadioDot
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar

@Composable
fun OrderCreateScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onNext: () -> Unit,
    onOpenAddPatient: () -> Unit,
) {
    val c = GuardTheme.colors
    val draft by repo.draft.collectAsState()
    val skus by repo.skus.collectAsState()
    val patients by repo.patients.collectAsState()
    val hospitals by repo.hospitals.collectAsState()
    val profile by repo.profile.collectAsState()
    val selectedSku = skus.firstOrNull { it.code == draft.skuCode } ?: skus.firstOrNull()
    val selectedPatient = patients.firstOrNull { it.id == draft.patientId } ?: patients.firstOrNull()
    val dateOptions = repo.currentDraftDateOptions()
    val slotOptions = DraftPlanner.slotOptions()

    LaunchedEffect(Unit) {
        if (repo.draft.value.scheduledStartAt == 0L) {
            repo.startDraft(repo.draft.value.skuCode.ifBlank { "escort_half" })
        }
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "预约服务", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                Column(Modifier.weight(1f)) {
                    Text("报价合计 · 含平台服务", fontSize = 11.sp, color = c.muted, fontWeight = FontWeight.SemiBold)
                    PriceText(cents = selectedSku?.priceCents ?: 0L, fontSize = 22)
                }
                GuardButton(
                    text = "下一步 · 确认告知",
                    onClick = onNext,
                    modifier = Modifier.width(168.dp),
                    enabled = selectedSku != null,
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
            // 报价接口不下发价目表版本号，客户端无从求证，故不再显示「v2026.12」。
            LabeledFieldLabel(label = "选服务", trailing = "${selectedPatient?.countyName ?: profile?.countyName ?: "未设置县区"} · 价格以报价为准")
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                skus.forEach { sku ->
                    val selected = sku.code == draft.skuCode
                    GuardOptionCard(
                        selected = selected,
                        onClick = {
                            repo.updateDraft {
                                it.copy(
                                    skuCode = sku.code,
                                    consentRisk = false,
                                    consentPrivacy = false,
                                    consentContract = false,
                                )
                            }
                        },
                    ) {
                        GuardRadioDot(selected = selected, modifier = Modifier.padding(top = 2.dp))
                        Column(Modifier.weight(1f)) {
                            Text(sku.name, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.ink)
                            Spacer(Modifier.height(2.dp))
                            // 目录接口无「每 SKU 短简介」，缺省时用包含项前两条兜底。
                            Text(
                                sku.shortDesc.ifBlank {
                                    sku.includes.takeIf { it.isNotBlank() }
                                        ?.split("、")?.take(2)?.joinToString("、")
                                        ?: sku.categoryLabel
                                },
                                fontSize = 12.sp, color = c.muted, lineHeight = 17.sp,
                            )
                        }
                        Text(
                            GuardMoney.yuan(sku.priceCents) + if (sku.priceSuffix.startsWith("起")) " 起" else "",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.brand,
                            style = GuardNumberStyle,
                        )
                    }
                }
            }

            Spacer(Modifier.height(16.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(1f)) { LabeledFieldLabel(label = "给谁下单") }
                com.guardcare.designsystem.LinkText(text = "＋ 添加家人", onClick = onOpenAddPatient, modifier = Modifier.padding(bottom = 4.dp))
            }
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                patients.forEach { patient ->
                    val selected = patient.id == draft.patientId
                    GuardOptionCard(
                        selected = selected,
                        onClick = { repo.updateDraft { it.copy(patientId = patient.id) } },
                    ) {
                        GuardAvatar(text = patient.name, size = 34.dp)
                        Column(Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.Bottom) {
                                Text(patient.name, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.ink)
                                Spacer(Modifier.width(5.dp))
                                Text(
                                    listOf(patient.relation, patient.age.takeIf { it > 0 }?.let { "$it 岁" })
                                        .filterNotNull().filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "家人" },
                                    fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.muted,
                                )
                            }
                            Spacer(Modifier.height(2.dp))
                            // 授权状态服务端无按患者查询的端点：未知时只写备注，不断言签没签。
                            Text(
                                listOfNotNull(
                                    patient.note.ifBlank { null } ?: "无特殊备注",
                                    patient.authorized?.let { if (it) "已签署代办授权" else "未签署代办授权" },
                                ).joinToString(" · "),
                                fontSize = 12.sp,
                                color = c.muted,
                                lineHeight = 17.sp,
                            )
                        }
                        GuardRadioDot(selected = selected, modifier = Modifier.padding(top = 8.dp))
                    }
                }
            }

            Spacer(Modifier.height(16.dp))
            LabeledFieldLabel(label = "去哪家医院", trailing = "仅展示已签准入协议的医院")
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                hospitals.forEach { hospital ->
                    GuardChip(
                        text = hospital.name,
                        selected = draft.hospitalName == hospital.name,
                        onClick = { repo.updateDraft { it.copy(hospitalName = hospital.name) } },
                    )
                }
            }

            Spacer(Modifier.height(16.dp))
            LabeledFieldLabel(label = "服务日期")
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                dateOptions.forEach { option ->
                    GuardChip(
                        text = option.label,
                        selected = draft.dateLabel == option.label,
                        onClick = { repo.selectDraftDate(option.dayOffset) },
                    )
                }
            }

            Spacer(Modifier.height(16.dp))
            LabeledFieldLabel(label = "时间段")
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                slotOptions.forEach { slot ->
                    GuardChip(
                        text = slot.label,
                        selected = draft.slotLabel == slot.label,
                        onClick = { repo.selectDraftSlot(slot.index) },
                    )
                }
            }

            Spacer(Modifier.height(16.dp))
            GuardTextField(
                value = draft.remark,
                onValueChange = { value -> repo.updateDraft { it.copy(remark = value) } },
                label = "给陪护员的交代（选填）",
                placeholder = "例如：老人耳背，请说方言；采血后要按压 5 分钟",
                singleLine = false,
                minLines = 3,
            )

            if (selectedSku != null) {
                // 包含/不包含明细取自价目表 JSONB，某县未配置时整块不渲染，而不是留一个空标题。
                if (selectedSku.includes.isNotBlank() || selectedSku.excludes.isNotBlank()) {
                    Spacer(Modifier.height(16.dp))
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(c.surfaceAlt)
                            .border(1.dp, c.lineStrong.copy(alpha = 0.7f), RoundedCornerShape(14.dp))
                            .padding(horizontal = 13.dp, vertical = 12.dp),
                    ) {
                        Text(
                            buildAnnotatedString {
                                if (selectedSku.includes.isNotBlank()) {
                                    withStyle(SpanStyle(fontWeight = FontWeight.ExtraBold, color = c.ink)) {
                                        append("${selectedSku.name}包含：")
                                    }
                                    append(selectedSku.includes)
                                }
                                if (selectedSku.includes.isNotBlank() && selectedSku.excludes.isNotBlank()) {
                                    append("\n")
                                }
                                if (selectedSku.excludes.isNotBlank()) {
                                    withStyle(SpanStyle(fontWeight = FontWeight.ExtraBold, color = c.danger)) {
                                        append("不包含：")
                                    }
                                    append(selectedSku.excludes)
                                }
                            },
                            fontSize = 12.sp,
                            lineHeight = 20.sp,
                            color = c.muted,
                        )
                    }
                }

                Spacer(Modifier.height(14.dp))
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(c.surface)
                        .border(1.dp, c.line, RoundedCornerShape(14.dp))
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("合计（1 ${selectedSku.unitLabel}）", fontSize = 12.5.sp, color = c.muted)
                    Text(
                        GuardMoney.yuan(selectedSku.priceCents),
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.ink,
                        style = GuardNumberStyle,
                    )
                }
            }
            Spacer(Modifier.height(10.dp))
            Box(Modifier.fillMaxWidth().height(1.dp).background(Color.Transparent))
        }
    }
}
