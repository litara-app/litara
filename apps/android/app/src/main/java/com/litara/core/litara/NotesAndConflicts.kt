package com.litara.core.litara

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import java.time.Instant
import java.util.UUID

// Editing notes from the Notes tab (ADR-0099) and deciding kept changes on the phone (ADR-0034, ADR-0110).

/** A book that has highlights, notes or bookmarks, for the Notes tab's book filter. */
@Serializable
data class LAnnotatedTitle(val titleId: String, val title: String, val authors: List<String>? = null, val annotations: Long = 0)

@Serializable
data class LAnnotatedTitles(val items: List<LAnnotatedTitle>? = null)

/** What the kept change would do, in a form the decision dialog can word. */
data class KeptChange(val what: What, val quote: String = "", val text: String = "", val name: String = "") {
    enum class What { POSITION, COMPLETION, ANNOTATION_EDIT, ANNOTATION_DELETE, SHELF_EDIT, SHELF_DELETE, MEMBERSHIP_ADD, MEMBERSHIP_REMOVE, SHELF_ORDER, OTHER }
}

private fun JsonElement?.obj(): JsonObject? = this as? JsonObject
private fun JsonObject.str(key: String): String? = (this[key] as? JsonPrimitive)?.contentOrNull

/** Reads a conflict's kept candidate: an annotation edit or delete, a shelf change, a membership change, or an order. */
fun keptChange(c: LPersonalConflict): KeptChange {
    val candidate = c.candidate.obj()
    val data = candidate?.get("data").obj()
    return when (c.resourceKind) {
        "position" -> KeptChange(KeptChange.What.POSITION)
        "completion" -> KeptChange(KeptChange.What.COMPLETION)
        "annotation" -> if (data == null) KeptChange(KeptChange.What.ANNOTATION_DELETE)
            else KeptChange(KeptChange.What.ANNOTATION_EDIT, quote = data.str("quote").orEmpty(), text = data.str("text").orEmpty())
        "shelf" -> if (data == null) KeptChange(KeptChange.What.SHELF_DELETE)
            else KeptChange(KeptChange.What.SHELF_EDIT, name = data.str("name").orEmpty())
        "membership" -> if (candidate?.str("action") == "remove") KeptChange(KeptChange.What.MEMBERSHIP_REMOVE)
            else KeptChange(KeptChange.What.MEMBERSHIP_ADD)
        "shelf-order" -> KeptChange(KeptChange.What.SHELF_ORDER)
        else -> KeptChange(KeptChange.What.OTHER)
    }
}

/** Using the kept change of a position or an annotation needs the current file version of its edition. */
fun needsContentVersion(c: LPersonalConflict): Boolean = c.resourceKind == "position" || c.resourceKind == "annotation"

/** An edit of a note's words: only the text changes; the place, quote and colour stay. */
fun noteTextWrite(a: LAnnotation, text: String, now: String = Instant.now().toString(), id: String = UUID.randomUUID().toString()): LAnnotationWrite? {
    val data = a.data ?: return null
    return LAnnotationWrite(id, a.revision, data.copy(text = text), now)
}

/** An audiobook bookmark change kept for the listener to decide (ADR-0110). */
@Serializable
data class LAudioBookmarkConflict(
    val id: String,
    val bookmarkId: String,
    val reason: String = "",
    val candidate: LAudioBookmarkData? = null,
    val baseRevision: String = "0",
    val currentRevision: String = "0",
    val createdAt: String = "",
)

@Serializable
data class LAudioBookmarkConflicts(val items: List<LAudioBookmarkConflict>? = null)

/** [choice] is keep_current or use_candidate; [baseRevision] is the bookmark's revision now. */
@Serializable
data class LAudioBookmarkResolve(val operationId: String, val choice: String, val baseRevision: String)
