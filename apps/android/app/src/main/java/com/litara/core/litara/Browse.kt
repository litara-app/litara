package com.litara.core.litara

import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.temporal.TemporalAdjusters
import kotlin.math.floor

// ---- wire models: library table, directories, shelves, personal rating and stats --------------------------------

@Serializable
data class LTitleRow(
    val id: String,
    val title: String,
    val authors: List<String> = emptyList(),
    val series: List<String> = emptyList(),
    val seriesIndex: Double? = null,
    val publisher: String? = null,
    val published: String? = null,
    val formats: List<String> = emptyList(),
    val ratingHalves: Int? = null,
    /** unread, reading or finished. */
    val status: String = "unread",
    val editionCount: Long = 0,
    val recordingCount: Long = 0,
    /** Paper copies in the account's libraries (ADR-0116); 0 from a server without physical books. */
    val physicalCopyCount: Long = 0,
    /** The recordings' file extensions, such as m4b or mp3 (ADR-0176); empty from an older server. */
    val audioFormats: List<String> = emptyList(),
    /** Where the reader is in the title, for the foil line on its cover (ADR-0177); null when there is none to show. */
    val progress: LTitleProgress? = null,
)

/** One line on a cover: how far through the ebook ("ebook"), the audiobook ("audio") or a paper copy ("paper"). */
@Serializable
data class LProgressBar(val medium: String, val fraction: Double)

/** The lines to draw on a cover, and every place the reader has (ADR-0177); the server has already applied their choice. */
@Serializable
data class LTitleProgress(
    val bars: List<LProgressBar> = emptyList(),
    val ebook: Double? = null,
    val audio: Double? = null,
    val paper: Double? = null,
)

private fun pct(f: Double) = "${Math.round(f * 100)}%"

/** "62% · ebook (audiobook 41%)": the place shown on the title page, and the other one when there is one. */
fun LTitleProgress.caption(ebook: String, audiobook: String, paperCopy: String): String {
    val shown = bars.firstOrNull() ?: return ""
    val name = mapOf("ebook" to ebook, "audio" to audiobook, "paper" to paperCopy)
    if (bars.size > 1) return bars.joinToString(" · ") { "${name.getValue(it.medium)} ${pct(it.fraction)}" }
    val other = if (shown.medium == "audio") (this.ebook ?: paper)?.let { (if (this.ebook != null) ebook else paperCopy) to it } else this.audio?.let { audiobook to it }
    return if (other == null) "${pct(shown.fraction)} · ${name.getValue(shown.medium)}"
    else "${pct(shown.fraction)} · ${name.getValue(shown.medium)} (${other.first} ${pct(other.second)})"
}

/** How the reader's covers show a title read and heard at once (ADR-0177): the server default, their choice and the result. */
@Serializable
data class LProgressBarSettings(val default: String, val choice: String, val effective: String)

@Serializable
data class LProgressBarChoice(val choice: String)

/** The choices, in the order the settings list them; "default" follows the administrator. */
val COVER_PROGRESS_CHOICES = listOf("default", "ahead", "recent", "ebook", "audio", "both", "off")

/** Paper uses the book-shaped ebook cover; the audiobook cover is only for a title with a recording and no ebook (ADR-0116). */
fun usesAudioCover(editionCount: Long, recordingCount: Long): Boolean = editionCount == 0L && recordingCount > 0

/** The ebook formats of a title row, without the markers for audio and paper. */
fun LTitleRow.ebookFormats(): List<String> = formats.filter { it != "audio" && it != "paper" }

/** The audiobook chip's format (ADR-0176): "M4B", "M4B +" for mixed formats, or null when the server did not say. */
fun LTitleRow.audioFormatLabel(): String? {
    val unique = audioFormats.map { it.uppercase() }.filter { it.isNotBlank() }.distinct()
    return when (unique.size) { 0 -> null; 1 -> unique[0]; else -> unique[0] + " +" }
}

@Serializable
data class LTitleRows(val items: List<LTitleRow>, val total: Long, val page: Long, val size: Long)

@Serializable
data class LTitleDetail(
    val title: LTitleSummary,
    /** The title's synopsis, publisher and publication date (YYYY, YYYY-MM or YYYY-MM-DD); older servers send none. */
    val description: String? = null,
    val publisher: String? = null,
    val published: String? = null,
    /** Where the reader is in the title (ADR-0177); null when there is no line to draw, or from an older server. */
    val progress: LTitleProgress? = null,
)

@Serializable
data class LRecordingLink(val id: String, val label: String, val libraryId: String)

@Serializable
data class LRecordingLinks(val items: List<LRecordingLink>, val total: Long, val page: Long, val size: Long)

@Serializable
data class LDirectoryAuthor(
    val name: String,
    val lastName: String = "",
    val titles: Long,
    val seriesCount: Long = 0,
    val coverTitleId: String = "",
    val photoVersion: String? = null,
    /** Up to three of the author's titles, for the fan of covers in the list (ADR-0178); older servers send none. */
    val covers: List<LDirectoryCover> = emptyList(),
)

/** Where a letter's first entry is in the unfiltered list (ADR-0152); # holds names outside A to Z. */
@Serializable
data class LLetterStart(val letter: String, val offset: Long)

@Serializable
data class LDirectoryAuthors(
    val items: List<LDirectoryAuthor>,
    val total: Long,
    val page: Long,
    val size: Long,
    val letters: List<String> = emptyList(),
    /** Sent without a letter filter, so the letter rail can jump; older servers send none. */
    val starts: List<LLetterStart> = emptyList(),
)

/** Loads pages until [count] rows are in, waiting while one is on its way; stops at the end or on an error. */
suspend fun <T> PagedList<T>.loadUntil(count: Int) {
    while (state.items.size < count && state.error == null && (state.loading || state.hasMore)) {
        if (state.loading) kotlinx.coroutines.delay(50) else loadMore()
    }
}

@Serializable
data class LDirectorySeries(
    val name: String,
    val titles: Long,
    val finished: Long = 0,
    val authors: List<String> = emptyList(),
    val coverTitleId: String = "",
    /** Books that are out and not in the libraries, new ones included (ADR-0150). Older servers send none. */
    val missing: Long = 0,
    /** Books out within the last 60 days. */
    @kotlinx.serialization.SerialName("new") val newBooks: Long = 0,
    /** Books announced and not out yet. */
    val coming: Long = 0,
    /** The earliest date (YYYY, YYYY-MM or YYYY-MM-DD) of a coming book; empty when none has a date. */
    val nextRelease: String = "",
    /** Whether the series is matched with an online record, which lists its books (ADR-0103). */
    val matched: Boolean = false,
    /** Up to five titles in series order, whose covers the list shows in a line (ADR-0174). */
    val covers: List<LDirectoryCover> = emptyList(),
)

/** One title whose cover stands for a series in the list. */
@Serializable
data class LDirectoryCover(val titleId: String, val title: String = "", val medium: String = "ebook")

/** The note on a series in the list: what is new beats what is coming beats what is missing, as on the web (ADR-0150). */
sealed interface SeriesNote {
    data class New(val count: Long) : SeriesNote
    /** [date] is empty when no coming book has a date. */
    data class Coming(val date: String) : SeriesNote
    data class Missing(val count: Long) : SeriesNote
}

fun seriesNote(s: LDirectorySeries): SeriesNote? = when {
    s.newBooks > 0 -> SeriesNote.New(s.newBooks)
    s.coming > 0 -> SeriesNote.Coming(s.nextRelease)
    s.missing > 0 -> SeriesNote.Missing(s.missing)
    else -> null
}

/** What the series list can show, and how it can sort, in the web's order (ADR-0150). */
val SERIES_SHOWS = listOf("all", "missing", "new", "coming", "unfinished", "finished", "unmatched")
val SERIES_SORTS = listOf("name", "titles", "missing", "next", "progress", "added")

private val MONTHS = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")

/** A release date of YYYY, YYYY-MM or YYYY-MM-DD in words, the web's way: "2027", "Mar 2027", "5 Mar 2027". */
fun releaseWords(date: String, withYear: Boolean = true): String {
    val parts = date.split("-")
    val y = parts.getOrNull(0).orEmpty()
    val month = parts.getOrNull(1)?.toIntOrNull()?.let { MONTHS.getOrNull(it - 1) } ?: return y
    val tail = if (withYear) " $y" else ""
    val d = parts.getOrNull(2)?.toIntOrNull()
    return if (d != null) "$d $month$tail" else "$month$tail"
}

@Serializable
data class LDirectorySeriesPage(val items: List<LDirectorySeries>, val total: Long, val page: Long, val size: Long)

@Serializable
data class LDirectoryField(
    val field: String,
    val value: JsonElement = JsonNull,
    val provider: String? = null,
    val providerUrl: String? = null,
    /** user is a saved edit, guessed is worked out from the name, none has no value. */
    val source: String = "none",
    /** A saved, deliberate clear. */
    val cleared: Boolean = false,
    val locked: Boolean = false,
)

@Serializable
data class LAuthorPhoto(
    val version: String? = null,
    val provider: String? = null,
    val providerUrl: String? = null,
    /** upload, url, provider or none. */
    val source: String = "none",
    val locked: Boolean = false,
)

@Serializable
data class LProviderMatch(val name: String, val provider: String, val url: String)

@Serializable
data class LDirectoryDetails(
    val name: String,
    val fields: List<LDirectoryField> = emptyList(),
    val photo: LAuthorPhoto? = null,
    val match: LProviderMatch? = null,
    /** Covers every field and the photo; an edit made against an older one is refused (ADR-0105). */
    val revision: String = "0",
) {
    /** The saved text of [field], or null when there is none. */
    fun text(field: String): String? = fields.firstOrNull { it.field == field }?.value?.let { v ->
        when (v) {
            is JsonNull -> null
            is JsonPrimitive -> v.content
            is JsonArray -> v.filterIsInstance<JsonPrimitive>().joinToString(", ") { it.content }
            else -> null
        }
    }?.takeIf { it.isNotBlank() }

    /** The provider a saved value came from, for the credit ADR-0106 requires; null when a person wrote it. */
    fun providerOf(field: String): String? = fields.firstOrNull { it.field == field && text(field) != null }?.provider
}

/** One change to a shared detail: set, reset, lock or unlock. [value] is only for a set that is not a clear. */
@Serializable
data class LDirectoryChange(
    val field: String,
    val action: String,
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) val clear: Boolean? = null,
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) val value: JsonElement? = null,
)

@Serializable
data class LDirectorySave(val operationId: String, val baseRevision: String, val changes: List<LDirectoryChange>)

@Serializable
data class LPhotoFromUrl(val operationId: String, val baseRevision: String, val url: String)

/** One author a provider offers for review (ADR-0102). Nothing is saved until [LDirectoryApply]. */
@Serializable
data class LAuthorCandidate(
    val id: String,
    val name: String,
    /** A short line to tell people of the same name apart. */
    val detail: String = "",
    val url: String = "",
    val biography: String = "",
    val hasPhoto: Boolean = false,
)

/** What one provider returned: ok, no_match, unavailable or unconfigured. */
@Serializable
data class LProviderAuthors(val provider: String, val status: String = "ok", val candidates: List<LAuthorCandidate> = emptyList())

/** [enabled] is false when no library of the author turns on a provider with author data; then nothing was asked. */
@Serializable
data class LAuthorLookupResults(val enabled: Boolean = false, val results: List<LProviderAuthors> = emptyList())

@Serializable
data class LDirectoryLookup(
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) val fresh: Boolean? = null,
)

/** Saves the chosen values of one candidate under the details' revision; the server reads the record again. */
@Serializable
data class LDirectoryApply(
    val operationId: String,
    val baseRevision: String,
    val provider: String,
    val candidateId: String,
    val fields: List<String>,
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) val photo: Boolean? = null,
)

/** The details an administrator can edit for an author or a series, in the order the editor shows them. */
fun directoryFields(series: Boolean): List<String> =
    if (series) listOf("description", "book_count", "status") else listOf("last_name", "introduction", "biography")

/** The longest text each field takes; [bookCount] is a number. */
fun directoryFieldLimit(field: String): Int = when (field) {
    "last_name" -> 200
    "introduction" -> 500
    else -> 8000
}

/** A set of [field] to what was typed, or null while it is not a value the server would take. */
fun directorySet(field: String, typed: String): LDirectoryChange? {
    val text = typed.trim()
    val value: JsonElement = when (field) {
        "book_count" -> text.toIntOrNull()?.takeIf { it in 1..10_000 }?.let { JsonPrimitive(it) } ?: return null
        "status" -> text.takeIf { it == "ongoing" || it == "complete" }?.let { JsonPrimitive(it) } ?: return null
        else -> text.takeIf { it.isNotEmpty() && it.length <= directoryFieldLimit(field) }?.let { JsonPrimitive(it) } ?: return null
    }
    return LDirectoryChange(field, "set", clear = false, value = value)
}

@Serializable
data class LMissingBook(
    val number: Long,
    val title: String,
    val authors: List<String> = emptyList(),
    val released: String = "",
    val url: String = "",
    val coverVersion: String? = null,
    /** missing, new (out within 60 days) or coming (not out yet), ADR-0150. Older servers send none. */
    val state: String = "missing",
)

@Serializable
data class LMissingBooks(
    val items: List<LMissingBook> = emptyList(),
    val match: LProviderMatch? = null,
    /** When the online list was last read (ADR-0150); empty from an older server. */
    val checkedAt: String = "",
)

/** A matched series in numbers: books owned, books out (owned or not), and how many are new and coming (ADR-0150). */
data class SeriesSummary(val have: Int, val out: Int, val fresh: Int, val coming: Int)

fun seriesSummary(have: Int, missing: LMissingBooks): SeriesSummary = SeriesSummary(
    have = have,
    out = have + missing.items.count { it.state != "coming" },
    fresh = missing.items.count { it.state == "new" },
    coming = missing.items.count { it.state == "coming" },
)

@Serializable
data class LContinueTarget(val titleId: String? = null, val title: String? = null, val medium: String? = null, val state: String? = null)

@Serializable
data class LShelfData(
    val name: String,
    /** manual or smart. */
    val kind: String,
    /** private or shared. */
    val visibility: String,
    /** A smart shelf's rules. Renaming passes them through unchanged; the rule editor replaces them (ADR-0107). */
    val filter: JsonElement? = null,
)

@Serializable
data class LShelf(
    val id: String,
    val revision: String,
    val data: LShelfData? = null,
    val deleted: Boolean = false,
    val canEdit: Boolean = false,
    val visibleTitleCount: Long = 0,
) {
    val manualAndEditable: Boolean get() = !deleted && canEdit && data?.kind == "manual"
}

/** A library the account can see, for a library rule. */
@Serializable
data class LLibraryName(val id: String, val name: String)

@Serializable
data class LLibraryNames(val items: List<LLibraryName> = emptyList())

/** A new order for a manual shelf: every title the owner can see, in the order wanted (ADR-0066). */
@Serializable
data class LShelfOrder(val operationId: String, val baseRevision: String, val visibleTitleIds: List<String>, val capturedAt: String)

@Serializable
data class LShelves(val items: List<LShelf>, val total: Long, val page: Long, val size: Long)

@Serializable
data class LShelfWrite(val operationId: String, val baseRevision: String, val data: LShelfData, val capturedAt: String)

/** A revision-checked change with no other content: delete a shelf, or add or remove one title. */
@Serializable
data class LRevisionedChange(val operationId: String, val baseRevision: String, val capturedAt: String)

@Serializable
data class LTitlePersonalData(
    val ratingHalves: Int? = null,
    val review: String = "",
    val startedAt: String? = null,
    val finishedAt: String? = null,
    /**
     * The reading status the reader picked (ADR-0163), absent when none is. Left out of a write unless it is being
     * changed, because sending it picks it again now; "automatic" clears the pick (ADR-0184).
     */
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) val readingStatus: String? = null,
)

@Serializable
data class LTitlePersonal(
    val titleId: String,
    val revision: String,
    val data: LTitlePersonalData,
    /** The dates worked out from the reader's reading, shown when they have set none of their own. */
    val derivedStartedAt: String? = null,
    val derivedFinishedAt: String? = null,
    /** The status shelves and filters see: the pick, or the one worked out from reading (ADR-0163). */
    val readingStatus: String = "unread",
) {
    /** True while the shown status is the reader's own pick rather than one worked out from their reading. */
    val statusPicked: Boolean get() = data.readingStatus.let { it != null && it != "automatic" && it == readingStatus }
    val startedAt: String? get() = data.startedAt ?: derivedStartedAt
    val finishedAt: String? get() = data.finishedAt ?: derivedFinishedAt
}

@Serializable
data class LTitlePersonalWrite(val operationId: String, val baseRevision: String, val data: LTitlePersonalData, val capturedAt: String)

@Serializable
data class LActivityDay(
    val date: String,
    val readingSeconds: Long = 0,
    val listeningSeconds: Long = 0,
    val readingSessions: Long = 0,
    val listeningSessions: Long = 0,
    val readingDay: Boolean = false,
) {
    val seconds: Long get() = readingSeconds + listeningSeconds
}

/** [activeSeconds] and [books] count ebook reading only; listening is reported beside them (ADR-0109). */
@Serializable
data class LReadingStats(
    val from: String,
    val to: String,
    val activeSeconds: Long,
    val books: Long,
    val sessions: Long,
    val listeningSeconds: Long = 0,
    val listeningSessions: Long = 0,
    val listenedBooks: Long = 0,
    val readingDays: Long = 0,
    val currentStreak: Long = 0,
    val longestStreak: Long = 0,
    val readingDaySeconds: Long = 300,
    val activity: List<LActivityDay> = emptyList(),
)

// ---- reading goals (ADR-0124) ------------------------------------------------------------------------------------

/** The account's goal for a year in books, and how many it has finished; [books] is null when no goal is set. */
@Serializable
data class LReadingGoal(
    val year: Int,
    val timeZone: String,
    val books: Int? = null,
    val completed: Int = 0,
    val revision: String = "0",
)

/** Sets, changes or, with no [books], removes a year's goal, from the revision the person saw. */
@Serializable
data class LReadingGoalWrite(val operationId: String, val baseRevision: String, val capturedAt: String, val books: Int?)

/** The goals the server takes. */
const val MAX_GOAL_BOOKS = 10_000

/** The goal typed into the box, or null while it is not one the server takes. */
fun typedGoal(text: String): Int? = text.trim().toIntOrNull()?.takeIf { it in 1..MAX_GOAL_BOOKS }

// ---- notes across books (ADR-0099) -------------------------------------------------------------------------------

/** One of the account's highlights, notes or bookmarks, with the book it belongs to. */
@Serializable
data class LNoteItem(
    val annotation: LAnnotation,
    val createdAt: String,
    val titleId: String,
    val title: String,
    val authors: List<String> = emptyList(),
    val editionLabel: String = "",
    val format: String = "",
)

@Serializable
data class LNotes(val items: List<LNoteItem>, val total: Long, val page: Long, val size: Long)

// ---- library search ----------------------------------------------------------------------------------------------

/** The title list's sorting and filters. Every set filter must match, as must the nested AND/OR rules (ADR-0085). */
@Serializable
data class TitleQuery(
    val q: String = "",
    /** One library, or null for every library the account can see. */
    val libraryId: String? = null,
    val mediaKind: String? = null,
    val status: String? = null,
    val rated: String? = null,
    val format: String = "",
    val author: String = "",
    val series: String = "",
    val publisher: String = "",
    val language: String = "",
    val sort: String = "title",
    val descending: Boolean = false,
    /** The AND/OR rules as the server takes them, in JSON; null without any. */
    val rules: String? = null,
) {
    /** The rules as the editor's working copy. */
    fun ruleTree(): FilterGroup =
        rules?.let { runCatching { fromWire(LitaraJson.parseToJsonElement(it)) }.getOrNull() } ?: emptyFilter()

    /** How many filters are on, not counting the search text or the sort. */
    val filterCount: Int get() = listOf(mediaKind, status, rated).count { it != null } +
        listOf(format, author, series, publisher, language).count { it.isNotBlank() } +
        (if (rules == null) 0 else countRules(ruleTree()))

    fun cleared() = TitleQuery(q = q, libraryId = libraryId, sort = sort, descending = descending)

    /**
     * The single filters and the rules as one tree, matching what `GET /titles` does with the single filters. They join
     * the rules' own outer group when that is an "all of" group, so no level of nesting is used up.
     */
    fun searchFilter(): JsonObject? {
        fun rule(field: String, operator: String, value: String? = null) = buildJsonObject {
            put("type", "rule")
            put("field", field)
            put("operator", operator)
            if (value != null) put("value", value)
        }
        val single = buildList {
            fun add(field: String, operator: String, value: String?) {
                val v = value?.trim()
                if (!v.isNullOrEmpty()) add(rule(field, operator, v))
            }
            add("author", "contains", author)
            add("series", "contains", series)
            add("publisher", "contains", publisher)
            add("language", "is", language)
            add("format", "is", format)
            add("status", "is", status)
            add("library", "is", libraryId)
            if (rated != null) add(rule("rating", if (rated == "rated") "not_empty" else "is_empty"))
        }
        val own = toWire(ruleTree())
        if (single.isEmpty()) return own
        val ownRules: List<JsonElement> = when {
            own == null -> emptyList()
            (own["join"] as? JsonPrimitive)?.content == "AND" -> (own["rules"] as JsonArray).toList()
            else -> listOf(own)
        }
        return buildJsonObject {
            put("type", "group")
            put("join", "AND")
            putJsonArray("rules") { (single + ownRules).forEach { add(it) } }
        }
    }

    /** True when the single filters and the rules together pass the server's limits on rules and nesting. */
    fun withinFilterLimits(): Boolean {
        if (rules == null) return true
        val tree = fromWire(searchFilter()) ?: return false
        return countRules(tree) <= MAX_FILTER_RULES && filterDepth(tree) <= MAX_FILTER_DEPTH
    }

    /** The body of `POST /titles/search`, which a list with AND/OR rules uses. */
    fun toSearchBody(page: Int, size: Int): JsonObject = buildJsonObject {
        searchFilter()?.let { put("filter", it) }
        q.take(200).trim().takeIf { it.isNotEmpty() }?.let { put("q", it) }
        mediaKind?.let { put("mediaKind", it) }
        put("sort", sort)
        put("order", if (descending) "desc" else "asc")
        put("page", page)
        put("size", size)
    }

    /** The query string of `GET /titles`. */
    fun toQueryString(page: Int, size: Int): String = buildString {
        append("page=$page&size=$size&sort=$sort&order=").append(if (descending) "desc" else "asc")
        fun add(name: String, value: String?) {
            val v = value?.trim()
            if (!v.isNullOrEmpty()) append('&').append(name).append('=').append(urlEncode(v))
        }
        add("q", q.take(200))
        add("libraryId", libraryId)
        add("mediaKind", mediaKind)
        add("status", status)
        add("rated", rated)
        add("format", format)
        add("author", author)
        add("series", series)
        add("publisher", publisher)
        add("language", language)
    }

    companion object {
        val SORTS = listOf("title", "author", "series", "added", "published", "rating", "status", "publisher", "language", "pages", "series_index", "editions")
    }
}

internal fun urlEncode(s: String): String = java.net.URLEncoder.encode(s, "UTF-8").replace("+", "%20")

// ---- author and series pages (ADR-0100) ---------------------------------------------------------------------------

/**
 * The name an author page is headed with. The server answers details under the name the author is listed by, so a
 * merged name or another spelling (ADR-0144) shows as the listed author, as on the web.
 */
fun listedAuthorName(requested: String, details: LDirectoryDetails?, titles: List<LTitleRow>): String =
    details?.name?.takeIf { it.isNotBlank() }
        ?: titles.flatMap { it.authors }.firstOrNull { it.equals(requested, ignoreCase = true) }
        ?: requested

/** In series order: numbered books by number, then unnumbered ones by title. */
val SERIES_ORDER: Comparator<LTitleRow> = compareBy<LTitleRow> { it.seriesIndex ?: Double.MAX_VALUE }.thenBy(String.CASE_INSENSITIVE_ORDER) { it.title }

/** One block of an author page: a series, or the books in none when [series] is null. */
data class SeriesGroup(val series: String?, val titles: List<LTitleRow>)

/** An author's books grouped by series (series by name), each in series order, then the books in no series by title. */
fun groupBySeries(rows: List<LTitleRow>): List<SeriesGroup> {
    val grouped = rows.filter { !it.series.firstOrNull().isNullOrBlank() }
        .groupBy { it.series.first().trim().lowercase() }
        .values
        .map { SeriesGroup(it.first().series.first().trim(), it.sortedWith(SERIES_ORDER)) }
        .sortedBy { it.series!!.lowercase() }
    val loose = rows.filter { it.series.firstOrNull().isNullOrBlank() }.sortedBy { it.title.lowercase() }
    return if (loose.isEmpty()) grouped else grouped + SeriesGroup(null, loose)
}

/** Whole numbers between the first and last book of a series that no book has (ADR-0100). */
fun missingNumbers(indexes: List<Double?>): List<Long> {
    val present = indexes.filterNotNull()
    if (present.isEmpty()) return emptyList()
    val whole = present.map { floor(it).toLong() }.toSet()
    val lo = floor(present.min()).toLong()
    val hi = floor(present.max()).toLong()
    if (hi - lo > MAX_SERIES_SPAN) return emptyList() // a wild number such as a year would list thousands
    return (lo..hi).filter { it !in whole }
}

private const val MAX_SERIES_SPAN = 500L

sealed interface SeriesPlace {
    data class Book(val row: LTitleRow) : SeriesPlace
    data class Gap(val number: Long) : SeriesPlace
    data class Missing(val member: LMissingBook) : SeriesPlace
}

/**
 * A series page's reading order, with each absent book in its place. Once the series is matched to a provider, the
 * provider's list says what is missing (ADR-0103); otherwise the gaps between owned numbers do.
 */
fun readingOrder(rows: List<LTitleRow>, missing: LMissingBooks?): List<SeriesPlace> {
    val ordered = rows.sortedWith(SERIES_ORDER)
    val absent: ArrayDeque<Pair<Long, SeriesPlace>> = ArrayDeque(
        if (missing?.match != null) missing.items.sortedBy { it.number }.map { it.number to SeriesPlace.Missing(it) }
        else missingNumbers(ordered.map { it.seriesIndex }).map { it to SeriesPlace.Gap(it) },
    )
    val out = ArrayList<SeriesPlace>()
    for (row in ordered) {
        while (absent.isNotEmpty() && (row.seriesIndex == null || absent.first().first < row.seriesIndex)) out += absent.removeFirst().second
        out += SeriesPlace.Book(row)
    }
    absent.forEach { out += it.second }
    return out
}

/** "#2" or "#2.5". */
fun bookNumber(n: Double): String = "#" + if (n == floor(n)) n.toLong().toString() else n.toString()

// ---- stats (ADR-0098, ADR-0109) -----------------------------------------------------------------------------------

/** One square of the activity grid. [level] is 0 for a quiet day and 1 to 4 by combined time, in the web's steps. */
data class HeatDay(val date: LocalDate, val day: LActivityDay?, val level: Int)

fun heatLevel(seconds: Long, readingDaySeconds: Long = 300): Int = when {
    seconds <= 0 -> 0
    seconds < readingDaySeconds -> 1
    seconds < 30 * 60 -> 2
    seconds < 60 * 60 -> 3
    else -> 4
}

/** Weeks of seven days starting Monday, covering [from] to [to]; days outside the range are null. */
fun heatWeeks(from: LocalDate, to: LocalDate, activity: List<LActivityDay>, readingDaySeconds: Long = 300): List<List<HeatDay?>> {
    if (to.isBefore(from)) return emptyList()
    val byDate = activity.associateBy { it.date }
    val start = from.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))
    return generateSequence(start) { it.plusWeeks(1) }.takeWhile { !it.isAfter(to) }.map { monday ->
        (0L..6L).map { offset ->
            val d = monday.plusDays(offset)
            if (d.isBefore(from) || d.isAfter(to)) null
            else byDate[d.toString()].let { HeatDay(d, it, heatLevel(it?.seconds ?: 0, readingDaySeconds)) }
        }
    }.toList()
}

// ---- paging -------------------------------------------------------------------------------------------------------

data class PageResult<T>(val items: List<T>, val total: Long)

data class PagedState<T>(
    val items: List<T> = emptyList(),
    val total: Long = 0,
    val loading: Boolean = false,
    val loaded: Boolean = false,
    val error: Throwable? = null,
) {
    val hasMore: Boolean get() = loaded && items.size < total
}

/**
 * A list read page by page as the person scrolls. [reset] starts over for a new query; an answer that arrives for an
 * older query is thrown away. Not thread-safe: call from one dispatcher (the main one in the app).
 */
class PagedList<T>(private val keyOf: (T) -> Any, private val onChange: (PagedState<T>) -> Unit) {
    var state = PagedState<T>()
        private set
    private var generation = 0
    private var nextPage = 0
    private var fetch: (suspend (page: Int) -> PageResult<T>)? = null
    private var refreshFailed = false

    private fun set(s: PagedState<T>) { state = s; onChange(s) }

    suspend fun reset(fetch: suspend (page: Int) -> PageResult<T>) {
        this.fetch = fetch
        generation++
        nextPage = 0
        refreshFailed = false
        set(PagedState())
        load()
    }

    /**
     * Reads the pages already shown again and swaps them in together. The old rows stay up meanwhile, so a screen the
     * person comes back to keeps its place. Before anything has been shown this is the same as [reset].
     */
    suspend fun refresh(fetch: suspend (page: Int) -> PageResult<T>) {
        if (!state.loaded) return reset(fetch)
        this.fetch = fetch
        rereadShown()
    }

    /** Loads the next page, or retries what failed. Does nothing while a page is on its way or at the end. */
    suspend fun loadMore() {
        if (state.loading) return
        if (refreshFailed) return rereadShown()
        if (state.loaded && !state.hasMore) return
        load()
    }

    /** Reads every remaining page, waiting while another request for a page is under way. Stops on an error. */
    suspend fun loadAll() {
        while (state.error == null && (state.loading || state.hasMore)) {
            if (state.loading) kotlinx.coroutines.delay(50) else loadMore()
        }
    }

    private suspend fun rereadShown() {
        val f = fetch ?: return
        val mine = ++generation
        refreshFailed = false
        set(state.copy(loading = true, error = null))
        try {
            val pages = maxOf(nextPage, 1)
            var all = emptyList<T>()
            var total = 0L
            var read = 0
            while (read < pages) {
                val r = f(read)
                if (mine != generation) return
                read++
                all = (all + r.items).distinctBy(keyOf)
                total = if (r.items.isEmpty()) all.size.toLong() else r.total
                if (r.items.isEmpty() || all.size >= total) break
            }
            nextPage = read
            set(PagedState(all, total, loaded = true))
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine != generation) return
            refreshFailed = true
            set(state.copy(loading = false, error = e))
        }
    }

    private suspend fun load() {
        val f = fetch ?: return
        val mine = generation
        set(state.copy(loading = true, error = null))
        try {
            val r = f(nextPage)
            if (mine != generation) return
            nextPage++
            // A title can move between pages while the list is read; showing it twice would repeat its list key.
            val all = (state.items + r.items).distinctBy(keyOf)
            // An empty page ends the list even if the total still says there is more.
            set(PagedState(all, if (r.items.isEmpty()) all.size.toLong() else r.total, loaded = true))
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine == generation) set(state.copy(loading = false, error = e))
        }
    }
}
