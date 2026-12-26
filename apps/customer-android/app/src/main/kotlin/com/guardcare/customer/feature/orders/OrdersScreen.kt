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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.GuardMoney
import com.guardcare.customer.navigation.Routes
import com.guardcare.customer.ui.CustomerBottomBar
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.OrderProgress
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.designsystem.GuardEmptyState
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardSegmented
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusTag
import com.guardcare.designsystem.GuardTagTone

@Composable
fun OrdersScreen(
    repo: CustomerRepository,
    onOpenOrder: (String, Boolean) -> Unit,
    onOpenHome: () -> Unit,
    onOpenProfile: () -> Unit,
) {
    val c = GuardTheme.colors
    val orders by repo.orders.collectAsState()
    var filter by rememberSaveable { mutableIntStateOf(0) }
    val filtered = when (filter) {
        1 -> orders.filter { OrderStatus.isActive(it.status) }
        2 -> orders.filter { it.status == OrderStatus.COMPLETED || it.status == OrderStatus.CANCELLED || it.status == OrderStatus.REFUNDED }
        else -> orders
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "我的订单") },
        bottomBar = {
            CustomerBottomBar(Routes.ORDERS) { route ->
                when (route) {
                    Routes.HOME -> onOpenHome()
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
                .padding(horizontal = 16.dp),
        ) {
            GuardSegmented(
                options = listOf("全部", "进行中", "已完成"),
                selectedIndex = filter,
                onSelect = { filter = it },
            )
            Spacer(Modifier.height(4.dp))
            if (filtered.isEmpty()) {
                GuardEmptyState(title = "还没有订单", description = "需要陪诊、陪护、接送或餐点代办时，从首页选择服务下单。")
            } else {
                filtered.forEach { order ->
                    OrderCard(order = order, onClick = { onOpenOrder(order.id, order.isCompleted) })
                }
            }
            Spacer(Modifier.height(12.dp))
        }
    }
}

@Composable
fun OrderCard(order: CustomerOrder, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    val live = order.status == OrderStatus.IN_SERVICE || order.status == OrderStatus.PENDING_CONFIRM
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 10.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(c.surface)
            .border(1.dp, c.line, RoundedCornerShape(16.dp))
            .clickable { onClick() }
            .padding(14.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Text(order.orderNo, fontSize = 11.5.sp, color = c.faint, style = GuardNumberStyle, letterSpacing = 0.4.sp)
            StatusTag(
                text = statusLabel(order),
                tone = when {
                    live -> GuardTagTone.Amber
                    order.status == OrderStatus.COMPLETED -> GuardTagTone.Teal
                    else -> GuardTagTone.Plain
                },
                dot = live,
            )
        }
        Spacer(Modifier.height(5.dp))
        Text("${order.skuName} · ${order.patientName}", fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
        Spacer(Modifier.height(3.dp))
        Text(
            "${order.scheduledDateLabel} ${order.scheduledSlotLabel} · ${order.hospitalName} · 陪护员 ${order.caregiverName ?: "待指派"}",
            fontSize = 12.sp,
            color = c.muted,
            lineHeight = 18.sp,
        )
        Spacer(Modifier.height(11.dp))
        Box(Modifier.fillMaxWidth().height(1.dp).background(c.line.copy(alpha = 0.75f)))
        Spacer(Modifier.height(10.dp))
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text("实付 ", fontSize = 12.sp, color = c.muted)
                Text(GuardMoney.yuan(order.paidCents.takeIf { it > 0 } ?: order.totalCents), fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
            }
            Text(
                when {
                    order.status == OrderStatus.IN_SERVICE -> "查看进度 ›"
                    order.status == OrderStatus.PENDING_CONFIRM -> "去确认 ›"
                    order.isCompleted && order.reviewStars != null -> "已评价 · ${order.reviewStars} 星"
                    order.isCompleted -> "查看 ›"
                    else -> "查看详情 ›"
                },
                fontSize = 12.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.brand,
            )
        }
    }
}

fun statusLabel(order: CustomerOrder): String = OrderProgress.displayLabel(order)
