package com.litara.feature.litara.browse

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.PlaylistAdd
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.litara.R
import com.litara.core.litara.FILTER_FIELDS
import com.litara.core.litara.FILTER_FORMATS
import com.litara.core.litara.FilterGroup
import com.litara.core.litara.FilterKind
import com.litara.core.litara.FilterRule
import com.litara.core.litara.LLibraryName
import com.litara.core.litara.MAX_FILTER_DEPTH
import com.litara.core.litara.MAX_FILTER_RULES
import com.litara.core.litara.countRules
import com.litara.core.litara.filterKind
import com.litara.core.litara.filterOperators
import com.litara.core.litara.needsSecondValue
import com.litara.core.litara.needsValue
import com.litara.core.litara.newGroup
import com.litara.core.litara.newRule
import com.litara.core.litara.removeNode
import com.litara.core.litara.updateGroup
import com.litara.core.litara.updateRule
import com.litara.core.litara.withField

/** An open rule editor: the working copy, what a library rule can choose from, and how the last save went. */
data class RuleEdit(
    val draft: FilterGroup,
    val libraries: List<LLibraryName> = emptyList(),
    val busy: Boolean = false,
    val error: String? = null,
)

private val FIELD_LABELS = mapOf(
    "title" to R.string.rule_field_title, "author" to R.string.rule_field_author, "series" to R.string.rule_field_series,
    "publisher" to R.string.rule_field_publisher, "language" to R.string.rule_field_language, "format" to R.string.rule_field_format,
    "tag" to R.string.rule_field_tag, "genre" to R.string.rule_field_genre, "status" to R.string.rule_field_status, "library" to R.string.rule_field_library,
    "rating" to R.string.rule_field_rating, "published" to R.string.rule_field_published, "added" to R.string.rule_field_added,
    "pages" to R.string.rule_field_pages, "series_index" to R.string.rule_field_series_index,
    "has_ebook" to R.string.rule_field_has_ebook, "has_audio" to R.string.rule_field_has_audio,
    "has_physical" to R.string.rule_field_has_physical, "has_description" to R.string.rule_field_has_description,
)

private val OPERATOR_LABELS = mapOf(
    "is" to R.string.rule_op_is, "is_not" to R.string.rule_op_is_not, "contains" to R.string.rule_op_contains,
    "not_contains" to R.string.rule_op_not_contains, "is_empty" to R.string.rule_op_is_empty, "not_empty" to R.string.rule_op_not_empty,
    "gt" to R.string.rule_op_gt, "gte" to R.string.rule_op_gte, "lt" to R.string.rule_op_lt, "lte" to R.string.rule_op_lte,
    "between" to R.string.rule_op_between, "before" to R.string.rule_op_before, "after" to R.string.rule_op_after,
)

/**
 * The nested "all of" / "any of" rule editor (ADR-0085), over the whole screen. Nothing is sent until the person
 * chooses [saveLabel]. [problem] says why the draft cannot be saved yet, or is null when it can.
 */
@Composable
fun RuleEditorDialog(
    title: String,
    edit: RuleEdit,
    saveLabel: String,
    problem: String?,
    onDraft: (FilterGroup) -> Unit,
    onSave: () -> Unit,
    onDismiss: () -> Unit,
) {
    // The window is not fitted to the system bars, so that the content makes room for the keyboard.
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Surface(Modifier.fillMaxSize()) {
            Column(Modifier.fillMaxSize().safeDrawingPadding().padding(horizontal = 16.dp)) {
                // Saving is in the top bar, where the keyboard can never cover it.
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onDismiss) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.browse_cancel)) }
                    Text(title, style = MaterialTheme.typography.titleLarge, maxLines = 2, modifier = Modifier.weight(1f))
                    Button(onSave, Modifier.testTag(BrowseTags.RULES_SAVE), enabled = problem == null && !edit.busy) {
                        Icon(Icons.Filled.Check, contentDescription = null, modifier = Modifier.size(ButtonDefaults.IconSize))
                        Spacer(Modifier.width(ButtonDefaults.IconSpacing))
                        Text(saveLabel)
                    }
                }
                if (edit.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                edit.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.NOTE)) }
                problem?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Group(edit.draft, 1, edit, onDraft)
                }
            }
        }
    }
}

@Composable
fun ActionButton(icon: ImageVector, label: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    TextButton(onClick, modifier, enabled = enabled) {
        Icon(icon, contentDescription = null, modifier = Modifier.size(ButtonDefaults.IconSize))
        Spacer(Modifier.width(ButtonDefaults.IconSpacing))
        Text(label)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Group(group: FilterGroup, depth: Int, edit: RuleEdit, onDraft: (FilterGroup) -> Unit) {
    val root = edit.draft
    val total = countRules(root)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.Center) {
        listOf("AND" to R.string.rule_join_all, "OR" to R.string.rule_join_any).forEach { (join, label) ->
            FilterChip(
                selected = group.join == join,
                onClick = { onDraft(root.updateGroup(group.id) { it.copy(join = join) }) },
                label = { Text(stringResource(label)) },
                modifier = Modifier.testTag(BrowseTags.ruleJoin(depth, join)),
            )
        }
        if (depth > 1) ActionButton(Icons.Filled.Delete, stringResource(R.string.rule_remove_group)) { onDraft(root.removeNode(group.id)) }
    }
    group.rules.forEach { node ->
        // Keyed, so a field keeps its own text and cursor when a rule above it is removed.
        key(node.id) {
            OutlinedCard(Modifier.fillMaxWidth(), border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)) {
                Column(Modifier.padding(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    when (node) {
                        is FilterGroup -> Group(node, depth + 1, edit, onDraft)
                        is FilterRule -> Rule(node, edit.libraries, { changed -> onDraft(root.updateRule(node.id) { changed }) },
                            { onDraft(root.removeNode(node.id)) })
                    }
                }
            }
        }
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        ActionButton(Icons.Filled.Add, stringResource(R.string.rule_add), Modifier.testTag(BrowseTags.ruleAdd(depth)),
            enabled = total < MAX_FILTER_RULES) { onDraft(root.updateGroup(group.id) { it.copy(rules = it.rules + newRule()) }) }
        ActionButton(Icons.Filled.PlaylistAdd, stringResource(R.string.rule_add_group), Modifier.testTag(BrowseTags.groupAdd(depth)),
            enabled = depth < MAX_FILTER_DEPTH && total < MAX_FILTER_RULES) {
            onDraft(root.updateGroup(group.id) { it.copy(rules = it.rules + newGroup()) })
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Rule(rule: FilterRule, libraries: List<LLibraryName>, onChange: (FilterRule) -> Unit, onRemove: () -> Unit) {
    val kind = filterKind(rule.field) ?: FilterKind.TEXT
    val fields = FILTER_FIELDS.map { it.first to stringResource(FIELD_LABELS.getValue(it.first)) }
    val operators = filterOperators(kind).map { it to stringResource(OPERATOR_LABELS.getValue(it)) }
    val fieldName = stringResource(FIELD_LABELS.getValue(rule.field))
    Row(verticalAlignment = Alignment.CenterVertically) {
        FlowRow(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Chooser(fieldName, fields, { onChange(rule.withField(it)) }, Modifier.testTag(BrowseTags.RULE_FIELD))
            Chooser(stringResource(OPERATOR_LABELS.getValue(rule.operator)), operators, { onChange(rule.copy(operator = it)) })
        }
        IconButton(onRemove) { Icon(Icons.Filled.Delete, contentDescription = stringResource(R.string.rule_remove, fieldName)) }
    }
    if (!needsValue(rule.operator)) return
    when (kind) {
        FilterKind.FORMAT -> Pick(rule.value, FILTER_FORMATS.map { it to it.uppercase() }) { onChange(rule.copy(value = it)) }
        FilterKind.STATUS -> Pick(rule.value, listOf(
            "unread" to stringResource(R.string.browse_status_unread), "reading" to stringResource(R.string.browse_status_reading),
            "finished" to stringResource(R.string.browse_status_finished))) { onChange(rule.copy(value = it)) }
        FilterKind.FLAG -> Pick(rule.value, listOf("true" to stringResource(R.string.rule_yes), "false" to stringResource(R.string.rule_no))) {
            onChange(rule.copy(value = it))
        }
        FilterKind.LIBRARY -> Pick(rule.value, libraries.map { it.id to it.name }) { onChange(rule.copy(value = it)) }
        else -> {
            val number = kind == FilterKind.NUMBER || kind == FilterKind.RATING
            val hint = when (kind) {
                FilterKind.RATING -> stringResource(R.string.rule_hint_rating)
                FilterKind.DATE -> stringResource(R.string.rule_hint_date)
                else -> stringResource(if (needsSecondValue(rule.operator)) R.string.rule_hint_from else R.string.rule_hint_value)
            }
            val keyboard = KeyboardOptions(keyboardType = if (number) KeyboardType.Decimal else KeyboardType.Text)
            OutlinedTextField(rule.value, { onChange(rule.copy(value = it.take(512))) }, label = { Text(hint) }, singleLine = true,
                keyboardOptions = keyboard, modifier = Modifier.fillMaxWidth().testTag(BrowseTags.RULE_VALUE))
            if (needsSecondValue(rule.operator)) {
                OutlinedTextField(rule.valueTo, { onChange(rule.copy(valueTo = it.take(512))) },
                    label = { Text(stringResource(if (kind == FilterKind.DATE) R.string.rule_hint_date_to else R.string.rule_hint_to)) },
                    singleLine = true, keyboardOptions = keyboard, modifier = Modifier.fillMaxWidth())
            }
        }
    }
}

@Composable
private fun Pick(value: String, options: List<Pair<String, String>>, onPick: (String) -> Unit) {
    Chooser(options.firstOrNull { it.first.equals(value, ignoreCase = true) }?.second ?: value.ifBlank { stringResource(R.string.rule_choose) },
        options, onPick, Modifier.testTag(BrowseTags.RULE_PICK))
}
