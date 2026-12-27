package com.guardcare.caregiver.feature.tasks

import androidx.compose.foundation.Canvas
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
import androidx.compose.material.icons.filled.Send
import androidx.compose.material3.Icon
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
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
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.caregiver.navigation.Routes
import com.guardcare.caregiver.ui.TaskRow
import com.guardcare.caregiver.ui.showToast
import com.guardcare.core.ApiException
import com.guardcare.core.ApiResult
import com.guardcare.core.ErrorCodes
import com.guardcare.core.ErrorMessages
import com.guardcare.core.GuardMoney
import com.guardcare.core.GuardTime
import com.guardcare.data.model.CaregiverTask
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.policy.LocationPolicy
import com.guardcare.data.policy.TaskProgress
import com.guardcare.data.repository.CaregiverRepository
import com.guardcare.designsystem.GuardActionBar
import com.guardcare.designsystem.GuardAlert
import com.guardcare.designsystem.GuardButton
import com.guardcare.designsystem.GuardButtonSize
import com.guardcare.designsystem.GuardButtonVariant
import com.guardcare.designsystem.GuardCard
import com.guardcare.designsystem.GuardChip
import com.guardcare.designsystem.GuardNumberStyle
import com.guardcare.designsystem.GuardPhotoTile
import com.guardcare.designsystem.GuardSheet
import com.guardcare.designsystem.GuardTagTone
import com.guardcare.designsystem.GuardTextField
import com.guardcare.designsystem.GuardTheme
import com.guardcare.designsystem.GuardTopBar
import com.guardcare.designsystem.LabeledFieldLabel
import com.guardcare.designsystem.SectionHeader
import com.guardcare.designsystem.StatusTag
import kotlinx.coroutines.launch

@Composable
fun NavScreen(
    repo: CaregiverRepository,
    taskId: String,
    onBack: () -> Unit,
    onOpenTaskList: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by repo.tasks.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: repo.activeTask()
    var simulatedDistance by rememberSaveable { mutableIntStateOf(-1) }
    var errorDistance by remember { mutableStateOf<Int?>(null) }
    var manualReview by remember { mutableStateOf(false) }

    if (task == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("前往医院并签到", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("没有进行中的任务", color = c.muted)
            }
        }
        return
    }

    val signed = TaskProgress.hasCheckedIn(task)
    val currentDistance = if (simulatedDistance >= 0) simulatedDistance else if (signed) task.checkinDistanceM ?: 42 else task.distanceM
    val inFence = currentDistance <= LocationPolicy.GEOFENCE_LIMIT_M
    val disclosure = LocationPolicy.disclosure(task.status)

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("前往医院并签到", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = if (signed) "已签到 · 进入任务清单" else "到达并签到",
                    onClick = {
                        if (signed) {
                            onOpenTaskList(task.id)
                        } else {
                            scope.launch {
                                when (val r = repo.checkin(task.id, currentDistance)) {
                                    is ApiResult.Success -> {
                                        errorDistance = null
                                        simulatedDistance = -1
                                        showToast(context, "已签到，已通知家属与运营")
                                    }
                                    is ApiResult.Failure -> {
                                        if (r.error.code == ErrorCodes.CHECKIN_OUT_OF_GEOFENCE) {
                                            errorDistance = currentDistance
                                        } else {
                                            showToast(context, ErrorMessages.describe(r.error))
                                        }
                                    }
                                }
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
                .padding(horizontal = 16.dp)
                .padding(bottom = 16.dp),
        ) {
            if (disclosure != null) {
                GuardAlert(tone = GuardTagTone.Teal) {
                    Text(disclosure, fontSize = 12.sp, color = c.brandDeep, lineHeight = 19.sp)
                }
                Spacer(Modifier.height(10.dp))
            }
            RouteMap(distanceM = currentDistance, hospitalName = task.hospitalName, campus = task.campus)
            Spacer(Modifier.height(14.dp))
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.SpaceBetween) {
                Column {
                    Text("距服务地点（${task.campus}大厅）", fontSize = 11.5.sp, color = c.faint)
                    Spacer(Modifier.height(2.dp))
                    Row(verticalAlignment = Alignment.Bottom) {
                        Text("$currentDistance", fontSize = 38.sp, fontWeight = FontWeight.Bold, color = c.ink, style = GuardNumberStyle)
                        Spacer(Modifier.width(3.dp))
                        Text("米", fontSize = 15.sp, color = c.muted, modifier = Modifier.padding(bottom = 6.dp))
                    }
                }
                StatusTag(
                    text = if (inFence) "已进入 500m 围栏" else "超出 500m 围栏",
                    tone = if (inFence) GuardTagTone.Teal else GuardTagTone.Danger,
                    dot = false,
                )
            }
            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 13.dp)) {
                Column {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("服务地点", fontSize = 12.5.sp, color = c.muted)
                        Text("${task.hospitalName} · ${task.campus}", fontSize = 11.5.sp, color = c.muted)
                    }
                    Spacer(Modifier.height(8.dp))
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("签到要求", fontSize = 12.5.sp, color = c.muted)
                        Text("围栏 500m 内 · 状态为「前往」或「已接单」", fontSize = 11.5.sp, color = c.muted)
                    }
                }
            }

            val errDist = errorDistance
            if (errDist != null) {
                Spacer(Modifier.height(12.dp))
                GuardAlert(tone = GuardTagTone.Danger) {
                    Column {
                        Text("签到位置距离服务地点超过 500 米", fontSize = 12.5.sp, fontWeight = FontWeight.ExtraBold, color = c.danger)
                        Spacer(Modifier.height(4.dp))
                        Text("43010 · CHECKIN_OUT_OF_GEOFENCE · 当前距服务地点 $errDist 米，请到院后重试，或申请人工复核。", fontSize = 12.sp, color = c.danger, lineHeight = 19.sp)
                        Spacer(Modifier.height(8.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            GuardButton(
                                text = "重新定位",
                                onClick = {
                                    errorDistance = null
                                    simulatedDistance = 186
                                    manualReview = false
                                },
                                variant = GuardButtonVariant.Ghost,
                                size = GuardButtonSize.Small,
                            )
                            GuardButton(
                                text = "申请人工复核",
                                onClick = {
                                    manualReview = true
                                    showToast(context, "已提交人工复核，值班调度会核对定位与现场照片")
                                },
                                variant = GuardButtonVariant.Soft,
                                size = GuardButtonSize.Small,
                            )
                        }
                    }
                }
            }

            if (manualReview) {
                Spacer(Modifier.height(10.dp))
                GuardAlert(tone = GuardTagTone.Amber) {
                    Text("人工复核已提交：值班调度会核对定位与现场照片，核实前请勿离开服务地点。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
                }
            }

            if (signed) {
                Spacer(Modifier.height(12.dp))
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(c.brandSoft)
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("✓", color = c.brandDark, fontSize = 13.sp, fontWeight = FontWeight.ExtraBold)
                    Spacer(Modifier.width(7.dp))
                    Text(
                        "${GuardTime.formatClock(task.checkinAt ?: 0L)} 已签到 · 距离 ${task.checkinDistanceM ?: 0}m，已通知家属与运营",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.brandDeep,
                    )
                }
            }

            Spacer(Modifier.height(14.dp))
            if (!signed) {
                Text(
                    "定位异常？模拟超出围栏",
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.muted,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable {
                            simulatedDistance = 812
                            errorDistance = null
                        }
                        .padding(vertical = 4.dp),
                )
            }
        }
    }
}

@Composable
private fun RouteMap(distanceM: Int, hospitalName: String, campus: String) {
    val c = GuardTheme.colors
    Box(
        Modifier
            .fillMaxWidth()
            .height(210.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(Color(0xFFE3EAE5))
            .border(1.dp, c.line, RoundedCornerShape(16.dp)),
    ) {
        Canvas(Modifier.fillMaxSize()) {
            val w = size.width
            val h = size.height
            // 街区
            val blocks = listOf(
                Rect(w * 0.04f, h * 0.08f, w * 0.29f, h * 0.34f),
                Rect(w * 0.36f, h * 0.06f, w * 0.58f, h * 0.22f),
                Rect(w * 0.66f, h * 0.07f, w * 0.95f, h * 0.33f),
                Rect(w * 0.05f, h * 0.45f, w * 0.25f, h * 0.66f),
                Rect(w * 0.64f, h * 0.49f, w * 0.81f, h * 0.67f),
                Rect(w * 0.84f, h * 0.49f, w * 0.97f, h * 0.87f),
                Rect(w * 0.05f, h * 0.76f, w * 0.29f, h * 0.94f),
                Rect(w * 0.34f, h * 0.79f, w * 0.54f, h * 0.94f),
            )
            blocks.forEach { drawRoundRect(color = Color(0xFFD4DFD8), topLeft = it.topLeft, size = it.size, cornerRadius = androidx.compose.ui.geometry.CornerRadius(6.dp.toPx())) }
            // 道路
            val road = Color(0xFFF7F9F6)
            drawLine(road, Offset(0f, h * 0.41f), Offset(w, h * 0.41f), strokeWidth = 9.dp.toPx())
            drawLine(road, Offset(w * 0.31f, 0f), Offset(w * 0.31f, h), strokeWidth = 9.dp.toPx())
            drawLine(road, Offset(w * 0.83f, 0f), Offset(w * 0.83f, h), strokeWidth = 9.dp.toPx())
            drawLine(road, Offset(0f, h * 0.71f), Offset(w, h * 0.71f), strokeWidth = 9.dp.toPx())
            drawLine(road, Offset(w * 0.54f, 0f), Offset(w * 0.54f, h), strokeWidth = 9.dp.toPx())
            // 围栏（500m）
            drawCircle(
                color = Color(0xFFE7A53C).copy(alpha = 0.10f),
                radius = w * 0.17f,
                center = Offset(w * 0.79f, h * 0.41f),
            )
            drawCircle(
                color = Color(0xFFE7A53C).copy(alpha = 0.6f),
                radius = w * 0.17f,
                center = Offset(w * 0.79f, h * 0.41f),
                style = Stroke(width = 1.4.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(8f, 7f))),
            )
            // 路线
            val path = Path().apply {
                moveTo(w * 0.11f, h * 0.85f)
                cubicTo(w * 0.20f, h * 0.80f, w * 0.25f, h * 0.62f, w * 0.31f, h * 0.61f)
                cubicTo(w * 0.40f, h * 0.58f, w * 0.44f, h * 0.45f, w * 0.54f, h * 0.44f)
                cubicTo(w * 0.65f, h * 0.43f, w * 0.72f, h * 0.41f, w * 0.77f, h * 0.41f)
            }
            drawPath(path, color = c.brand, style = Stroke(width = 3.dp.toPx(), cap = StrokeCap.Round, pathEffect = PathEffect.dashPathEffect(floatArrayOf(2f, 10f))))
            // 起点与终点
            drawCircle(Color.White, radius = 8.dp.toPx(), center = Offset(w * 0.11f, h * 0.85f))
            drawCircle(c.brand, radius = 6.dp.toPx(), center = Offset(w * 0.11f, h * 0.85f))
            drawCircle(c.ink, radius = 9.dp.toPx(), center = Offset(w * 0.79f, h * 0.41f))
            drawCircle(c.amber, radius = 3.5.dp.toPx(), center = Offset(w * 0.79f, h * 0.41f))
        }
        Row(
            Modifier
                .align(Alignment.TopStart)
                .padding(12.dp)
                .clip(RoundedCornerShape(8.dp))
                .background(Color.White.copy(alpha = 0.92f))
                .padding(horizontal = 9.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Default.Send, contentDescription = null, tint = c.brand, modifier = Modifier.size(13.dp))
            Spacer(Modifier.width(5.dp))
            Text(
                if (distanceM <= LocationPolicy.GEOFENCE_LIMIT_M) "步行 3 分钟 · ${distanceM}m" else "距围栏还差 ${distanceM - LocationPolicy.GEOFENCE_LIMIT_M}m",
                fontSize = 11.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.ink,
            )
        }
        Column(Modifier.align(Alignment.BottomStart).padding(12.dp)) {
            Text(hospitalName, fontSize = 11.sp, fontWeight = FontWeight.Bold, color = Color(0xFF566860))
            // 县域没有服务端字段可用（任务卡片只给 hospitalName/campus/addressLine），不再拼演示县名。
            Text(campus.ifBlank { "院区未记录" }, fontSize = 9.5.sp, color = Color(0xFF6C7C76))
        }
    }
}

@Composable
fun TaskListScreen(
    repo: CaregiverRepository,
    taskId: String,
    onBack: () -> Unit,
    onOpenHandover: (String) -> Unit,
    onOpenIncident: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by repo.tasks.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: repo.activeTask()
    var note by remember(task?.id) { mutableStateOf(task?.note ?: "") }
    var savingNote by remember { mutableStateOf(false) }
    var showCamera by remember { mutableStateOf(false) }

    if (task == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("服务任务清单", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("没有进行中的任务", color = c.muted)
            }
        }
        return
    }

    Scaffold(
        containerColor = c.canvas,
        topBar = {
            GuardTopBar(
                title = "服务任务清单",
                onBack = onBack,
                trailing = {
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .background(c.dangerSoft)
                            .clickable { onOpenIncident(task.id) }
                            .padding(horizontal = 10.dp, vertical = 6.dp),
                    ) {
                        Text("SOS", color = c.danger, fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
                    }
                },
            )
        },
        bottomBar = {
            GuardActionBar {
                GuardButton(text = "异常", onClick = { onOpenIncident(task.id) }, variant = GuardButtonVariant.Ghost)
                GuardButton(text = "提交交接单", onClick = { onOpenHandover(task.id) }, modifier = Modifier.weight(1f))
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
            Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text("${task.skuName} · ${task.patientName} · ${task.hospitalName}", fontSize = 12.5.sp, color = c.muted)
                StatusTag(text = "已完成 ${task.doneCount} / ${task.totalCount}", tone = GuardTagTone.Amber, dot = false)
            }
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    task.tasks.forEachIndexed { index, item ->
                        TaskRow(
                            title = item.title,
                            hint = item.hint,
                            done = item.done,
                            timeLabel = item.doneAtLabel ?: "待办",
                            showDivider = index < task.tasks.lastIndex,
                            onClick = {
                                if (task.status != OrderStatus.IN_SERVICE) {
                                    showToast(context, "服务开始后才能更新任务清单")
                                } else {
                                    scope.launch {
                                        when (val r = repo.toggleTaskItem(task.id, item.id)) {
                                            is ApiResult.Success -> Unit
                                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                        }
                                    }
                                }
                            },
                        )
                    }
                }
            }

            SectionHeader(title = "服务记录照片", trailing = "带时间水印 · 私有存储")
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                task.photos.chunked(3).forEach { row ->
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        row.forEachIndexed { index, photo ->
                            GuardPhotoTile(
                                timeLabel = photo.timeLabel,
                                label = photo.label,
                                alt = index % 2 == 1,
                                modifier = Modifier.weight(1f).height(104.dp),
                            )
                        }
                        repeat(3 - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Box(
                        Modifier
                            .weight(1f)
                            .height(96.dp)
                            .clip(RoundedCornerShape(11.dp))
                            .background(c.surfaceAlt)
                            .border(1.5.dp, c.lineStrong, RoundedCornerShape(11.dp))
                            .clickable { showCamera = true },
                        contentAlignment = Alignment.Center,
                    ) {
                        Text("＋ 拍照记录", fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold, color = c.muted)
                    }
                    repeat(2) { Spacer(Modifier.weight(1f)) }
                }
            }

            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = note,
                onValueChange = { note = it },
                label = "服务备注（会写进交接单）",
                placeholder = "记录患者状态、沟通方式与注意事项",
                singleLine = false,
                minLines = 3,
            )
            Spacer(Modifier.height(8.dp))
            GuardButton(
                text = "保存服务备注",
                onClick = {
                    if (savingNote) return@GuardButton
                    savingNote = true
                    scope.launch {
                        val r = repo.updateTaskNote(task.id, note)
                        savingNote = false
                        when (r) {
                            is ApiResult.Success -> showToast(context, "服务备注已保存")
                            is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                        }
                    }
                },
                modifier = Modifier.fillMaxWidth(),
                variant = GuardButtonVariant.Ghost,
                size = GuardButtonSize.Small,
                loading = savingNote,
            )
            Spacer(Modifier.height(8.dp))
        }
    }

    if (showCamera) {
        GuardSheet({ showCamera = false }) {
            Text("拍照记录", fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(4.dp))
            Text("演示模式：照片带时间水印，正式版只经预签名 URL 上传私有桶", fontSize = 11.5.sp, color = c.faint)
            Spacer(Modifier.height(12.dp))
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(280.dp)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Color(0xFF1B2B27)),
            ) {
                Text(
                    "水印：${GuardTime.formatDateTime(System.currentTimeMillis())} · ${task.hospitalName}",
                    fontSize = 11.sp,
                    color = Color.White.copy(alpha = 0.85f),
                    modifier = Modifier.align(Alignment.BottomStart).padding(12.dp),
                )
            }
            Spacer(Modifier.height(14.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                Box(
                    Modifier
                        .size(62.dp)
                        .clip(CircleShape)
                        .background(c.brandSoft)
                        .border(3.dp, c.brand, CircleShape)
                        .clickable {
                            scope.launch {
                                when (val r = repo.addPhoto(task.id, "服务记录")) {
                                    is ApiResult.Success -> {
                                        showCamera = false
                                        showToast(context, "已添加带水印照片")
                                    }
                                    is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
                                }
                            }
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    Text("拍摄", fontSize = 12.sp, fontWeight = FontWeight.ExtraBold, color = c.brandDark)
                }
            }
        }
    }
}

@Composable
fun CaregiverHandoverScreen(
    repo: CaregiverRepository,
    taskId: String,
    onBack: () -> Unit,
    onSubmitted: (String) -> Unit,
) {
    val c = GuardTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val tasks by repo.tasks.collectAsState()
    val profile by repo.profile.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: repo.activeTask()
    var note by remember(task?.id) { mutableStateOf(task?.handoverNote?.ifBlank { task.note } ?: "") }
    var notifyWay by rememberSaveable { mutableStateOf("已电话汇报") }
    var loading by remember { mutableStateOf(false) }
    val notifyOptions = listOf("已电话汇报", "已微信告知", "待家属线上查看")

    if (task == null) {
        Scaffold(containerColor = c.canvas, topBar = { GuardTopBar("提交交接单", onBack = onBack) }) { padding ->
            Column(Modifier.padding(padding).fillMaxSize().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Text("没有进行中的任务", color = c.muted)
            }
        }
        return
    }

    val startAt = task.checkinAt ?: task.scheduledStartAt
    val served = GuardTime.durationLabel(startAt, System.currentTimeMillis())

    Scaffold(
        containerColor = c.canvas,
        topBar = { GuardTopBar("提交交接单", onBack = onBack) },
        bottomBar = {
            GuardActionBar {
                GuardButton(
                    text = if (task.handoverSubmitted) "交接单已提交" else "提交交接单",
                    onClick = {
                        if (task.handoverSubmitted) {
                            onSubmitted(task.id)
                            return@GuardButton
                        }
                        if (note.trim().length < 5) {
                            showToast(context, "请填写给家属的交接说明")
                            return@GuardButton
                        }
                        loading = true
                        scope.launch {
                            val r = repo.submitHandover(task.id, note, notifyWay)
                            loading = false
                            when (r) {
                                is ApiResult.Success -> onSubmitted(task.id)
                                is ApiResult.Failure -> showToast(context, ErrorMessages.describe(r.error))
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
            GuardAlert(tone = GuardTagTone.Amber) {
                Text("服务开始 ${GuardTime.formatClock(startAt)} · 已服务 $served。提交后家属会收到交接单，24 小时内确认。", fontSize = 12.sp, color = c.amberInk, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(12.dp))
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                Column {
                    TaskRow("服务信息核对", "${task.patientName} · ${task.patientLine} · ${task.familyLine}", true, "")
                    TaskRow("完成任务 ${task.doneCount} / ${task.totalCount} 项", "未完成项会自动标出原因", true, "", showDivider = true)
                    TaskRow("服务记录照片 ${task.photos.size} 张", "均带时间、地点水印", true, "", showDivider = false)
                }
            }
            Spacer(Modifier.height(14.dp))
            GuardTextField(
                value = note,
                onValueChange = { note = it },
                label = "给家属的交接说明",
                placeholder = "写清完成事项、患者状态与下次注意事项",
                singleLine = false,
                minLines = 4,
            )
            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("家属知晓方式")
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                notifyOptions.forEach { option ->
                    GuardChip(text = option, selected = notifyWay == option, onClick = { notifyWay = option })
                }
            }
            Spacer(Modifier.height(14.dp))
            LabeledFieldLabel("陪护员签名", trailing = "与入驻档案一致")
            GuardCard(contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 14.dp, vertical = 10.dp)) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text(
                        profile?.name?.takeIf { it.isNotBlank() } ?: "档案姓名未读取",
                        fontSize = 25.sp,
                        fontFamily = FontFamily.Serif,
                        fontWeight = FontWeight.SemiBold,
                        color = c.ink,
                        modifier = Modifier.rotate(-2f),
                    )
                    Text(
                        "${GuardTime.formatDateTime(System.currentTimeMillis())}\n${task.hospitalName}",
                        fontSize = 11.5.sp,
                        color = c.faint,
                        textAlign = TextAlign.End,
                        lineHeight = 17.sp,
                    )
                }
            }
            Spacer(Modifier.height(12.dp))
            GuardAlert(tone = GuardTagTone.Info) {
                Text("提交后进入 待结算（ACCRUED）：T+7 后可结算。家属确认前如有投诉或事故，这笔应得会冻结，核实后再处理。", fontSize = 12.sp, color = c.info, lineHeight = 19.sp)
            }
            Spacer(Modifier.height(12.dp))
        }
    }
}

@Composable
fun SubmittedScreen(
    repo: CaregiverRepository,
    taskId: String,
    onOpenEarnings: () -> Unit,
    onOpenHall: () -> Unit,
) {
    val c = GuardTheme.colors
    val tasks by repo.tasks.collectAsState()
    val task = tasks.firstOrNull { it.id == taskId } ?: tasks.firstOrNull { it.handoverSubmitted && !it.history }
    Scaffold(containerColor = c.canvas) { padding ->
        Column(
            Modifier.padding(padding).fillMaxSize().padding(horizontal = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Box(Modifier.size(72.dp).clip(CircleShape).background(c.brand), contentAlignment = Alignment.Center) {
                Text("✓", color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.ExtraBold)
            }
            Spacer(Modifier.height(18.dp))
            Text("交接单已提交", fontSize = 21.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            Spacer(Modifier.height(8.dp))
            Text(
                "家属已收到通知，24 小时内确认。\n本单到手 ${GuardMoney.yuan(task?.payCents ?: 0L)}，完成满 7 天后进入周结算。",
                fontSize = 13.sp,
                color = c.muted,
                textAlign = TextAlign.Center,
                lineHeight = 21.sp,
            )
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                GuardButton(text = "看收益", onClick = onOpenEarnings, variant = GuardButtonVariant.Ghost)
                GuardButton(text = "返回接单大厅", onClick = onOpenHall)
            }
        }
    }
}
