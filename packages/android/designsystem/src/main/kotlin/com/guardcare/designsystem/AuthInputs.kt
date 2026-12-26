package com.guardcare.designsystem

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableIntState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay

/** 品牌标：松绿圆角方块 + 门廊拱形 + 守夜灯（对齐设计稿 .login-brand svg）。 */
@Composable
fun BrandMark(modifier: Modifier = Modifier, size: Dp = 34.dp) {
    Canvas(modifier = modifier.size(size)) {
        val w = this.size.width
        val h = this.size.height
        drawRoundRect(
            color = GuardColors.Brand,
            cornerRadius = CornerRadius(w * 0.22f, h * 0.22f),
            size = this.size,
        )
        val arch = Path().apply {
            moveTo(w * 0.27f, h * 0.82f)
            lineTo(w * 0.27f, h * 0.48f)
            cubicTo(w * 0.27f, h * 0.20f, w * 0.73f, h * 0.20f, w * 0.73f, h * 0.48f)
            lineTo(w * 0.73f, h * 0.82f)
        }
        drawPath(arch, color = Color(0xFFF3F7F4), style = Stroke(width = w * 0.095f, cap = StrokeCap.Round))
        drawCircle(color = GuardColors.Amber, radius = w * 0.095f, center = Offset(w * 0.5f, h * 0.62f))
    }
}

enum class AvatarTone { Teal, Amber, Ink }

@Composable
fun GuardAvatar(
    text: String,
    modifier: Modifier = Modifier,
    size: Dp = 42.dp,
    tone: AvatarTone = AvatarTone.Teal,
) {
    val c = GuardTheme.colors
    val bg = when (tone) {
        AvatarTone.Teal -> c.brandSoft
        AvatarTone.Amber -> c.amberSoft
        AvatarTone.Ink -> c.ink
    }
    val fg = when (tone) {
        AvatarTone.Teal -> c.brandDeep
        AvatarTone.Amber -> c.amberInk
        AvatarTone.Ink -> Color.White
    }
    Box(
        modifier = modifier
            .size(size)
            .clip(CircleShape)
            .background(bg),
        contentAlignment = Alignment.Center,
    ) {
        Text(text.take(1), color = fg, fontWeight = FontWeight.ExtraBold, fontSize = (size.value * 0.36f).sp)
    }
}

@Composable
fun rememberCountdown(): MutableIntState {
    val state = remember { mutableIntStateOf(0) }
    LaunchedEffect(state.intValue) {
        if (state.intValue > 0) {
            delay(1000)
            state.intValue -= 1
        }
    }
    return state
}

@Composable
fun PhoneField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    label: String? = null,
    enabled: Boolean = true,
) {
    GuardTextField(
        value = value,
        onValueChange = { onValueChange(it.filter { ch -> ch.isDigit() || ch == ' ' }.take(13)) },
        modifier = modifier,
        label = label,
        placeholder = "手机号",
        prefix = "+86",
        keyboardType = KeyboardType.Phone,
        enabled = enabled,
    )
}

@Composable
fun CodeField(
    value: String,
    onValueChange: (String) -> Unit,
    onSend: () -> Unit,
    countdown: Int,
    modifier: Modifier = Modifier,
    label: String? = null,
    placeholder: String = "6 位短信验证码",
) {
    val c = GuardTheme.colors
    GuardTextField(
        value = value,
        onValueChange = { onValueChange(it.filter { ch -> ch.isDigit() }.take(6)) },
        modifier = modifier,
        label = label,
        placeholder = placeholder,
        keyboardType = KeyboardType.Number,
        suffix = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.width(1.dp).height(18.dp).background(c.line))
                Spacer(Modifier.width(8.dp))
                Text(
                    text = if (countdown > 0) "${countdown}s 后重发" else "获取验证码",
                    color = if (countdown > 0) c.faint else c.brand,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(enabled = countdown == 0) { onSend() }
                        .padding(vertical = 4.dp),
                )
            }
        },
    )
}

@Composable
fun PasswordField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    label: String? = null,
    placeholder: String = "请输入登录密码",
) {
    val c = GuardTheme.colors
    var visible by remember { mutableStateOf(false) }
    GuardTextField(
        value = value,
        onValueChange = onValueChange,
        modifier = modifier,
        label = label,
        placeholder = placeholder,
        keyboardType = KeyboardType.Password,
        isPassword = !visible,
        suffix = {
            Text(
                text = if (visible) "隐藏" else "显示",
                color = c.brand,
                fontSize = 12.sp,
                fontWeight = FontWeight.Bold,
                modifier = Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .clickable { visible = !visible }
                    .padding(horizontal = 2.dp, vertical = 4.dp),
            )
        },
    )
}

/** 登录/深色页状态栏图标切换：lightIcons=true 用白色图标，离开页面自动恢复主题默认。 */
@Composable
fun StatusBarAppearance(lightIcons: Boolean) {
    val view = LocalView.current
    val activity = view.context.findActivity()
    DisposableEffect(lightIcons) {
        val window = activity?.window
        val controller = window?.let { WindowCompat.getInsetsController(it, view) }
        val previous = controller?.isAppearanceLightStatusBars
        controller?.isAppearanceLightStatusBars = !lightIcons
        onDispose {
            if (previous != null) controller?.isAppearanceLightStatusBars = previous
        }
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
