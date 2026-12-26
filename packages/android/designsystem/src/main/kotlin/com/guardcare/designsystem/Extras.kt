package com.guardcare.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.guardcare.core.GuardMoney

@Composable
fun LabeledFieldLabel(label: String, trailing: String? = null, modifier: Modifier = Modifier) {
    val c = GuardTheme.colors
    Row(modifier = modifier.fillMaxWidth().padding(bottom = 7.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(label, fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.muted, modifier = Modifier.weight(1f))
        if (trailing != null) Text(trailing, fontSize = 11.5.sp, color = c.faint)
    }
}

@Composable
fun LinkText(text: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Text(
        text = text,
        color = GuardTheme.colors.brand,
        fontSize = 12.5.sp,
        fontWeight = FontWeight.Bold,
        modifier = modifier
            .clip(RoundedCornerShape(6.dp))
            .clickable { onClick() }
            .padding(vertical = 3.dp),
    )
}

@Composable
fun DashedDivider(modifier: Modifier = Modifier, color: Color = GuardTheme.colors.line) {
    Box(modifier.fillMaxWidth().height(1.dp).background(color.copy(alpha = 0.75f)))
}

@Composable
fun PriceText(cents: Long, modifier: Modifier = Modifier, fontSize: Int = 22, color: Color = GuardTheme.colors.ink) {
    Row(modifier = modifier, verticalAlignment = Alignment.Bottom) {
        Text("¥", color = color, fontSize = (fontSize * 0.58f).sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(bottom = 1.dp))
        Text(
            text = GuardMoney.plainYuan(cents),
            color = color,
            fontSize = fontSize.sp,
            fontWeight = FontWeight.Bold,
            style = GuardNumberStyle,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GuardSheet(
    onDismiss: () -> Unit,
    content: @Composable () -> Unit,
) {
    val c = GuardTheme.colors
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = c.surface,
        shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
        dragHandle = {
            Box(
                Modifier
                    .padding(top = 10.dp, bottom = 12.dp)
                    .width(38.dp)
                    .height(4.dp)
                    .clip(RoundedCornerShape(4.dp))
                    .background(c.lineStrong),
            )
        },
    ) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 18.dp).padding(bottom = 24.dp)) {
            content()
        }
    }
}
