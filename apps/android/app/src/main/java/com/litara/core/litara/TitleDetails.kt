package com.litara.core.litara

import kotlinx.serialization.Serializable
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

// ---- a title's reading log (ADR-0022, ADR-0109) and paper copies (ADR-0116) --------------------------------------

@Serializable
data class LReadingSession(
    val id: String,
    val editionId: String,
    val startedAt: String,
    val endedAt: String = "",
    val activeSeconds: Long = 0,
    val startFraction: Double? = null,
    val endFraction: Double? = null,
)

@Serializable
data class LReadingSessions(val items: List<LReadingSession> = emptyList(), val total: Long = 0)

@Serializable
data class LListeningSession(
    val id: String,
    val recordingId: String,
    val startedAt: String,
    val endedAt: String = "",
    val listenedSeconds: Long = 0,
    val startFraction: Double? = null,
    val endFraction: Double? = null,
)

@Serializable
data class LListeningSessions(val items: List<LListeningSession> = emptyList(), val total: Long = 0)

/** A finish or unfinish of an edition ([editionId]), a recording ([recordingId]) or a paper copy ([copyId]). */
@Serializable
data class LHistoryEntry(
    val id: String,
    val event: String,
    val capturedAt: String,
    val editionId: String? = null,
    val recordingId: String? = null,
    val copyId: String? = null,
)

@Serializable
data class LHistory(val items: List<LHistoryEntry> = emptyList(), val total: Long = 0)

/** One line of the reading log, newest first. [seconds] is set for a session; [event] for a finish or start. */
data class LogLine(val key: String, val at: String, val what: Kind, val source: String, val seconds: Long = 0,
    val from: Double? = null, val to: Double? = null, val event: String = "") {
    enum class Kind { READ, LISTENED, EVENT }
}

/** Sessions from ebooks and audiobooks as one timeline, newest first, as the web's Reading log tab shows them. */
fun sessionLog(read: List<LReadingSession>, heard: List<LListeningSession>, editionName: (String) -> String, recordingName: (String) -> String): List<LogLine> =
    (read.map { LogLine(it.id, it.startedAt, LogLine.Kind.READ, editionName(it.editionId), it.activeSeconds, it.startFraction, it.endFraction) } +
        heard.map { LogLine(it.id, it.startedAt, LogLine.Kind.LISTENED, recordingName(it.recordingId), it.listenedSeconds, it.startFraction, it.endFraction) })
        .sortedByDescending { instantOrNull(it.at) ?: Instant.EPOCH }

/**
 * Finishes and unfinishes of editions, recordings and paper copies as one list, newest first. Paper's own words
 * (finished, unfinished) read like the others' (manual_finish, manual_unfinish).
 */
fun historyLog(ebook: List<LHistoryEntry>, audio: List<LHistoryEntry>, paper: List<LHistoryEntry>, editionName: (String) -> String,
    recordingName: (String) -> String, paperName: String): List<LogLine> =
    (ebook.map { LogLine(it.id, it.capturedAt, LogLine.Kind.EVENT, editionName(it.editionId.orEmpty()), event = it.event) } +
        audio.map { LogLine(it.id, it.capturedAt, LogLine.Kind.EVENT, recordingName(it.recordingId.orEmpty()), event = it.event) } +
        paper.map {
            val event = when (it.event) { "finished" -> "manual_finish"; "unfinished" -> "manual_unfinish"; else -> it.event }
            LogLine(it.id, it.capturedAt, LogLine.Kind.EVENT, paperName, event = event)
        })
        .sortedByDescending { it.at }

private fun instantOrNull(iso: String): Instant? = runCatching { Instant.parse(iso) }.getOrNull()

/** A paper copy of a title (ADR-0116). [binding] is hardcover, paperback or other. */
@Serializable
data class LPhysicalCopy(
    val id: String,
    val titleId: String = "",
    val libraryId: String = "",
    val binding: String? = null,
    val location: String? = null,
    val note: String? = null,
    val pageCount: Int? = null,
    val isbn: String? = null,
    val revision: String = "0",
)

@Serializable
data class LPhysicalCopies(val items: List<LPhysicalCopy> = emptyList(), val total: Long = 0)

/** The reader's own reading of one paper copy: not_started, reading or finished, with an optional page. */
@Serializable
data class LPaperReading(val copyId: String, val revision: String, val status: String = "not_started", val page: Int? = null, val changedAt: String? = null)

@Serializable
data class LPaperReadingWrite(val operationId: String, val baseRevision: String, val status: String, val capturedAt: String, val page: Int? = null)

// ---- your own dates on a title -----------------------------------------------------------------------------------

/** A typed date (YYYY-MM-DD) as the instant the server keeps: noon in [zone], as the web sends it. Null when blank or invalid. */
fun typedDateToIso(text: String, zone: ZoneId = ZoneId.systemDefault()): String? =
    runCatching { LocalDate.parse(text.trim()).atTime(12, 0).atZone(zone).toInstant().toString() }.getOrNull()

/** The day of an instant in [zone], as YYYY-MM-DD for editing; empty when there is none. */
fun isoToTypedDate(iso: String?, zone: ZoneId = ZoneId.systemDefault()): String =
    iso?.let { instantOrNull(it) }?.atZone(zone)?.toLocalDate()?.toString().orEmpty()
