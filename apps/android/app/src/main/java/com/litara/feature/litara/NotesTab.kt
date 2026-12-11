package com.litara.feature.litara

import android.app.Application
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.res.pluralStringResource
import com.litara.core.litara.ChangedElsewhereException
import com.litara.core.litara.LAnnotatedTitle
import com.litara.core.litara.LAnnotation
import com.litara.core.litara.LAnnotationDelete
import com.litara.core.litara.LitaraHttpException
import com.litara.core.litara.noteTextWrite
import kotlinx.coroutines.CancellationException
import java.util.UUID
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
import com.litara.ui.theme.LitaraFilterChip as FilterChip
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

data class NotesQuery(val q: String = "", val kind: String? = null, val titleId: String? = null)

/** The note being edited, whether its change is being sent, and what went wrong. */
data class NoteEdit(val item: LNoteItem, val busy: Boolean = false, val error: String? = null)

/** Highlights, notes and bookmarks from every book (ADR-0099), read a page at a time. */
@HiltViewModel
class NotesViewModel @Inject constructor(app: Application, repo: LitaraRepository, private val saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val _query = MutableStateFlow(NotesQuery(saved.get<String>("notes-q").orEmpty(), saved.get<String>("notes-kind"),
        saved.get<String>("notes-title")))
    val query: StateFlow<NotesQuery> = _query.asStateFlow()
    private val _list = MutableStateFlow(PagedState<LNoteItem>())
    val list: StateFlow<PagedState<LNoteItem>> = _list.asStateFlow()
    private val paged = PagedList<LNoteItem>({ it.annotation.id }) { _list.value = it }
    private var loading: Job? = null
    private val _books = MutableStateFlow<List<LAnnotatedTitle>>(emptyList())
    /** The books with notes, for the book filter. */
    val books: StateFlow<List<LAnnotatedTitle>> = _books.asStateFlow()
    private val _editing = MutableStateFlow<NoteEdit?>(null)
    val editing: StateFlow<NoteEdit?> = _editing.asStateFlow()

    fun edit(item: LNoteItem?) { _editing.value = item?.let { NoteEdit(it) } }

    /** Changes a note's words; the place and the marked words stay. */
    fun saveText(text: String) = send { a -> noteTextWrite(a, text.trim())?.let { client().putAnnotation(a.editionId, a.id, it) } }

    fun delete() = send { a -> client().deleteAnnotation(a.editionId, a.id, LAnnotationDelete(UUID.randomUUID().toString(), a.revision, Instant.now().toString())) }

    private fun send(block: suspend (LAnnotation) -> LAnnotation?) {
        val e = _editing.value ?: return
        if (e.busy) return
        _editing.value = e.copy(busy = true, error = null)
        viewModelScope.launch {
            try {
                block(e.item.annotation)
                _editing.value = null
                reload()
                loadBooks()
            } catch (ex: CancellationException) {
                throw ex
            } catch (_: ChangedElsewhereException) {
                _editing.value = e.copy(busy = false, error = text(R.string.notes_changed_elsewhere))
                reload()
            } catch (ex: LitaraHttpException) {
                val changed = ex.status == 409 || ex.status == 412
                _editing.value = e.copy(busy = false, error = if (changed) text(R.string.notes_changed_elsewhere) else message(ex))
                if (changed) reload()
            } catch (ex: Exception) {
                _editing.value = e.copy(busy = false, error = message(ex))
            }
        }
    }

    fun loadBooks() {
        viewModelScope.launch { runCatching { client().annotatedTitles() }.onSuccess { _books.value = it } }
    }

    fun change(query: NotesQuery) {
        if (query == _query.value) return
        val typing = query.kind == _query.value.kind && query.titleId == _query.value.titleId
        _query.value = query
        saved["notes-q"] = query.q
        saved["notes-kind"] = query.kind
        saved["notes-title"] = query.titleId
        reload(if (typing) 350 else 0)
    }

    fun reload(afterMs: Long = 0) {
        loading?.cancel()
        val query = _query.value
        loading = viewModelScope.launch {
            delay(afterMs)
            paged.reset { page -> client().notes(page, q = query.q, kind = query.kind, titleId = query.titleId).let { PageResult(it.items, it.total) } }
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
fun NoteRow(item: LNoteItem, onEdit: (() -> Unit)? = null, onClick: () -> Unit) {
    val data = item.annotation.data ?: return
    Row(verticalAlignment = Alignment.Top) {
    Column(Modifier.weight(1f).clickable(onClick = onClick).padding(vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(listOf(noteKind(data.kind), day(item.createdAt)).filter { it.isNotBlank() }.joinToString(" · "),
            style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
        if (data.quote.isNotBlank()) Text("“${data.quote}”", style = MaterialTheme.typography.bodyMedium, fontStyle = FontStyle.Italic,
            maxLines = 4, overflow = TextOverflow.Ellipsis)
        if (data.text.isNotBlank()) Text(data.text, style = MaterialTheme.typography.bodyMedium, maxLines = 4, overflow = TextOverflow.Ellipsis)
        Text((listOf(item.title) + item.authors.take(1)).joinToString(" · "), style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.Medium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
    if (onEdit != null) IconButton(onEdit, Modifier.testTag(ShellTags.noteEdit(item.annotation.id))) {
        Icon(Icons.Filled.Edit, contentDescription = stringResource(R.string.notes_edit))
    }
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
    val books by vm.books.collectAsStateWithLifecycle()
    val editing by vm.editing.collectAsStateWithLifecycle()
    var picking by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) { vm.loadBooks() }
    val book = books.firstOrNull { it.titleId == query.titleId }
    Row(verticalAlignment = Alignment.CenterVertically) {
        FilterChip(query.titleId != null, { picking = true },
            { Text(book?.title ?: stringResource(if (query.titleId == null) R.string.notes_every_book else R.string.notes_one_book),
                maxLines = 1, overflow = TextOverflow.Ellipsis) },
            Modifier.testTag(ShellTags.NOTES_BOOK))
        if (query.titleId != null) TextButton({ vm.change(query.copy(titleId = null)) }) { Text(stringResource(R.string.notes_every_book)) }
    }
    LazyColumn(Modifier.fillMaxSize().testTag(ShellTags.NOTES)) {
        items(list.items, key = { it.annotation.id }) { item ->
            NoteRow(item, onEdit = { vm.edit(item) }) { onBook(item.titleId) }
        }
        pagedFooter(list, vm::message, {
            EmptyNote(stringResource(if (query == NotesQuery()) R.string.notes_none_yet else R.string.browse_nothing))
        }, vm::loadMore)
    }
    if (picking) {
        AlertDialog(
            onDismissRequest = { picking = false },
            title = { Text(stringResource(R.string.notes_pick_book)) },
            text = {
                LazyColumn {
                    item {
                        Text(stringResource(R.string.notes_every_book), Modifier.fillMaxWidth()
                            .clickable { picking = false; vm.change(query.copy(titleId = null)) }.padding(vertical = 10.dp))
                    }
                    items(books, key = { it.titleId }) { b ->
                        Column(Modifier.fillMaxWidth().clickable { picking = false; vm.change(query.copy(titleId = b.titleId)) }
                            .padding(vertical = 8.dp).testTag(ShellTags.notesBook(b.titleId))) {
                            Text(b.title, style = MaterialTheme.typography.bodyLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            Text(listOfNotNull(b.authors.orEmpty().firstOrNull(), pluralStringResource(R.plurals.notes_count, b.annotations.toInt(),
                                b.annotations.toInt())).joinToString(" · "), style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            },
            confirmButton = { TextButton({ picking = false }) { Text(stringResource(R.string.browse_cancel)) } },
        )
    }
    editing?.let { e -> NoteEditDialog(e, vm::saveText, vm::delete) { vm.edit(null) } }
}

/** Changes a note's words or deletes the highlight, note or bookmark (ADR-0099). */
@Composable
private fun NoteEditDialog(e: NoteEdit, onSave: (String) -> Unit, onDelete: () -> Unit, onClose: () -> Unit) {
    val data = e.item.annotation.data ?: return
    var text by rememberSaveable(e.item.annotation.id) { mutableStateOf(data.text) }
    var confirmDelete by rememberSaveable(e.item.annotation.id) { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(noteKind(data.kind)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (data.quote.isNotBlank()) Text("“${data.quote}”", style = MaterialTheme.typography.bodySmall, fontStyle = FontStyle.Italic,
                    maxLines = 4, overflow = TextOverflow.Ellipsis)
                OutlinedTextField(text, { if (it.length <= MAX_NOTE) text = it }, Modifier.fillMaxWidth().testTag(ShellTags.NOTE_TEXT),
                    label = { Text(stringResource(R.string.notes_your_note)) }, minLines = 3)
                if (confirmDelete) Text(stringResource(R.string.notes_delete_confirm), color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodySmall)
                e.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            }
        },
        confirmButton = {
            TextButton({ onSave(text) }, Modifier.testTag(ShellTags.NOTE_SAVE), enabled = !e.busy && text.trim() != data.text) {
                Text(stringResource(R.string.save))
            }
        },
        dismissButton = {
            Row {
                TextButton({ if (confirmDelete) onDelete() else confirmDelete = true }, Modifier.testTag(ShellTags.NOTE_DELETE), enabled = !e.busy) {
                    Text(stringResource(if (confirmDelete) R.string.notes_delete_really else R.string.notes_delete), color = MaterialTheme.colorScheme.error)
                }
                TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) }
            }
        },
    )
}

/** The longest note the server takes. */
private const val MAX_NOTE = 65_536
