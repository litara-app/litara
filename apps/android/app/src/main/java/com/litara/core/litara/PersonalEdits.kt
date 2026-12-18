package com.litara.core.litara

import kotlinx.serialization.json.JsonObject
import java.time.Instant
import java.util.UUID

/** Another device or the web changed this first, so nothing was applied here (ADR-0066). */
class ChangedElsewhereException : Exception("changed elsewhere")

private inline fun <T> orChangedElsewhere(block: () -> T): T = try {
    block()
} catch (e: LitaraHttpException) {
    if (e.status == 409 || e.status == 412) throw ChangedElsewhereException()
    throw e
}

/**
 * Online shelf, rating and author or series changes. Every change names the revision it was made against. The identity of a change is
 * remembered until the server answers, so trying again after a lost connection repeats the same operation instead of
 * making a second one (and a new shelf is not created twice).
 */
class PersonalEdits(private val now: () -> String = { Instant.now().toString() }, private val newId: () -> String = { UUID.randomUUID().toString() }) {
    private data class Ids(val operationId: String, val capturedAt: String, val resourceId: String)

    private val waiting = HashMap<String, Ids>()

    private suspend fun <T> once(key: String, send: suspend (Ids) -> T): T {
        val ids = synchronized(waiting) { waiting.getOrPut(key) { Ids(newId(), now(), newId()) } }
        return try {
            orChangedElsewhere { send(ids) }.also { forget(key) }
        } catch (e: TransientException) {
            throw e // the outcome is unknown: keep the identity for the retry
        } catch (e: Exception) {
            forget(key)
            throw e
        }
    }

    private fun forget(key: String) = synchronized(waiting) { waiting.remove(key) }

    /** A manual shelf, or a smart one when [filter] holds its rules. */
    suspend fun createShelf(client: LitaraClient, name: String, shared: Boolean, filter: JsonObject? = null): LShelf {
        val data = LShelfData(name.trim(), if (filter == null) "manual" else "smart", if (shared) "shared" else "private", filter)
        return once("create|${data.name}|${data.visibility}|${data.filter}") {
            client.putShelf(it.resourceId, LShelfWrite(it.operationId, "0", data, it.capturedAt))
        }
    }

    /** Replaces a smart shelf's rules, keeping its name and visibility. [shelf] is the one the editing began with. */
    suspend fun setShelfFilter(client: LitaraClient, shelf: LShelf, filter: JsonObject): LShelf {
        val data = requireNotNull(shelf.data).copy(filter = filter)
        return once("filter|${shelf.id}|${shelf.revision}|$filter") {
            client.putShelf(shelf.id, LShelfWrite(it.operationId, shelf.revision, data, it.capturedAt))
        }
    }

    /** [titleIds] is every title of a manual shelf the owner can see, in the new order. */
    suspend fun orderShelf(client: LitaraClient, shelf: LShelf, titleIds: List<String>): LShelf =
        once("order|${shelf.id}|${shelf.revision}|${titleIds.joinToString(",")}") {
            client.orderShelf(shelf.id, LShelfOrder(it.operationId, shelf.revision, titleIds, it.capturedAt))
        }

    /** Keeps the shelf's kind, visibility and rules as they are. */
    suspend fun renameShelf(client: LitaraClient, shelf: LShelf, name: String): LShelf {
        val data = requireNotNull(shelf.data).copy(name = name.trim())
        return once("rename|${shelf.id}|${shelf.revision}|${data.name}") {
            client.putShelf(shelf.id, LShelfWrite(it.operationId, shelf.revision, data, it.capturedAt))
        }
    }

    suspend fun deleteShelf(client: LitaraClient, shelf: LShelf): LShelf = once("delete|${shelf.id}|${shelf.revision}") {
        client.deleteShelf(shelf.id, LRevisionedChange(it.operationId, shelf.revision, it.capturedAt))
    }

    suspend fun addToShelf(client: LitaraClient, shelf: LShelf, titleId: String): LShelf = once("add|${shelf.id}|${shelf.revision}|$titleId") {
        client.addToShelf(shelf.id, titleId, LRevisionedChange(it.operationId, shelf.revision, it.capturedAt))
    }

    suspend fun removeFromShelf(client: LitaraClient, shelf: LShelf, titleId: String): LShelf = once("remove|${shelf.id}|${shelf.revision}|$titleId") {
        client.removeFromShelf(shelf.id, titleId, LRevisionedChange(it.operationId, shelf.revision, it.capturedAt))
    }

    /** One change to an author's or series' shared details, against the revision on screen (ADR-0105). */
    suspend fun saveDirectory(client: LitaraClient, kind: String, name: String, revision: String, change: LDirectoryChange): LDirectoryDetails =
        once("directory|$kind|$name|$revision|$change") {
            client.saveDirectoryDetails(kind, name, LDirectorySave(it.operationId, revision, listOf(change)))
        }

    suspend fun uploadAuthorPhoto(client: LitaraClient, name: String, revision: String, image: ByteArray, mimeType: String): LDirectoryDetails =
        once("photo|$name|$revision|${image.contentHashCode()}") { client.putAuthorPhoto(name, it.operationId, revision, image, mimeType) }

    suspend fun authorPhotoFromUrl(client: LitaraClient, name: String, revision: String, url: String): LDirectoryDetails =
        once("photo-url|$name|$revision|$url") { client.authorPhotoFromUrl(name, LPhotoFromUrl(it.operationId, revision, url.trim())) }

    /** Saves chosen values from an online author record (ADR-0102), against the revision on screen. */
    suspend fun applyAuthorLookup(client: LitaraClient, name: String, revision: String, provider: String, candidateId: String,
        fields: List<String>, photo: Boolean): LDirectoryDetails =
        once("author-apply|$name|$revision|$provider|$candidateId|$fields|$photo") {
            client.applyAuthorLookup(name, LDirectoryApply(it.operationId, revision, provider, candidateId, fields, photo.takeIf { p -> p }))
        }

    /** Saves the private review, sending the rating and dates back unchanged. */
    suspend fun saveReview(client: LitaraClient, current: LTitlePersonal, review: String): LTitlePersonal =
        once("review|${current.titleId}|${current.revision}|${review.hashCode()}") {
            client.putTitlePersonal(current.titleId, LTitlePersonalWrite(it.operationId, current.revision, current.data.copy(review = review, readingStatus = null), it.capturedAt))
        }

    /** Saves the reader's own started and finished dates; null for both follows their reading again. */
    suspend fun saveDates(client: LitaraClient, current: LTitlePersonal, startedAt: String?, finishedAt: String?): LTitlePersonal =
        once("dates|${current.titleId}|${current.revision}|$startedAt|$finishedAt") {
            client.putTitlePersonal(current.titleId,
                LTitlePersonalWrite(it.operationId, current.revision, current.data.copy(startedAt = startedAt, finishedAt = finishedAt, readingStatus = null), it.capturedAt))
        }

    /** Starts, finishes or stops reading a paper copy (ADR-0116). [page] is kept only while reading. */
    suspend fun setPaperReading(client: LitaraClient, current: LPaperReading, status: String, page: Int? = null): LPaperReading =
        once("paper|${current.copyId}|${current.revision}|$status|$page") {
            client.putPaperReading(current.copyId, LPaperReadingWrite(it.operationId, current.revision, status, it.capturedAt,
                page.takeIf { status != "not_started" }))
        }

    /**
     * Picks a reading status (ADR-0163), or "automatic" to let reading decide again, sending the rating, review and dates
     * back unchanged (ADR-0184).
     */
    suspend fun setStatus(client: LitaraClient, current: LTitlePersonal, status: String): LTitlePersonal {
        require(status == "automatic" || status in READING_STATUSES) { "unknown reading status $status" }
        return once("status|${current.titleId}|${current.revision}|$status") {
            client.putTitlePersonal(current.titleId, LTitlePersonalWrite(it.operationId, current.revision, current.data.copy(readingStatus = status), it.capturedAt))
        }
    }

    /** Sets or clears the rating, sending the review and dates back unchanged. */
    suspend fun rate(client: LitaraClient, current: LTitlePersonal, halves: Int?): LTitlePersonal {
        require(halves == null || halves in 1..10) { "a rating is 1 to 10 half stars" }
        return once("rate|${current.titleId}|${current.revision}|$halves") {
            client.putTitlePersonal(current.titleId, LTitlePersonalWrite(it.operationId, current.revision, current.data.copy(ratingHalves = halves, readingStatus = null), it.capturedAt))
        }
    }
}

/** A title's reading statuses in the server's order (ADR-0163); "finished" is shown as Read. */
val READING_STATUSES = listOf("unread", "want_to_read", "reading", "on_hold", "rereading", "finished", "abandoned")

/** Every shelf of the signed-in account that a title can be added to. */
suspend fun LitaraClient.shelvesToAddTo(maxPages: Int = 20): List<LShelf> {
    val all = ArrayList<LShelf>()
    var page = 0
    var seen = 0
    while (page < maxPages) {
        val r = shelves(page, 200, "mine")
        seen += r.items.size
        all += r.items.filter { it.manualAndEditable }
        if (r.items.isEmpty() || seen >= r.total) break
        page++
    }
    return all.sortedBy { it.data?.name?.lowercase() }
}
