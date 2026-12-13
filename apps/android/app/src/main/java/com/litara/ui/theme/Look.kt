package com.litara.ui.theme

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBarItemColors
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.NavigationRailItemColors
import androidx.compose.material3.NavigationRailItemDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.offset
import androidx.compose.ui.unit.sp

/** What the two looks (ADR-0174) need beyond Material's colour roles. */
@Immutable
data class LitaraExtras(
    val readingRoom: Boolean,
    val dark: Boolean,
    /** Brass corners, rules and tags. */
    val brass: Color,
    /** The rating star: never grey. */
    val star: Color,
    val ok: Color,
    val audio: Color,
    /** Leather for the navigation bar and the status bar strip (Reading Room only). */
    val leather: Color,
    val leather2: Color,
    val leatherInk: Color,
    val leatherDim: Color,
    val foil: Color,
    val afterHours: Boolean = false,
)

fun litaraExtras(readingRoom: Boolean, dark: Boolean) = LitaraExtras(
    readingRoom = readingRoom,
    dark = dark,
    brass = if (dark) Color(0xFFDCB85F) else Color(0xFF9C7A2A),
    star = when {
        readingRoom && dark -> Color(0xFFDCB85F)
        readingRoom -> Color(0xFF8A5A00)
        dark -> Color(0xFFF0B429)
        else -> Color(0xFFD9930D)
    },
    ok = when {
        readingRoom -> if (dark) Color(0xFF8AD09A) else Color(0xFF2F6B3A)
        else -> if (dark) Color(0xFF69DB7C) else Color(0xFF2B8A3E)
    },
    audio = when {
        readingRoom -> if (dark) Color(0xFFC9A6E0) else Color(0xFF5A3470)
        else -> if (dark) Color(0xFFB197FC) else Color(0xFF7A2FB5)
    },
    leather = Color(0xFF3A2A20),
    leather2 = Color(0xFF271B14),
    leatherInk = Color(0xFFF3E8CF),
    leatherDim = Color(0xFFCDBB94),
    foil = Color(0xFFDCB85F),
)

internal val AfterHoursBar = Color(0xFF0D191B)
internal val AfterHoursExtras = litaraExtras(readingRoom = true, dark = true).copy(
    brass = Color(0xFFE2BC80),
    star = Color(0xFFF9CC86),
    audio = Color(0xFFC4CCC5),
    leather = Color(0xFF1B2C2D),
    leather2 = AfterHoursBar,
    leatherInk = Color(0xFFFFF4DF),
    leatherDim = Color(0xFFC4CCC5),
    foil = Color(0xFFE2BC80),
    afterHours = true,
)

val LocalLitara = staticCompositionLocalOf { litaraExtras(readingRoom = false, dark = true) }

object Litara {
    val extras: LitaraExtras @Composable get() = LocalLitara.current
}

/** Extends a header or feature through the surrounding page's side gutters. */
internal fun Modifier.horizontalBleed(side: Dp = 16.dp) = layout { measurable, constraints ->
    val extra = side.roundToPx() * 2
    val placeable = measurable.measure(constraints.offset(horizontal = extra))
    layout((placeable.width - extra).coerceAtLeast(0), placeable.height) { placeable.place(-extra / 2, 0) }
}

/**
 * A framed panel, so a page's sections never sit bare on the background: brass-cornered paper in Reading Room, a plain
 * rounded card in Clean.
 */
@Composable
fun LitaraPanel(modifier: Modifier = Modifier, padding: Int = 16, content: @Composable ColumnScope.() -> Unit) {
    val x = Litara.extras
    val scheme = MaterialTheme.colorScheme
    if (x.afterHours) {
        val shape = RoundedCornerShape(6.dp)
        Column(
            modifier.background(scheme.surfaceContainer, shape).border(1.dp, scheme.outlineVariant, shape).padding(padding.dp),
            content = content,
        )
    } else if (x.readingRoom) {
        val line = scheme.outlineVariant
        val brass = x.brass
        Column(
            modifier
                .drawBehind {
                    // The web's offset shadow (1px surface-2, 2px line) under the sheet.
                    drawRect(line, topLeft = Offset(2.dp.toPx(), 2.dp.toPx()), size = size)
                }
                .background(scheme.surfaceContainer)
                .border(1.dp, line)
                .drawBehind {
                    val w = 2.dp.toPx()
                    val c = 14.dp.toPx()
                    // Brass corners, top left and bottom right.
                    drawRect(brass, Offset(0f, 0f), androidx.compose.ui.geometry.Size(c, w))
                    drawRect(brass, Offset(0f, 0f), androidx.compose.ui.geometry.Size(w, c))
                    drawRect(brass, Offset(size.width - c, size.height - w), androidx.compose.ui.geometry.Size(c, w))
                    drawRect(brass, Offset(size.width - w, size.height - c), androidx.compose.ui.geometry.Size(w, c))
                }
                .padding(padding.dp),
            content = content,
        )
    } else {
        val dark = scheme.background.luminance() < 0.5f
        val shape = RoundedCornerShape(16.dp)
        Column(
            modifier
                .background(if (dark) scheme.surfaceContainerHigh else scheme.surfaceContainer, shape)
                .then(if (dark) Modifier else Modifier.border(1.dp, scheme.outlineVariant, shape))
                .padding(padding.dp),
            content = content,
        )
    }
}

@Composable
fun AfterHoursRuleHeading(text: String, modifier: Modifier = Modifier) {
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(text, style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(2f, fill = false).semantics { heading() })
        HorizontalDivider(Modifier.weight(1f), color = Litara.extras.brass.copy(alpha = 0.4f))
    }
}

/** A section's heading inside a panel: engraved capitals and a brass rule in Reading Room, a plain title in Clean. */
@Composable
fun SectionHeading(text: String, modifier: Modifier = Modifier, aside: String? = null) {
    val x = Litara.extras
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        if (x.afterHours) {
            AfterHoursRuleHeading(text, Modifier.weight(1f))
            aside?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        } else if (x.readingRoom) {
            Text(text.uppercase(), fontFamily = FellFamily, fontSize = 15.sp, letterSpacing = 1.8.sp, color = MaterialTheme.colorScheme.onSurface)
            Box(Modifier.weight(1f).height(1.dp).background(x.brass.copy(alpha = 0.55f)))
            aside?.let { Text(it, fontFamily = FellFamily, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        } else {
            Text(text, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
            aside?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
    }
}

enum class ChipTone { PLAIN, AUDIO, READING, DONE }

/** A small tag beside a book: a format, audio, paper or a reading status. Never drawn over a cover. */
@Composable
fun LitaraChip(text: String, tone: ChipTone = ChipTone.PLAIN, icon: ImageVector? = null) {
    val x = Litara.extras
    val scheme = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(if (x.readingRoom) 2.dp else 6.dp)
    val (fg, bg, edge) = if (x.afterHours) {
        val ink = when (tone) {
            ChipTone.READING -> scheme.tertiary
            ChipTone.DONE -> x.ok
            else -> scheme.onSurfaceVariant
        }
        Triple(ink, Color.Transparent, if (tone == ChipTone.PLAIN) scheme.outline else Color.Transparent)
    } else when (tone) {
        ChipTone.AUDIO -> Triple(x.audio, Color.Transparent, x.audio.copy(alpha = 0.45f))
        ChipTone.READING -> if (x.readingRoom) Triple(scheme.tertiary, Color.Transparent, scheme.tertiary)
            else Triple(scheme.onPrimaryContainer, scheme.primaryContainer, Color.Transparent)
        ChipTone.DONE -> Triple(x.ok, x.ok.copy(alpha = 0.15f), Color.Transparent)
        ChipTone.PLAIN -> if (x.readingRoom) Triple(scheme.onSurface, x.brass.copy(alpha = 0.14f), x.brass.copy(alpha = 0.45f))
            else Triple(scheme.onSurfaceVariant, scheme.surfaceVariant, scheme.outlineVariant)
    }
    Row(
        Modifier.background(bg, shape).border(1.dp, edge, shape).padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        icon?.let { Icon(it, contentDescription = null, tint = fg, modifier = Modifier.size(12.dp)) }
        Text(text, color = fg, fontSize = 11.sp, fontWeight = FontWeight.Bold, letterSpacing = 0.3.sp, maxLines = 1)
    }
}

/** A rating as a gold star and its number, e.g. ★ 4.5; [description] is what TalkBack reads. */
@Composable
fun RatingTag(text: String, modifier: Modifier = Modifier) {
    val star = Litara.extras.star
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
        Icon(Icons.Filled.Star, contentDescription = null, tint = star, modifier = Modifier.size(14.dp))
        Text(text, color = star, fontSize = 12.sp, fontWeight = FontWeight.Bold)
    }
}

/** Navigation bar colours: leather with foil in Reading Room, Material's own in Clean. */
@Composable
fun navigationBarContainer(): Color = if (Litara.extras.readingRoom) Litara.extras.leather2 else MaterialTheme.colorScheme.surfaceContainer

@Composable
fun navigationBarItemColors(): NavigationBarItemColors {
    val x = Litara.extras
    return if (x.readingRoom) NavigationBarItemDefaults.colors(
        selectedIconColor = x.foil, selectedTextColor = if (x.afterHours) x.foil else x.leatherInk,
        indicatorColor = x.foil.copy(alpha = if (x.afterHours) 0.12f else 0.2f),
        unselectedIconColor = x.leatherDim, unselectedTextColor = x.leatherDim,
    ) else NavigationBarItemDefaults.colors()
}

@Composable
fun navigationRailItemColors(): NavigationRailItemColors {
    val x = Litara.extras
    return if (x.readingRoom) NavigationRailItemDefaults.colors(
        selectedIconColor = x.foil, selectedTextColor = if (x.afterHours) x.foil else x.leatherInk,
        indicatorColor = x.foil.copy(alpha = if (x.afterHours) 0.12f else 0.2f),
        unselectedIconColor = x.leatherDim, unselectedTextColor = x.leatherDim,
    ) else NavigationRailItemDefaults.colors()
}
