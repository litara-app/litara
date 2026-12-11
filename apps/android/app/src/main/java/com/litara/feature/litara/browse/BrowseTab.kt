package com.litara.feature.litara.browse

import android.net.Uri
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.rememberScrollState
import com.litara.ui.theme.LitaraFilterChip as FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.dropUnlessResumed
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import com.litara.R

/**
 * The Library tab (ADR-0123): every way into the collection, switched with buttons. [section] is what is remembered,
 * so a section keeps its number even though the buttons are not in that order.
 */
@Composable
fun BrowseTab(nav: BrowseNav, section: Int, onSection: (Int) -> Unit) {
    val sections = listOf(
        Triple(0, R.string.browse_books, "titles"), Triple(2, R.string.browse_series, "series"),
        Triple(1, R.string.browse_authors, "authors"), Triple(3, R.string.browse_shelves, "shelves"),
        Triple(4, R.string.browse_podcasts, "podcasts"), Triple(5, R.string.browse_coming, "coming"),
    )
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        sections.forEach { (number, label, tag) ->
            FilterChip(section == number, { onSection(number) }, { Text(stringResource(label)) }, Modifier.testTag(BrowseTags.section(tag)))
        }
    }
    when (section) {
        0 -> TitlesSection(nav)
        1 -> AuthorsSection(nav)
        2 -> SeriesSection(nav)
        4 -> PodcastsSection(nav)
        5 -> ComingSoonSection(nav)
        else -> ShelvesSection(nav)
    }
}

private const val ROUTE_STATS = "stats"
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
    composable("title/{titleId}") {
        val back = dropUnlessResumed { nav.popBackStack() }
        TitleScreen(BrowseNav(back, actions.title, actions.author, actions.series, actions.shelf, titleLog = actions.titleLog), onRead, onListen)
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
