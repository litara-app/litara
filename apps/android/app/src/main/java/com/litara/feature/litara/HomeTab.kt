package com.litara.feature.litara

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.LocalFireDepartment
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Headphones
import kotlin.math.roundToInt
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LReadingGoal
import com.litara.core.litara.LReadingGoalWrite
import com.litara.core.litara.LReadingStats
import com.litara.core.litara.LTitleRow
import com.litara.core.litara.LitaraHttpException
import com.litara.core.litara.TitleQuery
import com.litara.core.litara.usesAudioCover
import com.litara.core.litara.LEdition
import com.litara.core.litara.LProgressBar
import com.litara.feature.litara.browse.BookCover
import com.litara.feature.litara.browse.BrowseViewModel
import com.litara.feature.litara.browse.ErrorLine
import com.litara.ui.theme.AfterHoursRuleHeading
import com.litara.ui.theme.FeaturedBook
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
import com.litara.ui.theme.horizontalBleed
import dagger.hilt.android.lifecycle.HiltViewModel
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.util.UUID
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** One book as Home draws it; [audio] picks the audiobook's cover. */
data class HomeBook(val titleId: String, val title: String, val authors: List<String>, val audio: Boolean, val recordingId: String? = null)

/** What the featured book offers beyond its title (ADR-0181): the lines of progress, and what Resume and Listen open. */
data class HomeFeature(val titleId: String, val bars: List<LProgressBar>, val edition: LEdition?, val recordingId: String?)

data class HomeUi(
    val loading: Boolean = true,
    val reading: List<HomeBook> = emptyList(),
    val listening: List<HomeBook> = emptyList(),
    val recent: List<HomeBook> = emptyList(),
    /** For the book Home leads with; null until read, or when reading it failed. */
    val feature: HomeFeature? = null,
    val stats: LReadingStats? = null,
    val goal: LReadingGoal? = null,
    /** Open while the goal is being set; null otherwise. */
    val editing: GoalEdit? = null,
    /** Set only when nothing at all could be loaded, which is not the same as an empty library. */
    val error: String? = null,
    val loaded: Boolean = false,
) {
    /** The book to pick up next: one being read comes before one being listened to. */
    val next: HomeBook? get() = reading.firstOrNull() ?: listening.firstOrNull()
}

private const val ROW = 20
private const val STATS_DAYS = 30L

private fun LTitleRow.asHomeBook() = HomeBook(id, title, authors, usesAudioCover(editionCount, recordingCount))

private fun instant(value: String?): Instant? = value?.let { runCatching { Instant.parse(it) }.getOrNull() }

@HiltViewModel
class HomeViewModel @Inject constructor(app: Application, repo: LitaraRepository) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(HomeUi())
    val ui: StateFlow<HomeUi> = _ui.asStateFlow()
    private var job: Job? = null

    private fun zone() = ZoneId.systemDefault().id

    fun editGoal() = _ui.update { if (it.goal == null) it else it.copy(editing = GoalEdit()) }

    fun closeGoal() = _ui.update { it.copy(editing = null) }

    /** Sets, changes or, with no [books], removes this year's goal. It is only shown as saved once the server has it. */
    fun saveGoal(books: Int?) {
        val goal = _ui.value.goal ?: return
        if (_ui.value.editing?.saving == true) return
        _ui.update { it.copy(editing = GoalEdit(saving = true)) }
        viewModelScope.launch {
            try {
                val write = LReadingGoalWrite(UUID.randomUUID().toString(), goal.revision, Instant.now().toString(), books)
                val saved = client().putReadingGoal(goal.year, zone(), write)
                _ui.update { it.copy(goal = saved, editing = null) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (e is LitaraHttpException && e.status == 409) {
                    // Changed elsewhere since it was read: show what is there now, and let the person decide again.
                    val current = runCatching { client().readingGoal(goal.year, zone()) }.getOrNull()
                    _ui.update { it.copy(goal = current ?: it.goal, editing = GoalEdit(message = text(R.string.goal_changed_elsewhere))) }
                } else {
                    val why = message(e)
                    _ui.update { it.copy(editing = GoalEdit(message = why)) }
                }
            }
        }
    }

    /** Each part is loaded on its own, so that one that fails does not blank the rest. */
    fun load() {
        if (job?.isActive == true) return
        _ui.update { it.copy(loading = true, error = null) }
        job = viewModelScope.launch {
            var failure: Throwable? = null
            suspend fun <T> part(block: suspend () -> T): T? = try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                failure = e
                null
            }
            coroutineScope {
                val stats = async {
                    part {
                        val today = LocalDate.now()
                        client().readingStats(today.minusDays(STATS_DAYS - 1).toString(), today.toString(), ZoneId.systemDefault().id)
                    }
                }
                val goal = async { part { client().readingGoal(LocalDate.now().year, zone()) } }
                val recent = async { part { client().titleRows(TitleQuery(sort = "added", descending = true), 0, ROW).items.map { it.asHomeBook() } } }
                val listening = async { part { listening() } }
                val reading = async { part { reading() } }
                val s = stats.await()
                val g = goal.await()
                val added = recent.await()
                val heard = listening.await()
                val read = reading.await()
                val nothing = added == null && heard == null && read == null
                _ui.update {
                    HomeUi(
                        loading = false, loaded = true, stats = s ?: it.stats, goal = g ?: it.goal, editing = it.editing,
                        recent = added ?: it.recent, listening = heard ?: it.listening, reading = read ?: it.reading,
                        feature = it.feature,
                        error = failure?.takeIf { nothing }?.let(::message),
                    )
                }
                // After the lists, so that the page does not wait for it.
                val next = _ui.value.next
                val feature = next?.let { part { feature(it) } }
                _ui.update { it.copy(feature = feature) }
            }
        }
    }

    /** Audiobooks started and not finished, the one used last first. */
    private suspend fun listening(): List<HomeBook> = client().listAllRecordings().items
        .filter { it.completion?.finished != true && it.lastActivityAt != null }
        .sortedByDescending { instant(it.lastActivityAt) }
        .take(ROW)
        .map { HomeBook(it.titleId, it.title, it.authors, audio = true, recordingId = it.id) }

    private suspend fun feature(book: HomeBook): HomeFeature {
        val detail = client().title(book.titleId)
        val openable = client().listAllEditions(book.titleId).filter { openability(it) is BookOpen.Yes }
        // With several ebooks, Resume opens the one read last.
        val edition = if (openable.size < 2) openable.firstOrNull() else openable.maxByOrNull {
            instant(client().editionPosition(it.id).position?.receivedAt) ?: Instant.EPOCH
        }
        val recording = book.recordingId ?: _ui.value.listening.firstOrNull { it.titleId == book.titleId }?.recordingId
            ?: client().titleRecordings(book.titleId).items.firstOrNull()?.id
        return HomeFeature(book.titleId, detail.progress?.bars.orEmpty(), edition, recording)
    }

    /**
     * Ebooks in progress, the one read last first. The title list neither says when a book was last read nor
     * orders by it, so the saved place of each ebook says both.
     */
    private suspend fun reading(): List<HomeBook> {
        // A book picked as Re-reading is in progress too (ADR-0163).
        val started = listOf("reading", "rereading").flatMap { client().titleRows(TitleQuery(status = it), 0, ROW).items }.filter { it.editionCount > 0 }
        return started.mapNotNull { row ->
            val last = client().listAllEditions(row.id)
                .filter { !it.completion.finished }
                .mapNotNull { instant(client().editionPosition(it.id).position?.receivedAt) }
                .maxOrNull()
            last?.let { it to HomeBook(row.id, row.title, row.authors, audio = false) }
        }.sortedByDescending { it.first }.map { it.second }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeTab(userName: String, onOpenProfile: () -> Unit, onOpenDownloads: () -> Unit, onBook: (String) -> Unit,
    onRead: (editionId: String, format: String) -> Unit, onListen: (recordingId: String) -> Unit, vm: HomeViewModel = hiltViewModel()) {
    // Loaded each time Home comes back, so what was just read or added shows.
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val afterHours = Litara.extras.afterHours
    val goal = ui.goal
    val edit = ui.editing
    if (goal != null && edit != null) GoalDialog(goal, edit, onSave = vm::saveGoal, onDismiss = vm::closeGoal)
    PullToRefreshBox(isRefreshing = ui.loading, onRefresh = vm::load, modifier = Modifier.fillMaxSize().testTag(ShellTags.HOME)) {
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom = 24.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Header(userName, onOpenProfile)
            val error = ui.error
            val empty = ui.reading.isEmpty() && ui.listening.isEmpty() && ui.recent.isEmpty()
            when {
                error != null -> Column(Modifier.padding(vertical = 32.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    ErrorLine(error, null)
                    Button(vm::load) { IconLabel(Icons.Outlined.Refresh, stringResource(R.string.browse_retry)) }
                    Button(onOpenDownloads) { IconLabel(Icons.Outlined.Download, stringResource(R.string.home_open_downloads)) }
                }
                empty && ui.loaded -> Text(stringResource(R.string.home_empty), color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(vertical = 48.dp))
                else -> {
                    // The book to pick up next: one being read comes before one being listened to.
                    val fromReading = ui.reading.firstOrNull()
                    val next = ui.next
                    if (!afterHours || next == null) Stats(ui.stats, ui.goal, vm::editGoal)
                    if (next != null) {
                        Continue(vm, next, stringResource(if (fromReading != null) R.string.home_continue_reading else R.string.home_continue_listening),
                            ui.feature?.takeIf { it.titleId == next.titleId }, onRead, onListen) { onBook(next.titleId) }
                    }
                    val moreReading = ui.reading.drop(1)
                    val moreListening = if (fromReading != null) ui.listening else ui.listening.drop(1)
                    BookRowStrip(vm, stringResource(R.string.home_up_next), moreReading, onBook)
                    BookRowStrip(vm, stringResource(R.string.home_continue_listening), moreListening, onBook)
                    BookRowStrip(vm, stringResource(R.string.home_recently_added), ui.recent, onBook)
                    if (afterHours && next != null) Stats(ui.stats, ui.goal, vm::editGoal)
                }
            }
        }
    }
}

/** An icon beside the words of a button. */
@Composable
fun IconLabel(icon: ImageVector, text: String) {
    Icon(icon, contentDescription = null, modifier = Modifier.size(18.dp))
    Text(text, modifier = Modifier.padding(start = 8.dp))
}

@Composable
private fun Header(userName: String, onOpenProfile: () -> Unit) {
    val greeting = stringResource(
        when (LocalTime.now().hour) {
            in 5..11 -> R.string.home_good_morning
            in 12..17 -> R.string.home_good_afternoon
            else -> R.string.home_good_evening
        },
    )
    val look = Litara.extras
    val frame = if (look.afterHours) Modifier.horizontalBleed().background(look.leather2) else Modifier
    val insets = if (look.afterHours) Modifier.padding(horizontal = 16.dp, vertical = 6.dp) else Modifier.padding(top = 8.dp)
    Column(frame.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().then(insets), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(greeting, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(userName, style = MaterialTheme.typography.titleLarge,
                    fontWeight = if (look.afterHours) FontWeight.Normal else FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Avatar(userName, if (look.afterHours) 48 else 40, Modifier.clickable(onClickLabel = stringResource(R.string.home_open_you), onClick = onOpenProfile))
        }
        if (look.afterHours) HorizontalDivider(color = look.foil.copy(alpha = 0.35f))
    }
}

/** The account's initial in a circle. */
@Composable
fun Avatar(name: String, size: Int, modifier: Modifier = Modifier) {
    Box(Modifier.size(size.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer).then(modifier), contentAlignment = Alignment.Center) {
        Text(name.take(1).uppercase(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onPrimaryContainer)
    }
}

/** Streak and yearly goal side by side, as BookOrbit had them; each shows once the server has answered for it. */
@Composable
private fun Stats(stats: LReadingStats?, goal: LReadingGoal?, onGoal: () -> Unit) {
    if (stats == null && goal == null) return
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        if (stats != null) StreakCard(stats, Modifier.weight(1f).fillMaxHeight())
        if (goal != null) GoalCard(goal, onGoal, Modifier.weight(1f).fillMaxHeight())
    }
}

@Composable
private fun StreakCard(stats: LReadingStats, modifier: Modifier) {
    val week = (6L downTo 0L).map { LocalDate.now().minusDays(it).toString() }
    val byDate = stats.activity.associateBy { it.date }
    StatCard(modifier, Icons.Filled.LocalFireDepartment, stringResource(R.string.home_streak)) {
        val days = stats.currentStreak.toInt()
        Text(pluralStringResource(R.plurals.home_streak_days, days, days), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
        // One dot for each of the last seven days, filled on the days that count toward a streak.
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp), modifier = Modifier.padding(top = 8.dp)) {
            week.forEach {
                Box(Modifier.size(8.dp).clip(CircleShape).background(
                    if (byDate[it]?.readingDay == true) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant))
            }
        }
    }
}

@Composable
fun StatCard(modifier: Modifier, icon: ImageVector, label: String, content: @Composable () -> Unit) {
    Card(modifier, shape = RoundedCornerShape(16.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
        Column(Modifier.fillMaxWidth().padding(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(start = 6.dp))
            }
            Spacer(Modifier.height(4.dp))
            content()
        }
    }
}

@Composable
private fun Continue(vm: BrowseViewModel, book: HomeBook, label: String, feature: HomeFeature?,
    onRead: (String, String) -> Unit, onListen: (String) -> Unit, onClick: () -> Unit) {
    if (Litara.extras.afterHours) {
        FeaturedBook(
            vm.coverUrl(book.titleId, book.audio), vm.covers, title = book.title, author = book.authors.firstOrNull(), description = null,
            // Up by the column's gap, so the artwork starts at the header's rule.
            modifier = Modifier.offset(y = (-8).dp).horizontalBleed().testTag(ShellTags.CONTINUE).clickable(role = Role.Button, onClick = onClick),
        ) {
            Text(label, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary, letterSpacing = 1.sp,
                modifier = Modifier.padding(top = 8.dp), textAlign = TextAlign.Center)
            Text(book.title, style = MaterialTheme.typography.headlineLarge, textAlign = TextAlign.Center, modifier = Modifier.semantics { heading() })
            if (book.authors.isNotEmpty()) {
                Text(book.authors.joinToString(", "), style = MaterialTheme.typography.bodyLarge.copy(fontFamily = FrauncesFamily, fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
            }
            if (feature != null) ResumeControls(feature, fromAudio = book.audio, onRead, onListen)
        }
        return
    }
    Card(onClick, Modifier.fillMaxWidth().testTag(ShellTags.CONTINUE), shape = RoundedCornerShape(20.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
        Column(Modifier.padding(16.dp)) {
            Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
            Row(Modifier.padding(top = 10.dp)) {
                BookCover(vm.coverUrl(book.titleId, book.audio), vm.covers, null, book.title, book.authors.firstOrNull(), width = 84)
                Column(Modifier.weight(1f).padding(start = 16.dp)) {
                    Text(book.title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    Text(book.authors.joinToString(", "), style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

/** A heading and a row of covers that scrolls sideways; nothing at all when there are no books. */
/** The progress lines and the Resume and Listen buttons under the featured book (ADR-0181). */
@Composable
private fun ResumeControls(feature: HomeFeature, fromAudio: Boolean, onRead: (String, String) -> Unit, onListen: (String) -> Unit) {
    Column(Modifier.fillMaxWidth().padding(top = 6.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        feature.bars.forEach { bar ->
            val name = stringResource(when (bar.medium) {
                "audio" -> R.string.home_progress_listening
                "paper" -> R.string.home_progress_paper
                else -> R.string.home_progress_reading
            })
            val fraction = bar.fraction.toFloat().coerceIn(0f, 1f)
            Column(Modifier.semantics(mergeDescendants = true) {}, verticalArrangement = Arrangement.spacedBy(5.dp)) {
                Row(Modifier.fillMaxWidth()) {
                    Text(name, Modifier.weight(1f), style = MaterialTheme.typography.bodySmall)
                    Text(stringResource(R.string.home_progress_percent, (fraction * 100).roundToInt()), style = MaterialTheme.typography.labelLarge)
                }
                LinearProgressIndicator(progress = { fraction }, modifier = Modifier.fillMaxWidth().height(5.dp),
                    color = Litara.extras.brass, trackColor = MaterialTheme.colorScheme.outlineVariant, drawStopIndicator = {})
            }
        }
        val edition = feature.edition
        val recording = feature.recordingId
        if (edition == null && recording == null) return@Column
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            val size = Modifier.weight(1f).heightIn(min = 48.dp)
            val shape = RoundedCornerShape(7.dp)
            // The filled button is the way the reader was last going.
            val listenFirst = recording != null && (fromAudio || edition == null)
            if (edition != null) {
                val resume = @Composable { IconLabel(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.home_resume)) }
                val open = { onRead(edition.id, edition.file.format) }
                if (listenFirst) OutlinedButton(open, size.testTag(ShellTags.RESUME)) { resume() }
                else Button(open, size.testTag(ShellTags.RESUME), shape = shape) { resume() }
            }
            if (recording != null) {
                val listen = @Composable { IconLabel(Icons.Outlined.Headphones, stringResource(R.string.title_listen_short)) }
                if (listenFirst) Button({ onListen(recording) }, size.testTag(ShellTags.LISTEN), shape = shape) { listen() }
                else OutlinedButton({ onListen(recording) }, size.testTag(ShellTags.LISTEN)) { listen() }
            }
        }
    }
}

@Composable
private fun BookRowStrip(vm: BrowseViewModel, heading: String, books: List<HomeBook>, onBook: (String) -> Unit) {
    if (books.isEmpty()) return
    val afterHours = Litara.extras.afterHours
    val headingPadding = Modifier.padding(vertical = 8.dp)
    Column {
        if (afterHours) AfterHoursRuleHeading(heading, Modifier.fillMaxWidth().then(headingPadding))
        else Text(heading, style = MaterialTheme.typography.titleMedium, modifier = headingPadding)
        LazyRow(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            // One title can hold both an ebook and an audiobook, so the key says which this is.
            items(books.distinctBy { it.titleId to it.audio }, key = { "${it.titleId}-${it.audio}" }) { b ->
                Column(Modifier.width(104.dp).clickable { onBook(b.titleId) }) {
                    BookCover(vm.coverUrl(b.titleId, b.audio), vm.covers, null, b.title, b.authors.firstOrNull(), width = 104)
                    val type = if (afterHours) MaterialTheme.typography.titleLarge.copy(fontSize = 18.sp, lineHeight = 21.sp)
                        else MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium)
                    Text(b.title, style = type, maxLines = 2,
                        overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp))
                    Text(b.authors.joinToString(", "), style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}
