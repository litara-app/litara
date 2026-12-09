package com.litara.feature.litara.browse

import android.app.Application
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Logout
import androidx.compose.material.icons.filled.LinkOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.litara.R
import com.litara.core.litara.LAgentConnection
import com.litara.core.litara.LAgentConnections
import com.litara.core.litara.LDelivery
import com.litara.core.litara.LAccountSession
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
import java.util.UUID
import javax.inject.Inject

// The account on the phone: where it is signed in (ADR-0021), the apps connected to it (ADR-0149) and what it sent
// to e-readers (ADR-0074). Mail settings and recipients stay in the web app.

/** A sign-out or revoke the reader asked for and is asked to confirm. */
sealed interface AccountConfirm {
    data class SignOut(val session: LAccountSession) : AccountConfirm
    data class Revoke(val connection: LAgentConnection) : AccountConfirm
}

data class AccountUi(
    val loading: Boolean = true,
    val error: String? = null,
    val note: String? = null,
    val sessions: List<LAccountSession> = emptyList(),
    val connections: LAgentConnections = LAgentConnections(),
    val deliveries: List<LDelivery> = emptyList(),
    val confirm: AccountConfirm? = null,
    val busy: Boolean = false,
)

@HiltViewModel
class AccountViewModel @Inject constructor(app: Application, repo: LitaraRepository) : BrowseViewModel(app, repo) {
    private val _ui = MutableStateFlow(AccountUi())
    val ui: StateFlow<AccountUi> = _ui.asStateFlow()

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            try {
                val c = client()
                coroutineScope {
                    val sessions = async { c.sessions() }
                    // Connected apps and sending are optional features: their absence must not hide the devices.
                    val connections = async { runCatching { c.agentConnections() }.getOrDefault(LAgentConnections()) }
                    val deliveries = async { runCatching { c.deliveries().items.orEmpty() }.getOrDefault(emptyList()) }
                    val s = sessions.await().sortedWith(compareByDescending<LAccountSession> { it.current }.thenByDescending { it.lastUsedAt })
                    _ui.update { it.copy(loading = false, sessions = s, connections = connections.await(), deliveries = deliveries.await()) }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(loading = false, error = message(e)) }
            }
        }
    }

    fun ask(confirm: AccountConfirm?) = _ui.update { it.copy(confirm = confirm, note = null) }

    fun confirmed() {
        val confirm = _ui.value.confirm ?: return
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, note = null) }
        viewModelScope.launch {
            try {
                when (confirm) {
                    is AccountConfirm.SignOut -> client().revokeSession(confirm.session.id)
                    is AccountConfirm.Revoke -> client().revokeAgentConnection(confirm.connection.id)
                }
                _ui.update { it.copy(busy = false, confirm = null) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(busy = false, confirm = null, note = message(e)) }
            }
        }
    }

    fun cancelDelivery(d: LDelivery) {
        viewModelScope.launch {
            try {
                val now = client().cancelDelivery(d, UUID.randomUUID().toString())
                _ui.update { u -> u.copy(deliveries = u.deliveries.map { if (it.id == now.id) now else it }) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _ui.update { it.copy(note = message(e)) }
                load()
            }
        }
    }
}

@Composable
fun AccountScreen(onBack: () -> Unit, vm: AccountViewModel = hiltViewModel()) {
    LaunchedEffect(Unit) { vm.load() }
    val ui by vm.ui.collectAsStateWithLifecycle()
    BrowsePage(stringResource(R.string.account_title), onBack) {
        if (ui.loading) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
        ui.error?.let { e -> item { ErrorLine(e, vm::load) } }
        ui.note?.let { n -> item { Text(n, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag(BrowseTags.NOTE)) } }
        item { Heading(stringResource(R.string.account_devices)) }
        items(ui.sessions, key = { "s-" + it.id }) { s ->
            Line(
                s.deviceName.ifBlank { stringResource(if (s.client == "web") R.string.account_a_browser else R.string.account_a_device) },
                listOf(
                    if (s.current) stringResource(R.string.account_this_phone) else stringResource(R.string.account_last_used, noticeTime(s.lastUsedAt)),
                    stringResource(if (s.client == "web") R.string.account_kind_web else R.string.account_kind_app),
                ).joinToString(" · "),
                Modifier.testTag(AccountTags.session(s.id)),
            ) {
                if (!s.current) TextButton({ vm.ask(AccountConfirm.SignOut(s)) }, enabled = !ui.busy) { Text(stringResource(R.string.account_sign_out)) }
            }
        }
        item { Heading(stringResource(R.string.account_connected_apps)) }
        val apps = ui.connections.items.orEmpty()
        if (!ui.loading && apps.isEmpty()) item { EmptyNote(stringResource(R.string.account_no_apps)) }
        items(apps, key = { "a-" + it.id }) { c ->
            Line(
                c.clientName + if (c.verified) "" else " " + stringResource(R.string.account_unverified),
                listOfNotNull(
                    ui.connections.allowed(c).joinToString(", ").ifBlank { null },
                    c.lastUsedAt?.let { stringResource(R.string.account_last_used, noticeTime(it)) },
                ).joinToString(" · "),
                Modifier.testTag(AccountTags.app(c.id)),
            ) {
                TextButton({ vm.ask(AccountConfirm.Revoke(c)) }, enabled = !ui.busy) { Text(stringResource(R.string.account_revoke)) }
            }
        }
        if (ui.deliveries.isNotEmpty()) {
            item { Heading(stringResource(R.string.account_sent)) }
            items(ui.deliveries, key = { "d-" + it.id }) { d ->
                Line(
                    d.recipientName.ifBlank { d.recipientAddress },
                    listOfNotNull(deliveryState(d), noticeTime(d.createdAt).ifBlank { null }).joinToString(" · "),
                    Modifier.testTag(AccountTags.delivery(d.id)),
                ) {
                    if (d.active) TextButton({ vm.cancelDelivery(d) }) { Text(stringResource(R.string.account_cancel_send)) }
                }
            }
        }
        item {
            Text(stringResource(R.string.account_web_note), style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 16.dp))
        }
    }
    when (val c = ui.confirm) {
        is AccountConfirm.SignOut -> AlertDialog(
            onDismissRequest = { vm.ask(null) },
            icon = { androidx.compose.material3.Icon(Icons.AutoMirrored.Outlined.Logout, contentDescription = null) },
            title = { Text(stringResource(R.string.account_sign_out_title, c.session.deviceName.ifBlank { stringResource(R.string.account_a_device) })) },
            text = { Text(stringResource(R.string.account_sign_out_body)) },
            confirmButton = { TextButton(vm::confirmed, Modifier.testTag(AccountTags.CONFIRM), enabled = !ui.busy) { Text(stringResource(R.string.account_sign_out)) } },
            dismissButton = { TextButton({ vm.ask(null) }) { Text(stringResource(R.string.browse_cancel)) } },
        )
        is AccountConfirm.Revoke -> AlertDialog(
            onDismissRequest = { vm.ask(null) },
            icon = { androidx.compose.material3.Icon(Icons.Filled.LinkOff, contentDescription = null) },
            title = { Text(stringResource(R.string.account_revoke_title, c.connection.clientName)) },
            text = { Text(stringResource(R.string.account_revoke_body)) },
            confirmButton = { TextButton(vm::confirmed, Modifier.testTag(AccountTags.CONFIRM), enabled = !ui.busy) { Text(stringResource(R.string.account_revoke)) } },
            dismissButton = { TextButton({ vm.ask(null) }) { Text(stringResource(R.string.browse_cancel)) } },
        )
        null -> Unit
    }
}

object AccountTags {
    const val OPEN = "account-open"
    const val CONFIRM = "account-confirm"
    const val SEND = "send-to-device"
    const val SEND_GO = "send-go"
    fun session(id: String) = "account-session-$id"
    fun app(id: String) = "account-app-$id"
    fun delivery(id: String) = "account-delivery-$id"
}

@Composable
private fun Heading(text: String) = Text(text, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 12.dp))

@Composable
private fun Line(title: String, detail: String, modifier: Modifier, action: @Composable () -> Unit) {
    Row(modifier.fillMaxWidth().padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            if (detail.isNotBlank()) Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        action()
    }
    HorizontalDivider()
}

@Composable
internal fun deliveryState(d: LDelivery): String = stringResource(when (d.state) {
    "queued" -> R.string.send_state_queued
    "sending" -> R.string.send_state_sending
    "retry_wait" -> R.string.send_state_retry
    "accepted" -> R.string.send_state_accepted
    "failed" -> R.string.send_state_failed
    "cancelled" -> R.string.send_state_cancelled
    else -> R.string.send_state_unknown
})
