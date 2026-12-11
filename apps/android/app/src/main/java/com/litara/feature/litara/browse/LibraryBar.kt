package com.litara.feature.litara.browse

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.litara.R
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara

/** The Library tab's parts, in the order the section menu lists them. */
class LibrarySections(val current: Int, val items: List<Triple<Int, Int, String>>, val onPick: (Int) -> Unit)

/** Set by [BrowseTab] so each section's [LibraryBar] can switch to another section. */
val LocalLibrarySections = staticCompositionLocalOf<LibrarySections?> { null }

/** Draws edge to edge across the shell's side padding of [side] on each side. */
private fun Modifier.bleed(side: Dp) = layout { measurable, constraints ->
    val extra = side.roundToPx() * 2
    val placeable = measurable.measure(constraints.copy(minWidth = constraints.minWidth + extra, maxWidth = constraints.maxWidth + extra))
    layout((placeable.width - extra).coerceAtLeast(0), placeable.height) { placeable.place(-extra / 2, 0) }
}

/**
 * The Library tab's one bar (ADR-0174, H1): the section as a menu, the count, the section's own tools as icons and a
 * search icon. The search field shows only while it is open or holds text, so the list keeps the rest of the screen.
 */
@Composable
fun LibraryBar(
    count: String? = null,
    query: String? = null,
    onQuery: (String) -> Unit = {},
    searchLabel: String = "",
    actions: @Composable RowScope.() -> Unit = {},
) {
    val extras = Litara.extras
    val rr = extras.readingRoom
    val scheme = MaterialTheme.colorScheme
    var searching by rememberSaveable { mutableStateOf(false) }
    val showField = query != null && (searching || query.isNotEmpty())
    val background = if (rr) extras.leather else scheme.surfaceContainer
    val ink = if (rr) extras.leatherInk else scheme.onSurface
    val line = if (rr) extras.foil else scheme.outlineVariant
    Column(Modifier.bleed(16.dp).fillMaxWidth()) {
        CompositionLocalProvider(LocalContentColor provides ink) {
            Row(
                Modifier.fillMaxWidth().background(background).drawBehind {
                    drawLine(line.copy(alpha = if (rr) 0.55f else 1f), Offset(0f, size.height - 0.5f), Offset(size.width, size.height - 0.5f), 1.dp.toPx())
                }.height(52.dp).padding(start = 8.dp, end = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                SectionMenu()
                Text(count.orEmpty(), style = MaterialTheme.typography.labelMedium, color = if (rr) extras.leatherDim else scheme.onSurfaceVariant,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f).padding(start = 4.dp).testTag(BrowseTags.COUNT))
                actions()
                if (query != null) {
                    BarIcon(Icons.Outlined.Search, stringResource(R.string.bar_search), Modifier.testTag(BrowseTags.SEARCH_OPEN), on = showField) {
                        // A second tap closes the field, and clears what it held.
                        if (showField) { onQuery(""); searching = false } else searching = true
                    }
                }
            }
        }
        if (showField && query != null) {
            val focus = remember { FocusRequester() }
            Box(Modifier.padding(horizontal = 16.dp).padding(top = 8.dp).focusRequester(focus)) { BrowseSearchField(query, onQuery, searchLabel) }
            // Opened from the icon: the keyboard comes up at once.
            LaunchedEffect(searching) { if (searching && query.isEmpty()) runCatching { focus.requestFocus() } }
        }
    }
}

/** The section's name; tapped, the other parts of the library. */
@Composable
private fun SectionMenu() {
    val sections = LocalLibrarySections.current ?: return
    val rr = Litara.extras.readingRoom
    var open by remember { mutableStateOf(false) }
    val label = sections.items.firstOrNull { it.first == sections.current }?.second ?: R.string.browse_books
    val menu = stringResource(R.string.bar_sections)
    Box {
        Row(
            Modifier.clickable { open = true }.semantics { contentDescription = menu }.testTag(BrowseTags.SECTION_MENU).padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(stringResource(label), style = MaterialTheme.typography.titleLarge.let { if (rr) it.copy(fontFamily = FrauncesFamily) else it }, maxLines = 1)
            Icon(Icons.Filled.ArrowDropDown, null, tint = if (rr) Litara.extras.foil else LocalContentColor.current)
        }
        DropdownMenu(open, { open = false }) {
            sections.items.forEach { (number, name, tag) ->
                DropdownMenuItem(
                    { Text(stringResource(name)) }, { open = false; sections.onPick(number) }, Modifier.testTag(BrowseTags.section(tag)),
                    leadingIcon = { Picked(number == sections.current) },
                )
            }
        }
    }
}

@Composable
private fun Picked(on: Boolean) = if (on) Icon(Icons.Filled.Check, null) else Spacer(Modifier.width(24.dp))

/** An icon in the bar, foil on leather in Reading Room; [dot] marks a choice that is not the default. */
@Composable
fun BarIcon(icon: ImageVector, description: String, modifier: Modifier = Modifier, dot: Boolean = false, on: Boolean = false, onClick: () -> Unit) {
    val extras = Litara.extras
    val tint = when {
        extras.readingRoom -> extras.foil
        on -> MaterialTheme.colorScheme.primary
        else -> LocalContentColor.current
    }
    IconButton(onClick, modifier) {
        Box {
            Icon(icon, description, tint = tint)
            if (dot) Box(Modifier.align(Alignment.TopEnd).offset(3.dp, (-2).dp).size(8.dp).background(
                if (extras.readingRoom) extras.leatherInk else MaterialTheme.colorScheme.primary, CircleShape))
        }
    }
}

/** A bar icon that opens a pick-one list; the current choice is checked. [more] adds entries after a line. */
@Composable
fun <T> BarChoice(
    icon: ImageVector,
    description: String,
    options: List<Pair<T, String>>,
    selected: T,
    onPick: (T) -> Unit,
    modifier: Modifier = Modifier,
    dot: Boolean = false,
    more: (@Composable ColumnScope.(close: () -> Unit) -> Unit)? = null,
) {
    var open by remember { mutableStateOf(false) }
    Box {
        BarIcon(icon, description, modifier, dot = dot) { open = true }
        DropdownMenu(open, { open = false }) {
            options.forEach { (value, text) ->
                DropdownMenuItem({ Text(text) }, { open = false; onPick(value) }, leadingIcon = { Picked(value == selected) })
            }
            if (more != null) {
                HorizontalDivider()
                more(this) { open = false }
            }
        }
    }
}

/** A plain entry for [BarChoice]'s extra list, checked when [on]. */
@Composable
fun BarMenuEntry(text: String, on: Boolean, onClick: () -> Unit) =
    DropdownMenuItem({ Text(text) }, onClick, leadingIcon = { Picked(on) })
