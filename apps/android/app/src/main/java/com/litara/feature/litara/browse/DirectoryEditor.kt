package com.litara.feature.litara.browse

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.LockOpen
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.litara.R
import com.litara.core.litara.LDirectoryChange
import com.litara.core.litara.LDirectoryDetails
import com.litara.core.litara.LDirectoryField
import com.litara.core.litara.directoryFieldLimit
import com.litara.core.litara.directoryFields
import com.litara.core.litara.directorySet

private val FIELD_NAMES = mapOf(
    "last_name" to R.string.directory_last_name, "introduction" to R.string.directory_introduction,
    "biography" to R.string.directory_biography, "description" to R.string.directory_description,
    "book_count" to R.string.directory_book_count, "status" to R.string.directory_status,
)

/**
 * The shared details of an author or a series (ADR-0102 to ADR-0105): each can be edited, reset, locked or left empty,
 * and an author's photo replaced. Every change is saved on its own. An author can also be looked up online from the
 * author page's menu (ADR-0177); series lookups stay in the web app.
 */
@Composable
fun DirectoryEditorDialog(vm: MemberViewModel, ui: MemberUi, series: Boolean) {
    val editor = ui.editor ?: return
    val details = ui.details ?: return
    // Only one field is typed at a time. It closes when the server accepts it, and stays after a failure.
    var open by rememberSaveable { mutableStateOf<String?>(null) }
    var typed by rememberSaveable { mutableStateOf("") }
    var seen by rememberSaveable { mutableIntStateOf(editor.saved) }
    LaunchedEffect(editor.saved) {
        if (editor.saved != seen) {
            open = null
            seen = editor.saved
        }
    }
    // The window is not fitted to the system bars, so that the content makes room for the keyboard.
    Dialog(onDismissRequest = vm::closeEditor, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Surface(Modifier.fillMaxSize()) {
            Column(Modifier.fillMaxSize().safeDrawingPadding().padding(horizontal = 16.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton({ open = null; vm.closeEditor() }, Modifier.testTag(BrowseTags.DIRECTORY_CLOSE)) {
                        Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.directory_close))
                    }
                    Text(stringResource(if (series) R.string.directory_edit_series else R.string.directory_edit_author),
                        style = MaterialTheme.typography.titleLarge)
                }
                if (editor.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                editor.note?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.NOTE)) }
                Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(stringResource(R.string.directory_note), style = MaterialTheme.typography.bodySmall)
                    directoryFields(series).forEach { id ->
                        val field = details.fields.firstOrNull { it.field == id } ?: return@forEach
                        Field(
                            field, details, editor.busy, open == id, typed,
                            onTyped = { typed = it },
                            onOpen = { typed = details.text(id).orEmpty(); open = id },
                            onClose = { open = null },
                            onChange = vm::save,
                        )
                        HorizontalDivider()
                    }
                    details.match?.let { match ->
                        Text(stringResource(R.string.directory_match, match.name, match.provider.replace("open_library", "Open Library")
                            .replace("hardcover", "Hardcover")))
                        ActionButton(Icons.Filled.Delete, stringResource(R.string.directory_match_remove), enabled = !editor.busy) {
                            vm.save(LDirectoryChange("match", "reset"))
                        }
                    }
                    if (!series) Photo(vm, details, editor)
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Field(
    field: LDirectoryField,
    details: LDirectoryDetails,
    busy: Boolean,
    open: Boolean,
    typed: String,
    onTyped: (String) -> Unit,
    onOpen: () -> Unit,
    onClose: () -> Unit,
    onChange: (LDirectoryChange) -> Unit,
) {
    val id = field.field
    val name = stringResource(FIELD_NAMES.getValue(id))
    val statuses = listOf("ongoing" to stringResource(R.string.directory_ongoing), "complete" to stringResource(R.string.directory_complete))
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        val marks = listOfNotNull(
            when (field.source) {
                "user" -> stringResource(R.string.directory_edited)
                "guessed" -> stringResource(R.string.directory_guessed)
                else -> null
            },
            stringResource(R.string.directory_locked).takeIf { field.locked },
        )
        Text(name + if (marks.isEmpty()) "" else " · " + marks.joinToString(" · "), style = MaterialTheme.typography.titleSmall)
        if (id == "last_name") Text(stringResource(R.string.directory_last_name_hint), style = MaterialTheme.typography.bodySmall)
        if (open && !field.locked) {
            if (id == "status") {
                Chooser(statuses.firstOrNull { it.first == typed }?.second ?: stringResource(R.string.rule_choose), statuses, onTyped,
                    Modifier.testTag(BrowseTags.DIRECTORY_VALUE))
            } else {
                val long = id == "biography" || id == "description"
                OutlinedTextField(typed, { onTyped(it.take(directoryFieldLimit(id))) }, label = { Text(name) }, singleLine = !long,
                    minLines = if (long) 5 else 1, maxLines = if (long) 12 else 1,
                    keyboardOptions = KeyboardOptions(keyboardType = if (id == "book_count") KeyboardType.Number else KeyboardType.Text),
                    modifier = Modifier.fillMaxWidth().testTag(BrowseTags.DIRECTORY_VALUE))
            }
            val change = directorySet(id, typed)
            FlowRow {
                ActionButton(Icons.Filled.Check, stringResource(R.string.directory_save), Modifier.testTag(BrowseTags.DIRECTORY_SAVE),
                    enabled = change != null && !busy) { change?.let(onChange) }
                ActionButton(Icons.Filled.Close, stringResource(R.string.browse_cancel), onClick = onClose)
                if (id != "last_name") ActionButton(Icons.Filled.Delete, stringResource(R.string.directory_leave_empty), enabled = !busy) {
                    onChange(LDirectoryChange(id, "set", clear = true))
                }
            }
            return@Column
        }
        val value = details.text(id)
        Text(
            when {
                field.cleared -> stringResource(R.string.directory_empty)
                value == null -> stringResource(R.string.directory_not_set)
                id == "status" -> statuses.firstOrNull { it.first == value }?.second ?: value
                else -> value
            },
            maxLines = 6,
        )
        field.provider?.let { p ->
            Text(stringResource(R.string.browse_credit, p.replace("open_library", "Open Library").replace("hardcover", "Hardcover")),
                style = MaterialTheme.typography.bodySmall)
        }
        FlowRow {
            val change = stringResource(R.string.directory_change_named, name)
            if (!field.locked) ActionButton(Icons.Filled.Edit, stringResource(R.string.directory_change),
                Modifier.testTag(BrowseTags.directoryEdit(id)), enabled = !busy, onClick = onOpen)
            if (field.source == "user" && !field.locked) {
                ActionButton(Icons.Filled.Refresh,
                    stringResource(if (id == "last_name") R.string.directory_reset_guess else R.string.directory_remove_saved),
                    Modifier.testTag(BrowseTags.directoryReset(id)), enabled = !busy) { onClose(); onChange(LDirectoryChange(id, "reset")) }
            }
            ActionButton(if (field.locked) Icons.Filled.LockOpen else Icons.Filled.Lock,
                stringResource(if (field.locked) R.string.directory_unlock else R.string.directory_lock),
                Modifier.testTag(BrowseTags.directoryLock(id)), enabled = !busy) {
                onClose()
                onChange(LDirectoryChange(id, if (field.locked) "unlock" else "lock"))
            }
        }
    }
}

@Composable
private fun Photo(vm: MemberViewModel, details: LDirectoryDetails, editor: EditorUi) {
    val photo = details.photo ?: return
    val resolver = LocalContext.current.contentResolver
    var address by rememberSaveable { mutableStateOf("") }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri -> uri?.let { vm.uploadPhoto(resolver, it) } }
    val enabled = !editor.busy && !photo.locked
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(R.string.directory_photo) + if (photo.locked) " · " + stringResource(R.string.directory_locked) else "",
            style = MaterialTheme.typography.titleSmall)
        Text(stringResource(if (photo.source == "none") R.string.directory_photo_none else R.string.directory_photo_saved),
            style = MaterialTheme.typography.bodySmall)
        photo.version?.let { Portrait(vm.name, vm.authorPhotoUrl(vm.name, it), vm.covers, stringResource(R.string.browse_photo_of, vm.name), size = 96) }
        ActionButton(Icons.Filled.Image, stringResource(R.string.directory_photo_choose), enabled = enabled) { pick.launch("image/*") }
        OutlinedTextField(address, { address = it.take(2048) }, label = { Text(stringResource(R.string.directory_photo_address)) },
            singleLine = true, enabled = enabled, modifier = Modifier.fillMaxWidth(),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
        ActionButton(Icons.Filled.Link, stringResource(R.string.directory_photo_use_address), enabled = enabled && address.trim().length >= 8) {
            vm.photoFromUrl(address)
        }
        ActionButton(Icons.Filled.Delete, stringResource(R.string.directory_photo_remove), enabled = enabled && photo.source != "none") {
            vm.save(LDirectoryChange("photo", "reset"))
        }
        ActionButton(if (photo.locked) Icons.Filled.LockOpen else Icons.Filled.Lock,
            stringResource(if (photo.locked) R.string.directory_unlock else R.string.directory_lock), enabled = !editor.busy) {
            vm.save(LDirectoryChange("photo", if (photo.locked) "unlock" else "lock"))
        }
    }
}
