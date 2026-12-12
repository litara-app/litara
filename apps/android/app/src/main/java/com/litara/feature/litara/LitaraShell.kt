package com.litara.feature.litara

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.EditNote
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LocalLibrary
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraStatusBar
import com.litara.ui.theme.navigationBarContainer
import com.litara.ui.theme.navigationBarItemColors
import com.litara.ui.theme.navigationRailItemColors
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.compose.dropUnlessResumed
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.litara.feature.litara.browse.PageHeader
import com.litara.R
import com.litara.feature.litara.browse.BrowseTab
import com.litara.feature.litara.browse.ROUTE_TITLE
import com.litara.feature.litara.browse.browseNav
import com.litara.feature.litara.browse.browseRoutes
import com.litara.feature.litara.browse.openAccount
import com.litara.feature.litara.browse.openAdmin
import com.litara.feature.litara.browse.openNotifications
import com.litara.feature.litara.browse.openStats
import com.litara.feature.player.MiniPlayer
import com.litara.feature.player.PlayerScreen
import com.litara.feature.player.PlayerViewModel
import com.litara.feature.settings.SettingsScreen
import com.litara.ui.theme.AfterHoursTheme

/** Test tags for the Litara shell. */
object ShellTags {
    const val NOTES_BOOK = "notes-book"
    const val NOTE_TEXT = "note-text"
    const val NOTE_SAVE = "note-save"
    const val NOTE_DELETE = "note-delete"
    fun noteEdit(id: String) = "note-edit-$id"
    fun notesBook(titleId: String) = "notes-book-$titleId"
    const val TAB_HOME = "shell-tab-home"
    const val TAB_LIBRARY = "shell-tab-library"
    const val TAB_SEARCH = "shell-tab-search"
    const val TAB_NOTES = "shell-tab-notes"
    const val TAB_YOU = "shell-tab-you"
    const val HOME = "shell-home"
    const val CONTINUE = "shell-continue"
    const val GOAL = "shell-goal"
    const val GOAL_BOOKS = "shell-goal-books"
    const val GOAL_SAVE = "shell-goal-save"
    const val SEARCH_RESULTS = "shell-search-results"
    const val NOTES = "shell-notes"
    const val DOWNLOADS_OPEN = "shell-downloads-open"
    const val PLAY = "shell-play"
    const val RESUME = "shell-home-resume"
    const val LISTEN = "shell-home-listen"
    const val DOWNLOAD = "shell-download"
    const val DELETE_DOWNLOAD = "shell-delete-download"
    const val SIGN_OUT = "shell-sign-out"
    const val SETTINGS = "shell-settings"
    const val DETAIL_TITLE = "shell-detail-title"
    const val EMPTY_DOWNLOADS = "shell-empty-downloads"
    const val BOOKS_NOTE = "shell-books-note"
    const val BOOKS_CONFLICTS = "shell-books-conflicts"
    const val CONFLICT_USE_MINE = "shell-conflict-use-mine"
    const val CONFLICT_KEEP_SERVER = "shell-conflict-keep-server"
    fun book(id: String) = "shell-book-$id"
    fun bookDownload(id: String) = "shell-book-download-$id"
    fun bookFinish(id: String) = "shell-book-finish-$id"
    fun bookStatus(id: String) = "shell-book-status-$id"
    fun download(id: String) = "shell-dl-$id"
}

private const val ROUTE_MAIN = "main"
private const val ROUTE_PLAYER = "player"
private const val ROUTE_SETTINGS = "settings"
private const val ROUTE_READER = "reader/{editionId}"
private const val ROUTE_PDF = "pdf/{editionId}"
private const val ROUTE_COMIC = "comic/{editionId}"

/**
 * The phone app for a signed-in Litara account, laid out as BookOrbit was (ADR-0123): Home, Library, Search, Notes
 * and You, over audiobook detail, with full-screen browsing pages, ebook, PDF and comic readers, the audiobook
 * player, stats and settings.
 */
@Composable
fun LitaraShell(vm: LitaraShellViewModel = hiltViewModel()) {
    val nav = rememberNavController()
    val player: PlayerViewModel = hiltViewModel()
    LaunchedEffect(Unit) { player.restoreLastBook() }
    val read: (String, String) -> Unit = { id, format ->
        nav.navigate(when {
            format == "pdf" -> "pdf/$id"
            format in COMIC_FORMATS -> "comic/$id"
            else -> "reader/$id"
        })
    }
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route
    Box(Modifier.fillMaxSize()) {
        NavHost(nav, startDestination = ROUTE_MAIN) {
            // An audiobook chosen while browsing opens on the usual recording page, over the tab it came from.
            browseRoutes(nav, read) { recordingId ->
                vm.openRecording(recordingId)
                nav.popBackStack(ROUTE_MAIN, inclusive = false)
            }
            composable(ROUTE_MAIN) {
                AfterHoursTheme {
                    ShellMain(vm, onListen = { handle ->
                        player.loadAndPlay(handle)
                        nav.navigate(ROUTE_PLAYER)
                    }, onOpenPlayer = { nav.navigate(ROUTE_PLAYER) }, onOpenSettings = { nav.navigate(ROUTE_SETTINGS) }, onReadBook = read,
                        onOpenStats = { openStats(nav) }, onOpenNotifications = { openNotifications(nav) },
                        onOpenAccount = { openAccount(nav) }, onOpenAdmin = { openAdmin(nav) }, browse = browseNav(nav))
                }
            }
            composable(ROUTE_PDF) {
                com.litara.feature.reader.pdf.PdfReaderScreen(onBack = dropUnlessResumed { nav.popBackStack() }, vm = hiltViewModel<LitaraPdfViewModel>())
            }
            composable(ROUTE_COMIC) {
                com.litara.feature.reader.comic.ComicReaderScreen(onBack = dropUnlessResumed { nav.popBackStack() }, vm = hiltViewModel<LitaraComicViewModel>())
            }
            composable(ROUTE_READER) {
                com.litara.feature.reader.ReaderScreen(onBack = dropUnlessResumed { nav.popBackStack() }, vm = hiltViewModel<LitaraReaderViewModel>())
            }
            composable(ROUTE_SETTINGS) {
                Column(Modifier.fillMaxSize().safeDrawingPadding()) {
                    PageHeader(stringResource(R.string.settings), dropUnlessResumed { nav.popBackStack() }, Modifier.padding(horizontal = 16.dp))
                    SettingsScreen()
                }
            }
            composable(ROUTE_PLAYER) { PlayerScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
        }
        AfterHoursTheme(active = route == ROUTE_MAIN || route == ROUTE_TITLE) { LitaraStatusBar() }
    }
}

/** The bottom bar, in order. */
private enum class Tab(val tag: String, val label: Int, val icon: ImageVector) {
    HOME(ShellTags.TAB_HOME, R.string.litara_tab_home, Icons.Outlined.Home),
    LIBRARY(ShellTags.TAB_LIBRARY, R.string.litara_tab_library, Icons.Outlined.LocalLibrary),
    SEARCH(ShellTags.TAB_SEARCH, R.string.litara_tab_search, Icons.Outlined.Search),
    NOTES(ShellTags.TAB_NOTES, R.string.litara_tab_notes, Icons.Outlined.EditNote),
    YOU(ShellTags.TAB_YOU, R.string.litara_tab_you, Icons.Outlined.Person),
}

/** At and above this width the bar is a rail on the left. */
private const val WIDE_DP = 600

@Composable
private fun ShellMain(vm: LitaraShellViewModel, onListen: (Int) -> Unit, onOpenPlayer: () -> Unit, onOpenSettings: () -> Unit, onReadBook: (String, String) -> Unit,
    onOpenStats: () -> Unit, onOpenNotifications: () -> Unit, onOpenAccount: () -> Unit, onOpenAdmin: () -> Unit,
    browse: com.litara.feature.litara.browse.BrowseNav) {
    var librarySection by rememberSaveable { mutableIntStateOf(0) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var tab by rememberSaveable { mutableStateOf(Tab.HOME) }
    var downloads by rememberSaveable { mutableStateOf(false) }
    val books: LitaraBooksViewModel = hiltViewModel()
    val booksUi by books.ui.collectAsStateWithLifecycle()
    val open: (Tab) -> Unit = { tab = it; downloads = false; vm.closeDetail() }
    // Back leaves the page on top first, then returns to Home before it leaves the app.
    BackHandler(enabled = ui.detail == null && !downloads && tab != Tab.HOME) { open(Tab.HOME) }
    BackHandler(enabled = ui.detail == null && downloads) { downloads = false }
    BackHandler(enabled = ui.detail != null) { vm.closeDetail() }
    val wide = LocalConfiguration.current.screenWidthDp >= WIDE_DP
    Scaffold(
        bottomBar = {
            Column {
                MiniPlayer(onOpenPlayer = onOpenPlayer)
                if (!wide) {
                    val look = Litara.extras
                    if (look.afterHours) HorizontalDivider(color = look.foil.copy(alpha = 0.35f))
                    NavigationBar(
                        Modifier.drawBehind {
                            if (look.readingRoom && !look.afterHours) drawRect(look.foil, size = androidx.compose.ui.geometry.Size(size.width, 2.dp.toPx()))
                        },
                        containerColor = navigationBarContainer(),
                    ) {
                        Tab.entries.forEach { t ->
                            NavigationBarItem(tab == t, { open(t) }, { Icon(t.icon, null) },
                                label = { Text(stringResource(t.label), maxLines = 1) }, modifier = Modifier.testTag(t.tag),
                                colors = navigationBarItemColors())
                        }
                    }
                }
            }
        },
    ) { padding ->
        Row(Modifier.padding(padding).consumeWindowInsets(padding).fillMaxSize()) {
            if (wide) {
                NavigationRail(containerColor = navigationBarContainer()) {
                    Spacer(Modifier.weight(1f))
                    Tab.entries.forEach { t ->
                        NavigationRailItem(tab == t, { open(t) }, { Icon(t.icon, null) },
                            label = { Text(stringResource(t.label), maxLines = 1) }, modifier = Modifier.testTag(t.tag),
                            colors = navigationRailItemColors())
                    }
                    Spacer(Modifier.weight(1f))
                }
            }
            Column(Modifier.weight(1f).fillMaxHeight().safeDrawingPadding().padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ui.note?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(LitaraTags.ERROR).clickable { vm.clearError() }) }
                if (ui.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                when {
                    ui.detail != null -> ShellDetail(vm, ui, onListen)
                    downloads -> DownloadsPage(vm, ui, books, onReadBook) { downloads = false }
                    tab == Tab.HOME -> {
                        // A change that waits for a decision is asked about where the app opens.
                        // An empty notices column would still take a gap, a strip above the After Hours header.
                        if (!Litara.extras.afterHours || booksUi.note != null || booksUi.conflicts.isNotEmpty()) EbookNotices(booksUi, books)
                        HomeTab(ui.account, onOpenProfile = { open(Tab.YOU) }, onOpenDownloads = { tab = Tab.YOU; downloads = true }, onBook = browse.title,
                            onRead = onReadBook, onListen = vm::openRecording)
                    }
                    tab == Tab.LIBRARY -> {
                        // The Library bar names the section, so the tab has no heading of its own (ADR-0174).
                        BrowseTab(browse, librarySection) { librarySection = it }
                    }
                    tab == Tab.SEARCH -> {
                        TabHeading(Tab.SEARCH.label)
                        SearchTab(browse)
                    }
                    tab == Tab.NOTES -> {
                        TabHeading(Tab.NOTES.label)
                        NotesTab(browse.title)
                    }
                    else -> YouTab(ui, onStats = onOpenStats, onNotifications = onOpenNotifications, onAccount = onOpenAccount, onAdmin = onOpenAdmin, onDownloads = { downloads = true }, onSettings = onOpenSettings, onSignOut = { vm.signOut() })
                }
            }
        }
    }
    ui.prompt?.let { p -> ConflictPromptHost(p, vm::resolve, vm::resolveCompletion) }
    if (ui.incompatible && ui.prompt == null) {
        AlertDialog(
            onDismissRequest = {},
            title = { Text(stringResource(R.string.litara_incompat_title)) },
            text = { Text(stringResource(R.string.litara_incompat_body)) },
            confirmButton = { TextButton({ vm.startOver() }) { Text(stringResource(R.string.litara_incompat_start_over)) } },
            dismissButton = { TextButton({ vm.keepSavedPosition() }) { Text(stringResource(R.string.litara_not_now)) } },
        )
    }
}

@Composable
private fun TabHeading(label: Int) = Text(stringResource(label), style = MaterialTheme.typography.headlineSmall, modifier = Modifier.padding(top = 8.dp))

@Composable
private fun ShellDetail(vm: LitaraShellViewModel, ui: ShellUi, onListen: (Int) -> Unit) {
    val view = ui.detail!!
    val snap = view.snapshot
    PageHeader(stringResource(R.string.litara_audiobook), { vm.closeDetail() })
    Row(verticalAlignment = Alignment.Top) {
        Cover(ui.detailHandle, snap.title, 96)
        Column(Modifier.padding(start = 12.dp)) {
            Text(snap.title, style = MaterialTheme.typography.titleLarge, modifier = Modifier.testTag(ShellTags.DETAIL_TITLE))
            Text(stringResource(R.string.litara_narrated_by, snap.authors.joinToString(), snap.narrators.joinToString()), style = MaterialTheme.typography.bodyMedium)
            if (ui.finished) Text(stringResource(R.string.litara_finished), color = MaterialTheme.colorScheme.primary, modifier = Modifier.testTag(LitaraTags.FINISHED))
        }
    }
    if (view.offline) Text(stringResource(R.string.litara_offline_copy))
    if (view.locked) Text(stringResource(R.string.litara_locked), color = MaterialTheme.colorScheme.error)
    if (snap.readiness != "ready") Text(stringResource(R.string.litara_incomplete, snap.issues.joinToString { it.code }), color = MaterialTheme.colorScheme.error)
    if (view.updateAvailable) Text(stringResource(R.string.litara_update_available))
    ui.downloading?.let { (d, t) -> Text(stringResource(R.string.litara_downloading, d + 1, t)) }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Button({ onListen(ui.detailHandle) }, enabled = snap.capabilities.play && !view.locked && ui.prompt == null && !ui.incompatible, modifier = Modifier.testTag(ShellTags.PLAY)) {
            Text(stringResource(R.string.litara_play))
        }
        Button({ vm.download() }, enabled = snap.capabilities.download && ui.downloading == null && !view.offline && !view.locked && (view.downloaded == null || view.updateAvailable),
            modifier = Modifier.testTag(ShellTags.DOWNLOAD)) {
            Text(stringResource(if (view.downloaded == null) R.string.litara_download else if (view.updateAvailable) R.string.litara_download_update else R.string.litara_downloaded))
        }
        OutlinedButton({ vm.setFinished(!ui.finished) }) { Text(stringResource(if (ui.finished) R.string.litara_mark_unfinished else R.string.litara_mark_finished)) }
    }
    if (view.downloaded != null && !view.locked) {
        TextButton({ vm.deleteDownload(snap.id) }, Modifier.testTag(ShellTags.DELETE_DOWNLOAD)) { Text(stringResource(R.string.litara_delete_download)) }
    }
    HorizontalDivider()
    Text(stringResource(R.string.litara_chapters), style = MaterialTheme.typography.titleMedium)
    LazyColumn {
        items(snap.chapters, key = { it.id }) { c ->
            Text(c.label + (if (c.generated) stringResource(R.string.litara_file_marker) else "") + " · ${(c.recordingStartMs ?: 0) / 1000}s",
                Modifier.fillMaxWidth().padding(vertical = 6.dp).testTag(LitaraTags.chapter(c.label)))
        }
    }
}

