package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LogLine
import com.litara.core.litara.historyLog
import com.litara.core.litara.sessionLog
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject
import kotlin.math.roundToInt

// A title's reading log, as the web's Reading log tab shows it (ADR-0022, ADR-0109): sessions in ebooks and
// audiobooks, then finishes and unfinishes of every edition, recording and paper copy (ADR-0116).

data class ReadingLogUi(
    val loading: Boolean = true,
    val error: String? = null,
    val sessions: List<LogLine> = emptyList(),
    val events: List<LogLine> = emptyList(),
)

@HiltViewModel
class ReadingLogViewModel @Inject constructor(app: Application, repo: LitaraRepository, saved: SavedStateHandle) : BrowseViewModel(app, repo) {
    private val titleId: String = saved.get<String>("titleId").orEmpty()
    private val _ui = MutableStateFlow(ReadingLogUi())
    val ui: StateFlow<ReadingLogUi> = _ui.asStateFlow()

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val c = client()
                val (sessions, events) = coroutineScope {
                    val title = async { c.title(titleId).title }
                    val read = async { c.readingSessions(titleId).items }
                    val heard = async { c.listeningSessions(titleId).items }
                    val ebook = async { c.readingHistory(titleId).items }
                    val audio = async { c.listeningHistory(titleId).items }
                    val paper = async { c.paperHistory(titleId).items }
                    val t = title.await()
                    val editions = if (t.editionCount > 0) c.listAllEditions(titleId).associate { it.id to it.label } else emptyMap()
                    val recordings = if (t.recordingCount > 0) c.titleRecordings(titleId).items.associate { it.id to it.label } else emptyMap()
                    val book = text(R.string.log_a_book)
                    val audiobook = text(R.string.log_an_audiobook)
                    val edition = { id: String -> editions[id]?.takeIf { it.isNotBlank() } ?: book }
                    val recording = { id: String -> recordings[id]?.takeIf { it.isNotBlank() } ?: audiobook }
                    sessionLog(read.await(), heard.await(), edition, recording) to
                        historyLog(ebook.await(), audio.await(), paper.await(), edition, recording, text(R.string.log_paper))
                }
                _ui.update { it.copy(loading = false, sessions = sessions, events = events) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }
}

@Composable
fun ReadingLogScreen(onBack: () -> Unit, vm: ReadingLogViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    BrowsePage(stringResource(R.string.title_reading_log), onBack) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e) { vm.load() } } }
        if (!ui.loading && ui.error == null && ui.sessions.isEmpty() && ui.events.isEmpty()) item { EmptyNote(stringResource(R.string.log_none)) }
        if (ui.sessions.isNotEmpty()) item { Text(stringResource(R.string.log_sessions), style = MaterialTheme.typography.titleMedium) }
        items(ui.sessions, key = { "s-" + it.key }) { LogRow(it) }
        if (ui.events.isNotEmpty()) item { Text(stringResource(R.string.log_finishes), style = MaterialTheme.typography.titleMedium) }
        items(ui.events, key = { "e-" + it.key }) { LogRow(it) }
    }
}

@Composable
private fun LogRow(line: LogLine) {
    val headline = when (line.what) {
        LogLine.Kind.READ -> stringResource(R.string.log_read, minutes(line.seconds))
        LogLine.Kind.LISTENED -> stringResource(R.string.log_listened, minutes(line.seconds))
        LogLine.Kind.EVENT -> stringResource(when (line.event) {
            "natural_end" -> R.string.log_reached_end
            "manual_unfinish" -> R.string.log_unfinished
            "started" -> R.string.log_started
            else -> R.string.log_finished
        })
    }
    val span = if (line.from != null && line.to != null) " · ${percent(line.from)} → ${percent(line.to)}" else ""
    Column(Modifier.fillMaxWidth().padding(vertical = 6.dp).testTag(BrowseTags.logLine(line.key))) {
        Text(headline, style = MaterialTheme.typography.bodyLarge)
        Text(listOf(line.source, noticeTime(line.at)).filter { it.isNotBlank() }.joinToString(" · ") + span,
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    HorizontalDivider()
}

@Composable
private fun minutes(seconds: Long): String {
    val m = ((seconds + 30) / 60).toInt()
    return if (m < 1) stringResource(R.string.log_under_minute) else stringResource(R.string.log_minutes, m)
}

private fun percent(fraction: Double) = "${(fraction * 100).roundToInt()}%"
