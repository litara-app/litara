package com.litara.feature.litara

import android.app.Application
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CollectionsBookmark
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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
import com.litara.core.litara.LDirectoryAuthor
import com.litara.core.litara.LDirectorySeries
import com.litara.core.litara.LNoteItem
import com.litara.core.litara.LShelf
import com.litara.core.litara.LTitleRow
import com.litara.core.litara.TitleQuery
import com.litara.feature.litara.browse.BookCover
import com.litara.feature.litara.browse.BrowseNav
import com.litara.feature.litara.browse.BrowseSearchField
import com.litara.feature.litara.browse.BrowseTags
import com.litara.feature.litara.browse.BrowseViewModel
import com.litara.feature.litara.browse.EmptyNote
import com.litara.feature.litara.browse.EntryRow
import com.litara.feature.litara.browse.ErrorLine
import com.litara.feature.litara.browse.Portrait
import com.litara.feature.litara.browse.TitleRowItem
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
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

/** The first matches of each kind, and how many there are in all. */
data class Found<T>(val items: List<T> = emptyList(), val total: Long = 0)

data class SearchResults(
    val books: Found<LTitleRow> = Found(),
    val authors: Found<LDirectoryAuthor> = Found(),
    val series: Found<LDirectorySeries> = Found(),
    val shelves: Found<LShelf> = Found(),
    val notes: Found<LNoteItem> = Found(),
) {
    val isEmpty: Boolean get() = listOf(books, authors, series, shelves, notes).all { it.items.isEmpty() }
}

data class SearchUi(
    val query: String = "",
    val loading: Boolean = false,
    /** Null until a search has answered. */
    val results: SearchResults? = null,
    val error: String? = null,
)

private const val BOOKS = 20
private const val OTHERS = 8
private const val SHELF_PAGE = 200

/** One search over books, authors, series, shelves, and highlights and notes. */
@HiltViewModel
class SearchViewModel @Inject constructor(app: Application, repo: LitaraRepository, private val saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(SearchUi(query = saved.get<String>("search-q").orEmpty()))
    val ui: StateFlow<SearchUi> = _ui.asStateFlow()
    private var job: Job? = null

    init { if (_ui.value.query.isNotBlank()) search(0) }

    fun change(query: String) {
        if (query == _ui.value.query) return
        saved["search-q"] = query
        _ui.update { it.copy(query = query, error = null) }
        search(350) // typing waits a moment before it asks the server
    }

    fun retry() = search(0)

    private fun search(afterMs: Long) {
        job?.cancel()
        val query = _ui.value.query.trim()
        if (query.isEmpty()) {
            _ui.update { it.copy(loading = false, results = null) }
            return
        }
        job = viewModelScope.launch {
            delay(afterMs)
            _ui.update { it.copy(loading = true, error = null) }
            try {
                val results = coroutineScope {
                    val books = async { client().titleRows(TitleQuery(q = query), 0, BOOKS).let { Found(it.items, it.total) } }
                    val authors = async { client().authors(query, "last", null, 0, OTHERS).let { Found(it.items, it.total) } }
                    val series = async { client().seriesList(query, "name", 0, OTHERS).let { Found(it.items, it.total) } }
                    val notes = async { client().notes(0, OTHERS, query).let { Found(it.items, it.total) } }
                    // The server has no search over shelves, so their names are matched here.
                    val shelves = async {
                        val matched = client().shelves(0, SHELF_PAGE).items.filter { matchesSearch(query, listOfNotNull(it.data?.name)) }
                        Found(matched, matched.size.toLong())
                    }
                    SearchResults(books.await(), authors.await(), series.await(), shelves.await(), notes.await())
                }
                _ui.update { it.copy(loading = false, results = results) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, results = null, error = message(e)) }
            }
        }
    }
}

@Composable
private fun Heading(label: Int, found: Found<*>) {
    val count = if (found.total > found.items.size) stringResource(R.string.search_shown_of, found.items.size, found.total.toInt())
    else found.total.toString()
    Text(stringResource(label) + " · " + count, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 16.dp, bottom = 4.dp))
}

@Composable
fun SearchTab(nav: BrowseNav, vm: SearchViewModel = hiltViewModel()) {
    val ui by vm.ui.collectAsStateWithLifecycle()
    BrowseSearchField(ui.query, vm::change, stringResource(R.string.search_everything))
    if (ui.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
    ui.error?.let { ErrorLine(it, vm::retry) }
    val results = ui.results
    when {
        ui.query.isBlank() -> EmptyNote(stringResource(R.string.search_hint))
        results == null -> Unit
        results.isEmpty -> EmptyNote(stringResource(R.string.search_nothing, ui.query.trim()))
        else -> LazyColumn(Modifier.fillMaxSize().testTag(ShellTags.SEARCH_RESULTS)) {
            if (results.books.items.isNotEmpty()) {
                item { Heading(R.string.search_books_heading, results.books) }
                items(results.books.items, key = { "book-" + it.id }) { row -> TitleRowItem(vm, row, { nav.title(row.id) }) }
            }
            if (results.authors.items.isNotEmpty()) {
                item { Heading(R.string.browse_authors, results.authors) }
                items(results.authors.items, key = { "author-" + it.name.lowercase() }) { a ->
                    EntryRow(a.name, listOf(pluralStringResource(R.plurals.browse_book_count, a.titles.toInt(), a.titles.toInt())),
                        { nav.author(a.name) }, Modifier.testTag(BrowseTags.author(a.name)),
                        leading = { Portrait(a.name, a.photoVersion?.let { vm.authorPhotoUrl(a.name, it) }, vm.covers, null) })
                }
            }
            if (results.series.items.isNotEmpty()) {
                item { Heading(R.string.browse_series, results.series) }
                items(results.series.items, key = { "series-" + it.name.lowercase() }) { s ->
                    EntryRow(s.name, listOf(s.authors.joinToString(", "), pluralStringResource(R.plurals.browse_book_count, s.titles.toInt(), s.titles.toInt())),
                        { nav.series(s.name) }, Modifier.testTag(BrowseTags.series(s.name)),
                        leading = { BookCover(vm.coverUrl(s.coverTitleId, audio = false), vm.covers, null, s.name, s.authors.firstOrNull()) })
                }
            }
            if (results.shelves.items.isNotEmpty()) {
                item { Heading(R.string.browse_shelves, results.shelves) }
                items(results.shelves.items, key = { "shelf-" + it.id }) { s ->
                    val name = s.data?.name.orEmpty()
                    EntryRow(name, listOf(pluralStringResource(R.plurals.browse_book_count, s.visibleTitleCount.toInt(), s.visibleTitleCount.toInt())),
                        { nav.shelf(s.id) }, Modifier.testTag(BrowseTags.shelf(name)),
                        leading = { Icon(Icons.Outlined.CollectionsBookmark, contentDescription = null) })
                }
            }
            if (results.notes.items.isNotEmpty()) {
                item { Heading(R.string.search_notes_heading, results.notes) }
                items(results.notes.items, key = { "note-" + it.annotation.id }) { n -> NoteRow(n) { nav.title(n.titleId) } }
            }
        }
    }
}
