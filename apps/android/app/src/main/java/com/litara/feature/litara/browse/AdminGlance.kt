package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LLibraryContent
import com.litara.core.litara.LScanRun
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

// The administrator's glance on the phone: how many items wait on Needs attention, and Scan now for each library.
// Fixing items and every other administration stay in the web app (Jared, 2026-12-09).

data class LibraryScan(val library: LLibraryContent, val latest: LScanRun? = null, val starting: Boolean = false)

data class AdminUi(
    /** Null until known; false hides the whole glance. */
    val isAdmin: Boolean? = null,
    val attention: Long? = null,
    val libraries: List<LibraryScan> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    val note: String? = null,
)

@HiltViewModel
class AdminViewModel @Inject constructor(app: Application, private val repository: LitaraRepository) : BrowseViewModel(app, repository) {
    private val _ui = MutableStateFlow(AdminUi(isAdmin = repository.currentIdentity?.user?.isAdmin))
    val ui: StateFlow<AdminUi> = _ui.asStateFlow()

    /** Where the web app's Needs attention list is, for fixing items. */
    val attentionUrl: String? get() = repository.currentIdentity?.serverUrl?.trimEnd('/')?.let { "$it/tools/attention" }

    /** Checks who is signed in now and, for an administrator, counts what needs attention. */
    fun count() {
        viewModelScope.launch {
            try {
                val admin = client().me().isAdmin
                _ui.update { it.copy(isAdmin = admin) }
                if (admin) {
                    val n = client().attentionCount()
                    _ui.update { it.copy(attention = n) }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // The glance is extra: the You tab shows without it.
            }
        }
    }

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val c = client()
                val n = c.attentionCount()
                val libraries = c.allLibraries().map { l -> LibraryScan(l, runCatching { c.libraryScans(l.id).latest }.getOrNull()) }
                _ui.update { it.copy(loading = false, isAdmin = true, attention = n, libraries = libraries) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: com.litara.core.litara.LitaraHttpException) {
                // A server older than this app has no Needs attention list: say so, not that access was lost.
                _ui.update { it.copy(loading = false, error = if (e.status == 404) text(R.string.admin_server_too_old) else message(e)) }
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    /** Starts a scan of [libraryId] and follows it for a while, so the page says when it is done. */
    fun scan(libraryId: String) {
        if (_ui.value.libraries.any { it.library.id == libraryId && (it.starting || it.latest?.active == true) }) return
        setScan(libraryId) { it.copy(starting = true) }
        _ui.update { it.copy(note = null) }
        viewModelScope.launch {
            try {
                var run = client().startScan(libraryId)
                setScan(libraryId) { it.copy(starting = false, latest = run) }
                repeat(POLLS) {
                    if (!run.active) return@repeat
                    delay(POLL_MS)
                    run = client().libraryScans(libraryId).latest ?: return@launch
                    setScan(libraryId) { it.copy(latest = run) }
                }
                if (!run.active) _ui.update { it.copy(attention = runCatching { client().attentionCount() }.getOrDefault(it.attention)) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                setScan(libraryId) { it.copy(starting = false) }
                _ui.update { it.copy(note = message(e)) }
            }
        }
    }

    private fun setScan(libraryId: String, change: (LibraryScan) -> LibraryScan) =
        _ui.update { u -> u.copy(libraries = u.libraries.map { if (it.library.id == libraryId) change(it) else it }) }

    private companion object {
        const val POLL_MS = 3_000L
        const val POLLS = 100
    }
}

@Composable
fun AdminScreen(onBack: () -> Unit, vm: AdminViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val uri = LocalUriHandler.current
    BrowsePage(stringResource(R.string.admin_title), onBack) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        ui.note?.let { n -> item { Text(n, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.NOTE)) } }
        ui.attention?.let { n ->
            item {
                Column(Modifier.padding(vertical = 8.dp).testTag(AdminTags.COUNT)) {
                    Text(stringResource(R.string.admin_attention), style = MaterialTheme.typography.titleMedium)
                    Text(if (n == 0L) stringResource(R.string.admin_attention_none) else pluralStringResource(R.plurals.admin_attention_items, n.toInt(), n.toInt()),
                        style = MaterialTheme.typography.bodyLarge)
                    vm.attentionUrl?.let { url ->
                        if (n > 0) ActionButton(Icons.AutoMirrored.Outlined.OpenInNew, stringResource(R.string.admin_open_web)) { runCatching { uri.openUri(url) } }
                    }
                }
                HorizontalDivider()
            }
        }
        if (ui.libraries.isNotEmpty()) item { Text(stringResource(R.string.admin_libraries), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp)) }
        items(ui.libraries, key = { it.library.id }) { s ->
            Row(Modifier.fillMaxWidth().padding(vertical = 6.dp).testTag(AdminTags.library(s.library.id)), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(s.library.name, style = MaterialTheme.typography.bodyLarge)
                    Text(scanLine(s.latest), style = MaterialTheme.typography.bodySmall,
                        color = if (s.latest?.state == "failed") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
                }
                ActionButton(Icons.Outlined.Refresh, stringResource(R.string.admin_scan_now), Modifier.testTag(AdminTags.scan(s.library.id)),
                    enabled = !s.starting && s.latest?.active != true) { vm.scan(s.library.id) }
            }
            HorizontalDivider()
        }
        item {
            Text(stringResource(R.string.admin_web_note), style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 16.dp))
        }
    }
}

@Composable
private fun scanLine(run: LScanRun?): String = when {
    run == null -> stringResource(R.string.admin_scan_never)
    run.state == "queued" -> stringResource(R.string.admin_scan_queued)
    run.state == "running" -> stringResource(R.string.admin_scan_running, run.filesSeen.toInt())
    run.state == "failed" -> stringResource(R.string.admin_scan_failed, run.failure.orEmpty())
    else -> stringResource(R.string.admin_scan_done, noticeTime(run.completedAt ?: run.createdAt))
}

object AdminTags {
    const val OPEN = "admin-open"
    const val COUNT = "admin-attention-count"
    fun library(id: String) = "admin-library-$id"
    fun scan(id: String) = "admin-scan-$id"
}
