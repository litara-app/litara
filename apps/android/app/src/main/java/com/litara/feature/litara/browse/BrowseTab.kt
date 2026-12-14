package com.litara.feature.litara.browse

import android.net.Uri
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.lifecycle.compose.dropUnlessResumed
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import com.litara.R
import com.litara.ui.theme.AfterHoursTheme

/**
 * The Library tab (ADR-0123): every way into the collection, switched from the section menu in the Library bar. [section] is what is remembered,
 * so a section keeps its number even though the menu is not in that order.
 */
@Composable
fun BrowseTab(nav: BrowseNav, section: Int, onSection: (Int) -> Unit) {
    val sections = listOf(
        Triple(0, R.string.browse_books, "titles"), Triple(2, R.string.browse_series, "series"),
        Triple(1, R.string.browse_authors, "authors"), Triple(3, R.string.browse_shelves, "shelves"),
        Triple(4, R.string.browse_podcasts, "podcasts"), Triple(5, R.string.browse_coming, "coming"),
    )
    // Each section draws the one Library bar (ADR-0174, H1); its section menu switches between them.
    CompositionLocalProvider(LocalLibrarySections provides LibrarySections(section, sections, onSection)) {
        when (section) {
            0 -> TitlesSection(nav)
            1 -> AuthorsSection(nav)
            2 -> SeriesSection(nav)
            4 -> PodcastsSection(nav)
            5 -> ComingSoonSection(nav)
            else -> ShelvesSection(nav)
        }
    }
}

private const val ROUTE_STATS = "stats"
internal const val ROUTE_TITLE = "title/{titleId}"
/** The shell's player route, opened when an episode starts. */
private const val ROUTE_PLAYER = "player"

fun browseNav(nav: NavHostController) = BrowseNav(
    back = { nav.popBackStack() },
    title = { nav.navigate("title/${Uri.encode(it)}") },
    author = { nav.navigate("author/${Uri.encode(it)}") },
    series = { nav.navigate("series/${Uri.encode(it)}") },
    shelf = { nav.navigate("shelf/${Uri.encode(it)}") },
    podcast = { nav.navigate("podcast/${Uri.encode(it)}") },
    titleLog = { nav.navigate("titlelog/${Uri.encode(it)}") },
    // The arrows swap the title shown, so Back still returns to the list it came from.
    step = { nav.navigate("title/${Uri.encode(it)}") { popUpTo(ROUTE_TITLE) { inclusive = true } } },
)

fun openStats(nav: NavHostController) = nav.navigate(ROUTE_STATS)

private const val ROUTE_NOTIFICATIONS = "notifications"

fun openNotifications(nav: NavHostController) = nav.navigate(ROUTE_NOTIFICATIONS)

private const val ROUTE_ACCOUNT = "account"

fun openAccount(nav: NavHostController) = nav.navigate(ROUTE_ACCOUNT)

private const val ROUTE_ADMIN = "admin-glance"

fun openAdmin(nav: NavHostController) = nav.navigate(ROUTE_ADMIN)

/** The full-screen browsing pages above the shell's tabs. */
fun NavGraphBuilder.browseRoutes(nav: NavHostController, onRead: (String, String) -> Unit, onListen: (String) -> Unit) {
    val actions = browseNav(nav)
    // A double tap during a transition must not pop or push twice.
    composable(ROUTE_TITLE) {
        val back = dropUnlessResumed { nav.popBackStack() }
        AfterHoursTheme {
            TitleScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf, titleLog = actions.titleLog, step = actions.step), onRead, onListen)
        }
    }
    composable("titlelog/{titleId}") { ReadingLogScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
    composable("author/{name}") {
        val back = dropUnlessResumed { nav.popBackStack() }
        AuthorScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf))
    }
    composable("series/{name}") {
        val back = dropUnlessResumed { nav.popBackStack() }
        SeriesScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf))
    }
    composable("shelf/{shelfId}") {
        val back = dropUnlessResumed { nav.popBackStack() }
        ShelfScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf))
    }
    composable("podcast/{podcastId}") {
        val back = dropUnlessResumed { nav.popBackStack() }
        PodcastScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf, actions.podcast),
            onOpenPlayer = { nav.navigate(ROUTE_PLAYER) })
    }
    composable(ROUTE_STATS) { StatsScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
    composable(ROUTE_NOTIFICATIONS) { NotificationsScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
    composable(ROUTE_ACCOUNT) { AccountScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
    composable(ROUTE_ADMIN) { AdminScreen(onBack = dropUnlessResumed { nav.popBackStack() }) }
}
