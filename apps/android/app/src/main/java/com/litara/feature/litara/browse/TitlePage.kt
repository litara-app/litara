package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.ChangedElsewhereException
import com.litara.core.litara.LEdition
import com.litara.core.litara.LRecordingLink
import com.litara.core.litara.LShelf
import com.litara.core.litara.LTitlePersonal
import com.litara.core.litara.LTitleSummary
import com.litara.core.litara.LPaperReading
import com.litara.core.litara.LPhysicalCopy
import com.litara.core.litara.isoToTypedDate
import com.litara.core.litara.releaseWords
import com.litara.core.litara.typedDateToIso
import com.litara.core.litara.PersonalEdits
import com.litara.core.litara.shelvesToAddTo
import com.litara.core.litara.usesAudioCover
import com.litara.feature.litara.BookOpen
import com.litara.feature.litara.EbookButtons
import com.litara.feature.litara.EbookNotices
import com.litara.feature.litara.EbookStatus
import com.litara.feature.litara.IconLabel
import com.litara.feature.litara.LitaraBooksViewModel
import com.litara.feature.litara.LitaraRepository
import com.litara.feature.litara.openability
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TitleUi(
    val loading: Boolean = true,
    val busy: Boolean = false,
    val error: String? = null,
    val note: String? = null,
    val title: LTitleSummary? = null,
    val editions: List<LEdition> = emptyList(),
    val recordings: List<LRecordingLink> = emptyList(),
    val personal: LTitlePersonal? = null,
    /** Synopsis, publisher and publication date from the title's details. */
    val description: String? = null,
    val publisher: String? = null,
    val published: String? = null,
    /** The title's paper copies, each with the reader's own reading of it (ADR-0116). */
    val copies: List<CopyReading> = emptyList(),
    /** Which editor is open: the review or the dates. */
    val editing: TitleEdit? = null,
    /** The shelves to choose from while the picker is open; null while it is closed. */
    val picker: List<LShelf>? = null,
)

data class CopyReading(val copy: LPhysicalCopy, val reading: LPaperReading?)

enum class TitleEdit { REVIEW, DATES }

/** One title: its books and audiobooks, the caller's private rating, and adding it to a shelf. */
@HiltViewModel
class TitleViewModel @Inject constructor(app: Application, repo: LitaraRepository, saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val titleId: String = saved.get<String>("titleId").orEmpty()
    private val _ui = MutableStateFlow(TitleUi())
    val ui: StateFlow<TitleUi> = _ui.asStateFlow()
    private val edits = PersonalEdits()

    private fun run(block: suspend () -> Unit) {
        viewModelScope.launch {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(error = message(e)) }
            } finally {
                _ui.update { it.copy(loading = false, busy = false) }
            }
        }
    }

    fun load() {
        _ui.update { it.copy(error = null) }
        run {
            val detail = client().title(titleId)
            val title = detail.title
            _ui.update { it.copy(title = title, description = detail.description, publisher = detail.publisher, published = detail.published) }
            val editions = if (title.editionCount > 0) client().listAllEditions(titleId) else emptyList()
            val recordings = if (title.recordingCount > 0) client().titleRecordings(titleId).items else emptyList()
            _ui.update { it.copy(editions = editions, recordings = recordings) }
            _ui.update { it.copy(personal = client().titlePersonal(titleId)) }
            if (title.physicalCopyCount > 0) loadCopies()
        }
    }

    private suspend fun loadCopies() {
        val copies = client().physicalCopies(titleId).items.map { c ->
            CopyReading(c, runCatching { client().paperReading(c.id) }.getOrNull())
        }
        _ui.update { it.copy(copies = copies) }
    }

    fun edit(what: TitleEdit?) = _ui.update { it.copy(editing = what, note = null) }

    fun saveReview(review: String) = savePersonal { edits.saveReview(client(), it, review.trim()) }

    /** [started] and [finished] are as typed (YYYY-MM-DD, or blank for none); null for both follows the reading again. */
    fun saveDates(started: String?, finished: String?) =
        savePersonal { edits.saveDates(client(), it, started?.let(::typedDateToIso), finished?.let(::typedDateToIso)) }

    private fun savePersonal(save: suspend (LTitlePersonal) -> LTitlePersonal) {
        val current = _ui.value.personal ?: return
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, error = null, note = null) }
        run {
            try {
                val saved = save(current)
                _ui.update { it.copy(personal = saved, editing = null) }
            } catch (_: ChangedElsewhereException) {
                val fresh = client().titlePersonal(titleId)
                _ui.update { it.copy(personal = fresh, editing = null, note = text(R.string.title_personal_changed)) }
            }
        }
    }

    /** Starts, finishes or stops reading one paper copy. */
    fun setPaperReading(copy: CopyReading, status: String) {
        val current = copy.reading ?: return
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, error = null, note = null) }
        run {
            try {
                val saved = edits.setPaperReading(client(), current, status, current.page)
                _ui.update { u -> u.copy(copies = u.copies.map { if (it.copy.id == copy.copy.id) it.copy(reading = saved) else it }) }
            } catch (_: ChangedElsewhereException) {
                loadCopies()
                _ui.update { it.copy(note = text(R.string.title_paper_changed)) }
            }
        }
    }

    fun rate(halves: Int?) {
        val current = _ui.value.personal ?: return
        if (_ui.value.busy || halves == current.data.ratingHalves) return
        _ui.update { it.copy(busy = true, error = null, note = null) }
        run {
            try {
                val saved = edits.rate(client(), current, halves)
                _ui.update { it.copy(personal = saved) }
            } catch (_: ChangedElsewhereException) {
                val fresh = client().titlePersonal(titleId)
                _ui.update { it.copy(personal = fresh, note = text(R.string.title_rating_changed)) }
            }
        }
    }

    fun openPicker() {
        _ui.update { it.copy(error = null, note = null) }
        run {
            val shelves = client().shelvesToAddTo()
            _ui.update { it.copy(picker = shelves) }
        }
    }

    fun closePicker() = _ui.update { it.copy(picker = null) }

    fun addTo(shelf: LShelf) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, picker = null) }
        run {
            try {
                edits.addToShelf(client(), shelf, titleId)
                _ui.update { it.copy(note = text(R.string.shelf_added, shelf.data?.name.orEmpty())) }
            } catch (_: ChangedElsewhereException) {
                _ui.update { it.copy(note = text(R.string.shelf_changed)) }
            }
        }
    }
}

private fun halfText(halves: Int) = if (halves % 2 == 0) "${halves / 2}" else "${halves / 2}.5"

/** Five stars to tap for whole ratings, with half-star steps either side. */
@Composable
private fun Rating(halves: Int?, enabled: Boolean, onRate: (Int?) -> Unit) {
    val label = stringResource(R.string.title_your_rating)
    val ofFive = stringResource(R.string.title_rating_value)
    val unrated = stringResource(R.string.title_unrated)
    val describe = { h: Int? -> h?.let { ofFive.format(halfText(it)) } ?: unrated }
    Column(Modifier.testTag(BrowseTags.RATING)) {
        // The slider below speaks the label and the score, so TalkBack takes this line only as the section's heading.
        Text(label + " · " + describe(halves), style = MaterialTheme.typography.titleMedium,
            modifier = Modifier.semantics { heading(); contentDescription = label })
        StarSlider(halves, enabled, label, describe, onRate, Modifier.testTag(BrowseTags.RATING_BAR))
        Text(stringResource(R.string.title_rating_hint), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (halves != null) TextButton({ onRate(null) }, enabled = enabled) { Text(stringResource(R.string.title_rating_clear)) }
    }
}

@Composable
fun TitleScreen(nav: BrowseNav, onRead: (editionId: String, format: String) -> Unit, onListen: (recordingId: String) -> Unit, vm: TitleViewModel = hiltViewModel(),
    books: LitaraBooksViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val booksUi by books.ui.collectAsStateWithLifecycle()
    var more by rememberSaveable { mutableStateOf(false) }
    val t = ui.title
    BrowsePage(t?.title.orEmpty(), nav.back) {
        if (ui.loading || ui.busy) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        ui.note?.let { n -> item { Text(n, color = MaterialTheme.colorScheme.primary, modifier = Modifier.testTag(BrowseTags.NOTE).clickable { more = !more }) } }
        if (t == null) return@BrowsePage
        item {
            Row(verticalAlignment = Alignment.Top) {
                BookCover(vm.coverUrl(t.id, audio = usesAudioCover(t.editionCount, t.recordingCount)), vm.covers, stringResource(R.string.browse_cover_of, t.title), t.title, t.authors.firstOrNull(), width = 112)
                Column(Modifier.padding(start = 8.dp)) {
                    t.authors.forEach { a -> TextButton({ nav.author(a) }) { Text(a) } }
                    t.series.forEach { s -> TextButton({ nav.series(s) }) { Text(s, style = MaterialTheme.typography.bodyMedium) } }
                }
            }
        }
        val facts = listOfNotNull(ui.publisher?.takeIf { it.isNotBlank() }, ui.published?.takeIf { it.isNotBlank() }?.let { releaseWords(it) })
        if (facts.isNotEmpty()) item { Text(facts.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        ui.description?.takeIf { it.isNotBlank() }?.let { d -> item { Synopsis(d) } }
        if (t.physicalCopyCount > 0) item {
            Text(pluralStringResource(R.plurals.title_paper_copies, t.physicalCopyCount.toInt(), t.physicalCopyCount.toInt()), Modifier.testTag(BrowseTags.PAPER),
                style = MaterialTheme.typography.titleMedium)
        }
        items(ui.copies, key = { "copy-" + it.copy.id }) { c -> PaperCopyRow(c, !ui.busy) { status -> vm.setPaperReading(c, status) } }
        ui.personal?.let { p ->
            item { Rating(p.data.ratingHalves, !ui.busy, vm::rate) }
            item { YourReview(p, !ui.busy) { vm.edit(TitleEdit.REVIEW) } }
            item { YourDates(p, !ui.busy, { vm.edit(TitleEdit.DATES) }, { nav.titleLog(t.id) }) }
        }
        item { OutlinedButton({ vm.openPicker() }, Modifier.testTag(BrowseTags.ADD_TO_SHELF), enabled = !ui.busy) { Text(stringResource(R.string.shelf_add_to)) } }
        if (ui.editions.isNotEmpty()) {
            item { Text(stringResource(R.string.title_editions), style = MaterialTheme.typography.titleMedium) }
            item { EbookNotices(booksUi, books) }
        }
        items(ui.editions, key = { "edition-" + it.id }) { e ->
            val open = openability(e)
            // The same edition as the ebook actions know it, which is the one that changes when they are used.
            val row = booksUi.books.firstOrNull { it.edition.id == e.id }
            Column {
                EntryRow(
                    e.label.ifBlank { e.file.format.uppercase() },
                    listOf(listOfNotNull(e.file.format.uppercase(), e.language,
                        stringResource(R.string.title_finished).takeIf { row == null && e.completion.finished }).joinToString(" · "),
                        (open as? BookOpen.No)?.let { stringResource(R.string.title_cannot_open, it.reason) }.orEmpty()),
                    null,
                    trailing = { Button({ onRead(e.id, e.file.format) }, enabled = open is BookOpen.Yes) { IconLabel(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.title_read)) } },
                )
                if (row != null) {
                    EbookStatus(row)
                    EbookButtons(row, booksUi, books)
                }
                if (e.file.availability == "available") SendToDeviceButton(e.file, e.label.ifBlank { e.file.format.uppercase() })
            }
        }
        if (ui.recordings.isNotEmpty()) item { Text(stringResource(R.string.title_audiobooks), style = MaterialTheme.typography.titleMedium) }
        items(ui.recordings, key = { "recording-" + it.id }) { r ->
            EntryRow(r.label.ifBlank { t.title }, emptyList(), null, trailing = {
                Button({ onListen(r.id) }, Modifier.testTag(BrowseTags.title(r.id))) { Text(stringResource(R.string.title_listen)) }
            })
        }
    }
    val personal = ui.personal
    if (personal != null && ui.editing == TitleEdit.REVIEW) ReviewDialog(personal, ui.busy, vm::saveReview) { vm.edit(null) }
    if (personal != null && ui.editing == TitleEdit.DATES) DatesDialog(personal, ui.busy, vm::saveDates) { vm.edit(null) }
    ui.picker?.let { shelves ->
        AlertDialog(
            onDismissRequest = vm::closePicker,
            title = { Text(stringResource(R.string.shelf_add_to)) },
            text = {
                if (shelves.isEmpty()) Text(stringResource(R.string.shelf_none_manual))
                else androidx.compose.foundation.lazy.LazyColumn {
                    items(shelves, key = { it.id }) { s ->
                        val name = s.data?.name.orEmpty()
                        Text(name, Modifier.fillMaxWidth().clickable { vm.addTo(s) }.padding(vertical = 12.dp).testTag(BrowseTags.shelfPick(name)))
                    }
                }
            },
            confirmButton = { TextButton(vm::closePicker) { Text(stringResource(R.string.browse_cancel)) } },
        )
    }
}

/** The synopsis, six lines until opened. */
@Composable
private fun Synopsis(text: String) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.testTag(BrowseTags.SYNOPSIS)) {
        Text(stringResource(R.string.title_synopsis), style = MaterialTheme.typography.titleMedium)
        Text(text, style = MaterialTheme.typography.bodyMedium, maxLines = if (open) Int.MAX_VALUE else 6,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
        if (text.length > 320) TextButton({ open = !open }) { Text(stringResource(if (open) R.string.title_show_less else R.string.title_show_more)) }
    }
}

@Composable
private fun YourReview(p: LTitlePersonal, enabled: Boolean, onEdit: () -> Unit) {
    Column(Modifier.testTag(BrowseTags.REVIEW)) {
        Text(stringResource(R.string.title_your_review), style = MaterialTheme.typography.titleMedium)
        if (p.data.review.isBlank()) Text(stringResource(R.string.title_review_none), style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant)
        else Text(p.data.review, style = MaterialTheme.typography.bodyMedium)
        ActionButton(Icons.Filled.Edit, stringResource(if (p.data.review.isBlank()) R.string.title_review_write else R.string.title_review_edit),
            enabled = enabled, onClick = onEdit)
    }
}

/** "Started 3 Nov 2026 · Finished 20 Nov 2026", noting which dates the reader set, with Change dates and the reading log. */
@Composable
private fun YourDates(p: LTitlePersonal, enabled: Boolean, onEdit: () -> Unit, onLog: () -> Unit) {
    val mine = stringResource(R.string.title_date_yours)
    fun day(iso: String?): String = isoToTypedDate(iso).takeIf { it.isNotEmpty() }?.let { releaseWords(it) } ?: "–"
    Column(Modifier.testTag(BrowseTags.DATES)) {
        Text(stringResource(R.string.title_your_reading), style = MaterialTheme.typography.titleMedium)
        Text(stringResource(R.string.title_started_on, day(p.startedAt)) + (if (p.data.startedAt != null) " $mine" else "") + " · " +
            stringResource(R.string.title_finished_on, day(p.finishedAt)) + (if (p.data.finishedAt != null) " $mine" else ""),
            style = MaterialTheme.typography.bodyMedium)
        Row {
            ActionButton(Icons.Filled.Edit, stringResource(R.string.title_change_dates), enabled = enabled, onClick = onEdit)
            ActionButton(Icons.Filled.History, stringResource(R.string.title_reading_log), Modifier.testTag(BrowseTags.READING_LOG), onClick = onLog)
        }
    }
}

@Composable
private fun ReviewDialog(p: LTitlePersonal, busy: Boolean, onSave: (String) -> Unit, onClose: () -> Unit) {
    var draft by rememberSaveable { mutableStateOf(p.data.review) }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.title_your_review)) },
        text = {
            Column {
                Text(stringResource(R.string.title_review_private), style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(draft, { if (it.length <= MAX_REVIEW) draft = it }, Modifier.fillMaxWidth().testTag(BrowseTags.REVIEW_FIELD), minLines = 5)
            }
        },
        confirmButton = { TextButton({ onSave(draft) }, enabled = !busy) { Text(stringResource(R.string.save)) } },
        dismissButton = { TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

/** The longest review the server takes. */
private const val MAX_REVIEW = 20_000

@Composable
private fun DatesDialog(p: LTitlePersonal, busy: Boolean, onSave: (String?, String?) -> Unit, onClose: () -> Unit) {
    var started by rememberSaveable { mutableStateOf(isoToTypedDate(p.startedAt)) }
    var finished by rememberSaveable { mutableStateOf(isoToTypedDate(p.finishedAt)) }
    val valid = listOf(started, finished).all { it.isBlank() || typedDateToIso(it) != null }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.title_dates)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.title_dates_note), style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(started, { started = it }, label = { Text(stringResource(R.string.title_date_started)) }, singleLine = true,
                    placeholder = { Text(stringResource(R.string.rule_hint_date)) }, modifier = Modifier.testTag(BrowseTags.DATE_STARTED))
                OutlinedTextField(finished, { finished = it }, label = { Text(stringResource(R.string.title_date_finished)) }, singleLine = true,
                    placeholder = { Text(stringResource(R.string.rule_hint_date)) }, modifier = Modifier.testTag(BrowseTags.DATE_FINISHED))
                TextButton({ onSave(null, null) }, enabled = !busy) { Text(stringResource(R.string.title_dates_use_reading)) }
            }
        },
        confirmButton = {
            TextButton({ onSave(started.takeIf { it.isNotBlank() }, finished.takeIf { it.isNotBlank() }) }, enabled = !busy && valid) {
                Text(stringResource(R.string.save))
            }
        },
        dismissButton = { TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

/** One paper copy: where it is, and the reader's own reading of it with the web's buttons (ADR-0116). */
@Composable
private fun PaperCopyRow(c: CopyReading, enabled: Boolean, onStatus: (String) -> Unit) {
    val where = listOfNotNull(
        when (c.copy.binding) { "hardcover" -> stringResource(R.string.paper_hardcover); "paperback" -> stringResource(R.string.paper_paperback); else -> null },
        c.copy.location?.takeIf { it.isNotBlank() },
    ).joinToString(" · ").ifEmpty { stringResource(R.string.paper_copy) }
    val r = c.reading
    Column(Modifier.testTag(BrowseTags.paperCopy(c.copy.id))) {
        Text(where, style = MaterialTheme.typography.bodyLarge)
        if (r != null) {
            Text(stringResource(when (r.status) {
                "finished" -> R.string.paper_status_finished
                "reading" -> R.string.paper_status_reading
                else -> R.string.paper_status_not_started
            }), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Row {
                when (r.status) {
                    "not_started" -> ActionButton(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.paper_start), enabled = enabled) { onStatus("reading") }
                    "finished" -> ActionButton(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.paper_read_again), enabled = enabled) { onStatus("reading") }
                }
                if (r.status != "finished") ActionButton(Icons.Filled.Check, stringResource(R.string.paper_mark_finished), enabled = enabled) { onStatus("finished") }
                if (r.status != "not_started") ActionButton(Icons.AutoMirrored.Filled.Undo,
                    stringResource(if (r.status == "finished") R.string.paper_mark_not_finished else R.string.paper_stop), enabled = enabled) { onStatus("not_started") }
            }
        }
    }
}
