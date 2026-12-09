package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LDelivery
import com.litara.core.litara.LDeliveryCreate
import com.litara.core.litara.LEditionFile
import com.litara.core.litara.LIntegrationSettings
import com.litara.core.litara.LRecipient
import com.litara.core.litara.LTransports
import com.litara.core.litara.LitaraHttpException
import com.litara.feature.litara.LitaraRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.UUID
import javax.inject.Inject

// Sends one exact original file to one saved recipient through one transport the reader picks, as the web does
// (ADR-0074): nothing is preselected and nothing falls back. Recipients and mail accounts are set up on the web.

data class SendUi(
    val settings: LIntegrationSettings? = null,
    /** The file being sent while the dialog is open. */
    val file: LEditionFile? = null,
    val label: String = "",
    val loading: Boolean = false,
    val recipients: List<LRecipient> = emptyList(),
    val transports: LTransports = LTransports(),
    val recipientId: String? = null,
    val transport: String? = null,
    val sending: Boolean = false,
    val sent: LDelivery? = null,
    val error: String? = null,
) {
    val tooBig: Boolean get() = (settings?.maxAttachmentBytes ?: 0) > 0 && (file?.sizeBytes ?: 0) > settings!!.maxAttachmentBytes
    val canSend: Boolean get() = !sending && sent == null && !tooBig && recipientId != null && transport != null
}

@HiltViewModel
class SendViewModel @Inject constructor(app: Application, repo: LitaraRepository) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(SendUi())
    val ui: StateFlow<SendUi> = _ui.asStateFlow()
    /** An identical retry after a lost answer reuses its operation id, so the server returns the same delivery. */
    private var op: Pair<LDeliveryCreate, String>? = null

    /** Whether sending is switched on for this server; the button shows only then. */
    fun loadSettings() {
        if (_ui.value.settings != null) return
        viewModelScope.launch { runCatching { client().integrationSettings() }.onSuccess { s -> _ui.update { it.copy(settings = s) } } }
    }

    fun open(file: LEditionFile, label: String) {
        _ui.update { SendUi(settings = it.settings, file = file, label = label, loading = true) }
        viewModelScope.launch {
            try {
                val recipients = client().deliveryRecipients().usable
                val transports = client().deliveryTransports()
                _ui.update { it.copy(loading = false, recipients = recipients, transports = transports) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    fun close() = _ui.update { SendUi(settings = it.settings) }

    fun pickRecipient(id: String) = _ui.update { it.copy(recipientId = id) }

    fun pickTransport(t: String) = _ui.update { it.copy(transport = t) }

    fun send() {
        val u = _ui.value
        val file = u.file ?: return
        val recipient = u.recipients.firstOrNull { it.id == u.recipientId } ?: return
        val transport = u.transport ?: return
        if (!u.canSend) return
        val tr = if (transport == "server") u.transports.server else u.transports.personal
        val body = LDeliveryCreate("", file.id, file.contentVersion, recipient.id, recipient.revision, transport, tr.revision)
        val id = op?.takeIf { it.first == body }?.second ?: UUID.randomUUID().toString()
        op = body to id
        _ui.update { it.copy(sending = true, error = null) }
        viewModelScope.launch {
            try {
                var d = client().createDelivery(body.copy(operationId = id))
                op = null
                _ui.update { it.copy(sending = false, sent = d) }
                // Followed while it is under way, as the web does; the Account page lists it later.
                repeat(POLLS) {
                    if (!d.active || _ui.value.sent?.id != d.id) return@launch
                    delay(POLL_MS)
                    d = client().delivery(d.id)
                    _ui.update { s -> if (s.sent?.id == d.id) s.copy(sent = d) else s }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: LitaraHttpException) {
                _ui.update { it.copy(sending = false, error = e.problem.detail.ifBlank { message(e) }) }
            } catch (e: Exception) {
                _ui.update { it.copy(sending = false, error = message(e)) }
            }
        }
    }

    private companion object {
        const val POLL_MS = 2_000L
        const val POLLS = 60
    }
}

/** A Send to device button for one ebook file, shown when the server sends mail. */
@Composable
fun SendToDeviceButton(file: LEditionFile, label: String, vm: SendViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.loadSettings() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    if (ui.settings?.emailEnabled != true) return
    ActionButton(Icons.AutoMirrored.Outlined.Send, stringResource(R.string.send_to_device), Modifier.testTag(AccountTags.SEND)) { vm.open(file, label) }
    if (ui.file?.id == file.id) SendDialog(ui, vm)
}

@Composable
private fun SendDialog(ui: SendUi, vm: SendViewModel) {
    AlertDialog(
        onDismissRequest = vm::close,
        title = { Text(stringResource(R.string.send_title, ui.label)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                if (ui.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (ui.tooBig) Text(stringResource(R.string.send_too_big), color = MaterialTheme.colorScheme.error)
                if (!ui.loading && ui.recipients.isEmpty()) Text(stringResource(R.string.send_no_recipients))
                if (ui.recipients.isNotEmpty()) Text(stringResource(R.string.send_to), style = MaterialTheme.typography.titleSmall)
                ui.recipients.forEach { r ->
                    val data = r.data ?: return@forEach
                    Choice(ui.recipientId == r.id, "${data.name} (${data.address})", enabled = ui.sent == null) { vm.pickRecipient(r.id) }
                }
                if (!ui.loading) {
                    Text(stringResource(R.string.send_through), style = MaterialTheme.typography.titleSmall)
                    if (!ui.transports.server.available && !ui.transports.personal.available) Text(stringResource(R.string.send_no_transport))
                    Choice(ui.transport == "server", stringResource(R.string.send_server_mail), ui.transports.server.available && ui.sent == null) { vm.pickTransport("server") }
                    Choice(ui.transport == "personal", stringResource(R.string.send_my_mail), ui.transports.personal.available && ui.sent == null) { vm.pickTransport("personal") }
                }
                ui.sent?.let { d -> Text(stringResource(R.string.send_status, deliveryState(d)), style = MaterialTheme.typography.bodyMedium) }
                ui.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            }
        },
        confirmButton = {
            if (ui.sent == null) TextButton(vm::send, Modifier.testTag(AccountTags.SEND_GO), enabled = ui.canSend) { Text(stringResource(R.string.send_go)) }
            else TextButton(vm::close) { Text(stringResource(R.string.send_done)) }
        },
        dismissButton = { if (ui.sent == null) TextButton(vm::close) { Text(stringResource(R.string.browse_cancel)) } },
    )
}

@Composable
private fun Choice(selected: Boolean, label: String, enabled: Boolean, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().selectable(selected, enabled = enabled, role = Role.RadioButton, onClick = onClick).padding(vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically) {
        RadioButton(selected, onClick = null, enabled = enabled)
        Text(label, Modifier.padding(start = 8.dp), style = MaterialTheme.typography.bodyMedium,
            color = if (enabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
