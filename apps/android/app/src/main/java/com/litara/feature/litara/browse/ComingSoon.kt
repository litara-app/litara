package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LComingSoon
import com.litara.core.litara.LFollow
import com.litara.core.litara.LFollowList
import com.litara.core.litara.LReleaseItem
import com.litara.core.litara.isFollowing
import com.litara.core.litara.releaseProvider
import com.litara.core.litara.releaseWords
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.TextButton
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.sp
import com.litara.core.litara.ReleaseStop
import com.litara.core.litara.daysUntil
import com.litara.core.litara.monthsAhead
import com.litara.core.litara.nextRelease
import com.litara.core.litara.releaseAfter
import com.litara.core.litara.releaseStops
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraPanel
import com.litara.ui.theme.SectionHeading
import java.time.LocalDate
import java.time.format.TextStyle
import java.util.Locale

// Coming soon and follows (ADR-0150 points 7 and 8), as on the web's /coming page.

data class ComingSoonUi(
    val scope: String = "followed",
    val loading: Boolean = true,
    val error: String? = null,
    val list: LComingSoon? = null,
    val follows: LFollowList? = null,
    /** The author or series whose follow is being changed. */
    val changing: String? = null,
)

@HiltViewModel
class ComingSoonViewModel @Inject constructor(app: Application, repo: LitaraRepository) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(ComingSoonUi())
    val ui: StateFlow<ComingSoonUi> = _ui.asStateFlow()

    fun load() {
        val scope = _ui.value.scope
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val list = client().releases(scope)
                val follows = client().follows()
                _ui.update { if (it.scope != scope) it else it.copy(loading = false, list = list, follows = follows) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    fun setScope(scope: String) {
        if (scope == _ui.value.scope) return
        _ui.update { it.copy(scope = scope, list = null) }
        load()
    }

    fun setFollow(f: LFollow, follow: Boolean) {
        if (_ui.value.changing != null) return
        _ui.update { it.copy(changing = f.kind + f.name) }
        viewModelScope.launch {
            try {
                val follows = client().setFollow(f.kind, f.name, follow)
                _ui.update { it.copy(changing = null, follows = follows) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(changing = null, error = message(e)) }
            }
        }
    }

    fun coverUrl(path: String): String? = path.takeIf { it.startsWith("/") }?.let { repo.clientOrNull()?.url(it) }
}

/** The Library tab's Coming soon: new and announced books of what the reader follows, by month, then what they follow. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ComingSoonSection(nav: BrowseNav, vm: ComingSoonViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val scopes = listOf("followed" to stringResource(R.string.coming_scope_followed), "all" to stringResource(R.string.coming_scope_all))
    LibraryBar {
        BarChoice(Icons.Filled.FilterList, stringResource(R.string.bar_show, scopes.first { it.first == ui.scope }.second),
            scopes, ui.scope, vm::setScope, Modifier.testTag(BrowseTags.COMING_SCOPE), dot = ui.scope != "followed")
    }
    if (ui.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
    ui.error?.let { ErrorLine(it, vm::load) }
    val list = ui.list
    val items = list?.items.orEmpty()
    val stops = releaseStops(items)
    val next = nextRelease(items)
    val today = remember { LocalDate.now() }
    val links = LocalUriHandler.current
    val open = { url: String -> runCatching { links.openUri(url) }; Unit }
    // The web's layout (ADR-0175, here ADR-0184): the next book with a day countdown, then a timeline by month with Today.
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
        if (list != null && stops.isEmpty()) {
            item {
                EmptyNote(stringResource(
                    if (ui.scope == "followed" && list.following == 0L) R.string.coming_follows_none else R.string.coming_nothing,
                ))
            }
        }
        if (next != null) item(key = "next") { NextUp(next, items, today, vm, nav, open) }
        val firstAhead = stops.indexOfFirst { !it.out }
        stops.forEachIndexed { i, stop ->
            if (i == firstAhead && i > 0) item(key = "today") { TodayMark() }
            item(key = "stop-" + stop.key) { StopHeading(stop, last = i == stops.lastIndex && stop.items.isEmpty()) }
            items(stop.items, key = { "release-" + it.key }) { r ->
                Rail(last = i == stops.lastIndex && r == stop.items.last()) {
                    ReleaseCard(r, today, ui.scope == "all", vm, nav, open)
                }
            }
        }
        val follows = ui.follows?.items.orEmpty()
        if (list != null && follows.isNotEmpty()) {
            item(key = "follows") {
                SectionHeading(stringResource(R.string.coming_what_you_follow), Modifier.padding(top = 20.dp, bottom = 4.dp))
                Text(stringResource(R.string.coming_follow_note), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            listOf("author" to R.string.coming_follows_authors, "series" to R.string.coming_follows_series).forEach { (kind, heading) ->
                val group = follows.filter { it.kind == kind }
                if (group.isNotEmpty()) {
                    item(key = "follows-$kind") {
                        Text(stringResource(heading), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp))
                    }
                    items(group, key = { "follow-" + it.kind + "-" + it.name.lowercase() }) { f ->
                        EntryRow(
                            f.name,
                            listOf(stringResource(if (f.source == "started") R.string.coming_from_reading else R.string.coming_followed_by_you)),
                            { if (f.kind == "author") nav.author(f.name) else nav.series(f.name) },
                            Modifier.testTag(BrowseTags.followRow(f.name)),
                            trailing = {
                                ActionButton(
                                    if (f.following) Icons.Filled.Close else Icons.Filled.Notifications,
                                    stringResource(if (f.following) R.string.coming_unfollow else R.string.coming_follow_again),
                                    enabled = ui.changing == null,
                                ) { vm.setFollow(f, !f.following) }
                            },
                        )
                    }
                }
            }
        }
    }
}

/** "13 Oct" or "12 Jan 2027" for a full date; the month and year for a month; the year alone. */
private fun dayMonth(date: String, withYear: Boolean): String {
    val d = runCatching { LocalDate.parse(date) }.getOrNull() ?: return releaseWords(date)
    val month = d.month.getDisplayName(TextStyle.SHORT, Locale.getDefault())
    return if (withYear) "${d.dayOfMonth} $month ${d.year}" else "${d.dayOfMonth} $month"
}

private fun monthName(month: Int, style: TextStyle): String =
    java.time.Month.of(month.coerceIn(1, 12)).getDisplayName(style, Locale.getDefault())

/** "Out 13 Oct", "Coming 12 Jan", "Coming in 2027" or "Date not announced". */
@Composable
private fun dayWords(it: LReleaseItem): String = when {
    it.released.isBlank() -> stringResource(R.string.coming_group_undated)
    it.released.length == 4 -> stringResource(R.string.coming_in_year, it.released)
    it.state == "new" -> stringResource(R.string.coming_out_on, if (it.released.length == 10) dayMonth(it.released, false) else releaseWords(it.released))
    else -> stringResource(R.string.coming_on, if (it.released.length == 10) dayMonth(it.released, false) else releaseWords(it.released))
}

/** How far off a full date is: "in 32 days", "tomorrow", "out today", "out 59 days ago". */
@Composable
private fun distanceWords(date: String, today: LocalDate): String? {
    val n = daysUntil(date, today) ?: return null
    return when {
        n == 0L -> stringResource(R.string.coming_out_today)
        n == 1L -> stringResource(R.string.coming_tomorrow)
        n > 1 -> pluralStringResource(R.plurals.coming_in_days, n.toInt(), n.toInt())
        n == -1L -> stringResource(R.string.coming_out_yesterday)
        else -> pluralStringResource(R.plurals.coming_days_ago, (-n).toInt(), (-n).toInt())
    }
}

/** "Book 2 of Bomb Light · Neal Stephenson", with the series and author tappable. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Place(item: LReleaseItem, nav: BrowseNav) {
    val link = MaterialTheme.colorScheme.primary
    val dim = MaterialTheme.colorScheme.onSurfaceVariant
    FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        if (item.seriesName.isNotBlank()) {
            if (item.seriesNumber > 0) Text(stringResource(R.string.coming_book_number, item.seriesNumber.toInt()), style = MaterialTheme.typography.bodyMedium, color = dim)
            Text(item.seriesName, style = MaterialTheme.typography.bodyMedium, color = link, modifier = Modifier.clickable { nav.series(item.seriesName) })
        }
        item.authors.firstOrNull()?.let { a ->
            if (item.seriesName.isNotBlank()) Text("·", style = MaterialTheme.typography.bodyMedium, color = dim)
            Text(a, style = MaterialTheme.typography.bodyMedium, color = link, modifier = Modifier.clickable { nav.author(a) })
        }
    }
}

/** The provider credit, opening the book's page there. */
@Composable
private fun Credit(item: LReleaseItem, open: (String) -> Unit) {
    val provider = releaseProvider(item.url)
    if (provider.isEmpty() || !item.url.startsWith("https://")) return
    TextButton({ open(item.url) }, contentPadding = PaddingValues(horizontal = 0.dp)) {
        Text(provider, style = MaterialTheme.typography.labelLarge)
        Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = null, modifier = Modifier.padding(start = 4.dp).size(14.dp))
    }
}

/** A release's cover in full colour; the cover endpoint draws a plain board when there is no picture. */
@Composable
private fun ReleaseCover(item: LReleaseItem, vm: ComingSoonViewModel, width: Int) =
    BookCover(vm.coverUrl(item.coverPath), vm.covers, null, item.title, item.authors.firstOrNull(), width = width)

/** Next to arrive: the cover, the day countdown, and the months ahead as a strip of bars. */
@Composable
private fun NextUp(item: LReleaseItem, all: List<LReleaseItem>, today: LocalDate, vm: ComingSoonViewModel, nav: BrowseNav, open: (String) -> Unit) {
    val x = Litara.extras
    val accent = if (x.readingRoom) x.brass else MaterialTheme.colorScheme.primary
    val days = daysUntil(item.released, today)
    val months = monthsAhead(all, today)
    val most = maxOf(1, months.maxOf { it.count })
    val coming = all.count { it.state == "coming" }
    val then = releaseAfter(all, item)
    LitaraPanel(Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 16.dp).testTag(BrowseTags.NEXT_RELEASE)) {
        Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            ReleaseCover(item, vm, 96)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Kicker(stringResource(R.string.coming_next_to_arrive))
                Text(item.title, style = MaterialTheme.typography.titleLarge.copy(fontFamily = if (x.readingRoom) FrauncesFamily else null), fontWeight = FontWeight.SemiBold)
                Place(item, nav)
                if (days != null && days > 0) {
                    Text(days.toString(), style = MaterialTheme.typography.displaySmall.copy(fontFamily = if (x.readingRoom) FrauncesFamily else null),
                        color = accent, fontWeight = FontWeight.SemiBold, modifier = Modifier.testTag(BrowseTags.COUNTDOWN))
                    Text(stringResource(if (days == 1L) R.string.coming_day_to_go else R.string.coming_days_to_go, dayMonth(item.released, true)),
                        style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    Text(if (days == 0L) stringResource(R.string.coming_out_today) else dayWords(item), style = MaterialTheme.typography.bodyLarge)
                }
                Credit(item, open)
            }
        }
        HorizontalDivider(Modifier.padding(vertical = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
        Kicker(stringResource(R.string.coming_months_ahead))
        Row(Modifier.fillMaxWidth().padding(top = 8.dp).semantics(mergeDescendants = true) {}, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            months.forEach { m ->
                Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Box(Modifier.fillMaxWidth().height(44.dp).background(MaterialTheme.colorScheme.surfaceContainerHighest, RoundedCornerShape(2.dp)),
                        contentAlignment = Alignment.BottomCenter) {
                        if (m.count > 0) Box(Modifier.fillMaxWidth().fillMaxHeight(m.count.toFloat() / most).background(accent, RoundedCornerShape(2.dp)))
                    }
                    Text(monthName(m.month, TextStyle.SHORT), style = MaterialTheme.typography.labelMedium,
                        fontWeight = if (m.now) FontWeight.Bold else FontWeight.Normal, color = if (m.now) accent else MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        val announced = pluralStringResource(R.plurals.coming_announced, coming, coming)
        Text(
            if (then == null) announced else announced + " · " + stringResource(R.string.coming_then, then.title) +
                if (then.released.length == 10) ", " + dayMonth(then.released, false) else "",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 8.dp),
        )
    }
}

/** Small spaced capitals over a part of the hero. */
@Composable
private fun Kicker(text: String) {
    val x = Litara.extras
    Text(text.uppercase(), style = MaterialTheme.typography.labelMedium, letterSpacing = 1.6.sp,
        color = if (x.readingRoom) x.brass else MaterialTheme.colorScheme.onSurfaceVariant)
}

/** The timeline's line down the left, with the content beside it. [last] ends the line. */
@Composable
private fun Rail(last: Boolean = false, node: Boolean = false, content: @Composable () -> Unit) {
    val x = Litara.extras
    val line = if (x.readingRoom) x.brass else MaterialTheme.colorScheme.outline
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min)) {
        Box(Modifier.width(24.dp).fillMaxHeight().drawBehind {
            val cx = 8.dp.toPx()
            drawLine(line.copy(alpha = 0.7f), Offset(cx, if (node) size.height / 2 else 0f), Offset(cx, if (last) size.height / 2 else size.height), 2.dp.toPx())
            if (node) {
                drawCircle(line, 6.dp.toPx(), Offset(cx, size.height / 2), style = Stroke(2.dp.toPx()))
            }
        })
        Box(Modifier.weight(1f).padding(bottom = 10.dp)) { content() }
    }
}

/** A month on the timeline: "Oct 2026", a year alone, or the undated books. */
@Composable
private fun StopHeading(stop: ReleaseStop, last: Boolean) {
    val x = Litara.extras
    val (mark, sub) = when {
        stop.year.isEmpty() -> stringResource(R.string.coming_later) to stringResource(R.string.coming_no_date)
        stop.month == 0 -> stop.year to stringResource(R.string.coming_sometime)
        else -> monthName(stop.month, TextStyle.SHORT) to stop.year
    }
    Rail(last = last, node = true) {
        Row(Modifier.padding(vertical = 6.dp).testTag(BrowseTags.RELEASE_GROUP).semantics(mergeDescendants = true) { heading() },
            verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(mark, style = MaterialTheme.typography.headlineSmall.copy(fontFamily = if (x.readingRoom) FrauncesFamily else null), fontWeight = FontWeight.SemiBold)
            Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(bottom = 3.dp))
        }
    }
}

/** The line between books already out and those still to come. */
@Composable
private fun TodayMark() {
    val red = MaterialTheme.colorScheme.error
    Column(Modifier.fillMaxWidth().padding(vertical = 6.dp).testTag(BrowseTags.TODAY)) {
        Text(stringResource(R.string.coming_today).uppercase(), style = MaterialTheme.typography.labelMedium, letterSpacing = 1.4.sp, color = red,
            modifier = Modifier.padding(start = 24.dp))
        Box(Modifier.fillMaxWidth().height(2.dp).drawBehind {
            drawLine(red, Offset(0f, size.height / 2), Offset(size.width, size.height / 2), 1.5.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(8f, 6f)))
        })
    }
}

/** One book on the timeline: its cover in colour, where it belongs, when it comes and where the date is from. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ReleaseCard(item: LReleaseItem, today: LocalDate, showFollowed: Boolean, vm: ComingSoonViewModel, nav: BrowseNav, open: (String) -> Unit) {
    val x = Litara.extras
    LitaraPanel(Modifier.fillMaxWidth().testTag(BrowseTags.release(item.key)), padding = 12) {
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            ReleaseCover(item, vm, 64)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(item.title, style = MaterialTheme.typography.titleMedium.copy(fontFamily = if (x.readingRoom) FrauncesFamily else null),
                    fontWeight = FontWeight.SemiBold, maxLines = 3, overflow = TextOverflow.Ellipsis)
                Place(item, nav)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(dayWords(item), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    if (item.released.length == 10) distanceWords(item.released, today)?.let {
                        Text("· $it", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Credit(item, open)
                    if (showFollowed && item.followed) Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Filled.Notifications, contentDescription = null, modifier = Modifier.size(14.dp), tint = MaterialTheme.colorScheme.primary)
                        Text(stringResource(R.string.coming_following), style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(start = 3.dp))
                    }
                }
            }
        }
    }
}

/** Follow or stop following an author or series, on its page; [follows] is null while it loads. */
@Composable
fun FollowButton(kind: String, name: String, follows: LFollowList?, busy: Boolean, onFollow: (Boolean) -> Unit) {
    val on = follows?.isFollowing(kind, name) == true
    val enabled = follows != null && !busy
    val label = stringResource(if (on) R.string.coming_following else R.string.coming_follow)
    val modifier = Modifier.fillMaxWidth().testTag(BrowseTags.FOLLOW)
    if (on) {
        OutlinedButton({ onFollow(false) }, modifier, enabled = enabled) {
            Icon(Icons.Filled.Check, contentDescription = null, modifier = Modifier.padding(end = 8.dp))
            Text(label)
        }
    } else {
        Button({ onFollow(true) }, modifier, enabled = enabled) {
            Icon(Icons.Filled.Notifications, contentDescription = null, modifier = Modifier.padding(end = 8.dp))
            Text(label)
        }
    }
}
