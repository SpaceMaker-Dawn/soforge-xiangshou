package com.guardcare.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

enum class GuardButtonVariant { Primary, Ghost, Soft, Danger, Amber }
enum class GuardButtonSize { Small, Medium, Large }
enum class GuardTagTone { Teal, Amber, Danger, Info, Plain, Outline }

@Composable
fun GuardButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    variant: GuardButtonVariant = GuardButtonVariant.Primary,
    size: GuardButtonSize = GuardButtonSize.Medium,
    enabled: Boolean = true,
    loading: Boolean = false,
    leadingIcon: ImageVector? = null,
) {
    val c = GuardTheme.colors
    val container = when (variant) {
        GuardButtonVariant.Primary -> c.brand
        GuardButtonVariant.Ghost -> Color.Transparent
        GuardButtonVariant.Soft -> c.brandSoft
        GuardButtonVariant.Danger -> c.danger
        GuardButtonVariant.Amber -> c.amber
    }
    val contentColor = when (variant) {
        GuardButtonVariant.Primary, GuardButtonVariant.Danger -> Color.White
        GuardButtonVariant.Ghost -> c.ink
        GuardButtonVariant.Soft -> c.brandDark
        GuardButtonVariant.Amber -> c.ink
    }
    val height = when (size) {
        GuardButtonSize.Small -> 34.dp
        GuardButtonSize.Medium -> 44.dp
        GuardButtonSize.Large -> 50.dp
    }
    val horizontal = when (size) {
        GuardButtonSize.Small -> 12.dp
        GuardButtonSize.Medium -> 16.dp
        GuardButtonSize.Large -> 20.dp
    }
    val shape = RoundedCornerShape(if (size == GuardButtonSize.Small) 10.dp else 12.dp)
    val effectiveContentColor = if (!enabled) c.faint else contentColor
    Button(
        onClick = onClick,
        modifier = modifier.height(height),
        enabled = enabled && !loading,
        shape = shape,
        contentPadding = PaddingValues(horizontal = horizontal, vertical = 0.dp),
        colors = ButtonDefaults.buttonColors(
            containerColor = container,
            contentColor = contentColor,
            disabledContainerColor = if (variant == GuardButtonVariant.Ghost) Color.Transparent else c.line,
            disabledContentColor = c.faint,
        ),
        border = if (variant == GuardButtonVariant.Ghost) BorderStroke(1.dp, c.lineStrong) else null,
    ) {
        if (loading) {
            CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                strokeWidth = 2.dp,
                color = effectiveContentColor,
            )
            Spacer(Modifier.width(8.dp))
        } else if (leadingIcon != null) {
            Icon(leadingIcon, contentDescription = null, tint = effectiveContentColor, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = text,
            color = effectiveContentColor,
            fontSize = when (size) {
                GuardButtonSize.Small -> 12.5.sp
                GuardButtonSize.Medium -> 14.sp
                GuardButtonSize.Large -> 15.5.sp
            },
            fontWeight = FontWeight.Bold,
            maxLines = 1,
        )
    }
}

@Composable
fun GuardCard(
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    containerColor: Color = GuardTheme.colors.surface,
    contentPadding: PaddingValues = PaddingValues(16.dp),
    content: @Composable () -> Unit,
) {
    val c = GuardTheme.colors
    val shape = RoundedCornerShape(16.dp)
    val base = modifier
        .clip(shape)
        .background(containerColor)
        .border(1.dp, c.line, shape)
        .let { if (onClick != null) it.clickable { onClick() } else it }
    Box(base.padding(contentPadding)) {
        content()
    }
}

@Composable
fun StatusTag(
    text: String,
    modifier: Modifier = Modifier,
    tone: GuardTagTone = GuardTagTone.Teal,
    dot: Boolean = true,
) {
    val c = GuardTheme.colors
    val bg = when (tone) {
        GuardTagTone.Teal -> c.brandSoft
        GuardTagTone.Amber -> c.amberSoft
        GuardTagTone.Danger -> c.dangerSoft
        GuardTagTone.Info -> c.infoSoft
        GuardTagTone.Plain -> c.surfaceAlt
        GuardTagTone.Outline -> Color.Transparent
    }
    val fg = when (tone) {
        GuardTagTone.Teal -> c.brandDark
        GuardTagTone.Amber -> c.amberInk
        GuardTagTone.Danger -> c.danger
        GuardTagTone.Info -> c.info
        GuardTagTone.Plain -> c.muted
        GuardTagTone.Outline -> c.muted
    }
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(50))
            .background(bg)
            .border(1.dp, if (tone == GuardTagTone.Outline) c.line else bg, RoundedCornerShape(50))
            .padding(horizontal = 9.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (dot) {
            val dotColor = when (tone) {
                GuardTagTone.Teal -> c.brand
                GuardTagTone.Amber -> c.amber
                GuardTagTone.Danger -> c.danger
                GuardTagTone.Info -> c.info
                else -> fg
            }
            Box(
                Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(dotColor),
            )
            Spacer(Modifier.width(5.dp))
        }
        Text(text, color = fg, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
    }
}

@Composable
fun GuardAlert(
    modifier: Modifier = Modifier,
    tone: GuardTagTone = GuardTagTone.Info,
    content: @Composable () -> Unit,
) {
    val c = GuardTheme.colors
    val bg = when (tone) {
        GuardTagTone.Teal -> c.brandSoft
        GuardTagTone.Amber -> c.amberSoft
        GuardTagTone.Danger -> c.dangerSoft
        GuardTagTone.Info -> c.infoSoft
        GuardTagTone.Plain -> c.surfaceAlt
        GuardTagTone.Outline -> c.surfaceAlt
    }
    val fg = when (tone) {
        GuardTagTone.Teal -> c.brandDark
        GuardTagTone.Amber -> c.amberInk
        GuardTagTone.Danger -> c.danger
        GuardTagTone.Info -> c.info
        GuardTagTone.Plain -> c.muted
        GuardTagTone.Outline -> c.muted
    }
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = bg,
    ) {
        Box(Modifier.padding(horizontal = 13.dp, vertical = 11.dp)) {
            androidx.compose.runtime.CompositionLocalProvider(
                androidx.compose.material3.LocalContentColor provides fg,
            ) {
                content()
            }
        }
    }
}

@Composable
fun SectionHeader(
    title: String,
    modifier: Modifier = Modifier,
    trailing: String? = null,
    actionText: String? = null,
    onAction: (() -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 6.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(title, fontSize = 15.sp, fontWeight = FontWeight.ExtraBold, color = c.ink, modifier = Modifier.weight(1f))
        if (trailing != null) {
            Text(trailing, fontSize = 11.5.sp, color = c.faint)
        }
        if (actionText != null && onAction != null) {
            Text(
                actionText,
                fontSize = 12.sp,
                fontWeight = FontWeight.Bold,
                color = c.brand,
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable { onAction() }
                    .padding(horizontal = 6.dp, vertical = 3.dp),
            )
        }
    }
}

@Composable
fun GuardTopBar(
    title: String,
    modifier: Modifier = Modifier,
    onBack: (() -> Unit)? = null,
    trailing: (@Composable () -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(54.dp)
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (onBack != null) {
            IconButton(onClick = onBack, modifier = Modifier.size(40.dp)) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.ink, modifier = Modifier.size(21.dp))
            }
        } else {
            Spacer(Modifier.width(8.dp))
        }
        Text(
            title,
            fontSize = 17.sp,
            fontWeight = FontWeight.ExtraBold,
            color = c.ink,
            modifier = Modifier.weight(1f),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (trailing != null) {
            trailing()
            Spacer(Modifier.width(8.dp))
        }
    }
}

@Composable
fun GuardChip(
    text: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = GuardTheme.colors
    val bg = if (selected) c.ink else c.surface
    val border = if (selected) c.ink else c.line
    val fg = if (selected) Color.White else c.muted
    Box(
        modifier = modifier
            .clip(RoundedCornerShape(50))
            .background(bg)
            .border(1.dp, border, RoundedCornerShape(50))
            .clickable { onClick() }
            .padding(horizontal = 13.dp, vertical = 7.dp),
    ) {
        Text(text, color = fg, fontSize = 12.5.sp, fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
    }
}

@Composable
fun GuardSegmented(
    options: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(11.dp))
            .background(c.wall2)
            .padding(3.dp),
    ) {
        options.forEachIndexed { index, label ->
            val selected = index == selectedIndex
            Box(
                modifier = Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(8.dp))
                    .background(if (selected) c.surface else Color.Transparent)
                    .clickable { onSelect(index) }
                    .padding(vertical = 8.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    label,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = if (selected) c.ink else c.muted,
                )
            }
        }
    }
}

@Composable
fun GuardTextField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    label: String? = null,
    placeholder: String = "",
    singleLine: Boolean = true,
    minLines: Int = 1,
    keyboardType: KeyboardType = KeyboardType.Text,
    isPassword: Boolean = false,
    prefix: String? = null,
    suffix: (@Composable () -> Unit)? = null,
    enabled: Boolean = true,
    errorText: String? = null,
) {
    val c = GuardTheme.colors
    Column(modifier) {
        if (label != null) {
            Text(label, fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted, modifier = Modifier.padding(bottom = 6.dp))
        }
        OutlinedTextField(
            value = value,
            onValueChange = onValueChange,
            modifier = Modifier.fillMaxWidth(),
            enabled = enabled,
            singleLine = singleLine,
            minLines = minLines,
            placeholder = { if (placeholder.isNotEmpty()) Text(placeholder, color = c.faint, fontSize = 14.sp) },
            prefix = prefix?.let { { Text(it, color = c.ink, fontWeight = FontWeight.Bold) } },
            suffix = suffix,
            isError = errorText != null,
            visualTransformation = if (isPassword) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(keyboardType = if (isPassword) KeyboardType.Password else keyboardType),
            shape = RoundedCornerShape(12.dp),
            textStyle = androidx.compose.ui.text.TextStyle(fontSize = 14.5.sp, color = c.ink),
            colors = OutlinedTextFieldDefaults.colors(
                focusedBorderColor = c.brand,
                unfocusedBorderColor = c.line,
                focusedContainerColor = c.surface,
                unfocusedContainerColor = c.surface,
                disabledContainerColor = c.surfaceAlt,
                disabledBorderColor = c.line,
                cursorColor = c.brand,
            ),
        )
        if (errorText != null) {
            Text(errorText, color = c.danger, fontSize = 11.5.sp, modifier = Modifier.padding(top = 4.dp))
        }
    }
}

@Composable
fun GuardCheckRow(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .clickable { onCheckedChange(!checked) }
            .padding(vertical = 6.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            modifier = Modifier
                .padding(top = 2.dp)
                .size(19.dp)
                .clip(RoundedCornerShape(5.dp))
                .background(if (checked) c.brand else c.surface)
                .border(1.5.dp, if (checked) c.brand else c.faint, RoundedCornerShape(5.dp)),
            contentAlignment = Alignment.Center,
        ) {
            if (checked) {
                Icon(Icons.Default.Check, contentDescription = null, tint = Color.White, modifier = Modifier.size(13.dp))
            }
        }
        Spacer(Modifier.width(9.dp))
        Column(Modifier.weight(1f)) { content() }
    }
}

@Composable
fun StatTile(
    label: String,
    value: String,
    modifier: Modifier = Modifier,
    unit: String? = null,
) {
    val c = GuardTheme.colors
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(12.dp))
            .background(c.surfaceAlt)
            .border(1.dp, c.line, RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
    ) {
        Text(label, fontSize = 11.sp, color = c.faint)
        Spacer(Modifier.height(3.dp))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(value, fontSize = 19.sp, fontWeight = FontWeight.ExtraBold, color = c.ink)
            if (unit != null) {
                Spacer(Modifier.width(2.dp))
                Text(unit, fontSize = 11.sp, color = c.muted, modifier = Modifier.padding(bottom = 2.dp))
            }
        }
    }
}

data class GuardTab(val route: String, val label: String, val icon: ImageVector, val badge: Boolean = false)

@Composable
fun GuardBottomBar(
    tabs: List<GuardTab>,
    currentRoute: String,
    onSelect: (String) -> Unit,
) {
    val c = GuardTheme.colors
    NavigationBar(containerColor = c.surface, tonalElevation = 0.dp) {
        tabs.forEach { tab ->
            val selected = tab.route == currentRoute
            NavigationBarItem(
                selected = selected,
                onClick = { onSelect(tab.route) },
                icon = {
                    Box {
                        Icon(tab.icon, contentDescription = tab.label, modifier = Modifier.size(21.dp))
                        if (tab.badge) {
                            Box(
                                Modifier
                                    .align(Alignment.TopEnd)
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(c.amber)
                                    .border(1.dp, c.surface, CircleShape),
                            )
                        }
                    }
                },
                label = { Text(tab.label, fontSize = 11.sp, fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium) },
                colors = NavigationBarItemDefaults.colors(
                    selectedIconColor = c.brand,
                    selectedTextColor = c.brand,
                    indicatorColor = Color.Transparent,
                    unselectedIconColor = c.faint,
                    unselectedTextColor = c.faint,
                ),
            )
        }
    }
}

@Composable
fun DutyBar(
    liveLabel: String,
    orderNo: String,
    title: String,
    time: String,
    meta: String,
    foot: String,
    modifier: Modifier = Modifier,
    actionText: String? = null,
    onAction: (() -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(c.ink)
            .padding(horizontal = 16.dp, vertical = 14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(c.amber),
            )
            Spacer(Modifier.width(6.dp))
            Text(liveLabel, color = c.amber, fontSize = 11.5.sp, fontWeight = FontWeight.Bold, letterSpacing = 0.6.sp)
            Spacer(Modifier.weight(1f))
            Text(orderNo, color = c.onDarkMuted, fontSize = 11.5.sp, style = GuardNumberStyle)
        }
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(title, color = c.onDark, fontSize = 19.sp, fontWeight = FontWeight.ExtraBold, modifier = Modifier.weight(1f), lineHeight = 25.sp)
            Spacer(Modifier.width(8.dp))
            Text(time, color = c.onDark, fontSize = 30.sp, style = GuardNumberStyle)
        }
        Spacer(Modifier.height(8.dp))
        Text(meta, color = Color(0xFFC5D5CF), fontSize = 12.sp)
        Spacer(Modifier.height(10.dp))
        Box(Modifier.fillMaxWidth().height(1.dp).background(Color.White.copy(alpha = 0.13f)))
        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(foot, color = Color(0xFFB9CCC5), fontSize = 11.5.sp, modifier = Modifier.weight(1f), lineHeight = 17.sp)
            if (actionText != null && onAction != null) {
                Spacer(Modifier.width(8.dp))
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(9.dp))
                        .background(c.amber)
                        .clickable { onAction() }
                        .padding(horizontal = 12.dp, vertical = 7.dp),
                ) {
                    Text(actionText, color = Color(0xFF2B1D05), fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
                }
            }
        }
    }
}

enum class TimelineState { Done, Current, Todo }

@Composable
fun GuardTimelineItem(
    time: String,
    title: String,
    desc: String,
    state: TimelineState = TimelineState.Done,
    isLast: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val c = GuardTheme.colors
    val dotColor = when (state) {
        TimelineState.Done -> c.brand
        TimelineState.Current -> c.amber
        TimelineState.Todo -> c.line
    }
    val titleColor = if (state == TimelineState.Todo) c.faint else c.ink
    Row(modifier = modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Text(time, fontSize = 11.5.sp, style = GuardNumberStyle, color = if (state == TimelineState.Current) c.amberInk else c.muted, modifier = Modifier.width(46.dp).padding(top = 2.dp))
        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.width(18.dp)) {
            Box(
                Modifier
                    .padding(top = 4.dp)
                    .size(9.dp)
                    .clip(CircleShape)
                    .background(if (state == TimelineState.Todo) c.surface else dotColor)
                    .border(1.5.dp, dotColor, CircleShape),
            )
            if (!isLast) {
                Box(
                    Modifier
                        .width(1.5.dp)
                        .height(44.dp)
                        .background(c.line),
                )
            }
        }
        Column(Modifier.weight(1f).padding(bottom = if (isLast) 2.dp else 10.dp)) {
            Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = titleColor)
            Spacer(Modifier.height(2.dp))
            Text(desc, fontSize = 11.5.sp, color = c.muted, lineHeight = 17.sp)
        }
    }
}

@Composable
fun GuardLoadingState(text: String = "加载中…", modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    Column(
        modifier = modifier.fillMaxWidth().padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        CircularProgressIndicator(color = c.brand, strokeWidth = 2.5.dp, modifier = Modifier.size(28.dp))
        Spacer(Modifier.height(10.dp))
        Text(text, color = c.muted, fontSize = 12.5.sp)
    }
}

@Composable
fun GuardEmptyState(
    title: String,
    description: String = "",
    modifier: Modifier = Modifier,
    actionText: String? = null,
    onAction: (() -> Unit)? = null,
) {
    val c = GuardTheme.colors
    Column(
        modifier = modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .size(52.dp)
                .clip(CircleShape)
                .background(c.brandSoft),
            contentAlignment = Alignment.Center,
        ) {
            Text("守", color = c.brand, fontSize = 20.sp, fontWeight = FontWeight.ExtraBold)
        }
        Spacer(Modifier.height(12.dp))
        Text(title, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.ink, textAlign = TextAlign.Center)
        if (description.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(description, fontSize = 12.sp, color = c.muted, textAlign = TextAlign.Center, lineHeight = 18.sp)
        }
        if (actionText != null && onAction != null) {
            Spacer(Modifier.height(14.dp))
            GuardButton(text = actionText, onClick = onAction, variant = GuardButtonVariant.Ghost, size = GuardButtonSize.Small)
        }
    }
}

@Composable
fun GuardErrorState(
    message: String,
    modifier: Modifier = Modifier,
    onRetry: (() -> Unit)? = null,
) {
    GuardEmptyState(
        title = "出了点问题",
        description = message,
        modifier = modifier,
        actionText = if (onRetry != null) "重试" else null,
        onAction = onRetry,
    )
}

/** 记录照片占位：演示模式不真正取景，只展示带时间/地点水印的占位卡片。 */
@Composable
fun GuardPhotoTile(
    timeLabel: String,
    label: String,
    modifier: Modifier = Modifier,
    alt: Boolean = false,
) {
    val c = GuardTheme.colors
    val brush = if (alt) {
        Brush.linearGradient(listOf(Color(0xFFDCE6E0), Color(0xFFC9D8D0)))
    } else {
        Brush.linearGradient(listOf(Color(0xFFE6EEE9), Color(0xFFD3E0D9)))
    }
    Box(
        modifier = modifier
            .clip(RoundedCornerShape(10.dp))
            .background(brush)
            .border(1.dp, c.line, RoundedCornerShape(10.dp)),
    ) {
        Text(
            "$timeLabel $label",
            fontSize = 10.sp,
            color = c.brandDark,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier
                .align(Alignment.BottomStart)
                .padding(6.dp)
                .clip(RoundedCornerShape(6.dp))
                .background(Color.White.copy(alpha = 0.82f))
                .padding(horizontal = 5.dp, vertical = 2.dp),
        )
    }
}

@Composable
fun GuardBulletList(items: List<String>, modifier: Modifier = Modifier, bulletColor: Color = GuardTheme.colors.brand) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items.forEach { item ->
            Row(verticalAlignment = Alignment.Top) {
                Box(
                    Modifier
                        .padding(top = 7.dp)
                        .size(5.dp)
                        .clip(CircleShape)
                        .background(bulletColor),
                )
                Spacer(Modifier.width(8.dp))
                Text(item, fontSize = 12.5.sp, color = GuardTheme.colors.muted, lineHeight = 19.sp, modifier = Modifier.weight(1f))
            }
        }
    }
}

/** 底部固定操作条：白底 + 顶部细线，对应设计稿 .actionbar。 */
@Composable
fun GuardActionBar(
    modifier: Modifier = Modifier,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    val c = GuardTheme.colors
    Surface(color = c.surface, tonalElevation = 0.dp) {
        Column(modifier.fillMaxWidth()) {
            Box(Modifier.fillMaxWidth().height(1.dp).background(c.line))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                content = content,
            )
        }
    }
}

/** 深墨导视牌：左侧琥珀竖条，用于区块标签。 */
@Composable
fun GuardPlate(text: String, modifier: Modifier = Modifier, small: String? = null) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(4.dp))
            .background(c.ink)
            .padding(start = 8.dp, end = 11.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(4.dp).height(14.dp).clip(RoundedCornerShape(1.dp)).background(c.amber))
        Spacer(Modifier.width(7.dp))
        Text(text, color = Color(0xFFF2F6F3), fontSize = 12.sp, fontWeight = FontWeight.Bold, letterSpacing = 0.4.sp)
        if (small != null) {
            Spacer(Modifier.width(6.dp))
            Text(small, color = Color(0xFFA9BFB7), fontSize = 11.sp, fontWeight = FontWeight.Normal)
        }
    }
}

/** 单选圆点：选项卡片左侧，对应设计稿 .radio-dot。 */
@Composable
fun GuardRadioDot(selected: Boolean, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    Box(
        modifier = modifier
            .size(18.dp)
            .clip(CircleShape)
            .background(c.surface)
            .border(1.5.dp, if (selected) c.brand else c.lineStrong, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        if (selected) {
            Box(Modifier.size(9.dp).clip(CircleShape).background(c.brand))
        }
    }
}

/** 单选选项卡：设计稿 .option（选中松绿淡底 + 松绿描边）。 */
@Composable
fun GuardOptionCard(
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    val c = GuardTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(if (selected) c.brandSoft else c.surface)
            .border(if (selected) 1.5.dp else 1.dp, if (selected) c.brand else c.line, RoundedCornerShape(14.dp))
            .clickable { onClick() }
            .padding(horizontal = 13.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(11.dp),
        content = content,
    )
}

/** 密码强度条：3 段，对应设计稿 .strength。 */
@Composable
fun GuardStrengthBar(level: Int, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    val activeColor = when {
        level >= 3 -> c.brand
        level == 2 -> c.amber
        else -> c.danger
    }
    Row(modifier = modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        repeat(3) { index ->
            Box(
                Modifier
                    .weight(1f)
                    .height(4.dp)
                    .clip(RoundedCornerShape(4.dp))
                    .background(if (index < level) activeColor else c.line),
            )
        }
    }
}

/** 认证步骤条：验证手机号 → 设置新密码 → 完成。 */
@Composable
fun GuardAuthSteps(steps: List<String>, currentIndex: Int, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    Row(modifier = modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        steps.forEachIndexed { index, label ->
            val bg = when {
                index < currentIndex -> c.brand
                index == currentIndex -> c.brandSoft
                else -> c.surfaceAlt
            }
            val fg = when {
                index < currentIndex -> Color.White
                index == currentIndex -> c.brandDeep
                else -> c.faint
            }
            Box(
                modifier = Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(6.dp))
                    .background(bg)
                    .border(1.dp, if (index <= currentIndex) c.brandSoft else c.line, RoundedCornerShape(6.dp))
                    .padding(vertical = 6.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(label, color = fg, fontSize = 10.5.sp, fontWeight = FontWeight.Bold, maxLines = 1)
            }
        }
    }
}

/** 星级评分：1–5 星，点击选择。 */
@Composable
fun GuardStarRow(
    stars: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
    size: Int = 34,
) {
    val c = GuardTheme.colors
    Row(modifier = modifier, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        (1..5).forEach { index ->
            Text(
                text = if (index <= stars) "★" else "☆",
                fontSize = size.sp,
                color = if (index <= stars) c.amber else c.lineStrong,
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable { onSelect(index) }
                    .padding(2.dp),
            )
        }
    }
}

/** 值班状态开关：对齐设计稿 .switch（松绿开启 / 灰线关闭）。 */
@Composable
fun GuardSwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = GuardTheme.colors
    Box(
        modifier = modifier
            .size(width = 46.dp, height = 27.dp)
            .clip(CircleShape)
            .background(if (checked) c.brand else c.lineStrong)
            .clickable { onCheckedChange(!checked) }
            .padding(3.dp),
        contentAlignment = if (checked) Alignment.CenterEnd else Alignment.CenterStart,
    ) {
        Box(
            Modifier
                .size(21.dp)
                .clip(CircleShape)
                .background(Color.White),
        )
    }
}
