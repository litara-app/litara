package com.litara.feature.litara.browse

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material.icons.outlined.Headphones
import androidx.compose.material3.HorizontalDivider
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.style.TextOverflow
import com.litara.ui.theme.ChipTone
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraChip
import com.litara.ui.theme.LitaraPanel
import com.litara.ui.theme.RatingTag
import android.app.Application
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountTree
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.foundation.layout.Box
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.FilterGroup
import com.litara.core.litara.countRules
import com.litara.core.litara.audioFormatLabel
import com.litara.core.litara.ebookFormats
import com.litara.core.litara.isComplete
import com.litara.core.litara.newRule
import com.litara.core.litara.toWire
import com.litara.core.litara.usesAudioCover
import com.litara.core.litara.LTitleRow
import com.litara.core.litara.LitaraJson
import com.litara.core.litara.PageResult
import com.litara.core.litara.PagedList
import com.litara.core.litara.PagedState
import com.litara.core.litara.LLibraryName
import com.litara.core.litara.TitleQuery
import com.litara.core.litara.bookNumber
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.encodeToString
import javax.inject.Inject

private const val KEY_QUERY = "title-query"

/** The server's title list with its own search, filters and sorting, read a page at a time. */
@HiltViewModel
class TitlesViewModel @Inject constructor(app: Application, repo: LitaraRepository, private val saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val _query = MutableStateFlow(saved.get<String>(KEY_QUERY)?.let { runCatching { LitaraJson.decodeFromString<TitleQuery>(it) }.getOrNull() } ?: TitleQuery())
    val query: StateFlow<TitleQuery> = _query.asStateFlow()
    private val _list = MutableStateFlow(PagedState<LTitleRow>())
    val list: StateFlow<PagedState<LTitleRow>> = _list.asStateFlow()
    private val paged = PagedList<LTitleRow>({ it.id }) { _list.value = it }
    private var loading: Job? = null

    private val _libraries = MutableStateFlow<List<LLibraryName>>(emptyList())
    val libraries: StateFlow<List<LLibraryName>> = _libraries.asStateFlow()

    init {
        reload()
        loadLibraries()
    }

    /** The choice of library is an extra, so a failure just leaves it out; the list reports its own failures. */
    fun loadLibraries() {
        viewModelScope.launch {
            try {
                _libraries.value = client().libraryNames()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                android.util.Log.w("LitaraBrowse", "libraries not listed", e)
            }
        }
    }

    /** Typing waits a moment before it asks the server; everything else asks at once. */
    fun change(query: TitleQuery) {
        if (query == _query.value) return
        val typing = query.copy(q = _query.value.q) == _query.value
        _query.value = query
        saved[KEY_QUERY] = LitaraJson.encodeToString(query)
        reload(if (typing) 350 else 0)
    }

    fun reload(afterMs: Long = 0) {
        loading?.cancel()
        val query = _query.value
        loading = viewModelScope.launch {
            delay(afterMs)
            paged.reset { page -> client().titleRows(query, page).let { PageResult(it.items, it.total) } }
        }
    }

    fun loadMore() { viewModelScope.launch { paged.loadMore() } }

    private val _rules = MutableStateFlow<RuleEdit?>(null)
    val rules: StateFlow<RuleEdit?> = _rules.asStateFlow()

    /** Opens the rule editor on the applied rules, then reads the libraries a library rule can choose from. */
    fun editRules() {
        val applied = _query.value.ruleTree()
        _rules.value = RuleEdit(if (applied.rules.isEmpty()) applied.copy(rules = listOf(newRule())) else applied)
        viewModelScope.launch {
            val libraries = try {
                client().libraryNames()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _rules.update { it?.copy(error = message(e)) }
                return@launch
            }
            _rules.update { it?.copy(libraries = libraries) }
        }
    }

    fun draftRules(draft: FilterGroup) = _rules.update { it?.copy(draft = draft) }

    fun closeRules() { _rules.value = null }

    /** The query the draft would give, or null while a rule is incomplete. */
    fun queryWith(draft: FilterGroup): TitleQuery? =
        if (isComplete(draft)) _query.value.copy(rules = toWire(draft)?.toString()) else null

    fun applyRules() {
        val next = _rules.value?.let { queryWith(it.draft) } ?: return
        if (!next.withinFilterLimits()) return
        _rules.value = null
        change(next)
    }
}

private val SORT_LABELS = mapOf(
    "title" to R.string.browse_sort_title, "author" to R.string.browse_sort_author, "series" to R.string.browse_sort_series,
    "added" to R.string.browse_sort_added, "published" to R.string.browse_sort_published, "rating" to R.string.browse_sort_rating,
    "status" to R.string.browse_sort_status, "publisher" to R.string.browse_sort_publisher, "language" to R.string.browse_sort_language,
    "pages" to R.string.browse_sort_pages, "series_index" to R.string.browse_sort_series_index, "editions" to R.string.browse_sort_editions,
)

/** A title's reading statuses (ADR-0163), in the server's order; "finished" is shown as Read. */
@Composable
fun readingStatusChoices(): List<Pair<String, String>> = listOf(
    "unread" to stringResource(R.string.browse_status_unread), "want_to_read" to stringResource(R.string.browse_status_want_to_read),
    "reading" to stringResource(R.string.browse_status_reading), "on_hold" to stringResource(R.string.browse_status_on_hold),
    "rereading" to stringResource(R.string.browse_status_rereading), "finished" to stringResource(R.string.browse_status_finished),
    "abandoned" to stringResource(R.string.browse_status_abandoned),
)

@Composable
fun statusLabel(status: String): String? = if (status == "unread") null else readingStatusChoices().firstOrNull { it.first == status }?.second

/** "★ 4.5" for a rating in half stars. */
fun stars(halves: Int?): String? = halves?.let { "★ " + if (it % 2 == 0) "${it / 2}" else "${it / 2}.5" }

/** One title in any of the browsing lists (ADR-0174): cover, title, authors, series, then chips and a gold star. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TitleRowItem(vm: BrowseViewModel, row: LTitleRow, onClick: () -> Unit, showNumber: Boolean = false) {
    val name = if (showNumber && row.seriesIndex != null) "${bookNumber(row.seriesIndex)} ${row.title}" else row.title
    val series = row.series.firstOrNull()?.let { s -> s + (row.seriesIndex?.let { " · ${bookNumber(it).removePrefix("#")}" } ?: "") }
    val look = Litara.extras
    val type = MaterialTheme.typography
    val afterHours = look.afterHours
    val titleStyle = when {
        afterHours -> type.titleLarge
        look.readingRoom -> type.titleMedium.copy(fontFamily = FrauncesFamily)
        else -> type.titleMedium
    }
    val seriesStyle = if (look.readingRoom && !afterHours) type.bodySmall.copy(fontFamily = FrauncesFamily, fontStyle = FontStyle.Italic) else type.bodySmall
    Row(
        Modifier.testTag(BrowseTags.title(row.id)).fillMaxWidth().clickable(onClick = onClick)
            .padding(horizontal = if (afterHours) 0.dp else 12.dp, vertical = if (afterHours) 14.dp else 10.dp),
        horizontalArrangement = Arrangement.spacedBy(if (afterHours) 16.dp else 12.dp),
    ) {
        BookCover(vm.coverUrl(row.id, audio = usesAudioCover(row.editionCount, row.recordingCount)), vm.covers, null, row.title, row.authors.firstOrNull(),
            width = if (afterHours) 65 else 56, progress = row.progress)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(name, style = titleStyle, maxLines = if (afterHours) 3 else 2, overflow = TextOverflow.Ellipsis)
            if (row.authors.isNotEmpty()) Text(row.authors.joinToString(", "), style = if (afterHours) type.bodyMedium else type.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (!showNumber && series != null) Text(series,
                color = if (afterHours) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.primary,
                maxLines = 1, overflow = TextOverflow.Ellipsis, style = seriesStyle)
            FlowRow(Modifier.fillMaxWidth().padding(top = 4.dp), horizontalArrangement = Arrangement.spacedBy(5.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                row.ebookFormats().forEach { LitaraChip(it.uppercase()) }
                if (row.recordingCount > 0) LitaraChip(row.audioFormatLabel() ?: stringResource(R.string.browse_chip_audio), ChipTone.AUDIO, Icons.Outlined.Headphones)
                if (row.physicalCopyCount > 0) LitaraChip(stringResource(R.string.browse_chip_paper))
                val status = if (afterHours && row.status == "unread") stringResource(R.string.browse_status_unread) else statusLabel(row.status)
                status?.let { label ->
                    LitaraChip(label, when (row.status) { "finished" -> ChipTone.DONE; "reading", "rereading" -> ChipTone.READING; else -> ChipTone.PLAIN })
                }
                row.ratingHalves?.let { h -> RatingTag(if (h % 2 == 0) "${h / 2}" else "${h / 2}.5", Modifier.align(Alignment.CenterVertically)) }
            }
        }
    }
    HorizontalDivider(Modifier.padding(horizontal = if (afterHours) 0.dp else 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TitlesSection(nav: BrowseNav, vm: TitlesViewModel = hiltViewModel()) {
    val query by vm.query.collectAsStateWithLifecycle()
    val list by vm.list.collectAsStateWithLifecycle()
    var filtering by rememberSaveable { mutableStateOf(false) }
    val scroll = rememberLazyListState()
    val libraries by vm.libraries.collectAsStateWithLifecycle()
    val sortName = stringResource(SORT_LABELS.getValue(query.sort))
    LibraryBar(
        count = if (list.loaded) pluralStringResource(R.plurals.browse_title_count, list.total.toInt(), list.total.toInt()) else null,
        query = query.q, onQuery = { vm.change(query.copy(q = it)) }, searchLabel = stringResource(R.string.browse_search_titles),
    ) {
        // The library choice lives in Filters, so a chosen library marks the icon like any filter.
        val filters = query.filterCount + if (query.libraryId != null) 1 else 0
        BarIcon(Icons.Filled.FilterList,
            if (filters == 0) stringResource(R.string.browse_filters) else stringResource(R.string.browse_filters_count, filters),
            Modifier.testTag(BrowseTags.FILTERS), dot = filters > 0) { filtering = true }
        BarChoice(Icons.AutoMirrored.Filled.Sort, stringResource(R.string.browse_sort, sortName),
            TitleQuery.SORTS.map { it to stringResource(SORT_LABELS.getValue(it)) }, query.sort, { vm.change(query.copy(sort = it)) },
            Modifier.testTag(BrowseTags.SORT)) { close ->
            BarMenuEntry(stringResource(R.string.browse_ascending), !query.descending) { close(); vm.change(query.copy(descending = false)) }
            BarMenuEntry(stringResource(R.string.browse_descending), query.descending) { close(); vm.change(query.copy(descending = true)) }
        }
    }
    // Pulled down, the list reloads without a refresh button taking room in the bar.
    var refreshing by remember { mutableStateOf(false) }
    // Ends once the reload has come back, or soon if it never started.
    LaunchedEffect(refreshing, list.loading) { if (refreshing && !list.loading) { delay(400); refreshing = false } }
    PullToRefreshBox(refreshing, { refreshing = true; vm.reload() }, Modifier.fillMaxSize().padding(bottom = 4.dp)) {
        val results: @Composable () -> Unit = {
            LazyColumn(Modifier.fillMaxSize(), state = scroll) {
                items(list.items, key = { it.id }) { row -> TitleRowItem(vm, row, { TitleNeighbours.remember(list.items.map { it.id }); nav.title(row.id) }) }
                pagedFooter(list, vm::message, { EmptyNote(stringResource(R.string.browse_nothing)) }, vm::loadMore)
            }
        }
        if (Litara.extras.afterHours) results()
        else LitaraPanel(Modifier.fillMaxSize(), padding = 0) { results() }
    }
    if (filtering) FilterDialog(query, libraries, onDismiss = { filtering = false }, onApply = { vm.change(it); filtering = false },
        onRules = { vm.change(it); filtering = false; vm.editRules() })
    val rules by vm.rules.collectAsStateWithLifecycle()
    rules?.let { edit ->
        val next = vm.queryWith(edit.draft)
        RuleEditorDialog(
            title = stringResource(R.string.rule_title_search), edit = edit, saveLabel = stringResource(R.string.browse_filters_apply),
            problem = when {
                next == null -> stringResource(R.string.rule_incomplete)
                !next.withinFilterLimits() -> stringResource(R.string.rule_too_much)
                else -> null
            },
            onDraft = vm::draftRules, onSave = vm::applyRules, onDismiss = vm::closeRules,
            suggestAuthors = vm::authorSuggestions,
        )
    }
}

@Composable
private fun Choice(label: String, value: String?, options: List<Pair<String?, String>>, onValue: (String?) -> Unit) {
    val all = listOf<Pair<String?, String>>(null to stringResource(R.string.browse_any)) + options
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f))
        Chooser(all.firstOrNull { it.first == value }?.second ?: value.orEmpty(), all, onValue)
    }
}

@Composable
private fun TextFilter(label: String, value: String, modifier: Modifier = Modifier, onValue: (String) -> Unit) =
    OutlinedTextField(value, onValue, label = { Text(label) }, singleLine = true, modifier = modifier.fillMaxWidth())

@Composable
private fun FilterDialog(start: TitleQuery, libraries: List<LLibraryName>, onDismiss: () -> Unit, onApply: (TitleQuery) -> Unit, onRules: (TitleQuery) -> Unit) {
    var q by remember { mutableStateOf(start) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.browse_filters)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.browse_filters_note), style = MaterialTheme.typography.bodySmall)
                val ruleCount = if (q.rules == null) 0 else countRules(q.ruleTree())
                ActionButton(Icons.Filled.AccountTree,
                    if (ruleCount == 0) stringResource(R.string.rule_open) else stringResource(R.string.rule_open_count, ruleCount),
                    Modifier.testTag(BrowseTags.RULES_OPEN)) { onRules(q) }
                if (!q.withinFilterLimits()) Text(stringResource(R.string.rule_too_much), color = MaterialTheme.colorScheme.error)
                if (libraries.size > 1 || q.libraryId != null) {
                    Box(Modifier.testTag(BrowseTags.LIBRARY)) {
                        Choice(stringResource(R.string.bar_library), q.libraryId, libraries.map { it.id to it.name }) { q = q.copy(libraryId = it) }
                    }
                }
                Choice(stringResource(R.string.browse_filter_kind), q.mediaKind,
                    listOf("ebook" to stringResource(R.string.browse_kind_ebook), "audio" to stringResource(R.string.browse_kind_audio))) { q = q.copy(mediaKind = it) }
                Choice(stringResource(R.string.browse_filter_status), q.status, readingStatusChoices()) { q = q.copy(status = it) }
                Choice(stringResource(R.string.browse_filter_rated), q.rated,
                    listOf("rated" to stringResource(R.string.browse_rated), "unrated" to stringResource(R.string.browse_unrated))) { q = q.copy(rated = it) }
                Choice(stringResource(R.string.browse_filter_format), q.format.ifBlank { null },
                    listOf("epub", "kepub", "pdf", "mobi", "azw3", "fb2", "cbz", "cbr", "cb7", "audio").map { it to it.uppercase() }) { q = q.copy(format = it.orEmpty()) }
                TextFilter(stringResource(R.string.browse_filter_author), q.author, Modifier.testTag(BrowseTags.FILTER_AUTHOR)) { q = q.copy(author = it) }
                TextFilter(stringResource(R.string.browse_filter_series), q.series) { q = q.copy(series = it) }
                TextFilter(stringResource(R.string.browse_filter_publisher), q.publisher) { q = q.copy(publisher = it) }
                TextFilter(stringResource(R.string.browse_filter_language), q.language) { q = q.copy(language = it) }
                ActionButton(Icons.Filled.Close, stringResource(R.string.browse_filters_clear)) { q = q.cleared() }
            }
        },
        confirmButton = {
            TextButton({ onApply(q) }, Modifier.testTag(BrowseTags.FILTER_APPLY), enabled = q.withinFilterLimits()) {
                Text(stringResource(R.string.browse_filters_apply))
            }
        },
        dismissButton = { TextButton(onDismiss) { Text(stringResource(R.string.browse_cancel)) } },
    )
}
