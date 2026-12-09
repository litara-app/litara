package com.litara.core.litara

import kotlinx.serialization.Serializable

// ---- follows and Coming soon (ADR-0150 points 7 and 8) -----------------------------------------------------------

/** [kind] is author or series; [source] is started (from a book the reader started or finished) or chosen (by hand). */
@Serializable
data class LFollow(val kind: String, val name: String, val following: Boolean = true, val source: String = "chosen")

@Serializable
data class LFollowList(val items: List<LFollow> = emptyList())

@Serializable
data class LFollowChange(val kind: String, val name: String, val follow: Boolean)

/** Whether the reader follows this author or series, from their list. */
fun LFollowList.isFollowing(kind: String, name: String): Boolean =
    items.any { it.kind == kind && it.following && it.name.equals(name, ignoreCase = true) }

/** A book of a followed author or series that is new (out within 60 days) or coming; [coverPath] is under the API base. */
@Serializable
data class LReleaseItem(
    val key: String,
    val title: String,
    val authors: List<String> = emptyList(),
    val released: String = "",
    val state: String = "coming",
    val url: String = "",
    val seriesName: String = "",
    val seriesNumber: Long = 0,
    val coverPath: String = "",
    val followed: Boolean = false,
)

/** [scope] is followed or all; [following] counts what the reader follows. */
@Serializable
data class LComingSoon(val scope: String = "followed", val following: Long = 0, val items: List<LReleaseItem> = emptyList())

/** One heading of the Coming soon list. [label] is set for the fixed groups; dated groups carry [year] and [month]. */
data class ReleaseGroup(val key: String, val kind: Kind, val year: String = "", val month: Int = 0, val items: List<LReleaseItem>) {
    enum class Kind { NEW, MONTH, YEAR, UNDATED }
}

/** Books out recently, then each month, then each year known only by year, then undated ones: the web's grouping. */
fun groupReleases(items: List<LReleaseItem>): List<ReleaseGroup> {
    val groups = LinkedHashMap<String, ReleaseGroup>()
    fun add(key: String, make: () -> ReleaseGroup, item: LReleaseItem) {
        val g = groups[key] ?: make()
        groups[key] = g.copy(items = g.items + item)
    }
    for (it in items) {
        when {
            it.state == "new" -> add("new", { ReleaseGroup("new", ReleaseGroup.Kind.NEW, items = emptyList()) }, it)
            it.released.isBlank() -> add("undated", { ReleaseGroup("undated", ReleaseGroup.Kind.UNDATED, items = emptyList()) }, it)
            it.released.length == 4 -> add("y${it.released}", { ReleaseGroup("y${it.released}", ReleaseGroup.Kind.YEAR, year = it.released, items = emptyList()) }, it)
            else -> {
                val (y, m) = it.released.split("-").let { p -> p[0] to (p.getOrNull(1)?.toIntOrNull() ?: 0) }
                val key = "m$y-" + m.toString().padStart(2, '0')
                add(key, { ReleaseGroup(key, ReleaseGroup.Kind.MONTH, year = y, month = m, items = emptyList()) }, it)
            }
        }
    }
    fun order(k: String) = when {
        k == "new" -> "0"
        k == "undated" -> "9"
        k.startsWith("y") -> "1" + k.drop(1) + "-13"
        else -> "1" + k.drop(1)
    }
    return groups.values.sortedBy { order(it.key) }
}

/** The provider a book's page belongs to, for its credit line; empty when unknown. */
fun releaseProvider(url: String): String = when {
    "hardcover.app" in url -> "Hardcover"
    "openlibrary.org" in url -> "Open Library"
    else -> ""
}

// ---- notifications (ADR-0089) -------------------------------------------------------------------------------------

/** [tone] is success, info, warning or error; [source] is user or system (release-day notices are system). */
@Serializable
data class LNotification(
    val id: String,
    val title: String,
    val detail: String = "",
    val tone: String = "info",
    val source: String = "system",
    val read: Boolean = false,
    val createdAt: String = "",
)

@Serializable
data class LNotifications(val items: List<LNotification> = emptyList(), val unread: Long = 0)
