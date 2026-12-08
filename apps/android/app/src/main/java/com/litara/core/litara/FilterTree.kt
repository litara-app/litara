package com.litara.core.litara

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import java.time.LocalDate
import java.util.concurrent.atomic.AtomicInteger

/**
 * The filter tree shared by library search and smart shelves (ADR-0085, ADR-0107): the working copy the rule editor
 * changes and the wire shape the server takes. The field and operator catalogue mirrors the server's
 * (`catalog/titlefilter.go`) and the web's (`filterTree.ts`); the server decides what is valid.
 */

enum class FilterKind { TEXT, FORMAT, STATUS, LIBRARY, NUMBER, RATING, DATE, FLAG }

const val MAX_FILTER_DEPTH = 3
const val MAX_FILTER_RULES = 30

private val TEXT_OPS = listOf("is", "is_not", "contains", "not_contains", "is_empty", "not_empty")
private val NUMBER_OPS = listOf("is", "is_not", "gt", "gte", "lt", "lte", "between", "is_empty", "not_empty")

fun filterOperators(kind: FilterKind): List<String> = when (kind) {
    FilterKind.TEXT -> TEXT_OPS
    FilterKind.FORMAT -> listOf("is", "is_not", "is_empty", "not_empty")
    FilterKind.STATUS, FilterKind.LIBRARY -> listOf("is", "is_not")
    FilterKind.NUMBER, FilterKind.RATING -> NUMBER_OPS
    FilterKind.DATE -> listOf("before", "after", "between")
    FilterKind.FLAG -> listOf("is")
}

/** Every field a rule can test, in the order the editor offers them. */
val FILTER_FIELDS: List<Pair<String, FilterKind>> = listOf(
    "title" to FilterKind.TEXT, "author" to FilterKind.TEXT, "series" to FilterKind.TEXT, "publisher" to FilterKind.TEXT,
    "language" to FilterKind.TEXT, "format" to FilterKind.FORMAT, "tag" to FilterKind.TEXT, "genre" to FilterKind.TEXT, "status" to FilterKind.STATUS,
    "library" to FilterKind.LIBRARY, "rating" to FilterKind.RATING, "published" to FilterKind.NUMBER, "added" to FilterKind.DATE,
    "pages" to FilterKind.NUMBER, "series_index" to FilterKind.NUMBER, "has_ebook" to FilterKind.FLAG,
    "has_audio" to FilterKind.FLAG, "has_physical" to FilterKind.FLAG, "has_description" to FilterKind.FLAG,
)

val FILTER_FORMATS = listOf("epub", "kepub", "pdf", "mobi", "azw", "azw3", "fb2", "cbz", "cbr", "cb7",
    "m4b", "m4a", "mp3", "aac", "ogg", "opus", "flac", "wav", "wma", "mka", "audio", "paper")

fun filterKind(field: String): FilterKind? = FILTER_FIELDS.firstOrNull { it.first == field }?.second

fun needsValue(operator: String) = operator != "is_empty" && operator != "not_empty"

fun needsSecondValue(operator: String) = operator == "between"

private val nextNodeId = AtomicInteger(1)

sealed interface FilterNode { val id: Int }

data class FilterRule(
    override val id: Int,
    val field: String,
    val operator: String,
    val value: String = "",
    val valueTo: String = "",
) : FilterNode

data class FilterGroup(
    override val id: Int,
    /** AND or OR. */
    val join: String,
    val rules: List<FilterNode>,
) : FilterNode

private fun defaultValue(field: String) = when (filterKind(field)) {
    FilterKind.FLAG -> "true"
    FilterKind.STATUS -> "unread"
    else -> ""
}

fun newRule(field: String = "author") =
    FilterRule(nextNodeId.getAndIncrement(), field, filterOperators(filterKind(field) ?: FilterKind.TEXT).first(), defaultValue(field))

fun newGroup(join: String = "OR") = FilterGroup(nextNodeId.getAndIncrement(), join, listOf(newRule()))

fun emptyFilter() = FilterGroup(nextNodeId.getAndIncrement(), "AND", emptyList())

/** Changing the field resets an operator or value the new field cannot take. */
fun FilterRule.withField(field: String): FilterRule {
    val ops = filterOperators(filterKind(field) ?: FilterKind.TEXT)
    return copy(field = field, operator = if (operator in ops) operator else ops.first(), value = defaultValue(field), valueTo = "")
}

fun countRules(node: FilterNode): Int = when (node) {
    is FilterRule -> 1
    is FilterGroup -> node.rules.sumOf(::countRules)
}

/** How many groups are nested, counting this one; a rule on its own is 0. */
fun filterDepth(node: FilterNode): Int = when (node) {
    is FilterRule -> 0
    is FilterGroup -> 1 + (node.rules.maxOfOrNull(::filterDepth) ?: 0)
}

fun FilterGroup.updateGroup(groupId: Int, change: (FilterGroup) -> FilterGroup): FilterGroup =
    if (id == groupId) change(this) else copy(rules = rules.map { if (it is FilterGroup) it.updateGroup(groupId, change) else it })

fun FilterGroup.updateRule(ruleId: Int, change: (FilterRule) -> FilterRule): FilterGroup = copy(rules = rules.map {
    when (it) {
        is FilterGroup -> it.updateRule(ruleId, change)
        is FilterRule -> if (it.id == ruleId) change(it) else it
    }
})

fun FilterGroup.removeNode(nodeId: Int): FilterGroup =
    copy(rules = rules.filter { it.id != nodeId }.map { if (it is FilterGroup) it.removeNode(nodeId) else it })

/** A whole number is written without a decimal point, as the web writes it. */
private fun numberValue(text: String): JsonPrimitive? {
    val n = text.trim().toDoubleOrNull()?.takeIf { it.isFinite() } ?: return null
    return if (n == Math.rint(n) && Math.abs(n) < 1e15) JsonPrimitive(n.toLong()) else JsonPrimitive(n)
}

private fun dateValue(text: String): JsonPrimitive? =
    runCatching { LocalDate.parse(text.trim()) }.getOrNull()?.let { JsonPrimitive(it.toString()) }

/** The rule as the server takes it, or null while it is incomplete. */
private fun wireRule(r: FilterRule): JsonObject? {
    val kind = filterKind(r.field) ?: return null
    fun read(text: String): JsonElement? = when (kind) {
        FilterKind.NUMBER, FilterKind.RATING -> numberValue(text)
        FilterKind.DATE -> dateValue(text)
        FilterKind.FLAG -> JsonPrimitive(text != "false")
        else -> text.trim().takeIf { it.isNotEmpty() }?.let(::JsonPrimitive)
    }
    val value = if (needsValue(r.operator)) read(r.value) ?: return null else null
    val upper = if (needsSecondValue(r.operator)) read(r.valueTo) ?: return null else null
    return buildJsonObject {
        put("type", "rule")
        put("field", r.field)
        put("operator", r.operator)
        if (value != null) put("value", value)
        if (upper != null) put("valueTo", upper)
    }
}

/** The tree as the server takes it, without empty groups and incomplete rules; null when nothing is left. */
fun toWire(node: FilterNode): JsonObject? = when (node) {
    is FilterRule -> wireRule(node)
    is FilterGroup -> node.rules.mapNotNull(::toWire).takeIf { it.isNotEmpty() }?.let { children ->
        buildJsonObject {
            put("type", "group")
            put("join", node.join)
            putJsonArray("rules") { children.forEach { add(it) } }
        }
    }
}

private fun wireRuleCount(w: JsonObject?): Int = when {
    w == null -> 0
    w.string("type") == "rule" -> 1
    else -> (w["rules"] as? JsonArray).orEmpty().sumOf { wireRuleCount(it as? JsonObject) }
}

/** True when every rule is filled in, so that saving keeps exactly what is on screen. An empty tree is complete too. */
fun isComplete(root: FilterGroup): Boolean = wireRuleCount(toWire(root)) == countRules(root)

/** A smart shelf also needs at least one rule, because an empty tree would match every title (ADR-0107). */
fun isSavableShelfFilter(root: FilterGroup): Boolean = countRules(root) > 0 && isComplete(root)

private fun JsonObject.string(key: String): String? = (this[key] as? JsonPrimitive)?.takeIf { it !is JsonNull }?.content

/**
 * A stored tree as a working copy, or null when the editor could not give it back unchanged: a rule with a list of
 * values, or a field, operator or node this app does not know. Such a filter is left to the web.
 */
fun fromWire(wire: JsonElement?): FilterGroup? {
    if (wire == null || wire is JsonNull) return emptyFilter()
    val root = nodeFromWire(wire) ?: return null
    return if (root is FilterGroup) root else FilterGroup(nextNodeId.getAndIncrement(), "AND", listOf(root))
}

private fun nodeFromWire(wire: JsonElement): FilterNode? {
    val w = wire as? JsonObject ?: return null
    return when (w.string("type")) {
        "group" -> {
            val join = w.string("join") ?: "AND"
            val children = (w["rules"] as? JsonArray).orEmpty().map { nodeFromWire(it) ?: return null }
            FilterGroup(nextNodeId.getAndIncrement(), join, children).takeIf { join == "AND" || join == "OR" }
        }
        "rule" -> {
            val field = w.string("field") ?: return null
            val operator = w.string("operator") ?: return null
            val kind = filterKind(field) ?: return null
            if (operator !in filterOperators(kind)) return null
            if (w["value"] is JsonArray || w["valueTo"] is JsonArray) return null
            FilterRule(nextNodeId.getAndIncrement(), field, operator, w.string("value").orEmpty(), w.string("valueTo").orEmpty())
        }
        else -> null
    }
}
