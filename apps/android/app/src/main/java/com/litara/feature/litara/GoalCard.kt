package com.litara.feature.litara

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Flag
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.litara.R
import com.litara.core.litara.LReadingGoal
import com.litara.core.litara.typedGoal

/** The goal pop-up's own state: whether it is being saved, and what to say if that did not work. */
data class GoalEdit(val saving: Boolean = false, val message: String? = null)

/** This year's goal and how far along it is; tapping it sets or changes the goal (ADR-0124). */
@Composable
fun GoalCard(goal: LReadingGoal, onClick: () -> Unit, modifier: Modifier) {
    StatCard(
        modifier.clickable(onClickLabel = stringResource(R.string.goal_edit_action), onClick = onClick).testTag(ShellTags.GOAL),
        Icons.Outlined.Flag, stringResource(R.string.goal_title, goal.year),
    ) {
        val target = goal.books
        if (target == null) {
            Text(pluralStringResource(R.plurals.goal_finished, goal.completed, goal.completed),
                style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
            Text(stringResource(R.string.goal_none), style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 4.dp))
        } else {
            Text(stringResource(R.string.goal_progress, goal.completed, target),
                style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
            LinearProgressIndicator(
                progress = { (goal.completed.toFloat() / target).coerceIn(0f, 1f) },
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp).height(6.dp).clip(CircleShape),
            )
            val left = target - goal.completed
            Text(if (left > 0) pluralStringResource(R.plurals.goal_to_go, left, left) else stringResource(R.string.goal_reached),
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 4.dp))
        }
    }
}

@Composable
fun GoalDialog(goal: LReadingGoal, edit: GoalEdit, onSave: (Int?) -> Unit, onDismiss: () -> Unit) {
    var text by rememberSaveable { mutableStateOf((goal.books ?: 12).toString()) }
    val books = typedGoal(text)
    val save = { if (books != null && !edit.saving) onSave(books) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.goal_dialog_title, goal.year)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(stringResource(R.string.goal_dialog_question))
                OutlinedTextField(
                    value = text, onValueChange = { new -> text = new.filter(Char::isDigit).take(5) }, singleLine = true,
                    label = { Text(stringResource(R.string.goal_books)) }, isError = books == null,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { save() }),
                    modifier = Modifier.fillMaxWidth().testTag(ShellTags.GOAL_BOOKS),
                )
                edit.message?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                if (edit.saving) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (goal.books != null) {
                    TextButton({ onSave(null) }, enabled = !edit.saving) { IconLabel(Icons.Outlined.Delete, stringResource(R.string.goal_remove)) }
                }
            }
        },
        confirmButton = {
            TextButton({ save() }, Modifier.testTag(ShellTags.GOAL_SAVE), enabled = books != null && !edit.saving) {
                IconLabel(Icons.Outlined.Check, stringResource(R.string.goal_save))
            }
        },
        dismissButton = { TextButton(onDismiss) { IconLabel(Icons.Outlined.Close, stringResource(R.string.goal_cancel)) } },
    )
}
