package com.guardcare.customer.feature.home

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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Send
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.customer.navigation.Routes
import com.guardcare.designsystem.AvatarTone
import com.guardcare.customer.ui.CustomerBottomBar
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.LinkText
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.ServiceSku
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.DutyBar
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardColors
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag

@Composable
fun HomeScreen(
    repo: CustomerRepository,
    onStartOrder: (String) -> Unit,
    onOpenOrders: () -> Unit,
    onOpenProfile: () -> Unit,
    onOpenOrderDetail: () -> Unit,
    onOpenPatient: () -> Unit,
    onOpenNotifications: () -> Unit,
) {
    val c = GuardTheme.colors
    val profile by repo.profile.collectAsState()
    val orders by repo.orders.collectAsState()
    val patients by repo.patients.collectAsState()
    val notifications by repo.notifications.collectAsState()
    val skus by repo.skus.collectAsState()
    val active = orders.firstOrNull { it.status == OrderStatus.IN_SERVICE || it.status == OrderStatus.PENDING_CONFIRM }
        ?: orders.firstOrNull { OrderStatus.isActive(it.status) }
    val unread = notifications.count { !it.read }
    val patient = patients.firstOrNull()

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            CustomerBottomBar(Routes.HOME) { route ->
                when (route) {
                    Routes.ORDERS -> onOpenOrders()
                    Routes.PROFILE -> onOpenProfile()
                }
            }
        },
    ) { padding ->
        Column(
            Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(bottom = 16.dp),
        ) {
            // 顶部位置与消息
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(top = 6.dp, bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(50))
                        .background(c.surface)
                        .border(1.dp, c.line, RoundedCornerShape(50))
                        .padding(start = 9.dp, end = 11.dp, top = 6.dp, bottom = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Default.LocationOn, contentDescription = null, tint = c.brand, modifier = Modifier.size(14.dp))
                    Spacer(Modifier.width(4.dp))
                    Text(
                        "${profile?.countyName ?: "青禾县"} · ${profile?.defaultHospitalName ?: "青禾县人民医院"}",
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.ink,
                    )
                }
                Box {
                    IconButton(onClick = onOpenNotifications, modifier = Modifier.size(38.dp)) {
                        Icon(Icons.Default.Notifications, contentDescription = "消息中心", tint = c.ink, modifier = Modifier.size(22.dp))
                    }
                    if (unread > 0) {
                        Box(
                            Modifier
                                .align(Alignment.TopEnd)
                                .padding(top = 8.dp, end = 9.dp)
                                .size(7.dp)
                                .clip(CircleShape)
                                .background(c.amber),
                        )
                    }
                }
            }

            // 问候语
            Column(Modifier.padding(horizontal = 16.dp).padding(top = 2.dp, bottom = 14.dp)) {
                Text(
                    "下午好，${profile?.name?.drop(1) ?: "晓燕"}",
                    fontSize = 24.sp,
                    fontWeight = FontWeight.ExtraBold,
                    color = c.ink,
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    when (active?.status) {
                        OrderStatus.IN_SERVICE -> "母亲今天的陪诊，春梅已经到院了。"
                        OrderStatus.PENDING_CONFIRM -> "母亲今天的陪诊已完成，交接单等你确认。"
                        null -> "今天还没有进行中的订单，需要帮忙随时下单。"
                        else -> "订单已支付，运营正在为你安排陪护员。"
                    },
                    fontSize = 12.5.sp,
                    color = c.muted,
                )
            }

            if (active != null) {
                Box(Modifier.padding(horizontal = 16.dp)) {
                    DutyBar(
                        liveLabel = if (active.status == OrderStatus.PENDING_CONFIRM) "服务已完成 · 待你确认" else "值守中 · 陪诊进行中",
                        orderNo = active.orderNo,
                        title = active.dutyTitle ?: OrderStatus.label(active.status),
                        time = active.dutyTimeLabel ?: "",
                        meta = "${active.patientName} ${active.skuName} · 陪护员 ${active.caregiverName ?: "待指派"}",
                        foot = active.dutyFoot ?: "",
                        actionText = "查看进度",
                        onAction = onOpenOrderDetail,
                    )
                }
            }

            Column(Modifier.padding(horizontal = 16.dp)) {
                SectionHeader(title = "需要什么帮助", trailing = "价格以报价为准")
                val rows = skus.chunked(2)
                rows.forEachIndexed { index, row ->
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        row.forEach { sku ->
                            ServiceCard(
                                sku = sku,
                                modifier = Modifier.weight(1f),
                                onClick = { onStartOrder(sku.code) },
                            )
                        }
                        if (row.size == 1) Spacer(Modifier.weight(1f))
                    }
                    if (index < rows.size - 1) Spacer(Modifier.height(10.dp))
                }

                SectionHeader(title = "为什么敢交给守伴", trailing = "写进合同里的边界")
                GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                    Column {
                        TrustRow(Icons.Default.CheckCircle, "人先过审，再派单", "健康证、培训考核、护理员证、保险，有一项过期就自动停派。")
                        TrustDivider()
                        TrustRow(Icons.Default.LocationOn, "到院 500 米内才能签到", "服务记录带时间水印；定位只在服务窗口开启。")
                        TrustDivider()
                        TrustRow(Icons.Default.List, "只做流程协助与生活照护", "不判读检查结果、不建议用药、不替家属签字。")
                    }
                }

                SectionHeader(title = "家人档案", actionText = "管理", onAction = onOpenPatient)
                if (patient != null) {
                    GuardCard(
                        onClick = onOpenPatient,
                        contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 13.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            GuardAvatar(patient.name)
                            Spacer(Modifier.width(11.dp))
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.Bottom) {
                                    Text(patient.name, fontSize = 14.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                                    Spacer(Modifier.width(5.dp))
                                    Text("${patient.relation} · ${patient.age} 岁", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
                                }
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    "默认医院：${patient.defaultHospital} · 备注：${patient.note.ifBlank { "无" }}",
                                    fontSize = 12.sp,
                                    color = c.muted,
                                )
                            }
                            StatusTag(text = if (patient.authorized) "已授权" else "未授权", tone = if (patient.authorized) com.guardcare.designsystem.GuardTagTone.Teal else com.guardcare.designsystem.GuardTagTone.Plain, dot = false)
                        }
                    }
                }
                Spacer(Modifier.height(8.dp))
            }
        }
    }
}

@Composable
private fun ServiceCard(sku: ServiceSku, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val c = GuardTheme.colors
    val icon: ImageVector = when (sku.code) {
        "escort_half" -> Icons.Default.AccountCircle
        "inpatient_day" -> Icons.Default.Favorite
        "transport" -> Icons.Default.Send
        else -> Icons.Default.List
    }
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, c.line, RoundedCornerShape(16.dp))
            .clickable { onClick() }
            .padding(start = 13.dp, end = 13.dp, top = 13.dp, bottom = 12.dp),
    ) {
        Box(
            Modifier
                .size(36.dp)
                .clip(RoundedCornerShape(11.dp))
                .background(c.brandSoft),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = c.brand, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.height(10.dp))
        Text(sku.name, fontSize = 14.5.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
        Spacer(Modifier.height(2.dp))
        Text(sku.shortDesc, fontSize = 11.5.sp, color = c.muted, lineHeight = 16.sp, minLines = 2, maxLines = 3)
        Spacer(Modifier.height(9.dp))
        Text(
            if (sku.priceSuffix.startsWith("起")) "调度费 ${com.guardcare.core.GuardMoney.yuan(sku.priceCents)} · 车费实报"
            else "${com.guardcare.core.GuardMoney.yuan(sku.priceCents).removeSuffix(".00")} 起 ${sku.priceSuffix}",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Bold,
            color = c.brand,
        )
    }
}

@Composable
private fun TrustRow(icon: ImageVector, title: String, desc: String) {
    val c = GuardTheme.colors
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 13.dp, vertical = 11.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Icon(icon, contentDescription = null, tint = c.brand, modifier = Modifier.size(17.dp).padding(top = 1.dp))
        Spacer(Modifier.width(10.dp))
        Column {
            Text(title, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.ink)
            Spacer(Modifier.height(2.dp))
            Text(desc, fontSize = 12.sp, color = c.muted, lineHeight = 18.sp)
        }
    }
}

@Composable
private fun TrustDivider() {
    Box(Modifier.fillMaxWidth().height(1.dp).background(GuardTheme.colors.line))
}
