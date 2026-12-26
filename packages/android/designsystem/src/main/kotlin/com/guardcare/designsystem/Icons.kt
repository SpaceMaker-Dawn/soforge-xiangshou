package com.guardcare.designsystem

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Send
import androidx.compose.material.icons.filled.Warning
import androidx.compose.ui.graphics.vector.ImageVector

/** 设计稿图标的统一映射：只使用 Compose material-icons-core，不引入第二套图标库。 */
object GuardIcons {
    val Doc: ImageVector = Icons.Default.List
    val Shield: ImageVector = Icons.Default.Lock
    val Pin: ImageVector = Icons.Default.Place
    val Phone: ImageVector = Icons.Default.Phone
    val Bell: ImageVector = Icons.Default.Notifications
    val Person: ImageVector = Icons.Default.Person
    val Check: ImageVector = Icons.Default.CheckCircle
    val Alert: ImageVector = Icons.Default.Warning
    val Nav: ImageVector = Icons.Default.Send
}
