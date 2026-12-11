package com.litara.feature.litara

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.RemoveDone
import androidx.compose.material.icons.outlined.SyncProblem
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.litara.R

/** Marking one ebook finished, and downloading it or removing its download. */
@Composable
fun EbookButtons(row: BookRow, ui: BooksUi, vm: LitaraBooksViewModel) {
    val e = row.edition
    Row(Modifier.horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) {
        val canDownload = !ui.offline && !row.downloaded && bookDownloadable(e)
        if (canDownload || row.downloaded || row.olderDownload) {
            val label = when {
                ui.downloading == e.id -> R.string.litara_book_download_working
                row.downloaded -> R.string.litara_delete_download
                canDownload && row.olderDownload -> R.string.litara_download_update
                canDownload -> R.string.litara_download
                else -> R.string.litara_delete_download
            }
            TextButton({ vm.changeDownload(row, remove = !canDownload) }, Modifier.testTag(ShellTags.bookDownload(e.id)), enabled = ui.downloading == null) {
                IconLabel(if (canDownload) Icons.Outlined.Download else Icons.Outlined.Delete, stringResource(label))
            }
        }
        if (!ui.offline) {
            TextButton({ vm.setFinished(row, !row.finished) }, Modifier.testTag(ShellTags.bookFinish(e.id))) {
                IconLabel(if (row.finished) Icons.Outlined.RemoveDone else Icons.Outlined.CheckCircle,
                    stringResource(if (row.finished) R.string.litara_mark_unfinished else R.string.litara_mark_finished))
            }
        }
    }
}

/** What an ebook's state is worth saying: downloaded, finished, or a change still to be sent. */
@Composable
fun EbookStatus(row: BookRow) {
    val status = listOfNotNull(
        stringResource(R.string.litara_downloaded).takeIf { row.downloaded },
        stringResource(R.string.litara_finished).takeIf { row.finished },
        stringResource(R.string.litara_waiting_to_sync).takeIf { row.waitingToSync },
    ).joinToString(" · ")
    if (status.isNotEmpty()) {
        Text(status, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary,
            modifier = Modifier.testTag(ShellTags.bookStatus(row.edition.id)))
    }
}

/** A downloaded ebook: tapping it opens the reader, also without a connection. */
@Composable
fun DownloadedBookRow(row: BookRow, ui: BooksUi, vm: LitaraBooksViewModel, onRead: (String, String) -> Unit) {
    val e = row.edition
    val open = openability(e)
    Column(Modifier.fillMaxWidth().padding(vertical = 8.dp).testTag(ShellTags.book(e.id))) {
        Column(Modifier.fillMaxWidth().clickable(enabled = open is BookOpen.Yes) { onRead(e.id, e.file.format) }) {
            Text(row.title, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            val detail = when (open) {
                BookOpen.Yes -> (row.authors + e.file.format.uppercase()).joinToString(" · ")
                is BookOpen.No -> if (e.capabilities.read.issues.any { it.code == "file_damaged" }) {
                    stringResource(R.string.litara_book_damaged)
                } else {
                    stringResource(R.string.litara_book_unsupported, open.reason)
                }
            }
            Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            EbookStatus(row)
        }
        EbookButtons(row, ui, vm)
    }
    HorizontalDivider()
}

/**
 * What needs saying about ebooks wherever they are shown: the result of the last action, and any change the
 * server could not apply and that waits for the person's decision.
 */
@Composable
fun EbookNotices(ui: BooksUi, vm: LitaraBooksViewModel) {
    var deciding by rememberSaveable { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        ui.note?.let { n ->
            Text(stringResource(booksNoteText(n)), style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.clickable { vm.consumeNote() }.testTag(ShellTags.BOOKS_NOTE))
        }
        if (ui.conflicts.isNotEmpty()) {
            OutlinedButton({ deciding = true }, Modifier.fillMaxWidth().testTag(ShellTags.BOOKS_CONFLICTS)) {
                IconLabel(Icons.Outlined.SyncProblem, stringResource(R.string.litara_conflicts_banner, ui.conflicts.size))
            }
        }
    }
    if (deciding && ui.conflicts.isNotEmpty()) {
        val c = ui.conflicts.first()
        val title = ui.books.firstOrNull { it.edition.id == c.editionId }?.title ?: stringResource(conflictKindName(c))
        if (decidableHere(c)) {
            AlertDialog(
                onDismissRequest = { deciding = false },
                title = { Text(stringResource(R.string.litara_conflict_title, title)) },
                text = { ConflictBody(c) },
                confirmButton = { TextButton({ vm.resolve(c, useCandidate = true) }, Modifier.testTag(ShellTags.CONFLICT_USE_MINE)) { Text(stringResource(R.string.litara_conflict_use_mine)) } },
                dismissButton = { TextButton({ vm.resolve(c, useCandidate = false) }, Modifier.testTag(ShellTags.CONFLICT_KEEP_SERVER)) { Text(stringResource(R.string.litara_conflict_keep_server)) } },
            )
        } else {
            AlertDialog(
                onDismissRequest = { deciding = false },
                title = { Text(stringResource(R.string.litara_conflict_title, title)) },
                text = { Text(stringResource(R.string.litara_conflict_web_only)) },
                confirmButton = { TextButton({ deciding = false }) { Text(stringResource(R.string.litara_not_now)) } },
            )
        }
    }
}

private fun booksNoteText(n: BooksNote): Int = when (n) {
    BooksNote.FINISH_QUEUED -> R.string.litara_note_finish_queued
    BooksNote.EARLIER_DELIVERED -> R.string.litara_note_earlier_delivered
    BooksNote.CONTENT_CHANGED -> R.string.litara_reader_content_changed
    BooksNote.ACCESS_ENDED -> R.string.litara_reader_access_ended
    BooksNote.CONFLICT_SAVED -> R.string.litara_note_conflict_saved
    BooksNote.RESOLVED -> R.string.litara_note_resolved
    BooksNote.DOWNLOAD_FAILED -> R.string.litara_book_download_failed
    BooksNote.RESOLVE_STALE -> R.string.litara_note_resolve_stale
    BooksNote.WIFI_ONLY -> R.string.litara_wifi_only_blocked
}

private fun conflictBodyText(c: com.litara.core.litara.LPersonalConflict): Int {
    val change = com.litara.core.litara.keptChange(c)
    return when (change.what) {
        com.litara.core.litara.KeptChange.What.COMPLETION -> R.string.litara_conflict_completion
        com.litara.core.litara.KeptChange.What.POSITION ->
            if (c.reason == "content_changed" || c.reason == "locator_incompatible") R.string.litara_conflict_position_changed else R.string.litara_conflict_position
        com.litara.core.litara.KeptChange.What.ANNOTATION_EDIT -> R.string.conflict_annotation_edit
        com.litara.core.litara.KeptChange.What.ANNOTATION_DELETE -> R.string.conflict_annotation_delete
        com.litara.core.litara.KeptChange.What.SHELF_EDIT -> R.string.conflict_shelf_edit
        com.litara.core.litara.KeptChange.What.SHELF_DELETE -> R.string.conflict_shelf_delete
        com.litara.core.litara.KeptChange.What.MEMBERSHIP_ADD -> R.string.conflict_membership_add
        com.litara.core.litara.KeptChange.What.MEMBERSHIP_REMOVE -> R.string.conflict_membership_remove
        com.litara.core.litara.KeptChange.What.SHELF_ORDER -> R.string.conflict_shelf_order
        com.litara.core.litara.KeptChange.What.OTHER -> R.string.litara_conflict_web_only
    }
}

private fun conflictKindName(c: com.litara.core.litara.LPersonalConflict): Int = when (c.resourceKind) {
    "annotation" -> R.string.conflict_kind_note
    "shelf", "membership", "shelf-order" -> R.string.conflict_kind_shelf
    else -> R.string.conflict_kind_book
}

/** Says what the kept change would do, with the words of a kept note or the new shelf name. */
@Composable
private fun ConflictBody(c: com.litara.core.litara.LPersonalConflict) {
    val change = com.litara.core.litara.keptChange(c)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(stringResource(conflictBodyText(c)))
        if (change.quote.isNotBlank()) Text("“${change.quote}”", style = MaterialTheme.typography.bodySmall, maxLines = 4, overflow = TextOverflow.Ellipsis)
        if (change.text.isNotBlank()) Text(stringResource(R.string.conflict_your_note, change.text), style = MaterialTheme.typography.bodySmall,
            maxLines = 6, overflow = TextOverflow.Ellipsis)
        if (change.name.isNotBlank()) Text(stringResource(R.string.conflict_your_shelf_name, change.name), style = MaterialTheme.typography.bodySmall)
    }
}
