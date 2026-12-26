package com.guardcare.ops.feature.auth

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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.data.model.OpsCaptcha
import com.guardcare.data.repository.OpsRepository
import com.guardcare.data.validation.Validators
import com.guardcare.designsystem.BrandMark
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAuthSteps
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardCheckRow
import com.guardcare.designsystem.GuardStrengthBar
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LinkText
import com.guardcare.designsystem.PasswordField
import com.guardcare.designsystem.StatusBarAppearance
import com.guardcare.designsystem.rememberCountdown
import com.guardcare.ops.ui.CaptchaImage
import com.guardcare.ops.ui.OtpBoxes
import com.guardcare.ops.ui.showToast
import kotlinx.coroutines.launch

@Composable
fun OpsLoginScreen(
    repo: OpsRepository,
    onLoggedIn: () -> Unit,
    onForgot: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var step by rememberSaveable { mutableIntStateOf(0) }
    var username by rememberSaveable { mutableStateOf("lin.lan") }
    var password by rememberSaveable { mutableStateOf("") }
    var rememberAccount by rememberSaveable { mutableStateOf(true) }
    var captcha by remember { mutableStateOf<OpsCaptcha?>(null) }
    var captchaCode by rememberSaveable { mutableStateOf("") }
    var mfaToken by rememberSaveable { mutableStateOf("") }
    var mfaBindRequired by rememberSaveable { mutableStateOf(false) }
    var mfaSecret by rememberSaveable { mutableStateOf("") }
    var mfaUri by rememberSaveable { mutableStateOf("") }
    var mfaCode by rememberSaveable { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    suspend fun loadCaptcha() {
        when (val r = repo.fetchCaptcha()) {
            is ApiResult.Success -> {
                captcha = r.data
                captchaCode = ""
            }
            is ApiResult.Failure -> error = ErrorMessages.describe(r.error)
        }
    }

    LaunchedEffect(Unit) {
        if (repo.requiresCaptcha) loadCaptcha()
    }

    StatusBarAppearance(lightIcons = true)
    Box(Modifier.fillMaxSize().background(c.ink)) {
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .offset(x = 60.dp, y = (-50).dp)
                .size(300.dp)
                .background(Brush.radialGradient(listOf(Color(0x55E7A53C), Color(0x22E7A53C), Color.Transparent))),
        )
        Column(Modifier.fillMaxSize().imePadding()) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 22.dp)
                    .padding(top = 56.dp, bottom = 18.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    BrandMark(size = 34.dp)
                    Spacer(Modifier.width(10.dp))
                    Text("守伴运营端", color = Color(0xFFF2F6F3), fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, letterSpacing = 0.6.sp)
                }
                Spacer(Modifier.height(22.dp))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(4.dp))
                        .border(1.dp, c.amber.copy(alpha = 0.45f), RoundedCornerShape(4.dp))
                        .padding(horizontal = 8.dp, vertical = 3.dp),
                ) {
                    Text("员工登录 · MFA", color = c.amber, fontSize = 11.sp, fontWeight = FontWeight.Bold, letterSpacing = 1.sp)
                }
                Spacer(Modifier.height(12.dp))
                Text("值班从登录开始，", color = Color(0xFFF2F6F3), fontSize = 27.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 35.sp)
                Text("先确认是你。", color = c.amber, fontSize = 27.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 35.sp)
                Spacer(Modifier.height(11.dp))
                Text(
                    "仅限已授权的县站与平台员工。登录强制两步验证，连续 5 次失败锁定 15 分钟；登录与操作都写入审计日志。",
                    color = Color(0xFFBDD0C8),
                    fontSize = 12.sp,
                    lineHeight = 20.sp,
                )
            }
            Surface(color = c.surface, shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)) {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 18.dp)
                        .padding(top = 18.dp, bottom = 22.dp),
                ) {
                    if (step == 0) {
                        Text("登录运营客服端", fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(3.dp))
                        Text("账号由管理员开通，不开放自助注册", fontSize = 12.5.sp, color = c.muted)
                        Spacer(Modifier.height(12.dp))
                        GuardTextField(
                            value = username,
                            onValueChange = { username = it },
                            label = "账号（工号 / 手机号）",
                            placeholder = "请输入账号",
                        )
                        Spacer(Modifier.height(12.dp))
                        PasswordField(
                            value = password,
                            onValueChange = { password = it },
                            label = "密码",
                            placeholder = "请输入登录密码",
                        )
                        if (repo.requiresCaptcha) {
                            Spacer(Modifier.height(12.dp))
                            Row(verticalAlignment = Alignment.Bottom) {
                                Column(Modifier.weight(1f)) {
                                    GuardTextField(
                                        value = captchaCode,
                                        onValueChange = { captchaCode = it.filter { ch -> ch.isLetterOrDigit() }.take(4).uppercase() },
                                        label = "图形验证码",
                                        placeholder = "4 位字符",
                                    )
                                }
                                Spacer(Modifier.width(8.dp))
                                CaptchaImage(dataUrl = captcha?.imageDataUrl ?: "")
                                Spacer(Modifier.width(6.dp))
                                LinkText(
                                    text = "换一张",
                                    onClick = { scope.launch { loadCaptcha() } },
                                    modifier = Modifier.padding(bottom = 10.dp),
                                )
                            }
                        }
                        Spacer(Modifier.height(10.dp))
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                            Row(
                                modifier = Modifier.weight(1f),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                GuardCheckRow(
                                    checked = rememberAccount,
                                    onCheckedChange = { rememberAccount = it },
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Text("记住账号", fontSize = 11.5.sp, color = c.muted)
                                }
                            }
                            LinkText(text = "忘记密码？", onClick = onForgot)
                        }
                        if (error != null) {
                            Spacer(Modifier.height(10.dp))
                            GuardAlert(tone = GuardTagTone.Danger) {
                                Text(error ?: "", fontSize = 11.5.sp, color = c.danger, lineHeight = 18.sp)
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        GuardButton(
                            text = "下一步 · 两步验证",
                            onClick = {
                                val inputError = when {
                                    username.isBlank() || password.isBlank() -> "请输入账号与登录密码。"
                                    password.length < 6 -> "账号或密码不正确，还可尝试 4 次；连续 5 次失败将锁定 15 分钟。"
                                    repo.requiresCaptcha && captchaCode.isBlank() -> "请输入图形验证码。"
                                    else -> null
                                }
                                if (inputError != null) {
                                    error = inputError
                                    return@GuardButton
                                }
                                error = null
                                loading = true
                                scope.launch {
                                    val result = repo.login(username, password, captcha?.captchaId ?: "", captchaCode)
                                    loading = false
                                    when (result) {
                                        is ApiResult.Success -> {
                                            val data = result.data
                                            if (!data.mfaRequired) {
                                                onLoggedIn()
                                            } else {
                                                mfaToken = data.mfaToken
                                                mfaBindRequired = data.mfaBindRequired
                                                mfaSecret = data.mfaSecret
                                                mfaUri = data.otpauthUri
                                                mfaCode = ""
                                                step = 1
                                            }
                                        }
                                        is ApiResult.Failure -> {
                                            error = ErrorMessages.describe(result.error)
                                            if (repo.requiresCaptcha) loadCaptcha()
                                        }
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            size = GuardButtonSize.Large,
                            loading = loading,
                        )
                        Spacer(Modifier.height(12.dp))
                        Text(
                            "账号或权限有问题，请联系县站负责人或平台管理员",
                            fontSize = 11.5.sp,
                            color = c.faint,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    } else {
                        LinkText(
                            text = "← 返回上一步",
                            onClick = {
                                step = 0
                                error = null
                                mfaCode = ""
                            },
                        )
                        Spacer(Modifier.height(8.dp))
                        Text("两步验证", fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(3.dp))
                        Text(
                            "输入 6 位动态验证码，已发送至绑定手机 138****6021",
                            fontSize = 12.5.sp,
                            color = c.muted,
                        )
                        if (mfaBindRequired && mfaSecret.isNotBlank()) {
                            Spacer(Modifier.height(10.dp))
                            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(12.dp)) {
                                Column {
                                    Text("首次登录需绑定身份验证器（TOTP）", fontSize = 12.5.sp, fontWeight = FontWeight.Bold, color = c.ink)
                                    Spacer(Modifier.height(4.dp))
                                    Text("手动输入密钥：$mfaSecret", fontSize = 12.sp, color = c.muted)
                                    if (mfaUri.isNotBlank()) {
                                        Spacer(Modifier.height(3.dp))
                                        Text("绑定 URI：$mfaUri", fontSize = 10.5.sp, color = c.faint, lineHeight = 15.sp)
                                    }
                                    Spacer(Modifier.height(4.dp))
                                    Text("在身份验证器 App 添加后输入 6 位动态码完成绑定并登录。", fontSize = 11.5.sp, color = c.faint)
                                }
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        OtpBoxes(value = mfaCode, onValueChange = { mfaCode = it })
                        Spacer(Modifier.height(12.dp))
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                            Text("没有收到？", fontSize = 11.5.sp, color = c.muted)
                            Spacer(Modifier.width(6.dp))
                            LinkText(
                                text = "重新发送",
                                onClick = { showToast(context, if (repo.requiresCaptcha) "请打开身份验证器查看当前 6 位动态码" else "演示：请输入任意 6 位动态码") },
                            )
                        }
                        if (error != null) {
                            Spacer(Modifier.height(10.dp))
                            GuardAlert(tone = GuardTagTone.Danger) {
                                Text(error ?: "", fontSize = 11.5.sp, color = c.danger, lineHeight = 18.sp)
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        GuardButton(
                            text = "验证并进入待派台",
                            onClick = {
                                if (mfaCode.length != 6) {
                                    error = "请输入完整的 6 位动态验证码。"
                                    return@GuardButton
                                }
                                error = null
                                loading = true
                                scope.launch {
                                    val result = repo.verifyMfa(mfaToken, mfaCode)
                                    loading = false
                                    when (result) {
                                        is ApiResult.Success -> onLoggedIn()
                                        is ApiResult.Failure -> error = ErrorMessages.describe(result.error)
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            size = GuardButtonSize.Large,
                            loading = loading,
                        )
                        Spacer(Modifier.height(10.dp))
                        Text(
                            "登录账号：$username · 员工两步验证",
                            fontSize = 11.5.sp,
                            color = c.faint,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun OpsForgotScreen(
    repo: OpsRepository,
    onBack: () -> Unit,
    onDone: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var step by rememberSaveable { mutableIntStateOf(0) }
    var username by rememberSaveable { mutableStateOf("lin.lan") }
    var code by rememberSaveable { mutableStateOf("") }
    var resetToken by rememberSaveable { mutableStateOf("") }
    var pwd by rememberSaveable { mutableStateOf("") }
    var pwd2 by rememberSaveable { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "找回密码", onBack = onBack) },
        bottomBar = {
            if (step < 2) {
                GuardActionBar {
                    GuardButton(
                        text = if (step == 0) "下一步 · 设置新密码" else "重置密码",
                        onClick = {
                            if (step == 0) {
                                val inputError = when {
                                    username.isBlank() -> "请输入账号或工号。"
                                    code.length != 6 -> "请输入 6 位短信验证码。"
                                    else -> null
                                }
                                if (inputError != null) {
                                    error = inputError
                                    return@GuardButton
                                }
                                error = null
                                loading = true
                                scope.launch {
                                    when (val r = repo.forgotVerify(username, code)) {
                                        is ApiResult.Success -> {
                                            loading = false
                                            resetToken = r.data.resetToken
                                            step = 1
                                        }
                                        is ApiResult.Failure -> {
                                            loading = false
                                            error = ErrorMessages.describe(r.error)
                                        }
                                    }
                                }
                            } else {
                                val inputError = Validators.passwordError(pwd) ?: Validators.confirmPasswordError(pwd, pwd2)
                                if (inputError != null) {
                                    error = inputError
                                    return@GuardButton
                                }
                                error = null
                                loading = true
                                scope.launch {
                                    when (val r = repo.forgotReset(resetToken, pwd)) {
                                        is ApiResult.Success -> {
                                            loading = false
                                            step = 2
                                            showToast(context, "密码已重置 · 原登录会话已全部失效")
                                        }
                                        is ApiResult.Failure -> {
                                            loading = false
                                            error = ErrorMessages.describe(r.error)
                                        }
                                    }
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
            GuardAuthSteps(steps = listOf("验证手机号", "设置新密码", "完成"), currentIndex = step)
            when (step) {
                0 -> {
                    Spacer(Modifier.height(14.dp))
                    Text("通过员工账号绑定的手机号验证身份后重置密码；重置成功后，原登录会话全部失效。", fontSize = 12.5.sp, color = c.muted, lineHeight = 19.sp)
                    Spacer(Modifier.height(14.dp))
                    GuardTextField(value = username, onValueChange = { username = it }, label = "账号（工号 / 手机号）", placeholder = "请输入账号")
                    Spacer(Modifier.height(12.dp))
                    GuardTextField(
                        value = code,
                        onValueChange = { code = it.filter { ch -> ch.isDigit() }.take(6) },
                        label = "短信验证码",
                        placeholder = "6 位验证码",
                        keyboardType = KeyboardType.Number,
                        suffix = {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Box(Modifier.width(1.dp).height(18.dp).background(c.line))
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    if (countdown.intValue > 0) "${countdown.intValue}s 后重发" else "获取验证码",
                                    color = if (countdown.intValue > 0) c.faint else c.brand,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Bold,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(6.dp))
                                        .clickable(enabled = countdown.intValue == 0) {
                                            scope.launch {
                                                when (val r = repo.forgotSend(username)) {
                                                    is ApiResult.Success -> {
                                                        countdown.intValue = 60
                                                        val hint = if (r.data.devCode.isNotBlank()) "（演示验证码 ${r.data.devCode}）" else ""
                                                        showToast(context, "验证码已发送至 ${r.data.maskedPhone}$hint")
                                                    }
                                                    is ApiResult.Failure -> error = ErrorMessages.describe(r.error)
                                                }
                                            }
                                        }
                                        .padding(vertical = 4.dp),
                                )
                            }
                        },
                    )
                    if (error != null) {
                        Spacer(Modifier.height(12.dp))
                        GuardAlert(tone = GuardTagTone.Danger) { Text(error ?: "", fontSize = 11.5.sp, color = c.danger) }
                    }
                    Spacer(Modifier.height(14.dp))
                    Text(
                        "手机号已停用或收不到验证码？请联系县站负责人或平台管理员在后台处理，不支持人工代改密码。",
                        fontSize = 11.5.sp,
                        color = c.faint,
                        lineHeight = 18.sp,
                    )
                }
                1 -> {
                    Spacer(Modifier.height(14.dp))
                    Text("设置 8–20 位新密码，至少包含字母与数字。", fontSize = 12.5.sp, color = c.muted)
                    Spacer(Modifier.height(14.dp))
                    PasswordField(value = pwd, onValueChange = { pwd = it }, label = "新密码", placeholder = "输入新密码")
                    if (pwd.isNotEmpty()) {
                        Spacer(Modifier.height(6.dp))
                        GuardStrengthBar(level = passwordStrength(pwd))
                    }
                    Spacer(Modifier.height(14.dp))
                    PasswordField(value = pwd2, onValueChange = { pwd2 = it }, label = "确认新密码", placeholder = "再次输入新密码")
                    if (error != null) {
                        Spacer(Modifier.height(12.dp))
                        GuardAlert(tone = GuardTagTone.Danger) { Text(error ?: "", fontSize = 11.5.sp, color = c.danger) }
                    }
                }
                else -> {
                    Spacer(Modifier.height(16.dp))
                    GuardCard {
                        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                            Box(
                                Modifier.size(54.dp).clip(CircleShape).background(c.brand),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("✓", color = Color.White, fontSize = 24.sp, fontWeight = FontWeight.ExtraBold)
                            }
                            Spacer(Modifier.height(12.dp))
                            Text("密码已重置", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                            Spacer(Modifier.height(6.dp))
                            Text("原有登录会话已全部失效，请用新密码重新登录并完成两步验证。", fontSize = 12.5.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 19.sp)
                            Spacer(Modifier.height(14.dp))
                            GuardButton(text = "去登录", onClick = onDone, modifier = Modifier.fillMaxWidth())
                        }
                    }
                }
            }
        }
    }
}

private fun passwordStrength(password: String): Int {
    if (password.isEmpty()) return 0
    var score = 0
    if (password.length >= 8) score++
    if (password.length in 8..20 && password.any { it.isLetter() } && password.any { it.isDigit() }) score++
    if (password.length >= 12 && password.any { it.isUpperCase() } && password.any { it.isLowerCase() } && password.any { !it.isLetterOrDigit() }) score++
    return score.coerceIn(0, 3)
}
