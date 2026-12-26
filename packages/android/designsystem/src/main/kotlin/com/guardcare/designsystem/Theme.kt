package com.guardcare.designsystem

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** 守伴「值守导视」色板：与 design/assets/guardcare.css、Web soforge-design 品牌主色一致 #0E6B5C。 */
object GuardColors {
    val Brand = Color(0xFF0E6B5C)
    val BrandDark = Color(0xFF0B5649)
    val BrandDeep = Color(0xFF093F36)
    val BrandSoft = Color(0xFFE4F0EB)

    val Ink = Color(0xFF12211D)
    val Canvas = Color(0xFFEFF2ED)
    val Surface = Color(0xFFFFFFFF)
    val SurfaceAlt = Color(0xFFF6F8F5)

    val Muted = Color(0xFF566860)
    val Faint = Color(0xFF6C7C76)
    val Line = Color(0xFFDCE3DD)

    val Amber = Color(0xFFE7A53C)
    val AmberSoft = Color(0xFFFBF0D6)
    val AmberInk = Color(0xFF7C4D06)

    val Danger = Color(0xFFB4452F)
    val DangerSoft = Color(0xFFF8E6E1)

    val Info = Color(0xFF2F5F89)
    val InfoSoft = Color(0xFFE6EEF5)

    val OnDark = Color(0xFFF3F7F4)
    val OnDarkMuted = Color(0xFF9FB8AF)
}

@Immutable
data class GuardExtraColors(
    val brand: Color = GuardColors.Brand,
    val brandDark: Color = GuardColors.BrandDark,
    val brandDeep: Color = GuardColors.BrandDeep,
    val brandSoft: Color = GuardColors.BrandSoft,
    val ink: Color = GuardColors.Ink,
    val canvas: Color = GuardColors.Canvas,
    val surface: Color = GuardColors.Surface,
    val surfaceAlt: Color = GuardColors.SurfaceAlt,
    val muted: Color = GuardColors.Muted,
    val faint: Color = GuardColors.Faint,
    val line: Color = GuardColors.Line,
    val lineStrong: Color = Color(0xFFC4D0C9),
    val wall2: Color = Color(0xFFE6ECE6),
    val amber: Color = GuardColors.Amber,
    val amberSoft: Color = GuardColors.AmberSoft,
    val amberInk: Color = GuardColors.AmberInk,
    val danger: Color = GuardColors.Danger,
    val dangerSoft: Color = GuardColors.DangerSoft,
    val info: Color = GuardColors.Info,
    val infoSoft: Color = GuardColors.InfoSoft,
    val onDark: Color = GuardColors.OnDark,
    val onDarkMuted: Color = GuardColors.OnDarkMuted,
)

val LocalGuardColors = staticCompositionLocalOf { GuardExtraColors() }

object GuardTheme {
    val colors: GuardExtraColors
        @Composable get() = LocalGuardColors.current
}

private val GuardLightColorScheme = lightColorScheme(
    primary = GuardColors.Brand,
    onPrimary = Color.White,
    primaryContainer = GuardColors.BrandSoft,
    onPrimaryContainer = GuardColors.BrandDeep,
    secondary = GuardColors.Amber,
    onSecondary = GuardColors.Ink,
    secondaryContainer = GuardColors.AmberSoft,
    onSecondaryContainer = GuardColors.AmberInk,
    tertiary = GuardColors.Info,
    onTertiary = Color.White,
    background = GuardColors.Canvas,
    onBackground = GuardColors.Ink,
    surface = GuardColors.Surface,
    onSurface = GuardColors.Ink,
    surfaceVariant = GuardColors.SurfaceAlt,
    onSurfaceVariant = GuardColors.Muted,
    outline = GuardColors.Line,
    outlineVariant = GuardColors.Line,
    error = GuardColors.Danger,
    onError = Color.White,
    errorContainer = GuardColors.DangerSoft,
    onErrorContainer = GuardColors.Danger,
)

val GuardTypography = Typography(
    headlineLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.ExtraBold,
        fontSize = 26.sp,
        lineHeight = 34.sp,
        color = GuardColors.Ink,
    ),
    headlineMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.ExtraBold,
        fontSize = 22.sp,
        lineHeight = 30.sp,
        color = GuardColors.Ink,
    ),
    headlineSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Bold,
        fontSize = 19.sp,
        lineHeight = 26.sp,
        color = GuardColors.Ink,
    ),
    titleLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Bold,
        fontSize = 17.sp,
        lineHeight = 24.sp,
        color = GuardColors.Ink,
    ),
    titleMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Bold,
        fontSize = 15.sp,
        lineHeight = 21.sp,
        color = GuardColors.Ink,
    ),
    titleSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 13.sp,
        lineHeight = 19.sp,
        color = GuardColors.Ink,
    ),
    bodyLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 15.sp,
        lineHeight = 23.sp,
        color = GuardColors.Ink,
    ),
    bodyMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 13.5.sp,
        lineHeight = 21.sp,
        color = GuardColors.Ink,
    ),
    bodySmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 12.sp,
        lineHeight = 18.sp,
        color = GuardColors.Muted,
    ),
    labelLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Bold,
        fontSize = 14.sp,
        lineHeight = 18.sp,
    ),
    labelMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 12.sp,
        lineHeight = 16.sp,
    ),
    labelSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 11.sp,
        lineHeight = 14.sp,
    ),
)

/** 数字 / 单号 / 金额 / 时间统一走等宽数字，建立「导视牌数字」性格。 */
val GuardNumberStyle: TextStyle = TextStyle(
    fontFamily = FontFamily.SansSerif,
    fontWeight = FontWeight.Bold,
    fontFeatureSettings = "tnum",
    letterSpacing = 0.2.sp,
)

@Composable
fun GuardCareTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    // 首版只有浅色「值守导视」主题；深色系统下仍保持浅色，避免品牌色失真。
    val extra = GuardExtraColors()
    CompositionLocalProvider(LocalGuardColors provides extra) {
        MaterialTheme(
            colorScheme = GuardLightColorScheme,
            typography = GuardTypography,
            content = content,
        )
    }
}

val GuardSpacing = object {
    val xs = 4.dp
    val sm = 8.dp
    val md = 12.dp
    val lg = 16.dp
    val xl = 20.dp
    val xxl = 28.dp
}
