package com.guardcare.ops.feature.mine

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
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.data.policy.OpsDisplay
import com.guardcare.data.policy.OpsPermissions
import com.guardcare.data.repository.OpsRepository
import com.guardcare.designsystem.AvatarTone
import com.guardcare.designsystem.GuardAvatar
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardSwitch
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.SectionHeader
import com.guardcare.ops.BuildConfig
import com.guardcare.ops.navigation.Routes
import com.guardcare.ops.ui.OpsBottomBar
import com.guardcare.ops.ui.showToast
import kotlinx.coroutines.launch

@Composable
fun MineScreen(
    repo: OpsRepository,
    onOpenDuty: () -> Unit,
    onOpenMessages: () -> Unit,
    onOpenIncident: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val profile by repo.profile.collectAsState()
    val dutyOn by repo.dutyOn.collectAsState()
    val messages by repo.messages.collectAsState()
    val unread = messages.count { it.unread }
    val permissions = OpsPermissions.forRole(profile?.roleCode ?: "dispatcher")

    Scaffold(
        containerColor = c.canvas,
        bottomBar = {
            OpsBottomBar(Routes.MINE, unread) { route ->
                when (route) {
                    Routes.DUTY -> onOpenDuty()
                    Routes.MESSAGES -> onOpenMessages()
                    Routes.INCIDENT -> onOpenIncident()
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
                GuardAvatar(
                    // profile 为空只出现在会话刚失效、尚未跳回登录页的那一帧，不留演示人物名与头像字。
                    text = profile?.avatarText?.ifBlank { profile?.name?.take(1) ?: "" } ?: "",
                    size = 46.dp,
                    tone = AvatarTone.Amber,
                )
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(profile?.name ?: "未登录", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFF2F6F3))
                    Spacer(Modifier.height(2.dp))
                    Text(
                        if (profile != null) OpsDisplay.roleTitle(profile!!) else "登录已失效，请重新登录",
                        fontSize = 12.5.sp,
                        color = Color(0xFFA9C2B9),
                    )
                }
                Text("›", fontSize = 22.sp, color = Color(0xFF9FB8AF))
            }

            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 14.dp)) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("值班状态", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                        Spacer(Modifier.height(3.dp))
                        Text(
                            if (dutyOn) "值班中 · 新待派单与超时告警会推送到本机"
                            else "休息中 · 新待派单将转给值班同事，仅保留事故与超时告警",
                            fontSize = 12.sp,
                            color = c.muted,
                            lineHeight = 18.sp,
                        )
                    }
                    Spacer(Modifier.width(12.dp))
                    GuardSwitch(
                        checked = dutyOn,
                        onCheckedChange = { next ->
                            scope.launch {
                                repo.setDuty(next)
                                showToast(context, if (next) "已切换为值班中" else "已切换为休息中")
                            }
                        },
                    )
                }
            }

            SectionHeader(title = "当前账号能做什么", trailing = "由 Casbin 与县区数据范围决定")
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    permissions.forEachIndexed { index, item ->
                        Row(
                            Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.Top,
                        ) {
                            Icon(
                                if (item.allowed) Icons.Default.Check else Icons.Default.Close,
                                contentDescription = null,
                                tint = if (item.allowed) c.brand else c.faint,
                                modifier = Modifier.padding(top = 2.dp).size(15.dp),
                            )
                            Spacer(Modifier.width(9.dp))
                            Text(
                                item.text,
                                fontSize = 12.5.sp,
                                fontWeight = if (item.allowed) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (item.allowed) c.ink else c.muted,
                                lineHeight = 19.sp,
                            )
                        }
                        if (index < permissions.lastIndex) {
                            Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
                        }
                    }
                }
            }

            Spacer(Modifier.height(14.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    ActionRow(
                        icon = Icons.Default.Phone,
                        iconBg = c.brandSoft,
                        iconColor = c.brand,
                        title = "值班电话",
                        sub = "400-000-0000 转 2 · 24 小时",
                        danger = false,
                        onClick = { showToast(context, "演示：值班电话 400-000-0000 转 2") },
                    )
                    Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
                    ActionRow(
                        icon = Icons.Default.List,
                        iconBg = c.amberSoft,
                        iconColor = c.amberInk,
                        title = "调度手册",
                        sub = "派单时限、事故分级、话术与升级路径",
                        danger = false,
                        onClick = { showToast(context, "演示：已打开操作手册（离线可读）") },
                    )
                    Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
                    ActionRow(
                        icon = Icons.Default.Close,
                        iconBg = c.dangerSoft,
                        iconColor = c.danger,
                        title = "退出登录",
                        sub = "退出后本机不再接收派单推送",
                        danger = true,
                        onClick = { scope.launch { repo.logout() } },
                    )
                }
            }
            Spacer(Modifier.height(14.dp))
            Text(
                "守伴运营端 · ops-android v${BuildConfig.VERSION_NAME}${if (BuildConfig.DEMO_MODE) "（演示）" else ""}",
                fontSize = 11.5.sp,
                color = c.faint,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun ActionRow(
    icon: ImageVector,
    iconBg: Color,
    iconColor: Color,
    title: String,
    sub: String,
    danger: Boolean,
    onClick: () -> Unit,
) {
    val c = GuardTheme.colors
    Row(
        Modifier.fillMaxWidth().clickable { onClick() }.padding(horizontal = 13.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(32.dp).clip(RoundedCornerShape(9.dp)).background(iconBg),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = iconColor, modifier = Modifier.size(16.dp))
        }
        Spacer(Modifier.width(11.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = if (danger) c.danger else c.ink)
            Spacer(Modifier.height(1.dp))
            Text(sub, fontSize = 11.5.sp, color = c.faint, lineHeight = 16.sp)
        }
        Text("›", fontSize = 18.sp, color = c.faint)
    }
}
