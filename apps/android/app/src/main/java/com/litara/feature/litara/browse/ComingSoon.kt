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
import androidx.compose.ui.draw.alpha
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
import com.litara.core.litara.ReleaseGroup
import com.litara.core.litara.groupReleases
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
    val groups = groupReleases(list?.items.orEmpty())
    val links = LocalUriHandler.current
    LazyColumn(Modifier.fillMaxSize()) {
        if (list != null && groups.isEmpty()) {
            item {
                EmptyNote(stringResource(
                    if (ui.scope == "followed" && list.following == 0L) R.string.coming_follows_none else R.string.coming_nothing,
                ))
            }
        }
        groups.forEach { g ->
            item(key = "group-" + g.key) {
                Text(groupLabel(g), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp).testTag(BrowseTags.RELEASE_GROUP))
            }
            items(g.items, key = { "release-" + it.key }) { r -> ReleaseRow(r, vm, nav) { url -> runCatching { links.openUri(url) } } }
        }
        val follows = ui.follows?.items.orEmpty()
        if (list != null && follows.isNotEmpty()) {
            item(key = "follows") {
                Text(stringResource(R.string.coming_what_you_follow), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 16.dp))
                Text(stringResource(R.string.coming_follow_note), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            items(follows, key = { "follow-" + it.kind + "-" + it.name.lowercase() }) { f ->
                EntryRow(
                    f.name,
                    listOf(stringResource(if (f.kind == "author") R.string.coming_kind_author else R.string.coming_kind_series) + " · " +
                        stringResource(if (f.source == "started") R.string.coming_from_reading else R.string.coming_followed_by_you)),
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

@Composable
private fun groupLabel(g: ReleaseGroup): String = when (g.kind) {
    ReleaseGroup.Kind.NEW -> stringResource(R.string.coming_group_new)
    ReleaseGroup.Kind.UNDATED -> stringResource(R.string.coming_group_undated)
    ReleaseGroup.Kind.YEAR -> stringResource(R.string.coming_group_year, g.year)
    ReleaseGroup.Kind.MONTH -> java.time.Month.of(g.month.coerceIn(1, 12))
        .getDisplayName(java.time.format.TextStyle.FULL, java.util.Locale.getDefault()) + " " + g.year
}

@Composable
private fun ReleaseRow(item: LReleaseItem, vm: ComingSoonViewModel, nav: BrowseNav, open: (String) -> Unit) {
    val place = buildList {
        if (item.seriesName.isNotBlank()) {
            add(if (item.seriesNumber > 0) stringResource(R.string.coming_book_of, item.seriesNumber.toInt(), item.seriesName) else item.seriesName)
        }
        item.authors.firstOrNull()?.let { a -> add(a) }
    }.joinToString(" · ")
    val state = when {
        item.state == "new" -> stringResource(R.string.browse_new_member, releaseWords(item.released))
        item.released.isNotBlank() -> stringResource(R.string.browse_coming_member, releaseWords(item.released))
        else -> stringResource(R.string.browse_coming_member_undated)
    }
    val provider = releaseProvider(item.url)
    EntryRow(
        item.title,
        listOf(place, if (provider.isEmpty()) state else "$state · " + stringResource(R.string.browse_credit, provider)),
        when {
            item.url.startsWith("https://") -> ({ open(item.url) })
            item.seriesName.isNotBlank() -> ({ nav.series(item.seriesName) })
            else -> null
        },
        Modifier.testTag(BrowseTags.release(item.key)),
        // Not in the libraries, so drawn faded like a series page's missing books (option A, ADR-0150).
        leading = { Box(Modifier.alpha(0.45f)) { BookCover(vm.coverUrl(item.coverPath), vm.covers, null, item.title, item.authors.firstOrNull()) } },
    )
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
