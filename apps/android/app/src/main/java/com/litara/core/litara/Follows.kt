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

// ---- the timeline look (ADR-0175 on the web, ADR-0184 on Android) ----------------------------------------------------

/**
 * One stop on the Coming soon timeline: a month ([year], [month]), a year known only by year ([month] 0), or the
 * undated books ([year] empty). [out] marks months of books already out, which come first, before Today.
 */
data class ReleaseStop(val key: String, val year: String, val month: Int, val out: Boolean, val items: List<LReleaseItem>)

/** The web's timeline grouping: months of books out, then coming months, then years known only by year, then undated. */
fun releaseStops(items: List<LReleaseItem>): List<ReleaseStop> {
    val stops = LinkedHashMap<String, ReleaseStop>()
    for (it in items) {
        val out = it.state == "new"
        val stop = when {
            it.released.isBlank() -> ReleaseStop("undated", "", 0, out, emptyList())
            it.released.length == 4 -> ReleaseStop("y${it.released}", it.released, 0, out, emptyList())
            else -> {
                val y = it.released.take(4)
                val m = it.released.drop(5).take(2)
                ReleaseStop((if (out) "n" else "m") + "$y-$m", y, m.toIntOrNull() ?: 0, out, emptyList())
            }
        }
        val found = stops[stop.key] ?: stop
        stops[stop.key] = found.copy(items = found.items + it)
    }
    fun order(k: String) = when {
        k.startsWith("n") -> "0" + k.drop(1)
        k == "undated" -> "9"
        k.startsWith("y") -> "1" + k.drop(1) + "-13"
        else -> "1" + k.drop(1)
    }
    return stops.values.map { g -> g.copy(items = g.items.sortedBy { it.released }) }.sortedBy { order(it.key) }
}

/** Whole days from [from] to a full YYYY-MM-DD [date]; null for a month, a year alone or no date. */
fun daysUntil(date: String, from: java.time.LocalDate): Long? {
    if (date.length != 10) return null
    val d = runCatching { java.time.LocalDate.parse(date) }.getOrNull() ?: return null
    return java.time.temporal.ChronoUnit.DAYS.between(from, d)
}

/** The book Coming soon leads with: the soonest coming book with a known day, else the first coming one. */
fun nextRelease(items: List<LReleaseItem>): LReleaseItem? {
    val coming = items.filter { it.state == "coming" }
    return coming.filter { it.released.length == 10 }.minByOrNull { it.released } ?: coming.firstOrNull()
}

/** The coming book after [next], in timeline order: a year alone after that year's months, undated last. */
fun releaseAfter(items: List<LReleaseItem>, next: LReleaseItem): LReleaseItem? {
    fun rank(d: String) = when { d.isEmpty() -> "9"; d.length == 4 -> "$d-13"; else -> d }
    return items.filter { it.state == "coming" && it.key != next.key }.minByOrNull { rank(it.released) }
}

/** Coming books in each of [count] months from [from]'s month on, for the months-ahead strip; [month] is 1 to 12. */
data class MonthAhead(val year: Int, val month: Int, val count: Int, val now: Boolean)

fun monthsAhead(items: List<LReleaseItem>, from: java.time.LocalDate, count: Int = 7): List<MonthAhead> =
    (0 until count).map { i ->
        val d = from.withDayOfMonth(1).plusMonths(i.toLong())
        val key = "%04d-%02d".format(d.year, d.monthValue)
        MonthAhead(d.year, d.monthValue, items.count { it.state == "coming" && it.released.startsWith(key) }, i == 0)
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
