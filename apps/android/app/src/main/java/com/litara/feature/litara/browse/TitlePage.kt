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
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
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
import com.litara.core.litara.LTitleProgress
import com.litara.core.litara.LTitleSummary
import com.litara.core.litara.LTitleRow
import com.litara.core.litara.bookNumber
import com.litara.core.litara.BookFacts
import com.litara.core.litara.averageWords
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import com.litara.core.litara.caption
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

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.DownloadDone
import androidx.compose.material.icons.outlined.EditNote
import androidx.compose.material.icons.outlined.Headphones
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Inventory2
import androidx.compose.material.icons.outlined.LibraryAdd
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.sp
import com.litara.ui.theme.FeaturedBook
import com.litara.ui.theme.horizontalBleed
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import com.litara.feature.litara.ShellTags
import com.litara.feature.litara.bookDownloadable
import com.litara.ui.theme.ChipTone
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraChip
import com.litara.ui.theme.LitaraPanel
import com.litara.ui.theme.SectionHeading
import androidx.compose.foundation.layout.Spacer
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.outlined.Bookmarks
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.runtime.remember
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
    /** Where the reader is, for the foil line on the cover (ADR-0177). */
    val progress: LTitleProgress? = null,
    /** The title's paper copies, each with the reader's own reading of it (ADR-0116). */
    val copies: List<CopyReading> = emptyList(),
    /** Which editor is open: the review or the dates. */
    val editing: TitleEdit? = null,
    /** The shelves to choose from while the picker is open; null while it is closed. */
    val picker: List<LShelf>? = null,
    /** "In this series" and "More by" rows under the page (ADR-0184), each without this title; empty ones are left out. */
    val related: List<RelatedRow> = emptyList(),
    /** Page count, ISBN and others' rating from the books' details (ADR-0184); null until loaded. */
    val facts: BookFacts? = null,
)

/** Other titles in this title's series ([series] true) or by one of its authors. */
data class RelatedRow(val name: String, val series: Boolean, val titles: List<LTitleRow>)

/** How many covers a related row shows, and how many authors get one, as on the web (ADR-0100). */
private const val RELATED_LIMIT = 12
private const val RELATED_AUTHORS = 2

/** How many of a title's books are asked for their details. */
private const val FACT_BOOKS = 5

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
            _ui.update { it.copy(title = title, description = detail.description, publisher = detail.publisher, published = detail.published, progress = detail.progress) }
            val editions = if (title.editionCount > 0) client().listAllEditions(titleId) else emptyList()
            val recordings = if (title.recordingCount > 0) client().titleRecordings(titleId).items else emptyList()
            _ui.update { it.copy(editions = editions, recordings = recordings) }
            _ui.update { it.copy(personal = client().titlePersonal(titleId)) }
            if (title.physicalCopyCount > 0) loadCopies()
            loadFacts(editions, recordings)
            loadRelated(title)
        }
    }

    /** Details are extras too: a book whose details fail to load is skipped. Audiobooks are asked only for an ISBN. */
    private suspend fun loadFacts(editions: List<LEdition>, recordings: List<LRecordingLink>) {
        val eds = editions.take(FACT_BOOKS).mapNotNull { e -> runCatching { client().editionDetails(e.id) }.getOrNull() }
        val recs = if (eds.any { !it.isbn.isNullOrBlank() }) emptyList()
            else recordings.take(FACT_BOOKS).mapNotNull { r -> runCatching { client().recordingDetails(r.id) }.getOrNull() }
        _ui.update { it.copy(facts = BookFacts.of(eds, recs)) }
    }

    /** The rows are extras: one that fails to load is left out rather than shown as an error. */
    private suspend fun loadRelated(title: LTitleSummary) {
        val asks = listOfNotNull(title.series.firstOrNull()?.trim()?.takeIf { it.isNotEmpty() }?.let { it to true }) +
            title.authors.map { it.trim() }.filter { it.isNotEmpty() }.distinctBy { it.lowercase() }.take(RELATED_AUTHORS).map { it to false }
        val rows = asks.mapNotNull { (name, series) ->
            val others = runCatching { client().titlesBy(if (series) "series" else "author", name) }.getOrNull()?.filter { it.id != titleId }
            others?.takeIf { it.isNotEmpty() }?.let { RelatedRow(name, series, it) }
        }
        _ui.update { it.copy(related = rows) }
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

    /** Picks a reading status, or "automatic" to let reading decide it again (ADR-0184). */
    fun setStatus(status: String) {
        val current = _ui.value.personal ?: return
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, error = null, note = null) }
        run {
            try {
                val saved = edits.setStatus(client(), current, status)
                _ui.update { it.copy(personal = saved) }
            } catch (_: ChangedElsewhereException) {
                val fresh = client().titlePersonal(titleId)
                _ui.update { it.copy(personal = fresh, note = text(R.string.title_personal_changed)) }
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

    /** Makes a private manual shelf named [name] and puts this book on it. */
    fun createAndAdd(name: String) {
        if (_ui.value.busy || name.isBlank()) return
        _ui.update { it.copy(busy = true, picker = null) }
        run {
            val shelf = edits.createShelf(client(), name, false)
            edits.addToShelf(client(), shelf, titleId)
            _ui.update { it.copy(note = text(R.string.shelf_added, name)) }
        }
    }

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

/** The parts of the title page that fold open in place (ADR-0174, layout C). About starts open. */
private enum class Fold { ABOUT, READING, FORMATS, PAPER }

/** Five gold stars to tap for whole ratings, with half-star steps either side, centered under the title. */
@Composable
private fun Rating(halves: Int?, enabled: Boolean, onRate: (Int?) -> Unit) {
    val label = stringResource(R.string.title_your_rating)
    val ofFive = stringResource(R.string.title_rating_value)
    val unrated = stringResource(R.string.title_unrated)
    val describe = { h: Int? -> h?.let { ofFive.format(halfText(it)) } ?: unrated }
    Column(Modifier.testTag(BrowseTags.RATING), horizontalAlignment = Alignment.CenterHorizontally) {
        StarSlider(halves, enabled, label, describe, onRate, Modifier.testTag(BrowseTags.RATING_BAR))
        Text(if (halves == null) stringResource(R.string.title_rating_hint) else describe(halves), style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/** Other readers' average under the reader's own stars (ADR-0168), credited to Hardcover when that is where it is from. */
@Composable
private fun OthersRating(f: BookFacts) {
    val value = f.rating ?: return
    val words = averageWords(value)
    val line = if (f.hardcover) stringResource(R.string.title_others_rating_hardcover, words) else stringResource(R.string.title_others_rating, words)
    val count = f.ratingCount?.let { pluralStringResource(R.plurals.title_rating_count, it.coerceAtMost(Int.MAX_VALUE.toLong()).toInt(),
        java.text.NumberFormat.getIntegerInstance().format(it)) }
    Text(listOfNotNull(line, count).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
        textAlign = TextAlign.Center, modifier = Modifier.testTag(BrowseTags.OTHERS_RATING))
}

/** Arrows to the book before and after this one in the list it was opened from (ADR-0184), as on the web. */
@Composable
private fun NeighbourArrows(previous: String?, next: String?, onStep: (String) -> Unit) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        TextButton({ previous?.let(onStep) }, Modifier.heightIn(min = 48.dp).testTag(BrowseTags.PREVIOUS_BOOK), enabled = previous != null) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, contentDescription = null)
            Text(stringResource(R.string.title_previous_book))
        }
        TextButton({ next?.let(onStep) }, Modifier.heightIn(min = 48.dp).testTag(BrowseTags.NEXT_BOOK), enabled = next != null) {
            Text(stringResource(R.string.title_next_book))
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null)
        }
    }
}

/** "In this series" or "More by" as a panel of covers (ADR-0184, after the web's ADR-0100); the heading opens the whole list. */
@Composable
private fun RelatedCovers(vm: TitleViewModel, r: RelatedRow, onHeading: () -> Unit, onTitle: (String) -> Unit) {
    val heading = stringResource(if (r.series) R.string.title_related_series else R.string.title_related_author, r.name)
    LitaraPanel(Modifier.fillMaxWidth().padding(bottom = 16.dp).testTag(BrowseTags.related(if (r.series) "series" else "author")), padding = 0) {
        SectionHeading(heading, Modifier.fillMaxWidth().clickable(onClick = onHeading).padding(horizontal = 16.dp, vertical = 14.dp),
            aside = if (r.titles.size > RELATED_LIMIT) stringResource(R.string.title_related_all, r.titles.size + 1) else null)
        androidx.compose.foundation.lazy.LazyRow(contentPadding = androidx.compose.foundation.layout.PaddingValues(start = 16.dp, end = 16.dp, bottom = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            items(r.titles.take(RELATED_LIMIT), key = { it.id }) { t ->
                Column(Modifier.width(84.dp).clickable { onTitle(t.id) }.testTag(BrowseTags.title(t.id)), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    BookCover(vm.coverUrl(t.id, audio = usesAudioCover(t.editionCount, t.recordingCount)), vm.covers, null, t.title, t.authors.firstOrNull(),
                        width = 84, progress = t.progress)
                    val name = if (r.series && t.seriesIndex != null) bookNumber(t.seriesIndex) + " " + t.title else t.title
                    Text(name, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

/**
 * The reading status under the stars (ADR-0184), as on the web (ADR-0163): a pick wins until reading moves it on, and
 * "Use automatic status" lets reading decide again. Says whether the status is the reader's pick.
 */
@Composable
private fun StatusMenu(p: LTitlePersonal, enabled: Boolean, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val choices = readingStatusChoices()
    val current = choices.firstOrNull { it.first == p.readingStatus }?.second ?: p.readingStatus
    Box {
        TextButton({ open = true }, Modifier.heightIn(min = 48.dp).testTag(BrowseTags.STATUS_MENU), enabled = enabled) {
            Icon(Icons.Outlined.Bookmarks, contentDescription = null, modifier = Modifier.size(18.dp))
            Text(stringResource(R.string.status_shown, current), Modifier.padding(start = 6.dp))
            Icon(Icons.Filled.ArrowDropDown, contentDescription = null)
        }
        DropdownMenu(open, { open = false }) {
            choices.forEach { (value, label) ->
                DropdownMenuItem({ Text(label) }, { open = false; onPick(value) }, Modifier.testTag(BrowseTags.status(value)),
                    leadingIcon = { if (value == p.readingStatus) Icon(Icons.Filled.Check, null) else Spacer(Modifier.width(24.dp)) })
            }
            HorizontalDivider()
            DropdownMenuItem({ Text(stringResource(R.string.status_automatic)) }, { open = false; onPick("automatic") },
                Modifier.testTag(BrowseTags.status("automatic")), enabled = p.data.readingStatus != null && p.data.readingStatus != "automatic",
                leadingIcon = { Spacer(Modifier.width(24.dp)) })
        }
    }
    Text(stringResource(if (p.statusPicked) R.string.status_set_by_you else R.string.status_from_reading), style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.testTag(BrowseTags.STATUS_SOURCE))
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TitleScreen(nav: BrowseNav, onRead: (editionId: String, format: String) -> Unit, onListen: (recordingId: String) -> Unit, vm: TitleViewModel = hiltViewModel(),
    books: LitaraBooksViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val booksUi by books.ui.collectAsStateWithLifecycle()
    var open by rememberSaveable { mutableStateOf(listOf(Fold.ABOUT.name)) }
    val toggle = { f: Fold -> open = if (f.name in open) open - f.name else open + f.name }
    val t = ui.title
    val afterHours = Litara.extras.afterHours
    // The title is set under the cover, so the bar above holds only the back arrow.
    BrowsePage("", nav.back) {
        if (ui.loading || ui.busy) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        ui.note?.let { n -> item { Text(n, color = MaterialTheme.colorScheme.primary, modifier = Modifier.testTag(BrowseTags.NOTE)) } }
        if (t == null) return@BrowsePage
        TitleNeighbours.around(t.id)?.let { (previous, next) ->
            item { NeighbourArrows(previous, next, nav.step) }
        }
        val readable = ui.editions.firstOrNull { openability(it) is BookOpen.Yes }
        val firstRecording = ui.recordings.firstOrNull()
        // The ebook the Download action works on: only when there is exactly one, else Formats lists each.
        val onlyRow = ui.editions.singleOrNull()?.let { e -> booksUi.books.firstOrNull { it.edition.id == e.id } }
        item {
            val coverUrl = vm.coverUrl(t.id, audio = usesAudioCover(t.editionCount, t.recordingCount))
            val coverLabel = stringResource(R.string.browse_cover_of, t.title)
            val series: @Composable () -> Unit = {
                if (t.series.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally)) {
                    t.series.forEach { s -> SeriesTag(s) { nav.series(s) } }
                }
            }
            val details: @Composable ColumnScope.() -> Unit = {
                ui.progress?.takeIf { it.bars.isNotEmpty() }?.let { p ->
                    Text(
                        p.caption(stringResource(R.string.cover_progress_ebook), stringResource(R.string.cover_progress_audiobook), stringResource(R.string.cover_progress_paper_copy)),
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.testTag(BrowseTags.PROGRESS_CAPTION),
                    )
                }
                if (afterHours) series()
                Text(
                    t.title, style = if (afterHours) MaterialTheme.typography.headlineLarge else MaterialTheme.typography.headlineSmall,
                    textAlign = TextAlign.Center,
                    modifier = if (afterHours) Modifier.semantics { heading() } else Modifier.padding(top = 6.dp),
                )
                if (t.authors.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.Center) {
                    if (!afterHours) Text(stringResource(R.string.title_by_word) + " ", style = byStyle(), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    t.authors.forEachIndexed { i, a ->
                        Text(a + if (i < t.authors.lastIndex) ", " else "", style = byStyle(), color = MaterialTheme.colorScheme.primary,
                            textAlign = if (afterHours) TextAlign.Center else null, modifier = Modifier.clickable { nav.author(a) })
                    }
                }
                if (!afterHours) series()
                FlowRow(horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    ui.editions.map { it.file.format.uppercase() }.distinct().forEach { LitaraChip(it) }
                    if (t.recordingCount > 0) LitaraChip(stringResource(R.string.browse_chip_audio), ChipTone.AUDIO, Icons.Outlined.Headphones)
                    if (t.physicalCopyCount > 0) LitaraChip(stringResource(R.string.browse_chip_paper))
                    t.languages.forEach { LitaraChip(it) }
                }
                ui.personal?.let { p ->
                    Rating(p.data.ratingHalves, !ui.busy, vm::rate)
                    ui.facts?.let { OthersRating(it) }
                    StatusMenu(p, !ui.busy, vm::setStatus)
                }
            }
            if (afterHours) {
                FeaturedBook(coverUrl, vm.covers, t.title, t.authors.firstOrNull(), coverLabel, Modifier.horizontalBleed(),
                    onCover = { ui.progress?.takeIf { it.bars.isNotEmpty() }?.let { CoverProgressLine(it, 116) } }, content = details)
            } else {
                Column(Modifier.fillMaxWidth().padding(top = 4.dp, bottom = 8.dp), horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    BookCover(coverUrl, vm.covers, coverLabel, t.title, t.authors.firstOrNull(), width = 140, progress = ui.progress)
                    details()
                }
            }
        }
        if (readable != null || firstRecording != null) item {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                val size = if (afterHours) Modifier.heightIn(min = 48.dp) else Modifier.height(48.dp)
                val shape = if (afterHours) RoundedCornerShape(7.dp) else ButtonDefaults.shape
                if (readable != null) Button({ onRead(readable.id, readable.file.format) }, Modifier.weight(1f).then(size), shape = shape) {
                    IconLabel(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.title_read))
                }
                if (firstRecording != null) {
                    val listen = @Composable { IconLabel(Icons.Outlined.Headphones, stringResource(R.string.title_listen_short)) }
                    val mod = Modifier.weight(1f).then(size).testTag(BrowseTags.title(firstRecording.id))
                    if (readable == null) Button({ onListen(firstRecording.id) }, mod, shape = shape) { listen() }
                    else OutlinedButton({ onListen(firstRecording.id) }, mod) { listen() }
                }
            }
        }
        item {
            Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), horizontalArrangement = Arrangement.SpaceEvenly) {
                val action = if (afterHours) Modifier.weight(1f) else Modifier
                if (onlyRow != null) {
                    val canDownload = !booksUi.offline && !onlyRow.downloaded && bookDownloadable(onlyRow.edition)
                    if (canDownload || onlyRow.downloaded) IconAction(if (canDownload) Icons.Outlined.Download else Icons.Outlined.DownloadDone,
                        stringResource(if (canDownload) R.string.title_download else R.string.title_downloaded), action.testTag(ShellTags.bookDownload(onlyRow.edition.id)),
                        enabled = booksUi.downloading == null) { books.changeDownload(onlyRow, remove = !canDownload) }
                }
                IconAction(Icons.Outlined.LibraryAdd, stringResource(R.string.shelf_add_to), action.testTag(BrowseTags.ADD_TO_SHELF), enabled = !ui.busy) { vm.openPicker() }
                IconAction(Icons.Filled.History, stringResource(R.string.title_reading_log), action.testTag(BrowseTags.READING_LOG)) { nav.titleLog(t.id) }
            }
        }
        if (ui.editions.isNotEmpty()) item { EbookNotices(booksUi, books) }
        item {
            LitaraPanel(Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 24.dp), padding = 0) {
                val facts = listOfNotNull(ui.publisher?.takeIf { it.isNotBlank() }, ui.published?.takeIf { it.isNotBlank() }?.let { releaseWords(it) })
                FoldRow(Icons.Outlined.Info, stringResource(R.string.title_about), facts.joinToString(" · "), Fold.ABOUT.name in open, first = true) { toggle(Fold.ABOUT) }
                if (Fold.ABOUT.name in open) FoldBody {
                    ui.description?.takeIf { it.isNotBlank() }?.let { Synopsis(it) }
                        ?: Text(stringResource(R.string.title_no_details), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (t.series.isNotEmpty()) Fact(stringResource(R.string.browse_series), t.series.joinToString(", "))
                    ui.publisher?.takeIf { it.isNotBlank() }?.let { Fact(stringResource(R.string.title_fact_publisher), it) }
                    ui.published?.takeIf { it.isNotBlank() }?.let { Fact(stringResource(R.string.title_fact_published), releaseWords(it)) }
                    if (t.languages.isNotEmpty()) Fact(stringResource(R.string.title_fact_language), t.languages.joinToString(", "))
                    ui.facts?.pages?.let { Fact(stringResource(R.string.title_fact_pages), it.toString()) }
                    ui.facts?.isbn?.let { Fact(stringResource(R.string.title_fact_isbn), it) }
                }
                ui.personal?.let { p ->
                    FoldRow(Icons.Outlined.EditNote, stringResource(R.string.title_your_reading), readingSummary(p), Fold.READING.name in open) { toggle(Fold.READING) }
                    if (Fold.READING.name in open) FoldBody {
                        YourDates(p, !ui.busy) { vm.edit(TitleEdit.DATES) }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        YourReview(p, !ui.busy) { vm.edit(TitleEdit.REVIEW) }
                        if (p.data.ratingHalves != null) TextButton({ vm.rate(null) }, enabled = !ui.busy) { Text(stringResource(R.string.title_rating_clear)) }
                    }
                }
                if (ui.editions.isNotEmpty() || ui.recordings.isNotEmpty()) {
                    FoldRow(Icons.Outlined.Download, stringResource(R.string.title_formats), formatsSummary(ui, booksUi), Fold.FORMATS.name in open) { toggle(Fold.FORMATS) }
                    if (Fold.FORMATS.name in open) FoldBody { Formats(t, ui, booksUi, books, onRead, onListen) }
                }
                if (t.physicalCopyCount > 0) {
                    FoldRow(Icons.Outlined.Inventory2, stringResource(R.string.title_on_paper), paperSummary(ui.copies, t.physicalCopyCount),
                        Fold.PAPER.name in open, Modifier.testTag(BrowseTags.PAPER)) { toggle(Fold.PAPER) }
                    if (Fold.PAPER.name in open) FoldBody {
                        ui.copies.forEach { c -> PaperCopyRow(c, !ui.busy) { status -> vm.setPaperReading(c, status) } }
                    }
                }
            }
        }
        ui.related.forEach { r ->
            item(key = "related-${if (r.series) "series" else "author"}-${r.name.lowercase()}") {
                RelatedCovers(vm, r, onHeading = { if (r.series) nav.series(r.name) else nav.author(r.name) }) { id ->
                    TitleNeighbours.remember(r.titles.map { it.id }); nav.title(id)
                }
            }
        }
    }
    val personal = ui.personal
    if (personal != null && ui.editing == TitleEdit.REVIEW) ReviewDialog(personal, ui.busy, vm::saveReview) { vm.edit(null) }
    if (personal != null && ui.editing == TitleEdit.DATES) DatesDialog(personal, ui.busy, vm::saveDates) { vm.edit(null) }
    ui.picker?.let { shelves -> ShelfPicker(shelves, vm::addTo, vm::createAndAdd, vm::closePicker) }
}

/**
 * The shelves this book can go on. With none yet, or after "New shelf", a name field makes one here and puts the book
 * on it, so nobody is sent off to Library to make a shelf first.
 */
@Composable
private fun ShelfPicker(shelves: List<LShelf>, onPick: (LShelf) -> Unit, onCreate: (String) -> Unit, onDismiss: () -> Unit) {
    var naming by rememberSaveable { mutableStateOf(shelves.isEmpty()) }
    var name by rememberSaveable { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(if (naming) R.string.shelf_new else R.string.shelf_add_to)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (naming) {
                    if (shelves.isEmpty()) Text(stringResource(R.string.shelf_none_manual))
                    OutlinedTextField(name, { name = it }, label = { Text(stringResource(R.string.shelf_name)) }, singleLine = true,
                        modifier = Modifier.fillMaxWidth().testTag(BrowseTags.SHELF_NEW_NAME))
                } else {
                    androidx.compose.foundation.lazy.LazyColumn(Modifier.weight(1f, fill = false)) {
                        items(shelves, key = { it.id }) { s ->
                            val shelfName = s.data?.name.orEmpty()
                            Text(shelfName, Modifier.fillMaxWidth().clickable { onPick(s) }.padding(vertical = 12.dp).testTag(BrowseTags.shelfPick(shelfName)))
                        }
                    }
                    TextButton({ naming = true }, Modifier.testTag(BrowseTags.SHELF_NEW_HERE)) {
                        Icon(Icons.Filled.Add, null)
                        Text(stringResource(R.string.shelf_new), Modifier.padding(start = 6.dp))
                    }
                }
            }
        },
        confirmButton = {
            if (naming) TextButton({ onCreate(name.trim()) }, Modifier.testTag(BrowseTags.SHELF_CREATE_ADD), enabled = name.isNotBlank()) {
                Text(stringResource(R.string.shelf_create_and_add))
            }
        },
        dismissButton = { TextButton(onDismiss) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

/** "by" and the authors: italic Fraunces in Reading Room, as on the web. */
@Composable
private fun byStyle(): TextStyle {
    val look = Litara.extras
    val body = MaterialTheme.typography.bodyLarge
    return when {
        look.afterHours -> body.copy(fontFamily = FrauncesFamily, fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
        look.readingRoom -> body.copy(fontFamily = FrauncesFamily, fontStyle = FontStyle.Italic)
        else -> body
    }
}

/** A series under the title: brass-outlined italic in Reading Room, a tinted pill in Clean. */
@Composable
private fun SeriesTag(name: String, onClick: () -> Unit) {
    val look = Litara.extras
    if (look.afterHours) {
        TextButton(onClick, Modifier.heightIn(min = 48.dp)) {
            Icon(Icons.AutoMirrored.Outlined.MenuBook, contentDescription = null, modifier = Modifier.size(15.dp))
            Text(name, Modifier.padding(start = 5.dp), style = MaterialTheme.typography.labelLarge, letterSpacing = 0.8.sp, textAlign = TextAlign.Center)
        }
        return
    }
    val rr = look.readingRoom
    val shape = if (rr) RoundedCornerShape(3.dp) else RoundedCornerShape(50)
    Row(
        Modifier.clip(shape)
            .then(if (rr) Modifier.border(1.dp, Litara.extras.brass, shape) else Modifier.background(MaterialTheme.colorScheme.primaryContainer, shape))
            .clickable(onClick = onClick).padding(horizontal = 10.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        Icon(Icons.AutoMirrored.Outlined.MenuBook, contentDescription = null, modifier = Modifier.size(14.dp),
            tint = if (rr) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onPrimaryContainer)
        Text(name, style = if (rr) MaterialTheme.typography.bodyMedium.copy(fontFamily = FrauncesFamily, fontStyle = FontStyle.Italic) else MaterialTheme.typography.labelLarge,
            color = if (rr) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onPrimaryContainer)
    }
}

/** An icon over a short label, one of the row of actions under Read and Listen. */
@Composable
private fun IconAction(icon: ImageVector, label: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    val look = Litara.extras
    val rr = look.readingRoom
    val scheme = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(if (rr) 4.dp else 18.dp)
    Column(
        modifier.clip(RoundedCornerShape(8.dp)).clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .then(if (look.afterHours) Modifier.heightIn(min = 48.dp) else Modifier)
            .padding(horizontal = 8.dp, vertical = 4.dp)
            .semantics(mergeDescendants = true) {},
        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        // Leather with a foil icon in Reading Room, so the actions stand off the cream page.
        Box(
            Modifier.size(width = 52.dp, height = if (look.afterHours) 26.dp else 36.dp)
                .then(when {
                    look.afterHours -> Modifier
                    rr -> Modifier.background(look.leather, shape).border(1.dp, look.foil.copy(alpha = 0.6f), shape)
                    else -> Modifier.background(scheme.surfaceContainerHigh, shape)
                }),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, modifier = Modifier.size(20.dp),
                tint = (if (rr) look.foil else scheme.primary).copy(alpha = if (enabled) 1f else 0.38f))
        }
        Text(label, style = MaterialTheme.typography.labelMedium, color = scheme.onSurface.copy(alpha = if (enabled) 1f else 0.38f),
            textAlign = if (look.afterHours) TextAlign.Center else null)
    }
}

/** A row that folds a part of the page open or shut, saying what is inside while shut. */
@Composable
internal fun FoldRow(icon: ImageVector, title: String, summary: String, isOpen: Boolean, modifier: Modifier = Modifier, first: Boolean = false, onToggle: () -> Unit) {
    val scheme = MaterialTheme.colorScheme
    val look = Litara.extras
    if (!first) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = scheme.outlineVariant)
    Row(
        modifier.fillMaxWidth().clickable(onClickLabel = stringResource(if (isOpen) R.string.title_section_close else R.string.title_section_open, title), onClick = onToggle)
            .padding(horizontal = 16.dp, vertical = 14.dp).semantics { heading() },
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        if (!look.afterHours) Icon(icon, contentDescription = null, tint = if (look.readingRoom) look.brass else scheme.primary, modifier = Modifier.size(22.dp))
        Column(Modifier.weight(1f)) {
            Text(title, style = when {
                look.afterHours -> MaterialTheme.typography.titleLarge
                look.readingRoom -> MaterialTheme.typography.titleMedium.copy(fontFamily = FrauncesFamily)
                else -> MaterialTheme.typography.titleMedium
            })
            if (summary.isNotBlank()) Text(summary, style = MaterialTheme.typography.bodySmall, color = scheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Icon(if (isOpen) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = null, tint = scheme.onSurfaceVariant)
    }
}

@Composable
internal fun FoldBody(content: @Composable ColumnScope.() -> Unit) =
    Column(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 14.dp), verticalArrangement = Arrangement.spacedBy(8.dp), content = content)

/** One fact as label and value, with the web's dotted leader in Reading Room. */
@Composable
private fun Fact(label: String, value: String) {
    val rr = Litara.extras.readingRoom
    val line = MaterialTheme.colorScheme.outlineVariant
    Row(verticalAlignment = Alignment.Bottom) {
        Text(label, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Box(Modifier.weight(1f).padding(horizontal = 6.dp, vertical = 5.dp).height(1.dp).drawBehind {
            if (rr) {
                var x = 0f
                while (x < size.width) { drawCircle(line, 1.dp.toPx() / 1.4f, androidx.compose.ui.geometry.Offset(x, size.height / 2)); x += 3.dp.toPx() }
            }
        })
        Text(value, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.End)
    }
}

@Composable
private fun readingSummary(p: LTitlePersonal): String {
    fun day(iso: String?): String? = isoToTypedDate(iso).takeIf { it.isNotEmpty() }?.let { releaseWords(it) }
    val dates = when {
        day(p.finishedAt) != null -> stringResource(R.string.title_finished_on, day(p.finishedAt)!!)
        day(p.startedAt) != null -> stringResource(R.string.title_started_on, day(p.startedAt)!!)
        else -> stringResource(R.string.title_no_reading_yet)
    }
    return dates + " · " + stringResource(if (p.data.review.isBlank()) R.string.title_no_review else R.string.title_review_written)
}

@Composable
private fun formatsSummary(ui: TitleUi, booksUi: com.litara.feature.litara.BooksUi): String {
    val downloaded = stringResource(R.string.title_downloaded).lowercase()
    val ebooks = ui.editions.map { e ->
        val name = e.file.format.uppercase()
        if (booksUi.books.any { it.edition.id == e.id && it.downloaded }) "$name ($downloaded)" else name
    }
    val audio = List(ui.recordings.size) { stringResource(R.string.title_listen_audiobook) }
    return (ebooks + audio).joinToString(" · ")
}

@Composable
private fun paperSummary(copies: List<CopyReading>, count: Long): String {
    val first = copies.firstOrNull() ?: return pluralStringResource(R.plurals.title_paper_copies, count.toInt(), count.toInt())
    val where = listOfNotNull(paperBinding(first.copy.binding), first.copy.location?.takeIf { it.isNotBlank() })
    val status = first.reading?.let { paperStatus(it.status) }
    val more = if (copies.size > 1) pluralStringResource(R.plurals.title_paper_copies, copies.size, copies.size) else null
    return (listOfNotNull(more) + where + listOfNotNull(status)).joinToString(" · ")
}

@Composable
private fun paperBinding(binding: String?): String? = when (binding) {
    "hardcover" -> stringResource(R.string.paper_hardcover)
    "paperback" -> stringResource(R.string.paper_paperback)
    else -> null
}

@Composable
private fun paperStatus(status: String): String = stringResource(when (status) {
    "finished" -> R.string.paper_status_finished
    "reading" -> R.string.paper_status_reading
    else -> R.string.paper_status_not_started
})

/** Every ebook and audiobook of the title, each with its own actions. */
@Composable
private fun Formats(t: LTitleSummary, ui: TitleUi, booksUi: com.litara.feature.litara.BooksUi, books: LitaraBooksViewModel,
    onRead: (String, String) -> Unit, onListen: (String) -> Unit) {
    ui.editions.forEachIndexed { i, e ->
        if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        val open = openability(e)
        // The same edition as the ebook actions know it, which is the one that changes when they are used.
        val row = booksUi.books.firstOrNull { it.edition.id == e.id }
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                LitaraChip(e.file.format.uppercase())
                Column(Modifier.weight(1f)) {
                    Text(e.label.ifBlank { e.file.format.uppercase() }, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold)
                    val line = listOfNotNull(e.language, stringResource(R.string.title_finished).takeIf { row == null && e.completion.finished },
                        (open as? BookOpen.No)?.let { stringResource(R.string.title_cannot_open, it.reason) }).joinToString(" · ")
                    if (line.isNotBlank()) Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (row != null) EbookStatus(row)
                }
                Button({ onRead(e.id, e.file.format) }, enabled = open is BookOpen.Yes) { IconLabel(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.title_read)) }
            }
            if (row != null) EbookButtons(row, booksUi, books)
            if (e.file.availability == "available") SendToDeviceButton(e.file, e.label.ifBlank { e.file.format.uppercase() })
        }
    }
    ui.recordings.forEachIndexed { i, r ->
        if (i > 0 || ui.editions.isNotEmpty()) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            LitaraChip(stringResource(R.string.browse_chip_audio), ChipTone.AUDIO, Icons.Outlined.Headphones)
            Text(r.label.ifBlank { t.title }, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
            OutlinedButton({ onListen(r.id) }) { IconLabel(Icons.Outlined.Headphones, stringResource(R.string.title_listen_short)) }
        }
    }
}

/** The synopsis, six lines until opened. */
@Composable
private fun Synopsis(text: String) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.testTag(BrowseTags.SYNOPSIS)) {
        Text(text, style = MaterialTheme.typography.bodyMedium, maxLines = if (open) Int.MAX_VALUE else 6,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
        if (text.length > 320) TextButton({ open = !open }) { Text(stringResource(if (open) R.string.title_show_less else R.string.title_show_more)) }
    }
}

@Composable
private fun YourReview(p: LTitlePersonal, enabled: Boolean, onEdit: () -> Unit) {
    Column(Modifier.testTag(BrowseTags.REVIEW)) {
        SectionHeading(stringResource(R.string.title_your_review), aside = stringResource(R.string.title_private))
        if (p.data.review.isBlank()) Text(stringResource(R.string.title_review_none), style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 4.dp))
        else Text(p.data.review, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(top = 4.dp))
        ActionButton(Icons.Filled.Edit, stringResource(if (p.data.review.isBlank()) R.string.title_review_write else R.string.title_review_edit),
            enabled = enabled, onClick = onEdit)
    }
}

/** Started and finished, noting which dates the reader set, with Change dates. */
@Composable
private fun YourDates(p: LTitlePersonal, enabled: Boolean, onEdit: () -> Unit) {
    val mine = stringResource(R.string.title_date_yours)
    fun day(iso: String?): String = isoToTypedDate(iso).takeIf { it.isNotEmpty() }?.let { releaseWords(it) } ?: "–"
    Column(Modifier.testTag(BrowseTags.DATES)) {
        Text(stringResource(R.string.title_started_on, day(p.startedAt)) + (if (p.data.startedAt != null) " $mine" else ""), style = MaterialTheme.typography.bodyMedium)
        Text(stringResource(R.string.title_finished_on, day(p.finishedAt)) + (if (p.data.finishedAt != null) " $mine" else ""), style = MaterialTheme.typography.bodyMedium)
        ActionButton(Icons.Filled.Edit, stringResource(R.string.title_change_dates), enabled = enabled, onClick = onEdit)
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
