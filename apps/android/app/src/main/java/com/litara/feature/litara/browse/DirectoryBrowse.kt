package com.litara.feature.litara.browse

import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.style.TextOverflow
import com.litara.core.litara.LDirectoryCover
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraPanel
import android.app.Application
import android.content.ContentResolver
import android.net.Uri
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import com.litara.ui.theme.LitaraFilterChip as FilterChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.ChangedElsewhereException
import com.litara.core.litara.LContinueTarget
import com.litara.core.litara.LDirectoryChange
import com.litara.core.litara.LitaraHttpException
import com.litara.core.litara.PersonalEdits
import com.litara.core.litara.LDirectoryAuthor
import com.litara.core.litara.LDirectoryDetails
import com.litara.core.litara.LDirectorySeries
import com.litara.core.litara.LFollowList
import com.litara.core.litara.LMissingBooks
import com.litara.core.litara.LTitleRow
import com.litara.core.litara.PageResult
import com.litara.core.litara.PagedList
import com.litara.core.litara.PagedState
import com.litara.core.litara.SERIES_SHOWS
import com.litara.core.litara.SERIES_SORTS
import com.litara.core.litara.SeriesNote
import com.litara.core.litara.SeriesPlace
import com.litara.core.litara.SeriesSummary
import com.litara.core.litara.releaseWords
import com.litara.core.litara.seriesNote
import com.litara.core.litara.seriesSummary
import com.litara.core.litara.bookNumber
import com.litara.core.litara.groupBySeries
import com.litara.core.litara.listedAuthorName
import com.litara.core.litara.missingNumbers
import com.litara.core.litara.readingOrder
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

// ---- the author and series directories (ADR-0100, ADR-0101) ------------------------------------------------------

/** [show] narrows the series list (ADR-0150); the author directory leaves it at "all". */
data class DirectoryQuery(val q: String = "", val sort: String, val letter: String? = null, val show: String = "all")

abstract class DirectoryViewModel<T>(app: Application, repo: LitaraRepository, defaultSort: String, keyOf: (T) -> Any) : BrowseViewModel(app, repo) {
    private val _query = MutableStateFlow(DirectoryQuery(sort = defaultSort))
    val query: StateFlow<DirectoryQuery> = _query.asStateFlow()
    private val _list = MutableStateFlow(PagedState<T>())
    val list: StateFlow<PagedState<T>> = _list.asStateFlow()
    private val paged = PagedList<T>(keyOf) { _list.value = it }
    private var loading: Job? = null

    /** The first letters that have entries; only the author directory reports them. */
    private val _letters = MutableStateFlow(emptyList<String>())
    val letters: StateFlow<List<String>> = _letters.asStateFlow()

    protected abstract suspend fun page(query: DirectoryQuery, page: Int): Pair<PageResult<T>, List<String>>

    fun start() { if (loading == null) reload() }

    fun change(query: DirectoryQuery) {
        if (query == _query.value) return
        val typing = query.q != _query.value.q
        _query.value = query
        reload(if (typing) 350 else 0)
    }

    fun reload(afterMs: Long = 0) {
        loading?.cancel()
        val query = _query.value
        loading = viewModelScope.launch {
            delay(afterMs)
            paged.reset { n -> page(query, n).also { (_, letters) -> _letters.value = letters }.first }
        }
    }

    fun loadMore() { viewModelScope.launch { paged.loadMore() } }
}

@HiltViewModel
class AuthorsViewModel @Inject constructor(app: Application, repo: LitaraRepository) :
    DirectoryViewModel<LDirectoryAuthor>(app, repo, "last", { it.name.lowercase() }) {
    override suspend fun page(query: DirectoryQuery, page: Int) =
        client().authors(query.q, query.sort, query.letter, page).let { PageResult(it.items, it.total) to it.letters }
}

@HiltViewModel
class SeriesListViewModel @Inject constructor(app: Application, repo: LitaraRepository) :
    DirectoryViewModel<LDirectorySeries>(app, repo, "name", { it.name.lowercase() }) {
    override suspend fun page(query: DirectoryQuery, page: Int) =
        client().seriesList(query.q, query.sort, page, show = query.show).let { PageResult(it.items, it.total) to emptyList<String>() }
}

@Composable
fun AuthorsSection(nav: BrowseNav, vm: AuthorsViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.start() }
    val query by vm.query.collectAsStateWithLifecycle()
    val list by vm.list.collectAsStateWithLifecycle()
    val letters by vm.letters.collectAsStateWithLifecycle()
    val sorts = listOf("last" to stringResource(R.string.browse_sort_last_name), "first" to stringResource(R.string.browse_sort_first_name))
    LibraryBar(
        count = if (list.loaded) pluralStringResource(R.plurals.browse_author_count, list.total.toInt(), list.total.toInt()) else null,
        query = query.q, onQuery = { vm.change(query.copy(q = it)) }, searchLabel = stringResource(R.string.browse_search_authors),
    ) {
        // A letter belongs to the sorted name, so changing the sort clears it.
        BarChoice(Icons.AutoMirrored.Filled.Sort, stringResource(R.string.browse_sort, sorts.first { it.first == query.sort }.second),
            sorts, query.sort, { vm.change(query.copy(sort = it, letter = null)) })
    }
    if (letters.isNotEmpty()) {
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            FilterChip(query.letter == null, { vm.change(query.copy(letter = null)) }, { Text(stringResource(R.string.browse_all_letters)) })
            letters.forEach { l -> FilterChip(query.letter == l, { vm.change(query.copy(letter = l)) }, { Text(l) }) }
        }
    }
    LazyColumn(Modifier.fillMaxSize()) {
        items(list.items, key = { it.name.lowercase() }) { a ->
            EntryRow(
                a.name,
                listOf(pluralStringResource(R.plurals.browse_book_count, a.titles.toInt(), a.titles.toInt()) +
                    if (a.seriesCount > 0) " · " + pluralStringResource(R.plurals.browse_series_count, a.seriesCount.toInt(), a.seriesCount.toInt()) else ""),
                { nav.author(a.name) }, Modifier.testTag(BrowseTags.author(a.name)),
                leading = { Portrait(a.name, a.photoVersion?.let { vm.authorPhotoUrl(a.name, it) }, vm.covers, null) },
            )
        }
        pagedFooter(list, vm::message, { EmptyNote(stringResource(if (query.q.isBlank() && query.letter == null) R.string.browse_none_yet else R.string.browse_nothing)) }, vm::loadMore)
    }
}

@Composable
fun SeriesSection(nav: BrowseNav, vm: SeriesListViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.start() }
    val query by vm.query.collectAsStateWithLifecycle()
    val list by vm.list.collectAsStateWithLifecycle()
    val sortNames = mapOf(
        "name" to R.string.browse_sort_name, "titles" to R.string.browse_sort_most, "missing" to R.string.series_sort_missing,
        "next" to R.string.series_sort_next, "progress" to R.string.series_sort_progress, "added" to R.string.series_sort_added,
    )
    val showNames = mapOf(
        "all" to R.string.series_show_all, "missing" to R.string.series_show_missing, "new" to R.string.series_show_new,
        "coming" to R.string.series_show_coming, "unfinished" to R.string.series_show_unfinished, "finished" to R.string.series_show_finished,
        "unmatched" to R.string.series_show_unmatched,
    )
    val sorts = SERIES_SORTS.map { it to stringResource(sortNames.getValue(it)) }
    val shows = SERIES_SHOWS.map { it to stringResource(showNames.getValue(it)) }
    LibraryBar(
        count = if (list.loaded) pluralStringResource(R.plurals.browse_series_count, list.total.toInt(), list.total.toInt()) else null,
        query = query.q, onQuery = { vm.change(query.copy(q = it)) }, searchLabel = stringResource(R.string.browse_search_series),
    ) {
        BarChoice(Icons.Filled.FilterList, stringResource(R.string.bar_show, shows.first { it.first == query.show }.second),
            shows, query.show, { vm.change(query.copy(show = it)) }, Modifier.testTag(BrowseTags.SERIES_SHOW), dot = query.show != "all")
        BarChoice(Icons.AutoMirrored.Filled.Sort, stringResource(R.string.browse_sort, sorts.first { it.first == query.sort }.second),
            sorts, query.sort, { vm.change(query.copy(sort = it)) })
    }
    val afterHours = Litara.extras.afterHours
    val results: @Composable () -> Unit = {
        LazyColumn(Modifier.fillMaxSize().then(if (afterHours) Modifier.padding(bottom = 4.dp) else Modifier),
            verticalArrangement = Arrangement.spacedBy(if (afterHours) 12.dp else 0.dp)) {
            items(list.items, key = { it.name.lowercase() }) { s -> SeriesRow(vm, s) { nav.series(s.name) } }
            pagedFooter(list, vm::message, { EmptyNote(stringResource(if (query.q.isBlank() && query.show == "all") R.string.browse_none_yet else R.string.browse_nothing)) }, vm::loadMore)
        }
    }
    if (afterHours) results()
    else LitaraPanel(Modifier.fillMaxSize().padding(bottom = 4.dp), padding = 0) { results() }
}

/** One series in the list: name, authors and count, its covers in a line, and how far the caller is through it. */
@Composable
private fun SeriesRow(vm: BrowseViewModel, s: LDirectorySeries, onClick: () -> Unit) {
    val look = Litara.extras
    val rr = look.readingRoom
    val scheme = MaterialTheme.colorScheme
    // Older servers send no covers: the one cover that stands for the series is shown alone.
    val covers = s.covers.ifEmpty { listOfNotNull(s.coverTitleId.takeIf { it.isNotBlank() }?.let { LDirectoryCover(it, s.name) }) }
    if (look.afterHours) {
        AfterHoursSeriesRow(vm, s, covers, onClick)
        return
    }
    Column(
        Modifier.testTag(BrowseTags.series(s.name)).fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Column(Modifier.weight(1f)) {
                Text(s.name, style = MaterialTheme.typography.titleMedium.let { if (rr) it.copy(fontFamily = FrauncesFamily) else it },
                    maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (s.authors.isNotEmpty()) Text(s.authors.joinToString(", "), color = scheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.bodySmall.let { if (rr) it.copy(fontFamily = FrauncesFamily, fontStyle = FontStyle.Italic) else it })
            }
            Text(pluralStringResource(R.plurals.browse_book_count, s.titles.toInt(), s.titles.toInt()), style = MaterialTheme.typography.bodySmall,
                color = scheme.onSurfaceVariant)
        }
        SeriesCovers(vm, s, covers, width = 54)
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            LinearProgressIndicator(
                progress = { if (s.titles > 0) (s.finished.toFloat() / s.titles).coerceIn(0f, 1f) else 0f },
                modifier = Modifier.width(90.dp).height(5.dp),
                color = if (rr) Litara.extras.brass else Litara.extras.ok, trackColor = scheme.outlineVariant, drawStopIndicator = {},
            )
            Text(stringResource(R.string.series_finished_of, s.finished.toInt(), s.titles.toInt()), style = MaterialTheme.typography.bodySmall,
                color = scheme.onSurfaceVariant, modifier = Modifier.weight(1f))
            seriesNote(s)?.let { Text(seriesNoteText(it), style = MaterialTheme.typography.labelMedium, color = scheme.primary, maxLines = 1) }
        }
    }
    HorizontalDivider(Modifier.padding(horizontal = 12.dp), color = scheme.outlineVariant)
}

@Composable
private fun SeriesCovers(vm: BrowseViewModel, series: LDirectorySeries, covers: List<LDirectoryCover>, width: Int) {
    val scheme = MaterialTheme.colorScheme
    Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
        covers.forEach { c ->
            BookCover(vm.coverUrl(c.titleId, audio = c.medium == "audio"), vm.covers, null, c.title, series.authors.firstOrNull(), width = width)
        }
        val rest = series.titles - covers.size
        if (rest > 0) {
            val more = stringResource(R.string.series_more_covers_description, rest.toInt())
            Box(
                Modifier.size(width.dp, (width * 3 / 2).dp).border(1.dp, scheme.outlineVariant, RoundedCornerShape(4.dp))
                    .semantics { contentDescription = more },
                contentAlignment = Alignment.Center,
            ) {
                Text(stringResource(R.string.series_more_covers, rest.toInt()), style = MaterialTheme.typography.titleSmall, color = scheme.onSurfaceVariant)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AfterHoursSeriesRow(vm: BrowseViewModel, series: LDirectorySeries, covers: List<LDirectoryCover>, onClick: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val typography = MaterialTheme.typography
    LitaraPanel(
        Modifier.testTag(BrowseTags.series(series.name)).fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onClick),
        padding = 14,
    ) {
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val cells = maxOf(4, covers.size + if (series.titles > covers.size) 1 else 0)
            val width = ((maxWidth - 7.dp * (cells - 1)) / cells).value.toInt().coerceIn(1, 96)
            SeriesCovers(vm, series, covers, width)
        }
        Row(Modifier.fillMaxWidth().padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(series.name, style = typography.titleLarge, modifier = Modifier.weight(1f))
            Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, contentDescription = null, tint = scheme.onSurfaceVariant)
        }
        if (series.authors.isNotEmpty()) {
            Text(series.authors.joinToString(", "), color = scheme.onSurfaceVariant, style = typography.bodyMedium)
        }
        FlowRow(
            Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 7.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.Start), verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(pluralStringResource(R.plurals.browse_book_count, series.titles.toInt(), series.titles.toInt()), style = typography.bodySmall,
                color = scheme.onSurfaceVariant)
            Text(stringResource(R.string.series_finished_of, series.finished.toInt(), series.titles.toInt()), style = typography.bodySmall,
                color = scheme.onSurfaceVariant)
        }
        LinearProgressIndicator(
            progress = { if (series.titles > 0) (series.finished.toFloat() / series.titles).coerceIn(0f, 1f) else 0f },
            modifier = Modifier.fillMaxWidth().height(5.dp),
            color = Litara.extras.brass, trackColor = scheme.outlineVariant, drawStopIndicator = {},
        )
        seriesNote(series)?.let {
            Text(seriesNoteText(it), style = typography.labelMedium, color = scheme.primary, modifier = Modifier.padding(top = 6.dp))
        }
    }
}

@Composable
private fun seriesNoteText(note: SeriesNote): String = when (note) {
    is SeriesNote.New -> stringResource(R.string.series_note_new, note.count.toInt())
    is SeriesNote.Coming -> if (note.date.isEmpty()) stringResource(R.string.series_note_coming_undated)
        else stringResource(R.string.series_note_coming, releaseWords(note.date, withYear = note.date.length == 4))
    is SeriesNote.Missing -> stringResource(R.string.series_note_missing, note.count.toInt())
}

// ---- one author or one series -------------------------------------------------------------------------------------

data class MemberUi(
    val loading: Boolean = true,
    val error: String? = null,
    val titles: List<LTitleRow> = emptyList(),
    /** Saved introduction, biography, description and photo; null while loading or when they could not be read. */
    val details: LDirectoryDetails? = null,
    val missing: LMissingBooks? = null,
    val next: LContinueTarget? = null,
    /** The open editor for the shared details, or null. */
    val editor: EditorUi? = null,
    /** A series' online list is being read again, and what went wrong the last time. */
    val checking: Boolean = false,
    val checkNote: String? = null,
    /** What the reader follows, for the Follow button (ADR-0150); null until read. */
    val follows: LFollowList? = null,
    val followBusy: Boolean = false,
)

/** [saved] counts the changes the server accepted, so the editor can close the field that was being typed. */
data class EditorUi(val busy: Boolean = false, val note: String? = null, val saved: Int = 0)

/** The largest photo the server takes. */
private const val MAX_PHOTO_BYTES = 10 shl 20

/** The books of one author or series, read the way the web reads them, with the saved details beside them. */
abstract class MemberViewModel(app: Application, repo: LitaraRepository, saved: SavedStateHandle, private val series: Boolean) : BrowseViewModel(app, repo) {
    val name: String = Uri.decode(saved.get<String>("name").orEmpty())
    private val _ui = MutableStateFlow(MemberUi())
    val ui: StateFlow<MemberUi> = _ui.asStateFlow()

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val titles = client().titlesBy(if (series) "series" else "author", name)
                _ui.update { it.copy(loading = false, titles = titles) }
                if (titles.isEmpty()) return@launch
                // The extras must not hide the books when one of them fails.
                coroutineScope {
                    val details = async { optional { client().directoryDetails(if (series) "series" else "authors", name) } }
                    val missing = async { if (series) optional { client().missingBooks(name) } else null }
                    val next = async { optional { client().continueReading(if (series) "series" else "author", name) } }
                    val follows = async { optional { client().follows() } }
                    _ui.update { it.copy(details = details.await(), missing = missing.await(), next = next.await(), follows = follows.await()) }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    private val edits = PersonalEdits()
    private val kind = if (series) "series" else "authors"

    /** Only an administrator can change shared details; the server also checks that they can see the author or series. */
    val canEdit: Boolean get() = repo.currentIdentity?.user?.isAdmin == true

    fun openEditor() = _ui.update { it.copy(editor = EditorUi()) }

    fun closeEditor() = _ui.update { it.copy(editor = null) }

    private fun editNote(note: String?) = _ui.update { it.copy(editor = it.editor?.copy(busy = false, note = note)) }

    /** Runs one edit. The fields and the photo share a revision, so only one is under way at a time. */
    private fun edit(block: suspend (LDirectoryDetails) -> LDirectoryDetails) {
        val details = _ui.value.details ?: return
        if (_ui.value.editor?.busy != false) return
        _ui.update { it.copy(editor = it.editor?.copy(busy = true, note = null)) }
        viewModelScope.launch {
            try {
                val next = block(details)
                _ui.update { it.copy(details = next, editor = it.editor?.copy(busy = false, saved = it.editor.saved + 1)) }
                if (series) optional { client().missingBooks(name) }?.let { m -> _ui.update { it.copy(missing = m) } }
            } catch (e: CancellationException) {
                throw e
            } catch (_: ChangedElsewhereException) {
                // Changed or locked elsewhere: show what is saved now, so the next try starts from it.
                optional { client().directoryDetails(kind, name) }?.let { d -> _ui.update { it.copy(details = d) } }
                editNote(text(R.string.directory_changed))
            } catch (e: LitaraHttpException) {
                editNote(if (e.status == 422 || e.status == 400) text(R.string.directory_refused, e.problem.detail) else message(e))
            } catch (e: Exception) {
                editNote(message(e))
            }
        }
    }

    /** Reads the series' online list again now (ADR-0150). Only an administrator may. */
    fun checkNow() {
        if (!series || _ui.value.checking) return
        _ui.update { it.copy(checking = true, checkNote = null) }
        viewModelScope.launch {
            try {
                val m = client().checkMissingBooks(name)
                _ui.update { it.copy(checking = false, missing = m) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: LitaraHttpException) {
                _ui.update { it.copy(checking = false, checkNote = e.problem.detail.takeIf { d -> d.isNotBlank() } ?: message(e)) }
            } catch (e: Exception) {
                _ui.update { it.copy(checking = false, checkNote = message(e)) }
            }
        }
    }

    /** Follows or stops following this author or series under [shown], the name it is listed by (ADR-0150). */
    fun setFollow(shown: String, follow: Boolean) {
        if (_ui.value.followBusy) return
        _ui.update { it.copy(followBusy = true) }
        viewModelScope.launch {
            try {
                val f = client().setFollow(if (series) "series" else "author", shown, follow)
                _ui.update { it.copy(followBusy = false, follows = f) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(followBusy = false, error = message(e)) }
            }
        }
    }

    fun save(change: LDirectoryChange) = edit { edits.saveDirectory(client(), kind, name, it.revision, change) }

    fun photoFromUrl(url: String) = edit { edits.authorPhotoFromUrl(client(), name, it.revision, url) }

    /** Reads the chosen picture and uploads it. The server checks it again and stores its own copy. */
    fun uploadPhoto(resolver: ContentResolver, picked: Uri) {
        val details = _ui.value.details ?: return
        viewModelScope.launch {
            val type = resolver.getType(picked)
            if (type !in PHOTO_TYPES) return@launch editNote(text(R.string.directory_photo_type))
            val bytes = try {
                withContext(Dispatchers.IO) { resolver.openInputStream(picked)?.use { readAtMost(it, MAX_PHOTO_BYTES + 1) } }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                null
            }
            when {
                bytes == null -> editNote(text(R.string.directory_photo_unreadable))
                bytes.size > MAX_PHOTO_BYTES -> editNote(text(R.string.directory_photo_large))
                _ui.value.details?.revision != details.revision -> editNote(text(R.string.directory_changed))
                else -> edit { edits.uploadAuthorPhoto(client(), name, it.revision, bytes, type!!) }
            }
        }
    }

    private suspend fun <T> optional(block: suspend () -> T): T? = try { block() } catch (e: CancellationException) { throw e } catch (e: Exception) {
        android.util.Log.w("LitaraBrowse", "optional details failed", e)
        null
    }
}

@HiltViewModel
class AuthorViewModel @Inject constructor(app: Application, repo: LitaraRepository, saved: SavedStateHandle) : MemberViewModel(app, repo, saved, series = false)

@HiltViewModel
class SeriesViewModel @Inject constructor(app: Application, repo: LitaraRepository, saved: SavedStateHandle) : MemberViewModel(app, repo, saved, series = true)

private val PHOTO_TYPES = setOf("image/jpeg", "image/png", "image/webp")

/** At most [limit] bytes, so a very large file is never read whole. */
private fun readAtMost(input: java.io.InputStream, limit: Int): ByteArray {
    val out = java.io.ByteArrayOutputStream()
    val buffer = ByteArray(64 * 1024)
    while (out.size() < limit) {
        val n = input.read(buffer, 0, minOf(buffer.size, limit - out.size()))
        if (n < 0) break
        out.write(buffer, 0, n)
    }
    return out.toByteArray()
}

/** Names the provider a saved value or a missing-books list came from, linking to the record (ADR-0106). */
@Composable
private fun Credit(text: String, url: String?) {
    val links = LocalUriHandler.current
    TextButton({ url?.let { runCatching { links.openUri(it) } } }, enabled = url?.startsWith("https://") == true) {
        Text(text, style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
private fun providerName(provider: String) = when (provider) {
    "hardcover" -> "Hardcover"
    "open_library" -> "Open Library"
    else -> provider
}

@Composable
private fun SavedText(details: LDirectoryDetails?, field: String) {
    val text = details?.text(field) ?: return
    Column {
        Text(text, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(vertical = 4.dp))
        val provider = details.providerOf(field) ?: return@Column
        Credit(stringResource(R.string.browse_credit, providerName(provider)), details.fields.first { it.field == field }.providerUrl)
    }
}

@Composable
private fun ContinueButton(next: LContinueTarget?, nav: BrowseNav) {
    if (next == null) return
    val id = next.titleId
    if (id == null) {
        EmptyNote(stringResource(R.string.browse_all_finished))
        return
    }
    Button({ nav.title(id) }, Modifier.fillMaxWidth()) {
        Text(stringResource(if (next.state == "reading") R.string.browse_continue else R.string.browse_start, next.title.orEmpty()))
    }
}

@Composable
private fun EditDetailsButton(onClick: () -> Unit) =
    ActionButton(Icons.Filled.Edit, stringResource(R.string.directory_edit), Modifier.testTag(BrowseTags.DIRECTORY_EDIT), onClick = onClick)

@Composable
fun AuthorScreen(nav: BrowseNav, vm: AuthorViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { if (vm.ui.value.editor == null) vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    DirectoryEditorDialog(vm, ui, series = false)
    // Another spelling, or a name merged into this author, shows under the name they are listed by (ADR-0144).
    val shown = listedAuthorName(vm.name, ui.details, ui.titles)
    BrowsePage(shown, nav.back) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        val photo = ui.details?.photo
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                photo?.version?.let { v ->
                    Portrait(shown, vm.authorPhotoUrl(vm.name, v), vm.covers, stringResource(R.string.browse_photo_of, shown), size = 120)
                    photo.provider?.let { p -> Credit(stringResource(R.string.browse_credit, providerName(p)), photo.providerUrl) }
                }
                if (vm.canEdit && ui.details != null) EditDetailsButton(vm::openEditor)
                SavedText(ui.details, "introduction")
                ContinueButton(ui.next, nav)
                if (ui.titles.isNotEmpty()) FollowButton("author", shown, ui.follows, ui.followBusy) { vm.setFollow(shown, it) }
                SavedText(ui.details, "biography")
            }
        }
        if (!ui.loading && ui.error == null && ui.titles.isEmpty()) item { EmptyNote(stringResource(R.string.browse_gone)) }
        groupBySeries(ui.titles).forEach { group ->
            item(key = "group-" + group.series?.lowercase()) {
                val series = group.series
                if (series == null) {
                    Text(stringResource(R.string.browse_no_series), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp))
                } else {
                    TextButton({ nav.series(series) }) { Text(series, style = MaterialTheme.typography.titleMedium) }
                }
            }
            items(group.titles, key = { it.id }) { t -> TitleRowItem(vm, t, { nav.title(t.id) }, showNumber = group.series != null) }
        }
    }
}

private const val MISSING_COVER_ALPHA = 0.45f

/** "You have 3 of 5 out · 1 new · 2 coming · checked 2 days ago", as on the web (ADR-0150). */
@Composable
private fun SeriesSummaryLine(s: SeriesSummary, checkedAt: String) {
    val parts = buildList {
        add(stringResource(R.string.series_have_of_out, s.have, s.out))
        if (s.fresh > 0) add(stringResource(R.string.series_note_new, s.fresh))
        if (s.coming > 0) add(stringResource(R.string.series_coming_count, s.coming))
        daysSince(checkedAt)?.let { days ->
            add(when (days) {
                0L -> stringResource(R.string.series_checked_today)
                1L -> stringResource(R.string.series_checked_yesterday)
                else -> stringResource(R.string.series_checked_days, days.toInt())
            })
        }
    }
    Text(parts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.testTag(BrowseTags.SERIES_SUMMARY))
}

/** Whole days since an ISO-8601 instant, or null when there is none or it can't be read. */
private fun daysSince(iso: String): Long? = runCatching {
    java.time.Duration.between(java.time.Instant.parse(iso), java.time.Instant.now()).toDays().coerceAtLeast(0)
}.getOrNull()

/** Past this many gaps the page names them in one sentence instead of giving each a row. */
private const val MAX_GAP_ROWS = 12

@Composable
fun SeriesScreen(nav: BrowseNav, vm: SeriesViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { if (vm.ui.value.editor == null) vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    DirectoryEditorDialog(vm, ui, series = true)
    val shown = ui.titles.firstOrNull()?.series?.firstOrNull() ?: vm.name
    val authors = ui.titles.flatMap { it.authors }.distinctBy { it.lowercase() }
    val links = LocalUriHandler.current
    BrowsePage(shown, nav.back) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(Modifier.horizontalScroll(rememberScrollState())) { authors.forEach { a -> TextButton({ nav.author(a) }) { Text(a) } } }
                if (vm.canEdit && ui.details != null) EditDetailsButton(vm::openEditor)
                SavedText(ui.details, "description")
                ContinueButton(ui.next, nav)
                ui.missing?.let { missing -> if (missing.match != null) SeriesSummaryLine(seriesSummary(ui.titles.size, missing), missing.checkedAt) }
                if (vm.canEdit && ui.missing?.match != null) {
                    ActionButton(Icons.Filled.Refresh, stringResource(R.string.series_check_now), Modifier.testTag(BrowseTags.SERIES_CHECK),
                        enabled = !ui.checking, onClick = vm::checkNow)
                    if (ui.checking) LinearProgressIndicator(Modifier.fillMaxWidth())
                    ui.checkNote?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                }
                if (ui.titles.isNotEmpty()) FollowButton("series", shown, ui.follows, ui.followBusy) { vm.setFollow(shown, it) }
                ui.missing?.match?.let { m -> Credit(stringResource(R.string.browse_credit_missing, providerName(m.provider)), m.url) }
            }
        }
        if (!ui.loading && ui.error == null && ui.titles.isEmpty()) item { EmptyNote(stringResource(R.string.browse_gone)) }
        val gaps = if (ui.missing?.match == null) missingNumbers(ui.titles.map { it.seriesIndex }) else emptyList()
        if (gaps.size > MAX_GAP_ROWS) item { EmptyNote(stringResource(R.string.browse_gaps_many, gaps.joinToString { "#$it" })) }
        items(
            readingOrder(ui.titles, ui.missing).filter { it !is SeriesPlace.Gap || gaps.size <= MAX_GAP_ROWS },
            key = {
                when (it) {
                    is SeriesPlace.Book -> it.row.id
                    is SeriesPlace.Gap -> "gap-${it.number}"
                    is SeriesPlace.Missing -> "missing-${it.member.number}"
                }
            },
        ) { place ->
            when (place) {
                is SeriesPlace.Book -> TitleRowItem(vm, place.row, { nav.title(place.row.id) }, showNumber = true)
                is SeriesPlace.Gap -> EmptyNote(stringResource(R.string.browse_gap, "#${place.number}"))
                is SeriesPlace.Missing -> {
                    val m = place.member
                    EntryRow(
                        bookNumber(m.number.toDouble()) + " " + m.title,
                        listOf(
                            m.authors.joinToString(", "),
                            when {
                                m.state == "new" -> stringResource(R.string.browse_new_member, releaseWords(m.released))
                                m.state == "coming" && m.released.isNotEmpty() -> stringResource(R.string.browse_coming_member, releaseWords(m.released))
                                m.state == "coming" -> stringResource(R.string.browse_coming_member_undated)
                                else -> stringResource(R.string.browse_missing_member)
                            },
                        ),
                        if (m.url.startsWith("https://")) ({ runCatching { links.openUri(m.url) }; Unit }) else null,
                        // A book the libraries lack is drawn faded, with words saying so (option A, ADR-0150).
                        leading = { Box(Modifier.alpha(MISSING_COVER_ALPHA)) { BookCover(m.coverVersion?.let { vm.missingCoverUrl(vm.name, m.number, it) }, vm.covers, null, m.title, m.authors.firstOrNull()) } },
                    )
                }
            }
        }
    }
}
