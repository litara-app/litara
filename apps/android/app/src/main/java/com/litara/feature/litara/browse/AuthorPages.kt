package com.litara.feature.litara.browse

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.TravelExplore
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.litara.R
import com.litara.core.litara.LDirectoryAuthor
import com.litara.core.litara.LDirectoryCover
import com.litara.core.litara.LLetterStart
import com.litara.core.litara.SeriesGroup
import com.litara.core.litara.bookNumber
import com.litara.core.litara.groupBySeries
import com.litara.core.litara.listedAuthorName
import com.litara.core.litara.usesAudioCover
import com.litara.feature.litara.IconLabel
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraPanel
import com.litara.ui.theme.SectionHeading
import com.litara.ui.theme.LitaraFilterChip as FilterChip
import kotlinx.coroutines.launch

// ---- the author directory (ADR-0100, ADR-0178 LA) -----------------------------------------------------------------

@Composable
fun AuthorsSection(nav: BrowseNav, vm: AuthorsViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.start() }
    val query by vm.query.collectAsStateWithLifecycle()
    val list by vm.list.collectAsStateWithLifecycle()
    val letters by vm.letters.collectAsStateWithLifecycle()
    val starts by vm.starts.collectAsStateWithLifecycle()
    val sorts = listOf("last" to stringResource(R.string.browse_sort_last_name), "first" to stringResource(R.string.browse_sort_first_name))
    LibraryBar(
        count = if (list.loaded) pluralStringResource(R.plurals.browse_author_count, list.total.toInt(), list.total.toInt()) else null,
        query = query.q, onQuery = { vm.change(query.copy(q = it)) }, searchLabel = stringResource(R.string.browse_search_authors),
    ) {
        // A letter belongs to the sorted name, so changing the sort clears it.
        BarChoice(Icons.AutoMirrored.Filled.Sort, stringResource(R.string.browse_sort, sorts.first { it.first == query.sort }.second),
            sorts, query.sort, { vm.change(query.copy(sort = it, letter = null)) })
    }
    // A server too old to say where letters start keeps the letter chips, which filter instead of jumping.
    val rail = starts.size > 1 && query.letter == null
    if (!rail && letters.isNotEmpty()) {
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            FilterChip(query.letter == null, { vm.change(query.copy(letter = null)) }, { Text(stringResource(R.string.browse_all_letters)) })
            letters.forEach { l -> FilterChip(query.letter == l, { vm.change(query.copy(letter = l)) }, { Text(l) }) }
        }
    }
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val current by remember(starts) { derivedStateOf { starts.lastOrNull { it.offset <= listState.firstVisibleItemIndex }?.letter } }
    Row(Modifier.fillMaxSize().padding(top = 8.dp)) {
        LitaraPanel(Modifier.weight(1f).fillMaxHeight().padding(bottom = 4.dp), padding = 0) {
            LazyColumn(Modifier.fillMaxSize(), state = listState) {
                itemsIndexed(list.items, key = { _, a -> a.name.lowercase() }) { i, a -> AuthorRow(vm, a, first = i == 0) { nav.author(a.name) } }
                pagedFooter(list, vm::message, { EmptyNote(stringResource(if (query.q.isBlank() && query.letter == null) R.string.browse_none_yet else R.string.browse_nothing)) }, vm::loadMore)
            }
        }
        if (rail) LetterRail(starts, current) { s ->
            scope.launch {
                vm.reach(s.offset.toInt())
                val last = vm.list.value.items.lastIndex
                if (last >= 0) listState.scrollToItem(s.offset.toInt().coerceAtMost(last))
            }
        }
    }
}

/** One author: portrait, name, the plaque of counts, and a fan of a few of their covers. */
@Composable
private fun AuthorRow(vm: AuthorsViewModel, a: LDirectoryAuthor, first: Boolean, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    if (!first) HorizontalDivider(Modifier.padding(horizontal = 12.dp), color = scheme.outlineVariant)
    Row(
        Modifier.testTag(BrowseTags.author(a.name)).fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Portrait(a.name, a.photoVersion?.let { vm.authorPhotoUrl(a.name, it) }, vm.covers, null, size = 52)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(a.name, style = nameStyle(), maxLines = 2, overflow = TextOverflow.Ellipsis)
            Plaque(a.titles, a.seriesCount)
        }
        // Older servers send one cover that stands for the author.
        val covers = a.covers.ifEmpty { listOfNotNull(a.coverTitleId.takeIf { it.isNotBlank() }?.let { LDirectoryCover(it, a.name) }) }
        CoverFan(vm, covers, a.name)
    }
}

@Composable
private fun nameStyle() = MaterialTheme.typography.titleMedium.let { if (Litara.extras.readingRoom) it.copy(fontFamily = FrauncesFamily) else it }

/** Up to three covers, overlapped and turned a little like books laid on a table. Decoration only. */
@Composable
private fun CoverFan(vm: BrowseViewModel, covers: List<LDirectoryCover>, author: String) {
    if (covers.isEmpty()) return
    val step = 17
    val n = covers.size
    Box(Modifier.size(width = (34 + step * (n - 1) + 6).dp, height = 58.dp).clearAndSetSemantics {}) {
        covers.forEachIndexed { i, c ->
            Box(Modifier.offset(x = (step * i + 3).dp, y = 3.dp).zIndex((n - i).toFloat()).rotate((i - (n - 1) / 2f) * 6f)) {
                BookCover(vm.coverUrl(c.titleId, audio = c.medium == "audio"), vm.covers, null, c.title, author, width = 34)
            }
        }
    }
}

/** "14 books | 3 series": an engraved brass plaque in Reading Room, as on the web's author cards; a soft pill in Clean. */
@Composable
fun Plaque(books: Long, series: Long, modifier: Modifier = Modifier) {
    val x = Litara.extras
    val scheme = MaterialTheme.colorScheme
    val rr = x.readingRoom
    val shape = if (rr) RoundedCornerShape(3.dp) else RoundedCornerShape(50)
    val word = MaterialTheme.typography.labelMedium.let { if (rr) it.copy(fontFamily = FrauncesFamily, fontStyle = FontStyle.Italic) else it }
    val number = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.Bold)
    val description = pluralStringResource(R.plurals.browse_book_count, books.toInt(), books.toInt()) +
        if (series > 0) ", " + pluralStringResource(R.plurals.browse_series_count, series.toInt(), series.toInt()) else ""
    Row(
        modifier.clip(shape)
            .then(if (rr) Modifier.background(Brush.verticalGradient(listOf(x.brass.copy(alpha = 0.24f), x.brass.copy(alpha = 0.08f))), shape)
                .border(1.dp, x.brass, shape) else Modifier.background(scheme.surfaceContainerHighest, shape))
            .padding(horizontal = 8.dp, vertical = 2.dp)
            .clearAndSetSemantics { contentDescription = description },
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(books.toString(), style = number)
        Text(pluralStringResource(R.plurals.author_plaque_books, books.toInt()), style = word, color = scheme.onSurfaceVariant)
        if (series > 0) {
            Box(Modifier.padding(horizontal = 3.dp).width(1.dp).height(11.dp).background(if (rr) x.brass else scheme.outlineVariant))
            Text(series.toString(), style = number)
            Text(pluralStringResource(R.plurals.author_plaque_series, series.toInt()), style = word, color = scheme.onSurfaceVariant)
        }
    }
}

/** The letters down the edge: tap or slide along them to jump to where a letter starts (ADR-0152). */
@Composable
private fun LetterRail(starts: List<LLetterStart>, current: String?, onPick: (LLetterStart) -> Unit) {
    val x = Litara.extras
    val scheme = MaterialTheme.colorScheme
    val pick by rememberUpdatedState(onPick)
    var height by remember { mutableIntStateOf(1) }
    var last by remember { mutableStateOf<String?>(null) }
    fun at(y: Float) {
        val s = starts[((y / height) * starts.size).toInt().coerceIn(0, starts.lastIndex)]
        if (s.letter != last) { last = s.letter; pick(s) }
    }
    val label = stringResource(R.string.author_letters)
    Column(
        Modifier.width(26.dp).fillMaxHeight().padding(vertical = 6.dp).onSizeChanged { height = it.height.coerceAtLeast(1) }
            .pointerInput(starts) { detectVerticalDragGestures(onDragStart = { at(it.y) }, onDragEnd = { last = null }) { change, _ -> at(change.position.y) } }
            .semantics { contentDescription = label }.testTag(BrowseTags.LETTER_RAIL),
        verticalArrangement = Arrangement.SpaceEvenly, horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        starts.forEach { s ->
            val on = s.letter == current
            Box(
                Modifier.size(20.dp).clip(CircleShape).background(if (on) scheme.primary else androidx.compose.ui.graphics.Color.Transparent)
                    .clickable { last = null; pick(s) },
                contentAlignment = Alignment.Center,
            ) {
                Text(s.letter, style = MaterialTheme.typography.labelSmall.let { if (x.readingRoom) it.copy(fontFamily = FrauncesFamily) else it },
                    fontWeight = FontWeight.SemiBold, color = if (on) scheme.onPrimary else if (x.readingRoom) scheme.onSurface else scheme.primary)
            }
        }
    }
}

// ---- one author (ADR-0104, ADR-0178 DA) ---------------------------------------------------------------------------

@Composable
fun AuthorScreen(nav: BrowseNav, vm: AuthorViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { if (vm.ui.value.editor == null && vm.ui.value.lookup == null) vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    DirectoryEditorDialog(vm, ui, series = false)
    AuthorLookupSheet(vm, ui)
    // Another spelling, or a name merged into this author, shows under the name they are listed by (ADR-0144).
    val shown = listedAuthorName(vm.name, ui.details, ui.titles)
    val groups = groupBySeries(ui.titles)
    var aboutOpen by rememberSaveable { mutableStateOf(true) }
    // The name is set under the portrait, so the bar above holds the back arrow and, for administrators, the menu.
    BrowsePage("", nav.back, actions = { if (vm.canEdit && ui.details != null) AuthorMenu(vm) }) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        item {
            val photo = ui.details?.photo
            Column(Modifier.fillMaxWidth().padding(bottom = 8.dp), horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Portrait(shown, photo?.version?.let { vm.authorPhotoUrl(vm.name, it) }, vm.covers, stringResource(R.string.browse_photo_of, shown), size = 128)
                Text(shown, style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center, modifier = Modifier.testTag(BrowseTags.PAGE_TITLE))
                if (ui.titles.isNotEmpty()) Plaque(ui.titles.size.toLong(), groups.count { it.series != null }.toLong())
            }
        }
        item {
            val next = ui.next
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (next?.titleId != null) Box(Modifier.weight(1.6f)) { ContinueButton(next, nav) }
                    if (ui.titles.isNotEmpty()) Box(Modifier.weight(1f)) { FollowButton("author", shown, ui.follows, ui.followBusy) { vm.setFollow(shown, it) } }
                }
                // Everything finished: the note says so in place of the button.
                if (next != null && next.titleId == null) ContinueButton(next, nav)
            }
        }
        item { About(vm, ui, aboutOpen) { aboutOpen = !aboutOpen } }
        if (!ui.loading && ui.error == null && ui.titles.isEmpty()) item { EmptyNote(stringResource(R.string.browse_gone)) }
        groups.forEach { g ->
            val series = g.series
            if (series != null) item(key = "series-" + series.lowercase()) { SeriesShelf(vm, g, series, nav) }
            else item(key = "loose") { LooseBooks(vm, g, onlyGroup = groups.size == 1, nav) }
        }
        item { Box(Modifier.height(24.dp)) }
    }
}

/** Find online and Edit details, for administrators. */
@Composable
private fun AuthorMenu(vm: AuthorViewModel) {
    var open by remember { mutableStateOf(false) }
    Box {
        IconButton({ open = true }, Modifier.testTag(BrowseTags.AUTHOR_MENU)) { Icon(Icons.Filled.MoreVert, stringResource(R.string.author_more)) }
        DropdownMenu(open, { open = false }) {
            DropdownMenuItem({ Text(stringResource(R.string.author_find_online)) }, { open = false; vm.findOnline() },
                Modifier.testTag(BrowseTags.AUTHOR_FIND_ONLINE), leadingIcon = { Icon(Icons.Outlined.TravelExplore, null) })
            DropdownMenuItem({ Text(stringResource(R.string.directory_edit)) }, { open = false; vm.openEditor() },
                Modifier.testTag(BrowseTags.DIRECTORY_EDIT), leadingIcon = { Icon(Icons.Filled.Edit, null) })
        }
    }
}

/** The introduction and biography, folded like the title page's rows, with the source credited (ADR-0106). */
@Composable
private fun About(vm: AuthorViewModel, ui: MemberUi, open: Boolean, onToggle: () -> Unit) {
    val details = ui.details
    val intro = details?.text("introduction")
    val bio = details?.text("biography")
    val provider = details?.providerOf("biography")
    val summary = listOfNotNull(
        bio?.let { stringResource(R.string.author_biography) },
        provider?.let { stringResource(R.string.browse_credit, providerName(it)) },
    ).joinToString(" · ")
    LitaraPanel(Modifier.fillMaxWidth().padding(top = 8.dp), padding = 0) {
        FoldRow(Icons.Outlined.Person, stringResource(R.string.author_about), summary, open, first = true, onToggle = onToggle)
        if (open) FoldBody {
            intro?.let { Text(it, style = MaterialTheme.typography.bodyMedium, fontStyle = FontStyle.Italic) }
            bio?.let { LongText(it) }
            if (bio != null && provider != null) Credit(stringResource(R.string.browse_credit, providerName(provider)),
                details?.fields?.firstOrNull { it.field == "biography" }?.providerUrl)
            val photo = details?.photo
            photo?.provider?.let { p -> Credit(stringResource(R.string.author_photo_credit, providerName(p)), photo.providerUrl) }
            if (intro == null && bio == null) {
                Text(stringResource(R.string.author_no_bio), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (vm.canEdit && details != null) TextButton({ vm.findOnline() }) { IconLabel(Icons.Outlined.TravelExplore, stringResource(R.string.author_find_online)) }
            }
        }
    }
}

/** Five lines until opened. */
@Composable
private fun LongText(text: String) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column {
        Text(text, style = MaterialTheme.typography.bodyMedium, maxLines = if (open) Int.MAX_VALUE else 5, overflow = TextOverflow.Ellipsis)
        if (text.length > 260) TextButton({ open = !open }) { Text(stringResource(if (open) R.string.title_show_less else R.string.title_show_more)) }
    }
}

/** One series as a shelf: its heading (tap for the series page) and its covers in order, numbered, finished ones ticked. */
@Composable
private fun SeriesShelf(vm: AuthorViewModel, g: SeriesGroup, series: String, nav: BrowseNav) {
    val finished = g.titles.count { it.status == "finished" }
    LitaraPanel(Modifier.fillMaxWidth().padding(top = 10.dp), padding = 0) {
        SectionHeading(series, Modifier.fillMaxWidth().testTag(BrowseTags.authorSeries(series)).clickable { nav.series(series) }
            .padding(horizontal = 16.dp, vertical = 14.dp), aside = stringResource(R.string.author_read_of, finished, g.titles.size))
        LazyRow(contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 14.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(g.titles, key = { it.id }) { t ->
                val x = Litara.extras
                Box(Modifier.testTag(BrowseTags.title(t.id)).clickable { TitleNeighbours.remember(g.titles.map { it.id }); nav.title(t.id) }) {
                    BookCover(vm.coverUrl(t.id, audio = usesAudioCover(t.editionCount, t.recordingCount)), vm.covers, t.title, t.title, t.authors.firstOrNull(), width = 64, progress = t.progress)
                    t.seriesIndex?.let { n ->
                        Text(bookNumber(n).removePrefix("#"), style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.Bold,
                            color = if (x.readingRoom) x.foil else androidx.compose.ui.graphics.Color.White,
                            modifier = Modifier.align(Alignment.TopStart).padding(3.dp)
                                .background(if (x.readingRoom) x.leather else androidx.compose.ui.graphics.Color.Black.copy(alpha = 0.72f), RoundedCornerShape(3.dp))
                                .padding(horizontal = 4.dp, vertical = 1.dp))
                    }
                    if (t.status == "finished") {
                        val done = stringResource(R.string.author_finished)
                        Icon(Icons.Filled.CheckCircle, done, tint = x.ok, modifier = Modifier.align(Alignment.BottomEnd).padding(3.dp).size(18.dp)
                            .background(MaterialTheme.colorScheme.surface, CircleShape))
                    }
                }
            }
        }
    }
}

/** The books in no series, as the Library list shows them. */
@Composable
private fun LooseBooks(vm: AuthorViewModel, g: SeriesGroup, onlyGroup: Boolean, nav: BrowseNav) {
    LitaraPanel(Modifier.fillMaxWidth().padding(top = 10.dp), padding = 0) {
        SectionHeading(stringResource(if (onlyGroup) R.string.author_books else R.string.author_other_books), Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            aside = g.titles.size.toString())
        g.titles.forEachIndexed { i, t ->
            if (i > 0) HorizontalDivider(Modifier.padding(horizontal = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
            TitleRowItem(vm, t, { TitleNeighbours.remember(g.titles.map { it.id }); nav.title(t.id) })
        }
    }
}
