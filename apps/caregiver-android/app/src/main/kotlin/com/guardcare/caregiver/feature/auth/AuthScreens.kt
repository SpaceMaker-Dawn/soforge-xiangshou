package com.guardcare.caregiver.feature.auth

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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorMessages
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.data.validation.Validators
import com.guardcare.designsystem.BrandMark
import com.guardcare.designsystem.CodeField
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardAuthSteps
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardColors
import com.guardcare.designsystem.GuardSegmented
import com.guardcare.designsystem.GuardStrengthBar
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.StatusBarAppearance
import com.guardcare.designsystem.PasswordField
import com.guardcare.designsystem.PhoneField
import com.guardcare.designsystem.rememberCountdown
import kotlinx.coroutines.launch

@Composable
fun CaregiverLoginScreen(
    repo: CaregiverRepository,
    onLoggedIn: () -> Unit,
    onActivate: () -> Unit,
    onForgot: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var tab by rememberSaveable { mutableIntStateOf(0) }
    var phone by rememberSaveable { mutableStateOf("139 0513 8842") }
    var code by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var loading by remember { mutableStateOf(false) }

    StatusBarAppearance(lightIcons = true)
    Box(Modifier.fillMaxSize().background(c.ink)) {
        Box(
            Modifier
                .align(Alignment.TopEnd)
                .offset(x = 70.dp, y = (-70).dp)
                .size(300.dp)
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
                    .padding(top = 56.dp, bottom = 18.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    BrandMark(size = 34.dp)
                    Spacer(Modifier.width(10.dp))
                    Text("守伴", color = Color(0xFFF2F6F3), fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, letterSpacing = 0.6.sp)
                    Spacer(Modifier.width(8.dp))
                    Text("CAREGIVER", color = Color(0xFF9FB8AF), fontSize = 10.sp, fontWeight = FontWeight.Bold, letterSpacing = 1.6.sp)
                }
                Spacer(Modifier.height(16.dp))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(50))
                        .background(Color.White.copy(alpha = 0.08f))
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                ) {
                    Text("陪护接单端", color = Color(0xFFD8E4DF), fontSize = 11.5.sp, fontWeight = FontWeight.Bold)
                }
                Spacer(Modifier.height(14.dp))
                Text("把每一单做好，", color = Color(0xFFF2F6F3), fontSize = 26.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 35.sp)
                Text("收入自己会说话。", color = c.amber, fontSize = 26.sp, fontWeight = FontWeight.ExtraBold, lineHeight = 35.sp)
                Spacer(Modifier.height(14.dp))
                Text(
                    "仅限已通过资质审核的陪诊员、护理员登录。\n健康证、培训、护理员证、保险有一项过期，系统会自动停派单。",
                    color = Color(0xFFBDD0C8),
                    fontSize = 12.5.sp,
                    lineHeight = 20.sp,
                )
            }
            Surface(color = c.surface, shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp)) {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 22.dp)
                        .padding(top = 22.dp, bottom = 26.dp),
                ) {
                    Text("登录陪护端", fontSize = 18.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                    Spacer(Modifier.height(3.dp))
                    Text("使用县站登记的手机号；账号由入驻审核后开通", fontSize = 12.5.sp, color = c.muted)
                    Spacer(Modifier.height(12.dp))
                    GuardSegmented(listOf("验证码登录", "密码登录"), tab, { tab = it })
                    Spacer(Modifier.height(12.dp))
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
                    Spacer(Modifier.height(14.dp))
                    GuardButton(
                        text = "登录并开始接单",
                        onClick = {
                            val err = Validators.phoneError(phone)
                                ?: if (tab == 0) Validators.smsCodeError(code) else if (password.isEmpty()) "请输入登录密码" else null
                            if (err != null) {
                                showToast(context, err)
                                return@GuardButton
                            }
                            loading = true
                            scope.launch {
                                val result = if (tab == 0) repo.loginBySms(phone, code) else repo.loginByPassword(phone, password)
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
                    Spacer(Modifier.height(10.dp))
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(
                            "首次登录？激活账号",
                            color = c.brand,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.clickable { onActivate() }.padding(vertical = 4.dp),
                        )
                        Text(
                            "忘记密码？",
                            color = c.brand,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.clickable { onForgot() }.padding(vertical = 4.dp),
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "陪护员账号由县站入驻审核后开通，不开放自助注册；有问题请联系县站运营 400-000-0000 转 3",
                        fontSize = 11.5.sp,
                        color = c.faint,
                        textAlign = TextAlign.Center,
                        lineHeight = 17.sp,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }
    }
}

@Composable
fun ActivateAccountScreen(
    repo: CaregiverRepository,
    onBack: () -> Unit,
    onActivated: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var phone by rememberSaveable { mutableStateOf("139 0513 8842") }
    var code by rememberSaveable { mutableStateOf("") }
    var pwd by rememberSaveable { mutableStateOf("") }
    var pwd2 by rememberSaveable { mutableStateOf("") }
    var loading by remember { mutableStateOf(false) }

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar(title = "激活账号", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = "激活并进入接单大厅",
                    onClick = {
                        val err = Validators.phoneError(phone)
                            ?: Validators.smsCodeError(code)
                            ?: Validators.passwordError(pwd)
                            ?: Validators.confirmPasswordError(pwd, pwd2)
                        if (err != null) {
                            showToast(context, err)
                            return@GuardButton
                        }
                        loading = true
                        scope.launch {
                            val result = repo.activateAccount(phone, code, pwd)
                            loading = false
                            when (result) {
                                is ApiResult.Success -> onActivated()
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
            GuardAlert(tone = GuardTagTone.Teal) {
                Text("陪护员账号由县站入驻审核通过后开通，不开放自助注册。首次登录请用登记手机号验证并设置登录密码。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = phone,
                onValueChange = {},
                label = "登记手机号",
                enabled = false,
            )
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
            Spacer(Modifier.height(14.dp))
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("激活只代表账号可用；能否接单仍以服务端资质校验为准：健康证、培训、护理员证、保险有一项过期，系统会自动停派单。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(10.dp))
            Text("手机号与县站登记不一致？请联系县站运营 400-000-0000 转 3 核对入驻信息。", fontSize = 11.5.sp, color = c.faint, lineHeight = 17.sp)
        }
    }
}

@Composable
fun CaregiverForgotScreen(
    repo: CaregiverRepository,
    onBack: () -> Unit,
    onDone: () -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val countdown = rememberCountdown()
    var step by rememberSaveable { mutableIntStateOf(0) }
    var phone by rememberSaveable { mutableStateOf("139 0513 8842") }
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
                                if (err != null) showToast(context, err) else step = 1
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
            Text("通过县站登记的手机号验证身份后重置登录密码；重置后原登录状态会失效。", fontSize = 12.5.sp, color = c.muted)
            Spacer(Modifier.height(14.dp))
            GuardAuthSteps(listOf("验证手机号", "设置新密码", "完成"), step)
            Spacer(Modifier.height(16.dp))
            when (step) {
                0 -> {
                    PhoneField(value = phone, onValueChange = { phone = it }, label = "登记手机号")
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
                    GuardAlert(tone = GuardTagTone.Teal) {
                        Text("验证码发送至登记手机号，10 分钟内有效。收不到？检查短信拦截，或联系县站运营 400-000-0000 转 3。", fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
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
                    Text("重置后请用新密码或短信验证码重新登录；如手机号已停用，请联系县站运营核对。", fontSize = 11.5.sp, color = c.faint)
                }
                else -> {
                    Column(Modifier.fillMaxWidth().padding(top = 30.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(Modifier.size(72.dp).clip(CircleShape).background(c.brand), contentAlignment = Alignment.Center) {
                            Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
                        }
                        Spacer(Modifier.height(18.dp))
                        Text("密码已重置", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
                        Spacer(Modifier.height(8.dp))
                        Text("请用新密码重新登录，登录后即可进入接单大厅。", fontSize = 13.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 20.sp)
                        Spacer(Modifier.height(20.dp))
                        GuardButton(text = "去登录", onClick = onDone)
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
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
