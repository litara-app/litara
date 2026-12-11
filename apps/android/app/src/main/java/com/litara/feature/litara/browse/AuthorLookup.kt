package com.litara.feature.litara.browse

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.litara.R
import com.litara.core.litara.LAuthorCandidate
import com.litara.core.litara.LDirectoryDetails
import com.litara.core.litara.LProviderAuthors
import com.litara.feature.litara.IconLabel
import com.litara.ui.theme.FrauncesFamily
import com.litara.ui.theme.Litara
import com.litara.ui.theme.LitaraPanel
import com.litara.ui.theme.SectionHeading
import com.litara.ui.theme.LitaraOutlinedButton as OutlinedButton

/** The web's provider names; a provider the app does not know keeps its own. */
fun lookupProviderName(provider: String) = when (provider) {
    "hardcover" -> "Hardcover"
    "open_library" -> "Open Library"
    else -> provider
}

/**
 * "Find author online" (ADR-0102), as on the web: the enabled providers' candidates, then one candidate reviewed value
 * by value. Nothing is ticked in advance and nothing is saved until Apply. Administrators only.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AuthorLookupSheet(vm: MemberViewModel, ui: MemberUi) {
    val lookup = ui.lookup ?: return
    val details = ui.details ?: return
    ModalBottomSheet(vm::closeLookup, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        modifier = Modifier.testTag(BrowseTags.AUTHOR_LOOKUP)) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(start = 16.dp, end = 16.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val pick = lookup.review
            if (pick == null) Results(vm, lookup) else Review(vm, lookup, pick, details)
        }
    }
}

@Composable
private fun SheetTitle(text: String) = Text(text, style = MaterialTheme.typography.titleLarge.let { if (Litara.extras.readingRoom) it.copy(fontFamily = FrauncesFamily) else it })

@Composable
private fun Results(vm: MemberViewModel, lookup: LookupUi) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) { SheetTitle(stringResource(R.string.author_lookup_results)) }
        IconButton(vm::closeLookup) { Icon(Icons.Filled.Close, stringResource(R.string.author_lookup_close)) }
    }
    if (lookup.searching) LinearProgressIndicator(Modifier.fillMaxWidth())
    lookup.error?.let { ErrorLine(it) { vm.findOnline(fresh = true) } }
    val r = lookup.results ?: return
    if (!r.enabled) Text(stringResource(R.string.author_lookup_disabled), style = MaterialTheme.typography.bodyMedium)
    r.results.forEach { p ->
        SectionHeading(lookupProviderName(p.provider))
        statusLine(p)?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        p.candidates.forEach { c -> Candidate(vm, p.provider, c) { vm.review(LookupPick(p.provider, c)) } }
    }
    if (r.enabled) OutlinedButton({ vm.findOnline(fresh = true) }, Modifier.fillMaxWidth(), enabled = !lookup.searching) {
        IconLabel(Icons.Filled.Refresh, stringResource(R.string.author_lookup_again))
    }
}

@Composable
private fun statusLine(p: LProviderAuthors): String? {
    val name = lookupProviderName(p.provider)
    return when (p.status) {
        "ok" -> null
        "no_match" -> stringResource(R.string.author_lookup_no_match, name)
        "unavailable" -> stringResource(R.string.author_lookup_unavailable, name)
        "unconfigured" -> stringResource(R.string.author_lookup_unconfigured, name)
        else -> "$name: ${p.status}"
    }
}

@Composable
private fun Candidate(vm: MemberViewModel, provider: String, c: LAuthorCandidate, onClick: () -> Unit) {
    LitaraPanel(Modifier.fillMaxWidth().clickable(onClick = onClick).testTag(BrowseTags.AUTHOR_CANDIDATE), padding = 12) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Portrait(c.name, if (c.hasPhoto) vm.candidatePhotoUrl(provider, c.id) else null, vm.covers, null, size = 48)
            Column(Modifier.weight(1f)) {
                Text(c.name, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold)
                if (c.detail.isNotBlank()) Text(c.detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (c.biography.isNotBlank()) Text(c.biography, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun Review(vm: MemberViewModel, lookup: LookupUi, pick: LookupPick, details: LDirectoryDetails) {
    val c = pick.candidate
    val name = lookupProviderName(pick.provider)
    val bio = details.fields.firstOrNull { it.field == "biography" }
    val photoLocked = details.photo?.locked == true
    val hasPhoto = c.hasPhoto
    val hasBio = c.biography.isNotBlank()
    var usePhoto by remember(pick) { mutableStateOf(false) }
    var useBio by remember(pick) { mutableStateOf(false) }
    val photo = hasPhoto && usePhoto && !photoLocked
    val fields = if (hasBio && useBio && bio?.locked != true) listOf("biography") else emptyList()
    val count = fields.size + if (photo) 1 else 0
    val busy = lookup.applying
    val links = LocalUriHandler.current

    Row(verticalAlignment = Alignment.CenterVertically) {
        IconButton({ vm.review(null) }, enabled = !busy) { Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.author_lookup_back)) }
        Column(Modifier.weight(1f)) { SheetTitle(stringResource(R.string.author_lookup_review, name)) }
    }
    Text(c.name, style = MaterialTheme.typography.titleMedium)
    if (c.url.startsWith("https://")) TextButton({ runCatching { links.openUri(c.url) } }) { Text(stringResource(R.string.author_lookup_view_on, name)) }
    if (hasPhoto) {
        Row(verticalAlignment = Alignment.Top) {
            Checkbox(photo, { usePhoto = it }, enabled = !photoLocked && !busy, modifier = Modifier.testTag(BrowseTags.LOOKUP_PHOTO))
            Column(Modifier.weight(1f).padding(top = 12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.author_lookup_use_photo), style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    Labelled(stringResource(R.string.author_lookup_now)) {
                        Portrait(details.name, details.photo?.version?.let { vm.authorPhotoUrl(vm.name, it) }, vm.covers, null, size = 56)
                    }
                    Icon(Icons.AutoMirrored.Filled.ArrowForward, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    Labelled(name) { Portrait(c.name, vm.candidatePhotoUrl(pick.provider, c.id), vm.covers, stringResource(R.string.author_lookup_photo_of, name), size = 56) }
                }
                when {
                    photoLocked -> Hint(stringResource(R.string.author_lookup_locked), warn = true)
                    (details.photo?.source ?: "none") != "none" -> Hint(stringResource(R.string.author_lookup_photo_kept))
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    }
    if (hasBio) {
        Row(verticalAlignment = Alignment.Top) {
            Checkbox(fields.isNotEmpty(), { useBio = it }, enabled = bio?.locked != true && !busy, modifier = Modifier.testTag(BrowseTags.LOOKUP_BIOGRAPHY))
            Column(Modifier.weight(1f).padding(top = 12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(stringResource(R.string.author_lookup_use_biography), style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold)
                Text(stringResource(R.string.author_lookup_now) + ": " + (details.text("biography") ?: stringResource(R.string.author_lookup_not_set)),
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
                LitaraPanel(Modifier.fillMaxWidth(), padding = 10) { Text(c.biography, style = MaterialTheme.typography.bodyMedium) }
                when {
                    bio?.locked == true -> Hint(stringResource(R.string.author_lookup_locked), warn = true)
                    bio?.source == "user" -> Hint(stringResource(R.string.author_lookup_user_kept))
                }
            }
        }
    }
    if (!hasPhoto && !hasBio) Text(stringResource(R.string.author_lookup_nothing), color = MaterialTheme.colorScheme.onSurfaceVariant)
    if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
    lookup.applyNote?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall, modifier = Modifier.testTag(BrowseTags.NOTE)) }
    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        // Use all leaves locked values and anything a person saved (ADR-0097), and an existing photo.
        if (hasPhoto || hasBio) OutlinedButton({
            useBio = hasBio && bio != null && !bio.locked && bio.source != "user"
            usePhoto = hasPhoto && !photoLocked && (details.photo?.source ?: "none") == "none"
        }, Modifier.weight(1f), enabled = !busy) { IconLabel(Icons.Filled.DoneAll, stringResource(R.string.author_lookup_use_all)) }
        Button({ vm.applyLookup(pick, fields, photo) }, Modifier.weight(1f).testTag(BrowseTags.LOOKUP_APPLY), enabled = count > 0 && !busy) {
            IconLabel(Icons.Filled.Check, pluralStringResource(R.plurals.author_lookup_apply, count, count))
        }
    }
}

@Composable
private fun Labelled(label: String, content: @Composable () -> Unit) =
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        content()
        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }

@Composable
private fun Hint(text: String, warn: Boolean = false) =
    Text(text, style = MaterialTheme.typography.bodySmall, color = if (warn) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
