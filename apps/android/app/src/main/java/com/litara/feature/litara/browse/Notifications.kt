package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LNotification
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import javax.inject.Inject

// The account's notification history (ADR-0089): results of background work and release-day notices (ADR-0150).
// Kept on the server and shown on every device; this app has an inbox and no push notifications.

data class NotificationsUi(
    val loading: Boolean = true,
    val error: String? = null,
    val items: List<LNotification> = emptyList(),
    val unread: Long = 0,
    val loaded: Boolean = false,
)

@HiltViewModel
class NotificationsViewModel @Inject constructor(app: Application, repo: LitaraRepository) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(NotificationsUi())
    val ui: StateFlow<NotificationsUi> = _ui.asStateFlow()

    /** Reads the history; [markRead] marks everything read once it is shown, as the web's page does. */
    fun load(markRead: Boolean) {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val n = client().notifications()
                _ui.update { it.copy(loading = false, loaded = true, items = n.items, unread = n.unread) }
                if (markRead && n.unread > 0) {
                    client().markNotificationsRead()
                    _ui.update { it.copy(unread = 0) }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    fun clear() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                client().clearNotifications()
                _ui.update { it.copy(loading = false, items = emptyList(), unread = 0) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }
}

private val WHEN = DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM, FormatStyle.SHORT)

/** "9 Dec 2026, 14:05" in the phone's zone, or nothing when the time can't be read. */
internal fun noticeTime(iso: String): String =
    runCatching { WHEN.withZone(ZoneId.systemDefault()).format(Instant.parse(iso)) }.getOrDefault("")

@Composable
fun NotificationsScreen(onBack: () -> Unit, vm: NotificationsViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load(markRead = true) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var confirm by rememberSaveable { mutableStateOf(false) }
    BrowsePage(stringResource(R.string.notifications_title), onBack) {
        item {
            Column {
                Text(stringResource(R.string.notifications_note), style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
                ActionButton(Icons.Filled.Delete, stringResource(R.string.notifications_clear), Modifier.testTag(BrowseTags.NOTIFICATIONS_CLEAR),
                    enabled = ui.items.isNotEmpty() && !ui.loading) { confirm = true }
            }
        }
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e) { vm.load(markRead = true) } } }
        if (ui.loaded && ui.items.isEmpty()) item { EmptyNote(stringResource(R.string.notifications_none)) }
        items(ui.items, key = { it.id }) { n ->
            // Long-press selects the text, so an error message can be copied (and pasted into a report).
            SelectionContainer {
                Column(Modifier.fillMaxWidth().padding(vertical = 8.dp).testTag(BrowseTags.notification(n.id))) {
                    Text(n.title, style = MaterialTheme.typography.bodyLarge, color = toneColor(n.tone))
                    if (n.detail.isNotBlank()) Text(n.detail, style = MaterialTheme.typography.bodyMedium)
                    noticeTime(n.createdAt).takeIf { it.isNotEmpty() }?.let {
                        Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
            HorizontalDivider()
        }
    }
    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text(stringResource(R.string.notifications_clear_title)) },
            text = { Text(stringResource(R.string.notifications_clear_body)) },
            confirmButton = { TextButton({ confirm = false; vm.clear() }) { Text(stringResource(R.string.notifications_clear)) } },
            dismissButton = { TextButton({ confirm = false }) { Text(stringResource(R.string.browse_cancel)) } },
        )
    }
}

@Composable
private fun toneColor(tone: String): Color = when (tone) {
    "error" -> MaterialTheme.colorScheme.error
    "warning" -> MaterialTheme.colorScheme.tertiary
    else -> MaterialTheme.colorScheme.onSurface
}
