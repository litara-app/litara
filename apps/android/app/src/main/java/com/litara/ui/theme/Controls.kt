package com.litara.ui.theme

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.SelectableChipColors
import androidx.compose.material3.TextFieldColors
import androidx.compose.material3.FilterChip
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

/*
 * Reading Room controls (ADR-0174). Material's outlined buttons, chips and fields are see-through, so on the cream page
 * they read as part of it (owner, 2026-12-11). In Reading Room they are bound in leather with cream lettering and a foil
 * edge instead; Clean keeps Material's own. Screens import these under Material's names, e.g.
 * `import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton`.
 */

/** Material's outlined button, bound in leather in Reading Room. */
@Composable
fun LitaraOutlinedButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) {
    val x = Litara.extras
    if (!x.readingRoom) {
        OutlinedButton(onClick, modifier, enabled, content = content)
        return
    }
    OutlinedButton(
        onClick, modifier, enabled,
        shape = RoundedCornerShape(5.dp),
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = x.leather, contentColor = x.leatherInk,
            disabledContainerColor = x.leather.copy(alpha = 0.45f), disabledContentColor = x.leatherDim.copy(alpha = 0.7f),
        ),
        border = BorderStroke(1.dp, x.foil.copy(alpha = if (enabled) 0.6f else 0.25f)),
        content = content,
    )
}

/** Material's filter chip: leather when not chosen and bookcloth blue when chosen, in Reading Room. */
@Composable
fun LitaraFilterChip(
    selected: Boolean,
    onClick: () -> Unit,
    label: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    leadingIcon: (@Composable () -> Unit)? = null,
    trailingIcon: (@Composable () -> Unit)? = null,
    colors: SelectableChipColors? = null,
) {
    val x = Litara.extras
    if (!x.readingRoom) {
        FilterChip(selected, onClick, label, modifier, enabled, leadingIcon, trailingIcon, colors = colors ?: FilterChipDefaults.filterChipColors())
        return
    }
    val scheme = MaterialTheme.colorScheme
    // The reading room's own blue, which stays deep on the dark page too.
    val cloth = androidx.compose.ui.graphics.Color(0xFF1F4F82)
    FilterChip(
        selected, onClick, label, modifier, enabled, leadingIcon, trailingIcon,
        shape = RoundedCornerShape(4.dp),
        colors = colors ?: FilterChipDefaults.filterChipColors(
            containerColor = x.leather, labelColor = x.leatherInk, iconColor = x.leatherInk,
            selectedContainerColor = cloth, selectedLabelColor = androidx.compose.ui.graphics.Color(0xFFFFF8E6),
            selectedLeadingIconColor = androidx.compose.ui.graphics.Color(0xFFFFF8E6),
            selectedTrailingIconColor = androidx.compose.ui.graphics.Color(0xFFFFF8E6),
            disabledContainerColor = x.leather.copy(alpha = 0.45f), disabledLabelColor = x.leatherDim.copy(alpha = 0.7f),
        ),
        border = FilterChipDefaults.filterChipBorder(
            enabled = enabled, selected = selected,
            borderColor = x.foil.copy(alpha = 0.55f), selectedBorderColor = x.foil,
            disabledBorderColor = scheme.outlineVariant, disabledSelectedBorderColor = scheme.outlineVariant,
        ),
    )
}

/** Field colours: white paper inside a dark edge in Reading Room, so a field never melts into the page. */
@Composable
fun litaraFieldColors(): TextFieldColors {
    val x = Litara.extras
    if (!x.readingRoom) return OutlinedTextFieldDefaults.colors()
    val scheme = MaterialTheme.colorScheme
    return OutlinedTextFieldDefaults.colors(
        focusedContainerColor = scheme.surfaceContainerLowest, unfocusedContainerColor = scheme.surfaceContainerLowest,
        unfocusedBorderColor = scheme.outline, focusedBorderColor = scheme.primary,
    )
}

/** Segmented buttons: leather, with the chosen segment in bookcloth blue, in Reading Room. */
@Composable
fun litaraSegmentedColors(): androidx.compose.material3.SegmentedButtonColors {
    val x = Litara.extras
    if (!x.readingRoom) return androidx.compose.material3.SegmentedButtonDefaults.colors()
    val ink = androidx.compose.ui.graphics.Color(0xFFFFF8E6)
    return androidx.compose.material3.SegmentedButtonDefaults.colors(
        activeContainerColor = androidx.compose.ui.graphics.Color(0xFF1F4F82), activeContentColor = ink, activeBorderColor = x.foil,
        inactiveContainerColor = x.leather, inactiveContentColor = x.leatherInk, inactiveBorderColor = x.foil.copy(alpha = 0.55f),
    )
}
