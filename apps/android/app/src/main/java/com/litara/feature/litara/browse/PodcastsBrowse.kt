package com.litara.feature.litara.browse

import android.app.Application
import android.content.ContentResolver
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CloudOff
import androidx.compose.material.icons.filled.RssFeed
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.UploadFile
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.RadioButton
import androidx.compose.material3.TextButton
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import com.litara.core.litara.LPodcastSettings
import com.litara.core.litara.PODCAST_REFRESH_CHOICES
import com.litara.core.litara.podcastsIn
import com.litara.core.litara.settings
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.PhoneAndroid
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.CircularProgressIndicator
import com.litara.ui.theme.LitaraFilterChip as FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import coil.ImageLoader
import com.litara.R
import com.litara.core.litara.EpisodeShow
import com.litara.core.litara.LLibraryContent
import com.litara.core.litara.LPodcast
import com.litara.core.litara.LPodcastEpisode
import com.litara.core.litara.LSubscribePodcast
import com.litara.core.litara.PageResult
import com.litara.core.litara.PagedList
import com.litara.core.litara.PagedState
import com.litara.core.litara.PodcastSubscription
import com.litara.core.litara.subscription
import com.litara.feature.litara.LitaraRepository
import com.litara.feature.litara.PhoneCopies
import com.litara.feature.litara.PodcastLocal
import com.litara.core.litara.PhoneEpisode
import com.litara.feature.player.PlayerViewModel
import com.litara.ui.CoverArt
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

// Podcasts (ADR-0126): a podcast library's subscriptions, each podcast's episodes, and playing a downloaded episode.

object PodcastTags {
    const val FEED = "podcast-feed"
    const val SUBSCRIBE = "podcast-subscribe"
    const val REFRESH = "podcast-refresh"
    const val AUTO = "podcast-auto"
    fun phone(id: String) = "podcast-phone-$id"
    fun onPhone(id: String) = "podcast-on-phone-$id"
    fun podcast(title: String) = "podcast-$title"
    fun play(id: String) = "podcast-play-$id"
    fun download(id: String) = "podcast-download-$id"
    fun removeDownload(id: String) = "podcast-remove-download-$id"
    fun library(id: String) = "podcast-library-$id"
    const val OPML = "podcast-opml"
    const val OPML_NOTE = "podcast-opml-note"
    const val SETTINGS = "podcast-settings"
    const val UNSUBSCRIBE = "podcast-unsubscribe"
    const val ADD_FEED = "podcast-add-feed"
    const val DELETE_FILES = "podcast-delete-files"
    const val KEEP_COUNT = "podcast-keep-count"
}

/** Podcast artwork, square; a podcast without artwork gets its title on it. */
@Composable
fun PodcastArt(url: String?, loader: ImageLoader, title: String, size: Int = 56) {
    CoverArt(url, title, null, null, Modifier.size(size.dp).clip(RoundedCornerShape(6.dp)), loader)
}

data class PodcastsUi(
    val loading: Boolean = true,
    val podcasts: List<LPodcast> = emptyList(),
    val libraries: List<LLibraryContent> = emptyList(),
    val error: String? = null,
    val subscribing: Boolean = false,
    val subscribeError: String? = null,
    /** The podcast library shown, when there are several; null shows them all. */
    val libraryId: String? = null,
    val importing: Boolean = false,
    /** What the last OPML import did, or why it failed. */
    val importNote: String? = null,
) {
    /** Where a new subscription or an import goes: the chosen library, else the first. */
    val target: LLibraryContent? get() = libraries.firstOrNull { it.id == libraryId } ?: libraries.firstOrNull()
    val shown: List<LPodcast> get() = podcastsIn(podcasts, libraryId)
}

@HiltViewModel
class PodcastsViewModel @Inject constructor(app: Application, repo: LitaraRepository, private val local: PodcastLocal) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(PodcastsUi())
    val ui: StateFlow<PodcastsUi> = _ui.asStateFlow()

    /** Episodes saved on this phone, which play without a network. */
    val copies: StateFlow<PhoneCopies> = local.copies

    fun phoneArtworkUrl(p: PhoneEpisode): String? =
        if (p.podcastHasArtwork) repo.clientOrNull()?.podcastArtworkUrl(p.episode.podcastId) else null

    /** Plays a saved copy; it needs no network. */
    fun playCopy(p: PhoneEpisode, player: PlayerViewModel) {
        viewModelScope.launch {
            val uri = local.localAudioUri(p.episode.id) ?: return@launch
            val podcast = LPodcast(id = p.episode.podcastId, libraryId = "", title = p.podcastTitle, hasArtwork = p.podcastHasArtwork)
            player.loadEpisode(p.episode, podcast, uri, phoneArtworkUrl(p))
        }
    }

    fun artworkUrl(p: LPodcast): String? = if (p.hasArtwork) repo.clientOrNull()?.podcastArtworkUrl(p.id) else null

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch { local.reload() }
        viewModelScope.launch {
            try {
                val c = client()
                val libraries = c.podcastLibraries()
                val podcasts = if (libraries.isEmpty()) emptyList() else c.podcasts().items
                _ui.update { it.copy(loading = false, libraries = libraries, podcasts = podcasts) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    fun showLibrary(id: String?) = _ui.update { it.copy(libraryId = id) }

    /** Reads an OPML file the reader picked and subscribes to each feed in it. */
    fun importOpml(resolver: ContentResolver, picked: Uri) {
        val library = _ui.value.target ?: return
        if (_ui.value.importing) return
        _ui.update { it.copy(importing = true, importNote = null) }
        viewModelScope.launch {
            try {
                val bytes = withContext(Dispatchers.IO) { resolver.openInputStream(picked)?.use { it.readBytes() } }
                    ?: return@launch _ui.update { it.copy(importing = false, importNote = text(R.string.podcast_opml_unreadable)) }
                val r = client().importOpml(library.id, bytes)
                val failed = r.failed.orEmpty()
                val note = text(R.string.podcast_opml_result, r.subscribed, r.alreadySubscribed, failed.size) +
                    failed.take(5).joinToString("") { "\n" + it.url + ": " + it.reason }
                _ui.update { it.copy(importing = false, importNote = note) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val problem = (e as? com.litara.core.litara.LitaraHttpException)?.problem?.detail
                _ui.update { it.copy(importing = false, importNote = problem?.takeIf { d -> d.isNotBlank() } ?: message(e)) }
            }
        }
    }

    /** Subscribes in the chosen podcast library; the server fetches the feed before it answers. */
    fun subscribe(feedUrl: String, libraryId: String, onSubscribed: (String) -> Unit) {
        if (_ui.value.subscribing || feedUrl.isBlank()) return
        _ui.update { it.copy(subscribing = true, subscribeError = null) }
        viewModelScope.launch {
            try {
                val p = client().subscribePodcast(LSubscribePodcast(libraryId, feedUrl.trim()))
                _ui.update { it.copy(subscribing = false) }
                onSubscribed(p.id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val problem = (e as? com.litara.core.litara.LitaraHttpException)?.problem?.detail
                _ui.update { it.copy(subscribing = false, subscribeError = problem?.takeIf { d -> d.isNotBlank() } ?: message(e)) }
            }
        }
    }
}

/** The Library tab's podcasts: subscribed podcasts first, with a field to subscribe to another feed. */
@Composable
fun PodcastsSection(nav: BrowseNav, vm: PodcastsViewModel = hiltViewModel(), player: PlayerViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val copies by vm.copies.collectAsStateWithLifecycle()
    var feed by rememberSaveable { mutableStateOf("") }
    LibraryBar()
    if (ui.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
    ui.error?.let { ErrorLine(it, vm::load) }
    val saved = copies.onPhone.values.sortedByDescending { it.episode.publishedAt.orEmpty() }
    if (ui.error != null && saved.isNotEmpty()) {
        // Without the server, what is on the phone still plays.
        Text(stringResource(R.string.podcast_offline_list), style = MaterialTheme.typography.titleMedium)
        LazyColumn(Modifier.fillMaxSize()) {
            items(saved, key = { it.episode.id }) { p -> PhoneRow(p, vm) { vm.playCopy(p, player) } }
        }
        return
    }
    if (!ui.loading && ui.error == null && ui.libraries.isEmpty()) {
        EmptyNote(stringResource(R.string.podcast_no_library))
        return
    }
    if (ui.libraries.size > 1) {
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FilterChip(ui.libraryId == null, { vm.showLibrary(null) }, { Text(stringResource(R.string.podcast_all_libraries)) },
                Modifier.testTag(PodcastTags.library("all")))
            ui.libraries.forEach { l ->
                FilterChip(ui.libraryId == l.id, { vm.showLibrary(l.id) }, { Text(l.name) }, Modifier.testTag(PodcastTags.library(l.id)))
            }
        }
    }
    val library = ui.target
    if (library != null) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(
                feed, { feed = it }, singleLine = true, label = { Text(stringResource(R.string.podcast_feed_address)) },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                modifier = Modifier.weight(1f).testTag(PodcastTags.FEED),
            )
            ActionButton(Icons.Filled.Add, stringResource(R.string.podcast_subscribe), Modifier.testTag(PodcastTags.SUBSCRIBE),
                enabled = feed.isNotBlank() && !ui.subscribing) {
                vm.subscribe(feed, library.id) { id -> feed = ""; nav.podcast(id) }
            }
        }
        if (ui.subscribing) LinearProgressIndicator(Modifier.fillMaxWidth())
        ui.subscribeError?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.ERROR)) }
        val resolver = LocalContext.current.contentResolver
        val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri -> uri?.let { vm.importOpml(resolver, it) } }
        Row(verticalAlignment = Alignment.CenterVertically) {
            ActionButton(Icons.Filled.UploadFile, stringResource(R.string.podcast_opml_import), Modifier.testTag(PodcastTags.OPML),
                enabled = !ui.importing) { pick.launch("*/*") }
            if (ui.libraries.size > 1) Text(stringResource(R.string.podcast_into_library, library.name), style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (ui.importing) LinearProgressIndicator(Modifier.fillMaxWidth())
        ui.importNote?.let { Text(it, style = MaterialTheme.typography.bodySmall, modifier = Modifier.testTag(PodcastTags.OPML_NOTE)) }
    }
    LazyColumn(Modifier.fillMaxSize()) {
        items(ui.shown, key = { it.id }) { p ->
            EntryRow(
                p.title,
                listOf(
                    p.author.orEmpty(),
                    listOfNotNull(
                        subscriptionLabel(p),
                        pluralStringResource(R.plurals.podcast_episodes, p.episodeCount.toInt(), p.episodeCount.toInt()),
                        if (p.unlistenedCount > 0) stringResource(R.string.podcast_new_count, p.unlistenedCount) else null,
                        if (p.lastError != null) stringResource(R.string.podcast_feed_problem) else null,
                    ).joinToString(" · "),
                ),
                { nav.podcast(p.id) },
                Modifier.testTag(PodcastTags.podcast(p.title)),
                leading = { PodcastArt(vm.artworkUrl(p), vm.covers, p.title) },
            )
        }
        if (!ui.loading && ui.error == null && ui.shown.isEmpty()) item { EmptyNote(stringResource(R.string.podcast_none)) }
        if (saved.isNotEmpty()) {
            item(key = "on-phone") { Text(stringResource(R.string.podcast_offline_list), style = MaterialTheme.typography.titleMedium) }
            items(saved, key = { "phone-" + it.episode.id }) { p -> PhoneRow(p, vm) { vm.playCopy(p, player) } }
        }
    }
}

/** The same three states as the web's badge: Subscribed, Not subscribed or No feed. */
@Composable
private fun subscriptionLabel(p: LPodcast): String = stringResource(
    when (p.subscription) {
        PodcastSubscription.SUBSCRIBED -> R.string.podcast_badge_subscribed
        PodcastSubscription.NO_FEED -> R.string.podcast_badge_no_feed
        PodcastSubscription.NOT_SUBSCRIBED -> R.string.podcast_badge_not_subscribed
    },
)

@Composable
private fun PhoneRow(p: PhoneEpisode, vm: PodcastsViewModel, onPlay: () -> Unit) {
    EntryRow(
        p.episode.title,
        listOf(p.podcastTitle, if (p.episode.listened) stringResource(R.string.podcast_listened)
            else if (p.episode.positionMs > 0) stringResource(R.string.podcast_started_at, formatLength(p.episode.positionMs)) else ""),
        onPlay,
        Modifier.testTag(PodcastTags.onPhone(p.episode.id)),
        leading = { PodcastArt(vm.phoneArtworkUrl(p), vm.covers, p.podcastTitle, 44) },
        trailing = {
            IconButton(onPlay) { Icon(Icons.Filled.PlayArrow, contentDescription = stringResource(R.string.podcast_play, p.episode.title)) }
        },
    )
}

data class PodcastUi(
    val podcast: LPodcast? = null,
    val loading: Boolean = true,
    val error: String? = null,
    val note: String? = null,
    /** The open management dialog, if any, and whether its change is being sent. */
    val dialog: PodcastDialog? = null,
    val busy: Boolean = false,
    val dialogError: String? = null,
)

enum class PodcastDialog { SETTINGS, UNSUBSCRIBE, ADD_FEED }

@HiltViewModel
class PodcastViewModel @Inject constructor(
    app: Application,
    repo: LitaraRepository,
    saved: SavedStateHandle,
    private val local: PodcastLocal,
) : BrowseViewModel(app, repo) {
    val copies: StateFlow<PhoneCopies> = local.copies

    private val podcastId: String = saved.get<String>("podcastId").orEmpty()
    private val _ui = MutableStateFlow(PodcastUi())
    val ui: StateFlow<PodcastUi> = _ui.asStateFlow()
    private val _episodes = MutableStateFlow(PagedState<LPodcastEpisode>())
    val episodes: StateFlow<PagedState<LPodcastEpisode>> = _episodes.asStateFlow()
    private val paged = PagedList<LPodcastEpisode>({ it.id }) { _episodes.value = it }
    private val _show = MutableStateFlow(EpisodeShow.ALL)
    val show: StateFlow<EpisodeShow> = _show.asStateFlow()

    init {
        // A place saved by the player shows on the list without reading the whole page again.
        viewModelScope.launch {
            local.saved.collect { id -> if (_episodes.value.items.any { it.id == id }) refreshEpisode(id) }
        }
        viewModelScope.launch { local.reload() }
    }

    /** Plays the copy on this phone when there is one, else streams from the server. */
    fun play(ep: LPodcastEpisode, podcast: LPodcast, player: PlayerViewModel, then: () -> Unit) {
        viewModelScope.launch {
            val uri = local.localAudioUri(ep.id) ?: audioUrl(ep) ?: return@launch
            player.loadEpisode(ep, podcast, uri, artworkUrl())
            then()
        }
    }

    fun saveToPhone(ep: LPodcastEpisode) {
        val p = _ui.value.podcast ?: return
        viewModelScope.launch { local.copyToPhone(ep, p, automatic = false) }
    }

    fun removeFromPhone(ep: LPodcastEpisode) { viewModelScope.launch { local.removeFromPhone(ep.id) } }

    fun setAutomatic(on: Boolean) { viewModelScope.launch { local.setAutomatic(podcastId, on) } }

    fun artworkUrl(): String? = _ui.value.podcast?.takeIf { it.hasArtwork }?.let { repo.clientOrNull()?.podcastArtworkUrl(it.id) }

    fun audioUrl(ep: LPodcastEpisode): String? = ep.contentVersion?.let { v -> repo.clientOrNull()?.episodeAudioUrl(ep.id, v) }

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val p = client().podcast(podcastId)
                _ui.update { it.copy(loading = false, podcast = p) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
        reloadEpisodes()
    }

    fun setShow(s: EpisodeShow) {
        _show.value = s
        reloadEpisodes()
    }

    private fun reloadEpisodes() {
        val s = _show.value
        viewModelScope.launch { paged.reset { n -> client().podcastEpisodes(podcastId, n, show = s).let { PageResult(it.items, it.total) } } }
    }

    fun loadMore() { viewModelScope.launch { paged.loadMore() } }

    /** Fetches the feed now; new episodes appear at the top. */
    fun refresh() {
        _ui.update { it.copy(loading = true, note = null) }
        viewModelScope.launch {
            try {
                val p = client().refreshPodcast(podcastId)
                _ui.update { it.copy(loading = false, podcast = p, note = p.lastError?.let { e -> text(R.string.podcast_refresh_failed, e) }) }
                reloadEpisodes()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, note = message(e)) }
            }
        }
    }

    fun openDialog(d: PodcastDialog?) = _ui.update { it.copy(dialog = d, dialogError = null) }

    /** Runs one management change; on success the dialog closes and the podcast is shown as the server has it. */
    private fun manage(block: suspend () -> LPodcast?) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, dialogError = null) }
        viewModelScope.launch {
            try {
                val p = block() ?: client().podcast(podcastId)
                _ui.update { it.copy(busy = false, dialog = null, podcast = p) }
                reloadEpisodes()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val problem = (e as? com.litara.core.litara.LitaraHttpException)?.problem?.detail
                _ui.update { it.copy(busy = false, dialogError = problem?.takeIf { d -> d.isNotBlank() } ?: message(e)) }
            }
        }
    }

    fun saveSettings(s: LPodcastSettings) {
        val send = s.forSending() ?: return _ui.update { it.copy(dialogError = text(R.string.podcast_settings_invalid)) }
        manage { client().setPodcastSettings(podcastId, send) }
    }

    fun unsubscribe(deleteFiles: Boolean) = manage {
        client().unsubscribePodcast(podcastId, deleteFiles)
        null
    }

    fun addFeed(feedUrl: String) {
        if (feedUrl.isBlank()) return
        manage { client().addPodcastFeed(podcastId, feedUrl.trim()) }
    }

    /** Deletes the server's copy of a downloaded episode; it can be downloaded again. */
    fun removeDownload(ep: LPodcastEpisode) {
        viewModelScope.launch {
            try {
                client().deleteEpisodeDownload(ep.id)
                refreshEpisode(ep.id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(note = message(e)) }
            }
        }
    }

    /** Asks the server to download the episode, then follows it until it is downloaded or fails. */
    fun download(ep: LPodcastEpisode) {
        viewModelScope.launch {
            try {
                replace(client().downloadEpisode(ep.id))
                var current = ep.id
                repeat(DOWNLOAD_POLLS) {
                    delay(DOWNLOAD_POLL_MS)
                    val now = client().podcastEpisode(current)
                    replace(now)
                    if (!now.inProgress) return@launch
                    current = now.id
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(note = message(e)) }
            }
        }
    }

    private suspend fun refreshEpisode(id: String) {
        runCatching { client().podcastEpisode(id) }.onSuccess(::replace)
    }

    private fun replace(ep: LPodcastEpisode) {
        _episodes.update { s -> s.copy(items = s.items.map { if (it.id == ep.id) ep else it }) }
    }

    private companion object {
        const val DOWNLOAD_POLL_MS = 3_000L
        /** About an hour; the server gives up on a download after three hours, the page sooner. */
        const val DOWNLOAD_POLLS = 1_200
    }
}

/** One podcast: what it is, then its episodes, newest first. */
@Composable
fun PodcastScreen(nav: BrowseNav, onOpenPlayer: () -> Unit, vm: PodcastViewModel = hiltViewModel(), player: PlayerViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val episodes by vm.episodes.collectAsStateWithLifecycle()
    val show by vm.show.collectAsStateWithLifecycle()
    val playing by player.state.collectAsStateWithLifecycle()
    val copies by vm.copies.collectAsStateWithLifecycle()
    val podcast = ui.podcast
    BrowsePage(podcast?.title.orEmpty(), nav.back) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        ui.note?.let { n -> item { Text(n, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.NOTE)) } }
        if (podcast != null) {
            item {
                Row(verticalAlignment = Alignment.Top) {
                    PodcastArt(vm.artworkUrl(), vm.covers, podcast.title, 96)
                    Column(Modifier.weight(1f).padding(start = 12.dp)) {
                        podcast.author?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
                        Text(pluralStringResource(R.plurals.podcast_episodes, podcast.episodeCount.toInt(), podcast.episodeCount.toInt()), style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                        when (podcast.subscription) {
                            PodcastSubscription.NOT_SUBSCRIBED -> Text(stringResource(R.string.podcast_not_subscribed), style = MaterialTheme.typography.bodySmall)
                            PodcastSubscription.NO_FEED -> Text(stringResource(R.string.podcast_no_feed_note), style = MaterialTheme.typography.bodySmall)
                            PodcastSubscription.SUBSCRIBED -> Unit
                        }
                        podcast.lastError?.let { Text(stringResource(R.string.podcast_refresh_failed, it), style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error) }
                        if (podcast.feedUrl != null) {
                            ActionButton(Icons.Filled.Refresh, stringResource(R.string.podcast_refresh), Modifier.testTag(PodcastTags.REFRESH),
                                enabled = !ui.loading, onClick = vm::refresh)
                        }
                        if (podcast.canManage) {
                            if (podcast.subscription == PodcastSubscription.NO_FEED) ActionButton(Icons.Filled.RssFeed,
                                stringResource(R.string.podcast_add_feed), Modifier.testTag(PodcastTags.ADD_FEED)) { vm.openDialog(PodcastDialog.ADD_FEED) }
                            // Without a feed there is nothing to check or download, so its settings would do nothing.
                            if (podcast.feedUrl != null) ActionButton(Icons.Filled.Settings, stringResource(R.string.podcast_settings),
                                Modifier.testTag(PodcastTags.SETTINGS)) { vm.openDialog(PodcastDialog.SETTINGS) }
                            if (podcast.subscribed) ActionButton(Icons.Filled.Close, stringResource(R.string.podcast_unsubscribe),
                                Modifier.testTag(PodcastTags.UNSUBSCRIBE)) { vm.openDialog(PodcastDialog.UNSUBSCRIBE) }
                        }
                    }
                }
            }
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.podcast_auto), style = MaterialTheme.typography.bodyMedium)
                        Text(stringResource(R.string.podcast_auto_detail, PodcastLocal.KEEP_NEWEST), style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Switch(podcast.id in copies.automatic, vm::setAutomatic, Modifier.testTag(PodcastTags.AUTO))
                }
            }
            podcast.description?.takeIf { it.isNotBlank() }?.let { d ->
                item { Text(d, style = MaterialTheme.typography.bodySmall, maxLines = 6, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis) }
            }
            item {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf(EpisodeShow.ALL to R.string.podcast_show_all, EpisodeShow.DOWNLOADED to R.string.podcast_show_downloaded,
                        EpisodeShow.UNLISTENED to R.string.podcast_show_unlistened).forEach { (value, label) ->
                        FilterChip(show == value, { vm.setShow(value) }, { Text(stringResource(label)) })
                    }
                }
            }
            items(episodes.items, key = { it.id }) { ep ->
                EpisodeRow(ep, isPlaying = playing.episode?.id == ep.id && playing.isPlaying, copies = copies,
                    onPlay = { vm.play(ep, podcast, player, onOpenPlayer) },
                    onDownload = { vm.download(ep) },
                    onSave = { vm.saveToPhone(ep) },
                    onRemove = { vm.removeFromPhone(ep) },
                    onRemoveDownload = if (podcast.canManage) ({ vm.removeDownload(ep) }) else null, hasFeed = podcast.feedUrl != null)
            }
            pagedFooter(episodes, vm::message, { EmptyNote(stringResource(R.string.podcast_no_episodes)) }, vm::loadMore)
        }
    }
    if (podcast != null) when (ui.dialog) {
        PodcastDialog.SETTINGS -> PodcastSettingsDialog(podcast.settings, ui.busy, ui.dialogError, vm::saveSettings) { vm.openDialog(null) }
        PodcastDialog.UNSUBSCRIBE -> UnsubscribeDialog(podcast.title, ui.busy, ui.dialogError, vm::unsubscribe) { vm.openDialog(null) }
        PodcastDialog.ADD_FEED -> AddFeedDialog(ui.busy, ui.dialogError, vm::addFeed) { vm.openDialog(null) }
        null -> Unit
    }
}

@Composable
private fun EpisodeRow(
    ep: LPodcastEpisode, isPlaying: Boolean, copies: PhoneCopies,
    onPlay: () -> Unit, onDownload: () -> Unit, onSave: () -> Unit, onRemove: () -> Unit, onRemoveDownload: (() -> Unit)? = null, hasFeed: Boolean = true,
) {
    var confirmRemove by rememberSaveable(ep.id) { mutableStateOf(false) }
    val onPhone = ep.id in copies.onPhone
    val copying = ep.id in copies.copying
    val lines = listOfNotNull(
        listOfNotNull(ep.publishedAt?.take(10), ep.durationMs?.let { formatLength(it) }).joinToString(" · "),
        when {
            ep.listened -> stringResource(R.string.podcast_listened)
            ep.positionMs > 0 -> stringResource(R.string.podcast_started_at, formatLength(ep.positionMs))
            else -> null
        },
        when (ep.downloadStatus) {
            "pending" -> stringResource(R.string.podcast_download_waiting)
            "downloading" -> stringResource(R.string.podcast_downloading)
            "failed" -> stringResource(R.string.podcast_download_failed, ep.downloadError.orEmpty())
            else -> null
        },
        when {
            copying -> stringResource(R.string.podcast_copying)
            onPhone -> stringResource(R.string.podcast_on_phone)
            else -> copies.failed[ep.id]?.let { why ->
                if (why == "wifi") stringResource(R.string.podcast_copy_wifi) else stringResource(R.string.podcast_copy_failed, why)
            }
        },
    )
    EntryRow(ep.title, lines, if (ep.playable || onPhone) onPlay else null, trailing = {
        if (ep.playable && onRemoveDownload != null) IconButton({ confirmRemove = true }, Modifier.testTag(PodcastTags.removeDownload(ep.id))) {
            Icon(Icons.Filled.CloudOff, contentDescription = stringResource(R.string.podcast_remove_download, ep.title))
        }
        if (ep.playable || onPhone) {
            when {
                copying -> CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 2.dp)
                onPhone -> IconButton(onRemove, Modifier.testTag(PodcastTags.phone(ep.id))) {
                    Icon(Icons.Filled.DeleteOutline, contentDescription = stringResource(R.string.podcast_remove_from_phone, ep.title))
                }
                else -> IconButton(onSave, Modifier.testTag(PodcastTags.phone(ep.id))) {
                    Icon(Icons.Filled.PhoneAndroid, contentDescription = stringResource(R.string.podcast_save_to_phone, ep.title))
                }
            }
        }
        when {
            ep.playable || onPhone -> IconButton(onPlay, Modifier.testTag(PodcastTags.play(ep.id))) {
                Icon(if (ep.listened && !isPlaying) Icons.Filled.CheckCircle else Icons.Filled.PlayArrow,
                    contentDescription = stringResource(R.string.podcast_play, ep.title))
            }
            ep.inProgress -> CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 2.dp)
            ep.downloadable -> IconButton(onDownload, Modifier.testTag(PodcastTags.download(ep.id))) {
                Icon(Icons.Filled.Download, contentDescription = stringResource(R.string.podcast_download, ep.title))
            }
        }
    })
    if (confirmRemove && onRemoveDownload != null) {
        AlertDialog(
            onDismissRequest = { confirmRemove = false },
            title = { Text(stringResource(R.string.podcast_remove_download_title)) },
            text = { Text(stringResource(if (hasFeed) R.string.podcast_remove_download_body else R.string.podcast_remove_folder_copy_body, ep.title)) },
            confirmButton = { TextButton({ confirmRemove = false; onRemoveDownload() }) { Text(stringResource(R.string.podcast_remove_download_confirm)) } },
            dismissButton = { TextButton({ confirmRemove = false }) { Text(stringResource(R.string.browse_cancel)) } },
        )
    }
}

/** 1:02:03 or 12:05. */
internal fun formatLength(ms: Long): String {
    val total = ms / 1000
    val h = total / 3600
    val m = (total % 3600) / 60
    val s = total % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%d:%02d".format(m, s)
}

@Composable
private fun DialogError(error: String?) {
    error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall, modifier = Modifier.testTag(BrowseTags.ERROR)) }
}

/** How often the feed is read, what the server downloads, and what it keeps (ADR-0126). */
@Composable
private fun PodcastSettingsDialog(current: LPodcastSettings, busy: Boolean, error: String?, onSave: (LPodcastSettings) -> Unit, onClose: () -> Unit) {
    var refresh by rememberSaveable { mutableStateOf(current.refreshIntervalMinutes) }
    var download by rememberSaveable { mutableStateOf(current.downloadPolicy) }
    var retention by rememberSaveable { mutableStateOf(current.retentionPolicy) }
    var keep by rememberSaveable { mutableStateOf(current.keepLatestN?.toString() ?: "10") }
    val chosen = LPodcastSettings(refresh, download, retention, keep.toIntOrNull())
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.podcast_settings)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(stringResource(R.string.podcast_settings_refresh), style = MaterialTheme.typography.titleSmall)
                val refreshChoices = (PODCAST_REFRESH_CHOICES + current.refreshIntervalMinutes).distinct().sorted()
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    refreshChoices.forEach { m -> FilterChip(refresh == m, { refresh = m }, { Text(refreshWords(m)) }) }
                }
                Text(stringResource(R.string.podcast_settings_download), style = MaterialTheme.typography.titleSmall)
                listOf("manual" to R.string.podcast_download_manual, "all" to R.string.podcast_download_all,
                    "latest_n" to R.string.podcast_download_latest).forEach { (v, label) -> RadioLine(download == v, stringResource(label)) { download = v } }
                Text(stringResource(R.string.podcast_settings_keep), style = MaterialTheme.typography.titleSmall)
                listOf("keep_all" to R.string.podcast_keep_all, "keep_latest_n" to R.string.podcast_keep_latest,
                    "delete_after_listened" to R.string.podcast_keep_unlistened).forEach { (v, label) -> RadioLine(retention == v, stringResource(label)) { retention = v } }
                if (chosen.needsCount) OutlinedTextField(keep, { keep = it.filter(Char::isDigit).take(4) }, singleLine = true,
                    label = { Text(stringResource(R.string.podcast_keep_count)) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    modifier = Modifier.testTag(PodcastTags.KEEP_COUNT))
                DialogError(error)
            }
        },
        confirmButton = { TextButton({ onSave(chosen) }, enabled = !busy && chosen.forSending() != null) { Text(stringResource(R.string.save)) } },
        dismissButton = { TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

@Composable
private fun RadioLine(selected: Boolean, label: String, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().selectable(selected, onClick = onClick, role = Role.RadioButton), verticalAlignment = Alignment.CenterVertically) {
        RadioButton(selected, onClick = null)
        Text(label, Modifier.padding(start = 8.dp), style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun refreshWords(minutes: Int): String = when {
    minutes % 1440 == 0 && minutes >= 10_080 -> stringResource(R.string.podcast_every_week)
    minutes % 1440 == 0 -> stringResource(R.string.podcast_every_days, minutes / 1440)
    minutes % 60 == 0 -> stringResource(R.string.podcast_every_hours, minutes / 60)
    else -> stringResource(R.string.podcast_every_minutes, minutes)
}

@Composable
private fun UnsubscribeDialog(title: String, busy: Boolean, error: String?, onUnsubscribe: (Boolean) -> Unit, onClose: () -> Unit) {
    var deleteFiles by rememberSaveable { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.podcast_unsubscribe_title, title)) },
        text = {
            Column {
                Text(stringResource(R.string.podcast_unsubscribe_body))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(deleteFiles, { deleteFiles = it }, Modifier.testTag(PodcastTags.DELETE_FILES))
                    Text(stringResource(R.string.podcast_unsubscribe_delete_files), style = MaterialTheme.typography.bodyMedium)
                }
                DialogError(error)
            }
        },
        confirmButton = { TextButton({ onUnsubscribe(deleteFiles) }, enabled = !busy) { Text(stringResource(R.string.podcast_unsubscribe)) } },
        dismissButton = { TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

/** Gives a podcast made from a storage folder its feed (ADR-0143). */
@Composable
private fun AddFeedDialog(busy: Boolean, error: String?, onAdd: (String) -> Unit, onClose: () -> Unit) {
    var feed by rememberSaveable { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(stringResource(R.string.podcast_add_feed)) },
        text = {
            Column {
                Text(stringResource(R.string.podcast_add_feed_body), style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(feed, { feed = it }, singleLine = true, label = { Text(stringResource(R.string.podcast_feed_address)) },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth().testTag(PodcastTags.FEED))
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                DialogError(error)
            }
        },
        confirmButton = { TextButton({ onAdd(feed) }, enabled = !busy && feed.isNotBlank()) { Text(stringResource(R.string.podcast_add_feed_confirm)) } },
        dismissButton = { TextButton(onClose) { Text(stringResource(R.string.browse_cancel)) } },
    )
}
