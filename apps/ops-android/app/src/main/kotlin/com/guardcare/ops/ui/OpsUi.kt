package com.guardcare.ops.ui

import android.content.Context
import android.util.Base64
import android.widget.Toast
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.designsystem.GuardBottomBar
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardTab
import com.guardcare.designsystem.GuardTheme
import com.guardcare.ops.navigation.Routes

fun showToast(context: Context, message: String) {
    Toast.makeText(context, message, Toast.LENGTH_SHORT).show()
}

@Composable
fun OpsBottomBar(currentRoute: String, unreadCount: Int, onNavigate: (String) -> Unit) {
    GuardBottomBar(
        tabs = listOf(
            GuardTab(Routes.DUTY, "待派", Icons.AutoMirrored.Filled.Send),
            GuardTab(Routes.MESSAGES, "消息", Icons.Default.Notifications, badge = unreadCount > 0),
            GuardTab(Routes.INCIDENT, "事故", Icons.Default.Warning),
            GuardTab(Routes.MINE, "我的", Icons.Default.Person),
        ),
        currentRoute = currentRoute,
        onSelect = onNavigate,
    )
}

/** 6 格动态验证码输入：透明输入框承接键盘，视觉按设计稿 6 个独立方块展示。 */
@Composable
fun OtpBoxes(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = GuardTheme.colors
    var focused by remember { mutableStateOf(false) }
    val focusRequester = remember { FocusRequester() }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(48.dp)
            .clickable { focusRequester.requestFocus() },
    ) {
        Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            repeat(6) { index ->
                val char = value.getOrNull(index)?.toString() ?: ""
                val active = focused && index == value.length.coerceAtMost(5)
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight()
                        .clip(RoundedCornerShape(9.dp))
                        .background(c.surface)
                        .border(if (active) 1.5.dp else 1.dp, if (active) c.brand else c.lineStrong, RoundedCornerShape(9.dp)),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(char, fontSize = 20.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
                }
            }
        }
        BasicTextField(
            value = value,
            onValueChange = { onValueChange(it.filter { ch -> ch.isDigit() }.take(6)) },
            modifier = Modifier
                .matchParentSize()
                .focusRequester(focusRequester)
                .onFocusChanged { focused = it.isFocused },
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            singleLine = true,
            cursorBrush = SolidColor(Color.Transparent),
            decorationBox = { innerTextField ->
                Box(Modifier.matchParentSize().alpha(0.01f)) { innerTextField() }
            },
        )
    }
}

/** 远程模式图形验证码：后端返回 SVG dataURL（4 位字符 + 干扰线），这里解码字符并用 Canvas 还原展示。 */
@Composable
fun CaptchaImage(dataUrl: String, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    val chars = remember(dataUrl) {
        runCatching {
            val base64 = dataUrl.substringAfter("base64,", "")
            if (base64.isBlank()) return@runCatching ""
            val svg = String(Base64.decode(base64, Base64.DEFAULT))
            Regex("<text[^>]*>([^<])</text>").findAll(svg).map { it.groupValues[1] }.joinToString("")
        }.getOrDefault("")
    }
    val density = LocalDensity.current
    Box(
        modifier = modifier
            .width(132.dp)
            .height(44.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(Color(0xFFF3F6F4))
            .border(1.dp, c.line, RoundedCornerShape(8.dp)),
        contentAlignment = Alignment.Center,
    ) {
        if (chars.isBlank()) {
            Text("验证码加载中", fontSize = 11.sp, color = c.faint)
        } else {
            Canvas(Modifier.fillMaxSize()) {
                val paint = android.graphics.Paint().apply {
                    isAntiAlias = true
                    textSize = with(density) { 24.sp.toPx() }
                    typeface = android.graphics.Typeface.create(android.graphics.Typeface.MONOSPACE, android.graphics.Typeface.BOLD)
                    color = android.graphics.Color.parseColor("#0E6B5C")
                }
                val step = size.width / (chars.length + 1)
                chars.forEachIndexed { index, ch ->
                    val x = step * (index + 1) - paint.measureText(ch.toString()) / 2f
                    val y = size.height * 0.72f + if (index % 2 == 0) -2f else 2f
                    drawContext.canvas.nativeCanvas.drawText(ch.toString(), x, y, paint)
                }
            }
        }
    }
}
