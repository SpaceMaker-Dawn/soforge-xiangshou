package com.guardcare.customer.feature.auth

import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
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
import com.guardcare.core.GuardMask
import com.guardcare.designsystem.BrandMark
import com.guardcare.designsystem.CodeField
import com.guardcare.designsystem.PasswordField
import com.guardcare.designsystem.PhoneField
import com.guardcare.designsystem.rememberCountdown
import com.guardcare.customer.ui.showToast
import com.guardcare.data.repository.CustomerRepository
import com.guardcare.data.validation.Validators
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAuthSteps
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardCheckRow
import com.guardcare.designsystem.GuardColors
import com.guardcare.designsystem.GuardSegmented
import com.guardcare.designsystem.GuardStrengthBar
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusBarAppearance
import kotlinx.coroutines.launch

@Composable
fun LoginScreen(
    repo: CustomerRepository,
    onLoggedIn: () -> Unit,
    onRegister: () -> Unit,
    onForgot: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var phone by rememberSaveable { mutableStateOf("138 0013 6021") }
    var code by rememberSaveable { mutableStateOf("") }
    var email by rememberSaveable { mutableStateOf("chen.xiaoyan@example.com") }
    var password by rememberSaveable { mutableStateOf("") }
    var agreed by rememberSaveable { mutableStateOf(true) }
    var loading by remember { mutableStateOf(false) }

    StatusBarAppearance(lightIcons = true)
    Box(Modifier.fillMaxSize().background(c.ink)) {
        // 右上角守夜灯暖光（对齐设计稿 .login-top::after）
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .offset(x = 70.dp, y = (-70).dp)
                .size(320.dp)
                .background(
                    Brush.radialGradient(
                        colors = listOf(Color(0x55E7A53C), Color(0x22E7A53C), Color.Transparent),
                    ),
                ),
        )
        Column(Modifier.fillMaxSize().imePadding()) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 24.dp)
                    .padding(top = 56.dp, bottom = 20.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    BrandMark(size = 34.dp)
                    Spacer(Modifier.width(10.dp))
                    Text("守伴", color = Color(0xFFF2F6F3), fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, letterSpacing = 0.6.sp)
                    Spacer(Modifier.width(8.dp))
                    Text("GUARDCARE", color = Color(0xFF9FB8AF), fontSize = 10.sp, fontWeight = FontWeight.Bold, letterSpacing = 1.6.sp)
                }
                Spacer(Modifier.height(26.dp))
                Text("你不在场，", color = Color(0xFFF2F6F3), fontSize = 27.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 36.sp)
                Text("我们替你在场。", color = c.amber, fontSize = 27.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 36.sp)
                Spacer(Modifier.height(20.dp))
                LoginPoint(Icons.Default.CheckCircle, "持证陪护员 · 每一单都有保险")
                Spacer(Modifier.height(9.dp))
                LoginPoint(Icons.Default.LocationOn, "到院签到、记录照片、交接单，全程留痕")
                Spacer(Modifier.height(9.dp))
                LoginPoint(Icons.Default.Lock, "做什么、不做什么，写进合同")
            }
            Surface(
                color = c.surface,
                shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
            ) {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 22.dp)
                        .padding(top = 22.dp, bottom = 26.dp),
                ) {
                    Text("登录守伴", fontSize = 19.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(3.dp))
                    Text("手机号即账号；未注册的手机号将自动创建账号", fontSize = 12.5.sp, color = c.muted)
                    Spacer(Modifier.height(12.dp))
                    GuardSegmented(
                        options = listOf("验证码登录", "密码登录", "邮箱登录"),
                        selectedIndex = tab,
                        onSelect = {
                            tab = it
                            if (it == 2) showToast(context, "邮箱登录：请输入注册邮箱与登录密码（8–20 位，含字母与数字）")
                        },
                    )
                    Spacer(Modifier.height(12.dp))
                    if (tab == 2) {
                        GuardTextField(
                            value = email,
                            onValueChange = { email = it.trim() },
                            placeholder = "请输入邮箱地址",
                            keyboardType = KeyboardType.Email,
                        )
                        Spacer(Modifier.height(10.dp))
                        PasswordField(value = password, onValueChange = { password = it })
                        Spacer(Modifier.height(8.dp))
                        Text("使用注册邮箱与登录密码登录；未注册邮箱请先用手机号登录后绑定", fontSize = 11.5.sp, color = c.faint)
                    } else {
                        PhoneField(value = phone, onValueChange = { phone = it })
                        Spacer(Modifier.height(10.dp))
                        if (tab == 0) {
                            CodeField(
                                value = code,
                                onValueChange = { code = it },
                                onSend = {
                                    scope.launch {
                                        when (val r = repo.sendSmsCode(phone)) {
                                            is ApiResult.Success -> {
                                                countdown.intValue = r.data.retryAfterSeconds
                                                showToast(context, "演示验证码：${r.data.devCode ?: "已发送"}")
                                            }
                                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                        }
                                    }
                                },
                                countdown = countdown.intValue,
                            )
                        } else {
                            PasswordField(value = password, onValueChange = { password = it })
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    GuardCheckRow(checked = agreed, onCheckedChange = { agreed = it }) {
                        Text("我已阅读并同意《用户协议》《隐私政策》与《敏感个人信息处理规则》", fontSize = 12.sp, color = c.muted, lineHeight = 18.sp)
                    }
                    Spacer(Modifier.height(6.dp))
                    GuardButton(
                        text = "登录 / 注册",
                        onClick = {
                            val accountErr = if (tab == 2) Validators.emailError(email) else Validators.phoneError(phone)
                            val agreeErr = Validators.loginAgreementError(agreed)
                            val secretErr = when (tab) {
                                0 -> Validators.smsCodeError(code)
                                else -> if (password.isEmpty()) "请输入登录密码" else null
                            }
                            val inputErr = accountErr ?: agreeErr ?: secretErr
                            if (inputErr != null) {
                                showToast(context, inputErr)
                                return@GuardButton
                            }
                            loading = true
                            scope.launch {
                                val result = when (tab) {
                                    0 -> repo.loginBySms(phone, code)
                                    1 -> repo.loginByPassword(phone, password)
                                    else -> repo.loginByEmail(email, password)
                                }
                                loading = false
                                when (result) {
                                    is ApiResult.Success -> onLoggedIn()
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                        size = GuardButtonSize.Large,
                        loading = loading,
                    )
                    Spacer(Modifier.height(14.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.weight(1f).height(1.dp).background(c.line))
                        Text("或", color = c.faint, fontSize = 11.5.sp, modifier = Modifier.padding(horizontal = 10.dp))
                        Box(Modifier.weight(1f).height(1.dp).background(c.line))
                    }
                    Spacer(Modifier.height(14.dp))
                    GuardButton(
                        text = "微信一键登录",
                        onClick = { showToast(context, "演示模式：请使用短信验证码或密码登录") },
                        modifier = Modifier.fillMaxWidth(),
                        variant = GuardButtonVariant.Ghost,
                    )
                    Spacer(Modifier.height(10.dp))
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(
                            "没有账号？注册",
                            color = c.brand,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.clickable { onRegister() }.padding(vertical = 4.dp),
                        )
                        Text(
                            "忘记密码？",
                            color = c.brand,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.clickable { onForgot() }.padding(vertical = 4.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun LoginPoint(icon: androidx.compose.ui.graphics.vector.ImageVector, text: String) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Icon(icon, contentDescription = null, tint = GuardColors.Amber, modifier = Modifier.size(15.dp))
        Spacer(Modifier.width(8.dp))
        Text(text, color = Color(0xFFBDD0C8), fontSize = 12.5.sp)
    }
}

@Composable
fun RegisterScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onRegistered: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var phone by rememberSaveable { mutableStateOf("138 0013 6021") }
    var code by rememberSaveable { mutableStateOf("") }
    var pwd by rememberSaveable { mutableStateOf("") }
    var pwd2 by rememberSaveable { mutableStateOf("") }
    var agreed by rememberSaveable { mutableStateOf(false) }
    var loading by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "注册账号", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "注册并登录",
                    onClick = {
                        val err = Validators.phoneError(phone)
                            ?: Validators.smsCodeError(code)
                            ?: Validators.passwordError(pwd)
                            ?: Validators.confirmPasswordError(pwd, pwd2)
                            ?: Validators.loginAgreementError(agreed)
                        if (err != null) {
                            showToast(context, err)
                            return@GuardButton
                        }
                        loading = true
                        scope.launch {
                            val result = repo.register(phone, code, pwd)
                            loading = false
                            when (result) {
                                is ApiResult.Success -> onRegistered()
                                is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    size = GuardButtonSize.Large,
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
                .padding(bottom = 16.dp),
        ) {
            Text("第一次用守伴，\n先把账号建好。", fontSize = 21.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, lineHeight = 29.sp)
            Spacer(Modifier.height(6.dp))
            Text("手机号即账号；注册后在 App 与微信小程序可用同一手机号登录。", fontSize = 12.5.sp, color = c.muted)
            Spacer(Modifier.height(16.dp))
            PhoneField(value = phone, onValueChange = { phone = it }, label = "手机号")
            Spacer(Modifier.height(14.dp))
            CodeField(
                value = code,
                onValueChange = { code = it },
                onSend = {
                    scope.launch {
                        when (val r = repo.sendSmsCode(phone)) {
                            is ApiResult.Success -> {
                                countdown.intValue = r.data.retryAfterSeconds
                                showToast(context, "演示验证码：${r.data.devCode ?: "已发送"}")
                            }
                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                        }
                    }
                },
                countdown = countdown.intValue,
                label = "短信验证码",
            )
            Spacer(Modifier.height(14.dp))
            PasswordField(value = pwd, onValueChange = { pwd = it }, label = "设置登录密码", placeholder = "8–20 位，含字母与数字")
            if (pwd.isNotEmpty()) {
                Spacer(Modifier.height(6.dp))
                GuardStrengthBar(level = passwordStrength(pwd))
            }
            Spacer(Modifier.height(14.dp))
            PasswordField(value = pwd2, onValueChange = { pwd2 = it }, label = "确认登录密码", placeholder = "再次输入密码")
            Spacer(Modifier.height(10.dp))
            GuardCheckRow(checked = agreed, onCheckedChange = { agreed = it }) {
                Text("我已阅读并同意《用户协议》《隐私政策》与《敏感个人信息处理规则》", fontSize = 12.sp, color = c.muted, lineHeight = 18.sp)
            }
            Spacer(Modifier.height(10.dp))
            GuardAlert(tone = com.guardcare.designsystem.GuardTagTone.Teal) {
                Text("注册只创建账号。给家人下单前，仍需单独签署风险告知、敏感信息单独同意与服务合同。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(10.dp))
            Text("密码用于「密码登录」；也可以不设密码，直接用短信验证码或微信登录。", fontSize = 11.5.sp, color = c.faint)
        }
    }
}

@Composable
fun ForgotPasswordScreen(
    repo: CustomerRepository,
    onBack: () -> Unit,
    onDone: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var step by rememberSaveable { mutableIntStateOf(0) }
    var phone by rememberSaveable { mutableStateOf("138 0013 6021") }
    var code by rememberSaveable { mutableStateOf("") }
    var pwd by rememberSaveable { mutableStateOf("") }
    var pwd2 by rememberSaveable { mutableStateOf("") }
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
                                val err = Validators.phoneError(phone) ?: Validators.smsCodeError(code)
                                if (err != null) {
                                    showToast(context, err)
                                } else {
                                    step = 1
                                }
                            } else {
                                val err = Validators.passwordError(pwd) ?: Validators.confirmPasswordError(pwd, pwd2)
                                if (err != null) {
                                    showToast(context, err)
                                    return@GuardButton
                                }
                                loading = true
                                scope.launch {
                                    val result = repo.resetPassword(phone, code, pwd)
                                    loading = false
                                    when (result) {
                                        is ApiResult.Success -> step = 2
                                        is ApiResult.Failure -> showToast(context, ErrorMessages.describe(result.error))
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
                .padding(horizontal = 16.dp),
        ) {
            Text("通过注册手机号验证身份后重置登录密码；重置后原登录状态会失效。", fontSize = 12.5.sp, color = c.muted)
            Spacer(Modifier.height(14.dp))
            GuardAuthSteps(steps = listOf("验证手机号", "设置新密码", "完成"), currentIndex = step)
            Spacer(Modifier.height(16.dp))
            when (step) {
                0 -> {
                    PhoneField(value = phone, onValueChange = { phone = it }, label = "注册手机号")
                    Spacer(Modifier.height(14.dp))
                    CodeField(
                        value = code,
                        onValueChange = { code = it },
                        onSend = {
                            scope.launch {
                                when (val r = repo.sendSmsCode(phone)) {
                                    is ApiResult.Success -> {
                                        countdown.intValue = r.data.retryAfterSeconds
                                        showToast(context, "演示验证码：${r.data.devCode ?: "已发送"}")
                                    }
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                }
                            }
                        },
                        countdown = countdown.intValue,
                        label = "短信验证码",
                    )
                    Spacer(Modifier.height(12.dp))
                    GuardAlert(tone = com.guardcare.designsystem.GuardTagTone.Teal) {
                        Text("验证码发送至注册手机号，10 分钟内有效。收不到？检查短信拦截，或用微信登录后在「我的 → 联系客服」处理。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                    }
                }
                1 -> {
                    PasswordField(value = pwd, onValueChange = { pwd = it }, label = "新密码", placeholder = "8–20 位，含字母与数字")
                    if (pwd.isNotEmpty()) {
                        Spacer(Modifier.height(6.dp))
                        GuardStrengthBar(level = passwordStrength(pwd))
                    }
                    Spacer(Modifier.height(14.dp))
                    PasswordField(value = pwd2, onValueChange = { pwd2 = it }, label = "确认新密码", placeholder = "再次输入新密码")
                    Spacer(Modifier.height(10.dp))
                    Text("新密码不能与最近 3 次使用过的密码相同；重置后请用新密码或验证码重新登录。", fontSize = 11.5.sp, color = c.faint)
                }
                else -> {
                    Column(
                        Modifier.fillMaxWidth().padding(top = 30.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Box(
                            Modifier.size(72.dp).clip(CircleShape).background(c.brand),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
                        }
                        Spacer(Modifier.height(18.dp))
                        Text("密码已重置", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(8.dp))
                        Text("请用新密码重新登录；也可以继续使用短信验证码或微信登录。", fontSize = 13.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 20.sp)
                        Spacer(Modifier.height(20.dp))
                        GuardButton(text = "去登录", onClick = onDone, size = GuardButtonSize.Medium)
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
            Text("手机号已停用？请联系守伴客服 400-000-0000，核实身份后协助更换绑定手机号。", fontSize = 11.5.sp, color = c.faint)
        }
    }
}

private fun passwordStrength(password: String): Int {
    if (password.isEmpty()) return 0
    var score = 1
    if (password.length >= 8) score = 2
    if (password.length >= 8 && password.any { it.isLetter() } && password.any { it.isDigit() }) {
        score = if (password.length >= 10 && password.any { !it.isLetterOrDigit() }) 3 else 2
    }
    return score.coerceIn(1, 3)
}
