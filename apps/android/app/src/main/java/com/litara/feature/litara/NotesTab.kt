package com.litara.feature.litara

import android.app.Application
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LNoteItem
import com.litara.core.litara.PageResult
import com.litara.core.litara.PagedList
import com.litara.core.litara.PagedState
import com.litara.feature.litara.browse.BrowseSearchField
import com.litara.feature.litara.browse.BrowseViewModel
import com.litara.feature.litara.browse.EmptyNote
import com.litara.feature.litara.browse.pagedFooter
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import javax.inject.Inject

data class NotesQuery(val q: String = "", val kind: String? = null)

/** Highlights, notes and bookmarks from every book (ADR-0099), read a page at a time. */
@HiltViewModel
class NotesViewModel @Inject constructor(app: Application, repo: LitaraRepository, private val saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val _query = MutableStateFlow(NotesQuery(saved.get<String>("notes-q").orEmpty(), saved.get<String>("notes-kind")))
    val query: StateFlow<NotesQuery> = _query.asStateFlow()
    private val _list = MutableStateFlow(PagedState<LNoteItem>())
    val list: StateFlow<PagedState<LNoteItem>> = _list.asStateFlow()
    private val paged = PagedList<LNoteItem>({ it.annotation.id }) { _list.value = it }
    private var loading: Job? = null

    fun change(query: NotesQuery) {
        if (query == _query.value) return
        val typing = query.kind == _query.value.kind
        _query.value = query
        saved["notes-q"] = query.q
        saved["notes-kind"] = query.kind
        reload(if (typing) 350 else 0)
    }

    fun reload(afterMs: Long = 0) {
        loading?.cancel()
        val query = _query.value
        loading = viewModelScope.launch {
            delay(afterMs)
            paged.reset { page -> client().notes(page, q = query.q, kind = query.kind).let { PageResult(it.items, it.total) } }
        }
    }

    fun loadMore() { viewModelScope.launch { paged.loadMore() } }
}

private fun day(value: String): String = runCatching {
    DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).format(Instant.parse(value).atZone(ZoneId.systemDefault()))
}.getOrDefault("")

@Composable
fun noteKind(kind: String): String = stringResource(
    when (kind) {
        "highlight" -> R.string.notes_kind_highlight
        "note" -> R.string.notes_kind_note
        else -> R.string.notes_kind_bookmark
    },
)

/** One highlight, note or bookmark: the words marked, what was written about them, and the book. */
@Composable
fun NoteRow(item: LNoteItem, onClick: () -> Unit) {
    val data = item.annotation.data ?: return
    Column(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(listOf(noteKind(data.kind), day(item.createdAt)).filter { it.isNotBlank() }.joinToString(" · "),
            style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
        if (data.quote.isNotBlank()) Text("“${data.quote}”", style = MaterialTheme.typography.bodyMedium, fontStyle = FontStyle.Italic,
            maxLines = 4, overflow = TextOverflow.Ellipsis)
        if (data.text.isNotBlank()) Text(data.text, style = MaterialTheme.typography.bodyMedium, maxLines = 4, overflow = TextOverflow.Ellipsis)
        Text((listOf(item.title) + item.authors.take(1)).joinToString(" · "), style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.Medium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
    HorizontalDivider()
}

@Composable
fun NotesTab(onBook: (String) -> Unit, vm: NotesViewModel = hiltViewModel()) {
    // Reloaded each time the tab comes back, so a highlight just made in a reader shows.
    LaunchedEffect(Unit) { vm.reload() }
    val query by vm.query.collectAsStateWithLifecycle()
    val list by vm.list.collectAsStateWithLifecycle()
    BrowseSearchField(query.q, { vm.change(query.copy(q = it)) }, stringResource(R.string.notes_search))
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        listOf(null to R.string.browse_all_letters, "highlight" to R.string.notes_filter_highlights, "note" to R.string.notes_filter_notes,
            "bookmark" to R.string.notes_filter_bookmarks).forEach { (kind, label) ->
            FilterChip(query.kind == kind, { vm.change(query.copy(kind = kind)) }, { Text(stringResource(label)) })
        }
    }
    LazyColumn(Modifier.fillMaxSize().testTag(ShellTags.NOTES)) {
        items(list.items, key = { it.annotation.id }) { item -> NoteRow(item) { onBook(item.titleId) } }
        pagedFooter(list, vm::message, {
            EmptyNote(stringResource(if (query == NotesQuery()) R.string.notes_none_yet else R.string.browse_nothing))
        }, vm::loadMore)
    }
}
