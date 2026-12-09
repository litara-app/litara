package com.litara.core.litara

import kotlinx.serialization.Serializable

// The account's own settings on the phone: signed-in devices (ADR-0021), connected apps (ADR-0149) and sending a
// book's file to an e-reader by email (ADR-0074).

@Serializable
data class LAccountSession(
    val id: String,
    val deviceName: String = "",
    /** native or web. */
    val client: String = "",
    val createdAt: String = "",
    val lastUsedAt: String = "",
    val current: Boolean = false,
)

@Serializable
data class LAccountSessions(val items: List<LAccountSession>? = null)

@Serializable
data class LAgentCapability(val name: String, val tier: String = "read", val title: String = "", val description: String = "")

@Serializable
data class LAgentConnection(
    val id: String,
    val clientName: String = "",
    val clientUri: String = "",
    val verified: Boolean = false,
    val capabilities: List<String>? = null,
    val effective: List<String>? = null,
    val createdAt: String = "",
    val lastUsedAt: String? = null,
)

@Serializable
data class LAgentConnections(val items: List<LAgentConnection>? = null, val capabilities: List<LAgentCapability>? = null) {
    /** The titles of what [c] may do now, in the server's order. */
    fun allowed(c: LAgentConnection): List<String> {
        val effective = c.effective.orEmpty().toSet()
        return capabilities.orEmpty().filter { it.name in effective }.map { it.title.ifBlank { it.name } }
    }
}

@Serializable
data class LIntegrationSettings(val emailEnabled: Boolean = false, val maxAttachmentBytes: Long = 0)

@Serializable
data class LRecipientData(val name: String, val address: String)

@Serializable
data class LRecipient(val id: String, val revision: String, val deleted: Boolean = false, val data: LRecipientData? = null)

@Serializable
data class LRecipients(val items: List<LRecipient>? = null) {
    val usable: List<LRecipient> get() = items.orEmpty().filter { !it.deleted && it.data != null }
}

@Serializable
data class LTransportState(val available: Boolean = false, val revision: String = "0")

@Serializable
data class LTransports(val server: LTransportState = LTransportState(), val personal: LTransportState = LTransportState())

@Serializable
data class LDeliveryCreate(
    val operationId: String,
    val fileId: String,
    val contentVersion: String,
    val recipientId: String,
    val recipientRevision: String,
    /** server or personal: chosen by the reader, never a fallback. */
    val transport: String,
    val transportRevision: String,
    val resendOf: String? = null,
    val acknowledgePossibleDuplicate: Boolean = false,
)

@Serializable
data class LDelivery(
    val id: String,
    val revision: String,
    val fileId: String = "",
    val recipientName: String = "",
    val recipientAddress: String = "",
    val transport: String = "",
    /** queued, sending, retry_wait, accepted, failed, outcome_unknown or cancelled. */
    val state: String,
    val attempts: Long = 0,
    val createdAt: String = "",
    val updatedAt: String = "",
    val code: String? = null,
) {
    val active: Boolean get() = state in ACTIVE_DELIVERY_STATES
}

val ACTIVE_DELIVERY_STATES = setOf("queued", "sending", "retry_wait")

@Serializable
data class LDeliveries(val items: List<LDelivery>? = null, val total: Long = 0)

@Serializable
data class LRevisionedMutation(val operationId: String, val baseRevision: String)

// ---- the administrator's glance (Jared, 2026-12-09: only a Needs attention count and Scan now on the phone) ---------

@Serializable
data class LAttentionCount(val total: Long = 0)

@Serializable
data class LScanRun(
    val id: String,
    val libraryId: String = "",
    /** queued, running, completed, failed or skipped. */
    val state: String,
    val trigger: String = "",
    val filesSeen: Long = 0,
    val failure: String? = null,
    val createdAt: String = "",
    val completedAt: String? = null,
) {
    val active: Boolean get() = state == "queued" || state == "running"
}

@Serializable
data class LScanRuns(val items: List<LScanRun>? = null) {
    /** The newest run, which says whether a scan is under way and how the last one went. */
    val latest: LScanRun? get() = items.orEmpty().maxByOrNull { it.createdAt }
}

@Serializable
data class LStartScan(val verify: Boolean = false)
