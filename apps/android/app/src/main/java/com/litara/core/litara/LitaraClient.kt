package com.litara.core.litara

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.add
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.util.UUID

/** Credentials as stored on the device (protected storage in the app; in memory in tests). */
data class StoredCredentials(val accessToken: String, val refreshToken: String)

/**
 * Protected credential storage. [pendingRefreshId] is the request ID of an exchange whose outcome is
 * unknown (ADR-0033): after an ambiguous failure the SAME ID is retried so a lost response is
 * recoverable inside the server's 60-second window instead of causing a second rotation.
 */
interface CredentialStore {
    fun load(): StoredCredentials?
    fun save(credentials: StoredCredentials)
    fun clear()
    var pendingRefreshId: String?
}

class InMemoryCredentialStore : CredentialStore {
    @Volatile private var creds: StoredCredentials? = null
    @Volatile override var pendingRefreshId: String? = null
    override fun load() = creds
    override fun save(credentials: StoredCredentials) { creds = credentials }
    override fun clear() { creds = null; pendingRefreshId = null }
}

/** A non-success HTTP answer. Branch on [problem].code / [status]; [Problem.detail] is display text only. */
class LitaraHttpException(val status: Int, val problem: Problem) : Exception("HTTP $status ${problem.code}")

/** The server ended this device session (revoked, reused, expired, retry window gone). Credentials were cleared. */
class SessionEndedException(val code: String) : Exception("session ended: $code")

/** A failure that says nothing about authorization (network, 5xx, throttling): the scope is kept and the call may be retried. */
class TransientException(cause: Throwable?, message: String) : Exception(message, cause)

/**
 * Litara API client: bearer on every request, single-flight refresh with a persisted request ID,
 * refresh-then-retry for an expired access token (including ranged media), and typed errors.
 * It never follows redirects to another host and never falls back from TLS to HTTP.
 */
class LitaraClient(
    baseUrl: String,
    private val http: OkHttpClient,
    private val creds: CredentialStore,
) {
    private val base = baseUrl.trimEnd('/')
    private val refreshMutex = Mutex()
    private val jsonType = "application/json".toMediaType()

    /** Number of refresh exchanges attempted (for tests and diagnostics). */
    @Volatile var refreshAttempts = 0
        private set

    private val origin: String = baseUrl.toHttpUrl().let { u ->
        val port = if (u.port == okhttp3.HttpUrl.defaultPort(u.scheme)) "" else ":${u.port}"
        "${u.scheme}://${u.host}$port"
    }

    /** An API-relative path (for example `/recordings`) under the configured API base. */
    fun url(path: String) = base + path

    /**
     * A server-relative path returned by the API (contentPath, artwork paths) already includes the
     * mount prefix and /api/v1, so it is resolved against the origin. It is never an absolute URL:
     * credentials are never sent to a different host.
     */
    fun serverUrl(path: String): String {
        require(path.startsWith("/")) { "server paths must be relative" }
        return origin + path
    }

    // ---- unauthenticated ----------------------------------------------------

    suspend fun discover(): Discovery = getJson("/discovery", authenticated = false)

    suspend fun login(username: String, password: String, deviceName: String): TokenPair {
        val tp: TokenPair = postJson("/auth/native/login", LitaraJson.encodeToString(LLogin(username, password, deviceName)), authenticated = false)
        creds.save(StoredCredentials(tp.accessToken, tp.refreshToken))
        return tp
    }

    /** Native logout revokes this device session; local credentials are cleared either way. */
    suspend fun logout() {
        try {
            execute(Request.Builder().url(url("/auth/native/logout")).post("".toRequestBody(jsonType))).use { }
        } finally {
            creds.clear()
        }
    }

    // ---- authenticated -------------------------------------------------------

    suspend fun listRecordings(page: Int = 0, size: Int = 50, q: String? = null, completion: String = "any", sort: String = "title"): LRecordings {
        val qs = buildString {
            append("?page=$page&size=$size&completion=$completion&sort=$sort")
            if (q != null) append("&q=").append(java.net.URLEncoder.encode(q, "UTF-8"))
        }
        return getJson("/recordings$qs")
    }

    /**
     * The whole authorized catalog. The server may cap the page size, so this follows the EFFECTIVE size and
     * total it reports instead of assuming one page is everything.
     */
    suspend fun listAllRecordings(pageSize: Int = 200, maxPages: Int = 500): LRecordings {
        val all = ArrayList<LRecordingSummary>()
        var page = 0
        var total = 0L
        var effective = pageSize.toLong()
        while (page < maxPages) {
            val r = listRecordings(page = page, size = pageSize)
            all += r.items
            total = r.total
            if (r.size > 0) effective = r.size
            if (r.items.isEmpty() || all.size >= total) break
            page++
        }
        return LRecordings(all, total, 0, effective)
    }

    suspend fun snapshot(recordingId: String): LRecording = getJson("/recordings/$recordingId")
    suspend fun position(recordingId: String): LPositionState = getJson("/recordings/$recordingId/position")
    suspend fun completion(recordingId: String): LCompletion = getJson("/recordings/$recordingId/completion")

    suspend fun writePosition(recordingId: String, w: LPositionWrite): LPositionState =
        sendJson("PUT", "/recordings/$recordingId/position", LitaraJson.encodeToString(w))

    suspend fun resolveConflict(recordingId: String, conflictId: String, r: LResolveConflict): LPositionState =
        postJson("/recordings/$recordingId/conflicts/$conflictId/resolve", LitaraJson.encodeToString(r))

    suspend fun resolveCompletionConflict(recordingId: String, conflictId: String, r: LResolveCompletion): LCompletion =
        postJson("/recordings/$recordingId/completion-conflicts/$conflictId/resolve", LitaraJson.encodeToString(r))

    suspend fun writeCompletion(recordingId: String, w: LCompletionWrite): LCompletion =
        sendJson("PUT", "/recordings/$recordingId/completion", LitaraJson.encodeToString(w))

    // ---- ebooks and comics (T005 editions) -----------------------------------------

    suspend fun listTitles(page: Int = 0, size: Int = 50, q: String? = null, mediaKind: String? = null): LTitles {
        val qs = buildString {
            append("?page=$page&size=$size")
            if (q != null) append("&q=").append(java.net.URLEncoder.encode(q, "UTF-8"))
            if (mediaKind != null) append("&mediaKind=").append(java.net.URLEncoder.encode(mediaKind, "UTF-8"))
        }
        return getJson("/titles$qs")
    }

    /** Every title the account may see (display titles and authors for editions), following the effective page size and total. */
    suspend fun listAllTitles(pageSize: Int = 200, maxPages: Int = 500): List<LTitleSummary> {
        val all = ArrayList<LTitleSummary>()
        var page = 0
        while (page < maxPages) {
            val r = listTitles(page = page, size = pageSize)
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun listEditions(page: Int = 0, size: Int = 50, titleId: String? = null): LEditions {
        val qs = buildString {
            append("?page=$page&size=$size")
            if (titleId != null) append("&titleId=").append(java.net.URLEncoder.encode(titleId, "UTF-8"))
        }
        return getJson("/editions$qs")
    }

    /** Every edition the account may see, following the server's effective page size and total. */
    suspend fun listAllEditions(titleId: String? = null, pageSize: Int = 200, maxPages: Int = 500): List<LEdition> {
        val all = ArrayList<LEdition>()
        var page = 0
        while (page < maxPages) {
            val r = listEditions(page = page, size = pageSize, titleId = titleId)
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun edition(editionId: String): LEdition = getJson("/editions/$editionId")
    suspend fun readerSnapshot(editionId: String): LReaderSnapshot = getJson("/editions/$editionId/reader")
    suspend fun editionPosition(editionId: String): LEditionPositionState = getJson("/editions/$editionId/position")
    suspend fun editionCompletion(editionId: String): LCompletion = getJson("/editions/$editionId/completion")

    suspend fun writeEditionPosition(editionId: String, w: LEditionPositionWrite): LEditionPositionState =
        sendJson("PUT", "/editions/$editionId/position", LitaraJson.encodeToString(w))

    suspend fun writeEditionCompletion(editionId: String, w: LEditionCompletionWrite): LCompletion =
        sendJson("PUT", "/editions/$editionId/completion", LitaraJson.encodeToString(w))

    /** Sends one reading or listening session; the server keeps the longest version it has seen (ADR-0109). */
    suspend fun putSession(e: SessionEntry) {
        val (path, body) = when (e.kind) {
            SessionKind.READ -> "/editions/${e.targetId}/reading-sessions/${e.sessionId}" to
                LitaraJson.encodeToString(LReadingSessionWrite(e.iso(e.startedAtMs), e.iso(e.endedAtMs), e.seconds, e.startFraction, e.endFraction))
            SessionKind.LISTEN -> "/recordings/${e.targetId}/listening-sessions/${e.sessionId}" to
                LitaraJson.encodeToString(LListeningSessionWrite(e.iso(e.startedAtMs), e.iso(e.endedAtMs), e.seconds, e.startFraction, e.endFraction))
        }
        call(Request.Builder().url(url(path)).put(body.toRequestBody(jsonType)), authenticated = true) // answers with no body
    }

    /** Every audiobook bookmark of the recording INCLUDING tombstones (ADR-0110). */
    suspend fun listAllBookmarks(recordingId: String, pageSize: Int = 200, maxPages: Int = 100): List<LAudioBookmark> {
        val all = ArrayList<LAudioBookmark>()
        var page = 0
        while (page < maxPages) {
            val r: LAudioBookmarks = getJson("/recordings/$recordingId/bookmarks?page=$page&size=$pageSize&includeDeleted=true")
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun putBookmark(recordingId: String, bookmarkId: String, w: LAudioBookmarkWrite): LAudioBookmark =
        sendJson("PUT", "/recordings/$recordingId/bookmarks/$bookmarkId", LitaraJson.encodeToString(w))

    suspend fun deleteBookmark(recordingId: String, bookmarkId: String, d: LAnnotationDelete): LAudioBookmark =
        sendJson("DELETE", "/recordings/$recordingId/bookmarks/$bookmarkId", LitaraJson.encodeToString(d))

    suspend fun bookmark(recordingId: String, bookmarkId: String): LAudioBookmark = getJson("/recordings/$recordingId/bookmarks/$bookmarkId")

    suspend fun bookmarkConflicts(recordingId: String): List<LAudioBookmarkConflict> =
        getJson<LAudioBookmarkConflicts>("/recordings/$recordingId/bookmark-conflicts").items.orEmpty()

    /** Settles a kept bookmark change; the server answers with no body. */
    suspend fun resolveBookmarkConflict(recordingId: String, conflictId: String, r: LAudioBookmarkResolve) {
        call(Request.Builder().url(url("/recordings/$recordingId/bookmark-conflicts/$conflictId/resolve"))
            .post(LitaraJson.encodeToString(r).toRequestBody(jsonType)), authenticated = true)
    }

    /** The current extraction state of a comic file version; read-only and never starts a job. */
    suspend fun comicManifest(fileId: String, contentVersion: String): LPageManifest =
        getJson("/files/$fileId/versions/$contentVersion/pages")

    /** Asks the server to extract the pages (idempotent per file version); returns the manifest state. */
    suspend fun prepareComicPages(fileId: String, contentVersion: String, r: LExtraction): LPageManifest =
        postJson("/files/$fileId/versions/$contentVersion/pages", LitaraJson.encodeToString(r))

    /** Every annotation of the edition INCLUDING tombstones, following the effective page size and total. */
    suspend fun listAllAnnotations(editionId: String, pageSize: Int = 200, maxPages: Int = 500): List<LAnnotation> {
        val all = ArrayList<LAnnotation>()
        var page = 0
        while (page < maxPages) {
            val r: LAnnotations = getJson("/editions/$editionId/annotations?page=$page&size=$pageSize&includeDeleted=true")
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun putAnnotation(editionId: String, annotationId: String, w: LAnnotationWrite): LAnnotation =
        sendJson("PUT", "/editions/$editionId/annotations/$annotationId", LitaraJson.encodeToString(w))

    suspend fun deleteAnnotation(editionId: String, annotationId: String, d: LAnnotationDelete): LAnnotation =
        sendJson("DELETE", "/editions/$editionId/annotations/$annotationId", LitaraJson.encodeToString(d))

    suspend fun listPersonalConflicts(page: Int = 0, size: Int = 50, resourceId: String? = null, includeResolved: Boolean = false): LPersonalConflicts {
        val qs = buildString {
            append("?page=$page&size=$size&includeResolved=$includeResolved")
            if (resourceId != null) append("&resourceId=").append(java.net.URLEncoder.encode(resourceId, "UTF-8"))
        }
        return getJson("/personal-conflicts$qs")
    }

    /** Every unresolved conflict of the signed-in account, following the effective page size and total. */
    suspend fun listAllPersonalConflicts(pageSize: Int = 200, maxPages: Int = 500): List<LPersonalConflict> {
        val all = ArrayList<LPersonalConflict>()
        var page = 0
        while (page < maxPages) {
            val r = listPersonalConflicts(page = page, size = pageSize)
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun resolvePersonalConflict(conflictId: String, r: LResolve): LResolved =
        postJson("/personal-conflicts/$conflictId/resolve", LitaraJson.encodeToString(r))

    // ---- browsing: library table, directories, shelves, ratings and stats ------------------------

    /** One page of the sortable, filterable title list. */
    suspend fun titleRows(query: TitleQuery, page: Int, size: Int = 50): LTitleRows =
        if (query.rules == null) getJson("/titles?" + query.toQueryString(page, size))
        else postJson("/titles/search", query.toSearchBody(page, size).toString())

    suspend fun libraryNames(): List<LLibraryName> = getJson<LLibraryNames>("/libraries?size=200").items

    /** One page of the account's highlights, notes and bookmarks from every book, newest change first. */
    suspend fun notes(page: Int, size: Int = 50, q: String? = null, kind: String? = null, titleId: String? = null): LNotes =
        getJson("/annotations?page=$page&size=$size" + optional("q", q?.take(200)?.ifBlank { null }) + optional("kind", kind) +
            optional("titleId", titleId))

    /** The books that have highlights, notes or bookmarks, for the Notes tab's book filter. */
    suspend fun annotatedTitles(): List<LAnnotatedTitle> = getJson<LAnnotatedTitles>("/annotations/titles").items.orEmpty()

    /**
     * Every title by an author or in a series, using the title search's "is" rule so these pages agree with the web's
     * (ADR-0100). Capped at [maxPages] pages of [pageSize].
     */
    suspend fun titlesBy(field: String, name: String, pageSize: Int = 200, maxPages: Int = 5): List<LTitleRow> {
        val all = ArrayList<LTitleRow>()
        var page = 0
        while (page < maxPages) {
            val body = buildJsonObject {
                putJsonObject("filter") {
                    put("type", "rule")
                    put("field", field)
                    put("operator", "is")
                    putJsonArray("value") { add(name) }
                }
                put("sort", if (field == "series") "series_index" else "title")
                put("order", "asc")
                put("page", page)
                put("size", pageSize)
            }
            val r: LTitleRows = postJson("/titles/search", body.toString())
            all += r.items
            if (r.items.isEmpty() || all.size >= r.total) break
            page++
        }
        return all
    }

    suspend fun title(titleId: String): LTitleDetail = getJson("/titles/$titleId")

    /** How covers show progress for a title read and heard at once (ADR-0177). */
    /** One ebook's effective details: page count, ISBN and other readers' rating (ADR-0184). */
    suspend fun editionDetails(editionId: String): LEditionDetails = getJson("/editions/$editionId/details")

    /** One audiobook's effective details; an audiobook has no page count or rating (ADR-0184). */
    suspend fun recordingDetails(recordingId: String): LRecordingDetails = getJson("/recordings/$recordingId/details")

    suspend fun progressBarSettings(): LProgressBarSettings = getJson("/progress-bar")

    suspend fun setProgressBar(choice: String): LProgressBarSettings =
        sendJson("PUT", "/progress-bar", LitaraJson.encodeToString(LProgressBarChoice(choice)))

    suspend fun titleRecordings(titleId: String): LRecordingLinks = getJson("/titles/$titleId/recordings?page=0&size=200")

    suspend fun authors(q: String, sort: String, letter: String?, page: Int, size: Int = 50): LDirectoryAuthors =
        getJson("/authors?page=$page&size=$size&sort=$sort" + optional("q", q.take(200)) + optional("letter", letter))

    suspend fun seriesList(q: String, sort: String, page: Int, size: Int = 50, show: String = "all"): LDirectorySeriesPage =
        getJson("/series?page=$page&size=$size&sort=$sort" + optional("q", q.take(200)) + optional("show", show.takeIf { it != "all" }))

    private fun optional(name: String, value: String?) = if (value.isNullOrBlank()) "" else "&$name=" + urlEncode(value.trim())

    /** [kind] is `authors` or `series`. */
    suspend fun directoryDetails(kind: String, name: String): LDirectoryDetails = getJson("/$kind/details?name=" + urlEncode(name))

    /** [kind] is `authors` or `series`. Changing shared details needs an administrator (ADR-0104). */
    suspend fun saveDirectoryDetails(kind: String, name: String, save: LDirectorySave): LDirectoryDetails =
        sendJson("PATCH", "/$kind/details?name=" + urlEncode(name), LitaraJson.encodeToString(save))

    suspend fun putAuthorPhoto(name: String, operationId: String, baseRevision: String, image: ByteArray, mimeType: String): LDirectoryDetails =
        decode(call(Request.Builder()
            .url(url("/authors/photo?name=${urlEncode(name)}&operationId=$operationId&baseRevision=$baseRevision"))
            .put(image.toRequestBody(mimeType.toMediaType())), authenticated = true))

    suspend fun authorPhotoFromUrl(name: String, w: LPhotoFromUrl): LDirectoryDetails =
        sendJson("POST", "/authors/photo/from-url?name=" + urlEncode(name), LitaraJson.encodeToString(w))

    /** Asks the providers enabled for the author's libraries (ADR-0102); administrators only. Saves nothing. */
    suspend fun lookupAuthor(name: String, fresh: Boolean = false): LAuthorLookupResults =
        postJson("/authors/lookup?name=" + urlEncode(name), LitaraJson.encodeToString(LDirectoryLookup(fresh.takeIf { it })))

    /** Saves the chosen values of a looked-up author record; administrators only. */
    suspend fun applyAuthorLookup(name: String, apply: LDirectoryApply): LDirectoryDetails =
        postJson("/authors/lookup/apply?name=" + urlEncode(name), LitaraJson.encodeToString(apply))

    suspend fun missingBooks(series: String): LMissingBooks = getJson("/series/missing?name=" + urlEncode(series))

    /** Reads a matched series' online list again now (ADR-0150); administrators only. */
    suspend fun checkMissingBooks(series: String): LMissingBooks = postJson("/series/missing/check?name=" + urlEncode(series), "")

    /** [by] is `author` or `series`: the unfinished book used most recently, or else the first unread one. */
    suspend fun continueReading(by: String, name: String): LContinueTarget = getJson("/continue-reading?by=$by&name=" + urlEncode(name))

    suspend fun shelves(page: Int, size: Int = 50, scope: String? = null): LShelves =
        getJson("/shelves?page=$page&size=$size" + optional("scope", scope))

    suspend fun shelf(shelfId: String): LShelf = getJson("/shelves/$shelfId")

    suspend fun shelfTitles(shelfId: String, page: Int, size: Int = 50): LTitles = getJson("/shelves/$shelfId/titles?page=$page&size=$size")

    suspend fun orderShelf(shelfId: String, o: LShelfOrder): LShelf = sendJson("PUT", "/shelves/$shelfId/order", LitaraJson.encodeToString(o))

    suspend fun putShelf(shelfId: String, w: LShelfWrite): LShelf = sendJson("PUT", "/shelves/$shelfId", LitaraJson.encodeToString(w))

    suspend fun deleteShelf(shelfId: String, c: LRevisionedChange): LShelf = sendJson("DELETE", "/shelves/$shelfId", LitaraJson.encodeToString(c))

    suspend fun addToShelf(shelfId: String, titleId: String, c: LRevisionedChange): LShelf =
        sendJson("PUT", "/shelves/$shelfId/titles/$titleId", LitaraJson.encodeToString(c))

    suspend fun removeFromShelf(shelfId: String, titleId: String, c: LRevisionedChange): LShelf =
        sendJson("DELETE", "/shelves/$shelfId/titles/$titleId", LitaraJson.encodeToString(c))

    suspend fun titlePersonal(titleId: String): LTitlePersonal = getJson("/titles/$titleId/personal")

    // ---- a title's reading log and paper copies (ADR-0022, ADR-0109, ADR-0116) ----

    suspend fun readingSessions(titleId: String, size: Int = 50): LReadingSessions = getJson("/titles/$titleId/reading-sessions?size=$size")

    suspend fun listeningSessions(titleId: String, size: Int = 50): LListeningSessions = getJson("/titles/$titleId/listening-sessions?size=$size")

    /** Finishes and unfinishes of the title's ebook editions. */
    suspend fun readingHistory(titleId: String, size: Int = 100): LHistory = getJson("/titles/$titleId/reading-history?size=$size")

    /** Finishes and unfinishes of the title's recordings. */
    suspend fun listeningHistory(titleId: String, size: Int = 100): LHistory = getJson("/titles/$titleId/history?size=$size")

    suspend fun paperHistory(titleId: String, size: Int = 100): LHistory = getJson("/titles/$titleId/paper-history?size=$size")

    suspend fun physicalCopies(titleId: String): LPhysicalCopies = getJson("/titles/$titleId/physical-copies?size=100")

    suspend fun paperReading(copyId: String): LPaperReading = getJson("/physical-copies/$copyId/reading")

    suspend fun putPaperReading(copyId: String, w: LPaperReadingWrite): LPaperReading =
        sendJson("PUT", "/physical-copies/$copyId/reading", LitaraJson.encodeToString(w))

    suspend fun putTitlePersonal(titleId: String, w: LTitlePersonalWrite): LTitlePersonal =
        sendJson("PUT", "/titles/$titleId/personal", LitaraJson.encodeToString(w))

    suspend fun readingGoal(year: Int, timeZone: String): LReadingGoal =
        getJson("/reading-goals/$year?timeZone=" + urlEncode(timeZone))

    suspend fun putReadingGoal(year: Int, timeZone: String, w: LReadingGoalWrite): LReadingGoal =
        sendJson("PUT", "/reading-goals/$year?timeZone=" + urlEncode(timeZone), LitaraJson.encodeToString(w))

    suspend fun readingStats(from: String, to: String, timeZone: String): LReadingStats =
        getJson("/stats/reading?from=$from&to=$to&timeZone=" + urlEncode(timeZone))

    // ---- the account: devices, connected apps, sending to an e-reader -------------------

    suspend fun sessions(): List<LAccountSession> = getJson<LAccountSessions>("/sessions").items.orEmpty()

    /** Who is signed in now, so an administrator made or unmade since sign-in is seen as such. */
    suspend fun me(): LUser = getJson("/me")

    /** How many items wait on Needs attention, across the libraries this administrator manages. */
    suspend fun attentionCount(): Long = getJson<LAttentionCount>("/admin/attention?page=0&size=1").total

    suspend fun allLibraries(): List<LLibraryContent> = getJson<LLibraryContents>("/libraries?size=200").items

    suspend fun libraryScans(libraryId: String): LScanRuns = getJson("/admin/libraries/$libraryId/scans")

    /** Starts a scan now; the server queues it and answers at once. */
    suspend fun startScan(libraryId: String): LScanRun =
        postJson("/admin/libraries/$libraryId/scans", LitaraJson.encodeToString(LStartScan()))

    /** Signs out one device or browser; it must sign in again. */
    suspend fun revokeSession(sessionId: String) {
        call(Request.Builder().url(url("/sessions/$sessionId")).delete(), authenticated = true)
    }

    suspend fun agentConnections(): LAgentConnections = getJson("/agent-connections")

    suspend fun revokeAgentConnection(connectionId: String) {
        call(Request.Builder().url(url("/agent-connections/$connectionId")).delete(), authenticated = true)
    }

    suspend fun integrationSettings(): LIntegrationSettings = getJson("/integrations/settings")

    suspend fun deliveryRecipients(): LRecipients = getJson("/delivery/recipients")

    suspend fun deliveryTransports(): LTransports = getJson("/delivery/transports")

    suspend fun createDelivery(d: LDeliveryCreate): LDelivery = postJson("/deliveries", LitaraJson.encodeToString(d))

    suspend fun delivery(deliveryId: String): LDelivery = getJson("/deliveries/$deliveryId")

    suspend fun deliveries(size: Int = 20): LDeliveries = getJson("/deliveries?page=0&size=$size")

    suspend fun cancelDelivery(d: LDelivery, operationId: String): LDelivery =
        postJson("/deliveries/${d.id}/cancel", LitaraJson.encodeToString(LRevisionedMutation(operationId, d.revision)))

    // ---- podcasts (ADR-0126) ------------------------------------------------------

    /** The podcast libraries this account can open; a library without a content field holds books. */
    suspend fun podcastLibraries(): List<LLibraryContent> =
        getJson<LLibraryContents>("/libraries?size=200").items.filter { it.content == "podcasts" }

    /** Every podcast the account can open, unsubscribed ones and those made from a folder with no feed included (ADR-0143). */
    suspend fun podcasts(includeUnsubscribed: Boolean = true): LPodcastList =
        getJson("/podcasts?includeUnsubscribed=$includeUnsubscribed")

    suspend fun podcast(podcastId: String): LPodcast = getJson("/podcasts/$podcastId")

    suspend fun subscribePodcast(s: LSubscribePodcast): LPodcast = postJson("/podcasts", LitaraJson.encodeToString(s))

    suspend fun refreshPodcast(podcastId: String): LPodcast = postJson("/podcasts/$podcastId/refresh", "")

    /** Ends the subscription; [deleteFiles] also removes the downloaded episodes and artwork from the server. */
    suspend fun unsubscribePodcast(podcastId: String, deleteFiles: Boolean) {
        call(Request.Builder().url(url("/podcasts/$podcastId/unsubscribe"))
            .post(LitaraJson.encodeToString(LUnsubscribe(deleteFiles)).toRequestBody(jsonType)), authenticated = true)
    }

    /** Gives a podcast made from a storage folder its feed (ADR-0143); the server matches the files to episodes. */
    suspend fun addPodcastFeed(podcastId: String, feedUrl: String): LPodcast =
        postJson("/podcasts/$podcastId/feed", LitaraJson.encodeToString(LAddPodcastFeed(feedUrl)))

    suspend fun setPodcastSettings(podcastId: String, s: LPodcastSettings): LPodcast =
        sendJson("PUT", "/podcasts/$podcastId/settings", buildJsonObject {
            // The server takes no null count: it is left out where no policy uses it.
            put("refreshIntervalMinutes", s.refreshIntervalMinutes)
            put("downloadPolicy", s.downloadPolicy)
            put("retentionPolicy", s.retentionPolicy)
            s.keepLatestN?.let { put("keepLatestN", it) }
        }.toString())

    /** Subscribes to every feed in an OPML file, in [libraryId]. */
    suspend fun importOpml(libraryId: String, opml: ByteArray): LOpmlImport =
        decode(call(Request.Builder().url(url("/podcasts/opml?libraryId=" + urlEncode(libraryId)))
            .post(opml.toRequestBody("text/x-opml".toMediaType())), authenticated = true))

    /** Deletes the server's copy of a downloaded episode; it can be downloaded again. */
    suspend fun deleteEpisodeDownload(episodeId: String) {
        call(Request.Builder().url(url("/podcast-episodes/$episodeId/download")).delete(), authenticated = true)
    }

    suspend fun podcastEpisodes(podcastId: String, page: Int, size: Int = 50, show: EpisodeShow = EpisodeShow.ALL): LPodcastEpisodeList =
        getJson("/podcasts/$podcastId/episodes?page=$page&size=$size&show=${show.wire}")

    suspend fun podcastEpisode(episodeId: String): LPodcastEpisode = getJson("/podcast-episodes/$episodeId")

    /** Asks the server to download the episode; it answers at once and downloads in the background. */
    suspend fun downloadEpisode(episodeId: String): LPodcastEpisode = postJson("/podcast-episodes/$episodeId/download", "")

    /** [LEpisodeProgress.listened] is left out when null: the server then applies its 95% rule. */
    suspend fun putEpisodeProgress(episodeId: String, p: LEpisodeProgress): LPodcastEpisode =
        sendJson("PUT", "/podcast-episodes/$episodeId/progress", buildJsonObject {
            put("positionMs", p.positionMs)
            p.listened?.let { put("listened", it) }
            p.recordedAt?.let { put("recordedAt", it) }
        }.toString())

    /** Where the episode's audio streams from; the player's HTTP client adds the bearer for this server. */
    fun episodeAudioUrl(episodeId: String, contentVersion: String) = url("/podcast-episodes/$episodeId/versions/$contentVersion/content")

    fun podcastArtworkUrl(podcastId: String) = url("/podcasts/$podcastId/artwork")

    /** The downloaded episode as a file the range downloader can copy to the phone; null when the server has no copy. */
    fun episodeFile(ep: LPodcastEpisode): LFile? {
        val v = ep.contentVersion ?: return null
        if (ep.downloadStatus != "downloaded") return null
        return LFile(
            id = ep.id, contentVersion = v, sequence = 0, filename = "${ep.id}.audio", mimeType = ep.mime ?: "audio/mpeg",
            sizeBytes = ep.fileSize, durationMs = ep.durationMs, available = true,
            contentPath = base.removePrefix(origin) + "/podcast-episodes/${ep.id}/versions/$v/content",
        )
    }

    // ---- follows, Coming soon and notifications (ADR-0150, ADR-0089) ------------

    suspend fun follows(): LFollowList = getJson("/follows")

    /** Follows or stops following an author or series by hand; answers with the whole list. */
    suspend fun setFollow(kind: String, name: String, follow: Boolean): LFollowList =
        postJson("/follows", LitaraJson.encodeToString(LFollowChange(kind, name, follow)))

    /** New and coming books of what the reader follows, or of every author ([scope] all). */
    suspend fun releases(scope: String): LComingSoon = getJson("/releases?scope=" + urlEncode(scope))

    suspend fun notifications(limit: Int = 100): LNotifications = getJson("/notifications?limit=$limit")

    suspend fun markNotificationsRead() = sendNoContent("POST", "/notifications/read")

    /** Clears the account's whole notification history, on every device. */
    suspend fun clearNotifications() = sendNoContent("DELETE", "/notifications")

    // ---- plumbing ---------------------------------------------------------------

    /** A request whose success has no body to read. */
    private suspend fun sendNoContent(method: String, path: String) {
        call(Request.Builder().url(url(path)).method(method, "".toRequestBody(jsonType)), true)
    }

    private suspend inline fun <reified T> getJson(path: String, authenticated: Boolean = true): T =
        decode(call(Request.Builder().url(url(path)).get(), authenticated))

    private suspend inline fun <reified T> postJson(path: String, body: String, authenticated: Boolean = true): T =
        sendJson("POST", path, body, authenticated)

    private suspend inline fun <reified T> sendJson(method: String, path: String, body: String, authenticated: Boolean = true): T =
        decode(call(Request.Builder().url(url(path)).method(method, body.toRequestBody(jsonType)), authenticated))

    private suspend fun call(b: Request.Builder, authenticated: Boolean): String {
        val resp = if (authenticated) execute(b) else raw(b.build())
        // Reading the body is network I/O; it must never run on the caller's (possibly main) thread.
        return withContext(Dispatchers.IO) {
            resp.use { r ->
                val text = r.body?.string().orEmpty()
                if (!r.isSuccessful) throw LitaraHttpException(r.code, problemOf(text, r.code))
                text
            }
        }
    }

    private inline fun <reified T> decode(text: String): T = LitaraJson.decodeFromString(text)

    internal fun problemOf(text: String, status: Int): Problem =
        runCatching { LitaraJson.decodeFromString<Problem>(text) }.getOrNull() ?: Problem(status = status)

    private suspend fun raw(req: Request): Response = withContext(Dispatchers.IO) {
        try {
            http.newCall(req).execute()
        } catch (e: IOException) {
            throw TransientException(e, "network error") // not an authorization denial
        }
    }

    /**
     * Executes an authenticated request. On 401 token_expired the access token is refreshed
     * (single-flight) and the request retried once. The caller closes the returned response.
     * Non-2xx answers are returned as-is so media callers can inspect 206/416/412.
     */
    suspend fun execute(builder: Request.Builder): Response {
        var attempt = 0
        while (true) {
            val used = creds.load()?.accessToken ?: throw SessionEndedException("signed_out")
            val resp = raw(builder.header("Authorization", "Bearer $used").build())
            if (resp.code != 401 || attempt > 0) return resp
            val problem = problemOf(withContext(Dispatchers.IO) { resp.peekBody(64 * 1024).string() }, 401)
            // A concurrent refresh rotates the access token away; a request that had already read the old one is then
            // answered `unauthenticated` (the server no longer knows that token). Retry once with the current token.
            if (problem.code == "unauthenticated" && creds.load()?.accessToken?.let { it != used } == true) {
                resp.close()
                attempt++
                continue
            }
            if (problem.code != "token_expired") {
                if (problem.code == "session_revoked" || problem.code == "session_expired") {
                    resp.close()
                    creds.clear()
                    throw SessionEndedException(problem.code)
                }
                return resp
            }
            resp.close()
            refreshIfStale(used)
            attempt++
        }
    }

    /** The current access token, for media data sources that attach it themselves. */
    fun accessToken(): String? = creds.load()?.accessToken

    /**
     * Refreshes the access token if [staleAccess] is still current (single-flight). Used by media
     * data sources (OkHttp Authenticator) so a ranged stream survives token expiry.
     */
    suspend fun refreshAfter(staleAccess: String?): String? {
        refreshIfStale(staleAccess ?: return creds.load()?.accessToken)
        return creds.load()?.accessToken
    }

    /** Single-flight: concurrent callers that saw the same expired token share one exchange. */
    private suspend fun refreshIfStale(usedAccess: String) = refreshMutex.withLock {
        val cur = creds.load() ?: throw SessionEndedException("signed_out")
        if (cur.accessToken != usedAccess) return@withLock // someone else already refreshed
        val requestId = creds.pendingRefreshId ?: UUID.randomUUID().toString().also { creds.pendingRefreshId = it }
        refreshAttempts++
        val req = Request.Builder().url(url("/auth/native/refresh"))
            .post(LitaraJson.encodeToString(LRefresh(cur.refreshToken, requestId)).toRequestBody(jsonType)).build()
        val resp = try {
            raw(req)
        } catch (e: TransientException) {
            throw e // keep credentials and the pending request ID; retry the SAME exchange later
        }
        withContext(Dispatchers.IO) { resp.use { r ->
            val text = r.body?.string().orEmpty()
            when {
                r.isSuccessful -> {
                    val tp = LitaraJson.decodeFromString<TokenPair>(text)
                    creds.save(StoredCredentials(tp.accessToken, tp.refreshToken))
                    creds.pendingRefreshId = null
                }
                r.code == 401 -> {
                    val code = problemOf(text, 401).code
                    creds.clear()
                    throw SessionEndedException(code)
                }
                else -> throw TransientException(null, "refresh failed with HTTP ${r.code}") // 429/5xx: keep scope and request ID
            }
        } }
    }
}
