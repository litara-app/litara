package com.litara.feature.litara.browse

import com.litara.ui.theme.Litara

import androidx.compose.foundation.border

import androidx.compose.foundation.layout.RowScope

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.geometry.Offset
import com.litara.core.litara.leatherIndex
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.AndroidViewModel
import coil.ImageLoader
import kotlin.coroutines.cancellation.CancellationException
import coil.compose.AsyncImage
import com.litara.R
import com.litara.core.litara.LDirectoryAuthor
import com.litara.core.litara.LTitleProgress
import com.litara.core.litara.LitaraClient
import com.litara.core.litara.LitaraHttpException
import com.litara.core.litara.PagedState
import com.litara.core.litara.SessionEndedException
import com.litara.core.litara.TransientException
import com.litara.core.litara.urlEncode
import com.litara.feature.litara.LitaraRepository
import com.litara.feature.litara.IconLabel
import com.litara.ui.CoverArt
import com.litara.ui.theme.horizontalBleed

/** Test tags for the browsing screens. */
object BrowseTags {
    const val AUTHOR_MENU = "author-menu"
    const val STATUS_MENU = "title-status-menu"
    const val PREVIOUS_BOOK = "title-previous"
    const val OTHERS_RATING = "title-others-rating"
    const val NEXT_RELEASE = "coming-next-release"
    const val COUNTDOWN = "coming-countdown"
    const val TODAY = "coming-today"
    const val NEXT_BOOK = "title-next"
    fun related(kind: String) = "title-related-$kind"
    const val STATUS_SOURCE = "title-status-source"
    fun status(value: String) = "title-status-$value"
    const val PROGRESS_CAPTION = "cover-progress-caption"
    const val LETTER_RAIL = "letter-rail"
    fun authorSeries(name: String) = "author-series-" + name.lowercase()
    const val AUTHOR_FIND_ONLINE = "author-find-online"
    const val AUTHOR_LOOKUP = "author-lookup"
    const val AUTHOR_CANDIDATE = "author-candidate"
    const val LOOKUP_PHOTO = "author-lookup-photo"
    const val LOOKUP_BIOGRAPHY = "author-lookup-biography"
    const val LOOKUP_APPLY = "author-lookup-apply"
    const val SYNOPSIS = "title-synopsis"
    const val REVIEW = "title-review"
    const val REVIEW_FIELD = "title-review-field"
    const val DATES = "title-dates"
    const val DATE_STARTED = "title-date-started"
    const val DATE_FINISHED = "title-date-finished"
    const val READING_LOG = "title-reading-log"
    fun paperCopy(id: String) = "paper-copy-$id"
    fun logLine(key: String) = "log-line-$key"
    fun section(name: String) = "browse-section-$name"
    const val SEARCH = "browse-search"
    const val SEARCH_OPEN = "browse-search-open"
    const val SECTION_MENU = "browse-section-menu"
    const val LIBRARY = "browse-library"
    const val FILTERS = "browse-filters"
    const val SERIES_SHOW = "browse-series-show"
    const val SERIES_CHECK = "browse-series-check"
    const val SERIES_SUMMARY = "browse-series-summary"
    const val COMING_SCOPE = "browse-coming-scope"
    const val RELEASE_GROUP = "browse-release-group"
    const val FOLLOW = "browse-follow"
    const val NOTIFICATIONS_OPEN = "you-notifications"
    const val NOTIFICATIONS_CLEAR = "notifications-clear"
    fun release(key: String) = "browse-release-$key"
    fun followRow(name: String) = "browse-follow-row-$name"
    fun notification(id: String) = "notification-$id"
    const val FILTER_APPLY = "browse-filter-apply"
    const val FILTER_AUTHOR = "browse-filter-author"
    const val SORT = "browse-sort"
    const val COUNT = "browse-count"
    const val ERROR = "browse-error"
    const val PAGE_TITLE = "browse-page-title"
    const val BACK = "browse-back"
    const val NEW_SHELF = "browse-new-shelf"
    const val SHELF_NAME = "browse-shelf-name"
    const val SHELF_CONFIRM = "browse-shelf-confirm"
    const val SHELF_DELETE = "browse-shelf-delete"
    const val ADD_TO_SHELF = "browse-add-to-shelf"
    const val SHELF_NEW_HERE = "browse-shelf-new-here"
    const val SHELF_NEW_NAME = "browse-shelf-new-name"
    const val SHELF_CREATE_ADD = "browse-shelf-create-add"
    const val RATING = "browse-rating"
    const val RATING_BAR = "browse-rating-bar"
    const val REFRESH = "browse-refresh"
    const val NOTE = "browse-note"
    const val PAPER = "browse-paper"
    const val STATS_OPEN = "browse-stats-open"
    const val STATS_TOTALS = "browse-stats-totals"
    const val DIRECTORY_EDIT = "browse-directory-edit"
    const val DIRECTORY_VALUE = "browse-directory-value"
    const val DIRECTORY_SAVE = "browse-directory-save"
    const val DIRECTORY_CLOSE = "browse-directory-close"
    fun directoryEdit(field: String) = "browse-directory-edit-$field"
    fun directoryLock(field: String) = "browse-directory-lock-$field"
    fun directoryReset(field: String) = "browse-directory-reset-$field"
    const val RULES_OPEN = "browse-rules-open"
    const val RULES_SAVE = "browse-rules-save"
    const val RULE_FIELD = "browse-rule-field"
    const val RULE_VALUE = "browse-rule-value"
    const val RULE_SUGGESTION = "browse-rule-suggestion"
    const val RULE_PICK = "browse-rule-pick"
    const val SHELF_SMART = "browse-shelf-smart"
    const val SHELF_RULES = "browse-shelf-rules"
    const val SHELF_LOAD_ALL = "browse-shelf-load-all"
    fun ruleJoin(depth: Int, join: String) = "browse-rule-join-$depth-$join"
    fun ruleAdd(depth: Int) = "browse-rule-add-$depth"
    fun groupAdd(depth: Int) = "browse-group-add-$depth"
    fun moveUp(id: String) = "browse-shelf-up-$id"
    fun moveDown(id: String) = "browse-shelf-down-$id"
    fun title(id: String) = "browse-title-$id"
    fun author(name: String) = "browse-author-$name"
    fun series(name: String) = "browse-series-$name"
    fun shelf(name: String) = "browse-shelf-$name"
    fun shelfPick(name: String) = "browse-shelf-pick-$name"
    fun removeFromShelf(id: String) = "browse-shelf-remove-$id"
}

/** Where the browsing screens can go. */
/**
 * The titles of the list a title page was last opened from, in its order, so the page can step to the book before or
 * after it as the web does (ADR-0184). Kept for the life of the app process only.
 */
object TitleNeighbours {
    @Volatile private var ids: List<String> = emptyList()

    fun remember(list: List<String>) { ids = list.distinct() }

    /** The titles either side of [titleId] in the remembered list; null when it is not in it or is alone there. */
    fun around(titleId: String): Pair<String?, String?>? {
        val list = ids
        val i = list.indexOf(titleId)
        if (i < 0 || list.size < 2) return null
        return list.getOrNull(i - 1) to list.getOrNull(i + 1)
    }
}

class BrowseNav(
    val back: () -> Unit,
    val title: (String) -> Unit,
    val author: (String) -> Unit,
    val series: (String) -> Unit,
    val shelf: (String) -> Unit,
    val podcast: (String) -> Unit = {},
    /** Opens a title's reading log. */
    val titleLog: (String) -> Unit = {},
    /** Opens another title in place of the one shown, for the previous and next arrows. */
    val step: (String) -> Unit = title,
)

/** What the browsing screens share: the signed-in client and one wording for failures. Browsing is online only. */
abstract class BrowseViewModel(private val app: Application, protected val repo: LitaraRepository) : AndroidViewModel(app) {
    protected fun client(): LitaraClient = repo.clientOrNull() ?: throw SessionEndedException("signed_out")

    val covers: ImageLoader get() = repo.coverLoader()

    /** Up to 8 authors the reader can see whose name contains [text], for the rule editor's author value; none on failure. */
    suspend fun authorSuggestions(text: String): List<LDirectoryAuthor> =
        try { client().authors(text, "last", null, 0, 8).items } catch (e: CancellationException) { throw e } catch (_: Exception) { emptyList() }

    fun coverUrl(titleId: String, audio: Boolean): String? =
        repo.clientOrNull()?.url("/titles/$titleId/cover?medium=" + if (audio) "audio" else "ebook")

    fun authorPhotoUrl(name: String, version: String): String? =
        repo.clientOrNull()?.url("/authors/photo?name=${urlEncode(name)}&v=${urlEncode(version)}")

    fun missingCoverUrl(series: String, number: Long, version: String): String? =
        repo.clientOrNull()?.url("/series/missing/cover?name=${urlEncode(series)}&number=$number&v=${urlEncode(version)}")

    fun message(e: Throwable): String {
        android.util.Log.w("LitaraBrowse", "request failed", e)
        return when (e) {
            is TransientException -> app.getString(R.string.browse_offline)
            is SessionEndedException -> { repo.refreshSignedIn(); app.getString(R.string.litara_err_signed_out, e.code) }
            is LitaraHttpException ->
                if (e.status == 404 || e.status == 403) app.getString(R.string.browse_gone)
                else app.getString(R.string.browse_failed, e.problem.code.ifEmpty { "HTTP ${e.status}" })
            else -> app.getString(R.string.browse_failed, e.javaClass.simpleName)
        }
    }

    protected fun text(id: Int, vararg args: Any): String = app.getString(id, *args)
}

/** A book cover; a book without a cover image gets one with its [title] on it. */
@Composable
fun BookCover(
    url: String?, loader: ImageLoader, description: String?, title: String, author: String? = null, width: Int = 44,
    /** Where the reader is: a thin foil line along the foot of the cover (ADR-0177). */
    progress: LTitleProgress? = null,
) {
    Box(Modifier.size(width.dp, (width * 3 / 2).dp).clip(RoundedCornerShape(4.dp))) {
        CoverArt(url, title, author, description, Modifier.fillMaxSize(), loader)
        if (progress != null && progress.bars.isNotEmpty()) CoverProgressLine(progress, width)
    }
}

/** One line per bar, brass for reading above lilac for listening, on a dark track so it shows on any cover. */
@Composable
internal fun BoxScope.CoverProgressLine(progress: LTitleProgress, width: Int) {
    val thick = (width / 18).coerceIn(3, 6).dp
    // `map` is inline, so the string lookups stay in the composable's own scope.
    val label = progress.bars.map {
        stringResource(
            when (it.medium) { "audio" -> R.string.cover_progress_listened; "paper" -> R.string.cover_progress_paper; else -> R.string.cover_progress_read },
            Math.round(it.fraction * 100).toInt(),
        )
    }.joinToString(" · ")
    Column(
        Modifier.align(Alignment.BottomCenter).fillMaxWidth().background(Color(0xB30A0603)).semantics { contentDescription = label },
        verticalArrangement = Arrangement.spacedBy(1.dp),
    ) {
        progress.bars.forEach { b ->
            Box(Modifier.fillMaxWidth().height(thick)) {
                Box(Modifier.fillMaxHeight().fillMaxWidth(b.fraction.toFloat().coerceIn(0f, 1f)).background(if (b.medium == "audio") Color(0xFFB58AD6) else Color(0xFFDCB85F)))
            }
        }
    }
}

/** The web's eight author bindings (kit.css data-leather 0 to 7): base and highlight, in [leatherIndex] order. */
private val LEATHER_COLOURS = listOf(
    Color(0xFF27432F) to Color(0xFF3D6148), Color(0xFF1F3F5C) to Color(0xFF386288), Color(0xFF4A2230) to Color(0xFF733A4E),
    Color(0xFF2F3A52) to Color(0xFF4B5C80), Color(0xFF4F3A1C) to Color(0xFF7A5B2E), Color(0xFF22494A) to Color(0xFF3A7274),
    Color(0xFF3D2A52) to Color(0xFF5F428A), Color(0xFF5A2A1F) to Color(0xFF86463A),
)
private val LEATHER_GOLD = Color(0xFFE9CD85)

/** An author's photo, or their initials on a leather binding (ADR-0104, ADR-0179). */
@Composable
fun Portrait(name: String, url: String?, loader: ImageLoader, description: String?, size: Int = 44) {
    // A brass ring in Reading Room, as on the web's author cards.
    val x = Litara.extras
    val ring = if (x.readingRoom) Modifier.border(if (size >= 80) 3.dp else 2.dp, x.brass, CircleShape) else Modifier
    // Without a photo, a leather binding chosen by name with gold initials, as on the web (ADR-0179, ADR-0184).
    val (leather, leatherHi) = LEATHER_COLOURS[leatherIndex(name)]
    val fill = if (url == null) Modifier.background(Brush.radialGradient(listOf(leatherHi, leather))) else Modifier.background(MaterialTheme.colorScheme.surfaceVariant)
    Box(Modifier.size(size.dp).clip(CircleShape).then(fill).then(ring), contentAlignment = Alignment.Center) {
        if (url == null) {
            val initials = name.split(' ').filter { it.isNotBlank() }.let { parts ->
                listOfNotNull(parts.firstOrNull(), parts.drop(1).lastOrNull()).joinToString("") { it.take(1).uppercase() }
            }
            val type = if (size >= 80) MaterialTheme.typography.headlineMedium else MaterialTheme.typography.titleMedium
            Text(initials, style = type.copy(shadow = Shadow(Color.Black.copy(alpha = 0.45f), Offset(0f, 1f), 2f)), color = LEATHER_GOLD)
        } else {
            AsyncImage(url, description, imageLoader = loader, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
    }
}

/** One tappable list row: an image, two or three lines, and optionally something at the end. */
@Composable
fun EntryRow(
    title: String,
    lines: List<String>,
    onClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    leading: @Composable () -> Unit = {},
    trailing: @Composable () -> Unit = {},
) {
    Row(
        (if (onClick != null) modifier.clickable(onClick = onClick) else modifier).fillMaxWidth().padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        leading()
        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
            Text(title, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            lines.filter { it.isNotBlank() }.forEach {
                Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
        trailing()
    }
    HorizontalDivider()
}

@Composable
fun BrowseSearchField(value: String, onValue: (String) -> Unit, label: String) {
    val focus = LocalFocusManager.current
    OutlinedTextField(
        value = value, onValueChange = onValue, singleLine = true, label = { Text(label) },
        leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
        trailingIcon = if (value.isEmpty()) null else {
            { IconButton({ onValue("") }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.litara_search_clear)) } }
        },
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
        modifier = Modifier.fillMaxWidth().testTag(BrowseTags.SEARCH),
        colors = com.litara.ui.theme.litaraFieldColors(),
    )
}

/** A button that opens a short list of choices. */
@Composable
fun <T> Chooser(label: String, options: List<Pair<T, String>>, onPick: (T) -> Unit, modifier: Modifier = Modifier) {
    var open by remember { mutableStateOf(false) }
    Box {
        OutlinedButton({ open = true }, modifier) { Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        DropdownMenu(open, { open = false }) {
            options.forEach { (value, text) -> DropdownMenuItem({ Text(text) }, { open = false; onPick(value) }) }
        }
    }
}

@Composable
fun ErrorLine(message: String, onRetry: (() -> Unit)?) {
    Column {
        Text(message, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.ERROR))
        if (onRetry != null) TextButton(onRetry) { Text(stringResource(R.string.browse_retry)) }
    }
}

/**
 * The rows of a paged list, ending with whatever its state calls for: a progress bar, the error with a retry, the
 * empty message, or the request for the next page as soon as the end scrolls into view.
 */
fun <T> LazyListScope.pagedFooter(state: PagedState<T>, describe: (Throwable) -> String, empty: @Composable () -> Unit, loadMore: () -> Unit) {
    item(key = "paged-footer") {
        val error = state.error
        when {
            error != null -> ErrorLine(remember(error) { describe(error) }, loadMore)
            state.loading -> LinearProgressIndicator(Modifier.fillMaxWidth().padding(vertical = 12.dp))
            state.loaded && state.items.isEmpty() -> empty()
            state.hasMore -> {
                LaunchedEffect(state.items.size) { loadMore() }
                Box(Modifier.fillMaxWidth().height(24.dp).width(1.dp))
            }
        }
    }
}

@Composable
fun EmptyNote(text: String) = Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 16.dp))

/** The top of a page opened from another: a back arrow, then what the page is. Every such page starts with this. */
@Composable
fun PageHeader(title: String, onBack: () -> Unit, modifier: Modifier = Modifier, actions: @Composable RowScope.() -> Unit = {}) {
    Row(modifier, verticalAlignment = Alignment.CenterVertically) {
        IconButton(onBack, Modifier.testTag(BrowseTags.BACK)) {
            Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = stringResource(R.string.browse_back))
        }
        Text(title, style = MaterialTheme.typography.titleLarge, maxLines = 2, overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f).testTag(BrowseTags.PAGE_TITLE))
        actions()
    }
}

/** A full-screen page with a back button and a scrolling body. */
@Composable
fun BrowsePage(title: String, onBack: () -> Unit, actions: @Composable RowScope.() -> Unit = {}, content: LazyListScope.() -> Unit) {
    val look = Litara.extras
    Surface(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().safeDrawingPadding().padding(horizontal = 16.dp)) {
            if (look.afterHours && title.isEmpty()) {
                Column(Modifier.horizontalBleed().fillMaxWidth().background(look.leather2)) {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp).heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                        TextButton(onBack, Modifier.testTag(BrowseTags.BACK)) {
                            IconLabel(Icons.AutoMirrored.Outlined.ArrowBack, stringResource(R.string.browse_back))
                        }
                        Spacer(Modifier.weight(1f))
                        actions()
                    }
                    HorizontalDivider(color = look.foil.copy(alpha = 0.35f))
                }
            } else {
                PageHeader(title, onBack, actions = actions)
            }
            LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(4.dp), content = content)
        }
    }
}

/** Reloads the list on screen; an icon, named for screen readers, so it takes little room beside a count. */
@Composable
fun RefreshButton(onClick: () -> Unit) {
    IconButton(onClick, Modifier.testTag(BrowseTags.REFRESH)) {
        Icon(Icons.Outlined.Refresh, contentDescription = stringResource(R.string.browse_refresh))
    }
}
