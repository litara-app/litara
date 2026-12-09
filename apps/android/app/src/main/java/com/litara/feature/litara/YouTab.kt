package com.litara.feature.litara

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.outlined.Logout
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.outlined.AdminPanelSettings
import androidx.compose.material.icons.outlined.BarChart
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.litara.R
import com.litara.feature.litara.browse.AccountTags
import com.litara.feature.litara.browse.AdminTags
import com.litara.feature.litara.browse.AdminViewModel
import com.litara.feature.litara.browse.BrowseTags
import com.litara.feature.litara.browse.NotificationsViewModel
import com.litara.feature.litara.browse.PageHeader
import com.litara.ui.CoverArt
import com.litara.ui.LocalImageUrls

/** The account, and everything that is about it rather than about finding a book. */
@Composable
fun YouTab(ui: ShellUi, onStats: () -> Unit, onNotifications: () -> Unit, onAccount: () -> Unit, onAdmin: () -> Unit, onDownloads: () -> Unit, onSettings: () -> Unit, onSignOut: () -> Unit,
    notices: NotificationsViewModel = hiltViewModel(), admin: AdminViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { admin.count() }
    val adminUi by admin.ui.collectAsStateWithLifecycle()
    // Counted each time the tab shows, so a notice read on the web or here stops counting.
    LaunchedEffect(Unit) { notices.load(markRead = false) }
    val noticesUi by notices.ui.collectAsStateWithLifecycle()
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Row(Modifier.fillMaxWidth().padding(vertical = 16.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(ui.account, 56)
            Column(Modifier.padding(start = 16.dp)) {
                Text(ui.account, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(stringResource(R.string.litara_account_server, ui.server), style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        HorizontalDivider()
        Entry(Icons.Outlined.BarChart, stringResource(R.string.stats_open), onStats, Modifier.testTag(BrowseTags.STATS_OPEN))
        Entry(Icons.Outlined.Notifications,
            if (noticesUi.unread > 0) stringResource(R.string.notifications_unread, stringResource(R.string.notifications_title), noticesUi.unread.toInt())
            else stringResource(R.string.notifications_title),
            onNotifications, Modifier.testTag(BrowseTags.NOTIFICATIONS_OPEN))
        Entry(Icons.Outlined.Download, stringResource(R.string.litara_tab_downloads), onDownloads, Modifier.testTag(ShellTags.DOWNLOADS_OPEN))
        Entry(Icons.Outlined.Devices, stringResource(R.string.account_open), onAccount, Modifier.testTag(AccountTags.OPEN))
        Entry(Icons.Outlined.Settings, stringResource(R.string.litara_settings), onSettings, Modifier.testTag(ShellTags.SETTINGS))
        if (adminUi.isAdmin == true) {
            val n = adminUi.attention ?: 0
            Entry(Icons.Outlined.AdminPanelSettings,
                if (n > 0) pluralStringResource(R.plurals.admin_entry_count, n.toInt(), n.toInt()) else stringResource(R.string.admin_entry),
                onAdmin, Modifier.testTag(AdminTags.OPEN))
        }
        Entry(Icons.AutoMirrored.Outlined.Logout, stringResource(R.string.litara_sign_out), onSignOut, Modifier.testTag(ShellTags.SIGN_OUT), opens = false)
        Text(stringResource(R.string.litara_account_note), style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 16.dp))
    }
}

@Composable
private fun Entry(icon: ImageVector, label: String, onClick: () -> Unit, modifier: Modifier, opens: Boolean = true) {
    Row(modifier.fillMaxWidth().clickable(onClick = onClick).heightIn(min = 56.dp), verticalAlignment = Alignment.CenterVertically) {
        Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(label, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f).padding(start = 16.dp))
        if (opens) Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    HorizontalDivider()
}

/** Everything saved on this device, audiobooks and ebooks, usable without a connection. */
@Composable
fun DownloadsPage(vm: LitaraShellViewModel, ui: ShellUi, books: LitaraBooksViewModel, onRead: (String, String) -> Unit, onBack: () -> Unit) {
    LaunchedEffect(Unit) {
        vm.refresh()
        books.refresh()
    }
    val booksUi by books.ui.collectAsStateWithLifecycle()
    val ebooks = booksUi.books.filter { it.downloaded || it.olderDownload }
    PageHeader(stringResource(R.string.litara_tab_downloads), onBack)
    if (booksUi.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
    booksUi.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(LitaraTags.ERROR)) }
    EbookNotices(booksUi, books)
    if (ui.downloads.isEmpty() && ebooks.isEmpty()) {
        if (!booksUi.loading) {
            Box(Modifier.fillMaxSize().testTag(ShellTags.EMPTY_DOWNLOADS), contentAlignment = Alignment.Center) {
                Text(stringResource(R.string.downloads_none), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        return
    }
    LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        if (ui.downloads.isNotEmpty()) item { SectionHeading(stringResource(R.string.downloads_audiobooks_heading)) }
        items(ui.downloads, key = { "audio-" + it.id }) { d ->
            Row(Modifier.fillMaxWidth().clickable { vm.openDownload(d) }.padding(vertical = 8.dp).testTag(ShellTags.download(d.id)),
                verticalAlignment = Alignment.CenterVertically) {
                Cover(d.handle, d.title, 40)
                Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                    Text(d.title, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(listOf(d.authors.joinToString(", "), stringResource(R.string.litara_size_mb, (d.sizeBytes / 1_048_576).toInt())).filter { it.isNotBlank() }.joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (d.locked) Text(stringResource(R.string.litara_locked), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
                }
                IconButton({ vm.deleteDownload(d.id) }, Modifier.testTag(ShellTags.DELETE_DOWNLOAD)) {
                    Icon(Icons.Filled.Delete, contentDescription = stringResource(R.string.litara_delete_download), tint = MaterialTheme.colorScheme.error)
                }
            }
            HorizontalDivider()
        }
        if (ebooks.isNotEmpty()) item { SectionHeading(stringResource(R.string.downloads_ebooks_heading)) }
        items(ebooks, key = { "ebook-" + it.edition.id }) { row -> DownloadedBookRow(row, booksUi, books, onRead) }
    }
}

@Composable
private fun SectionHeading(text: String) = Text(text, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp))

/** An audiobook's cover, by the handle the player knows it by. */
@Composable
fun Cover(handle: Int, title: String, size: Int) {
    val url = LocalImageUrls.current.thumbnail(handle)
    CoverArt(url, title, null, title, Modifier.size(width = size.dp, height = (size * 3 / 2).dp).clip(RoundedCornerShape(4.dp)))
}
