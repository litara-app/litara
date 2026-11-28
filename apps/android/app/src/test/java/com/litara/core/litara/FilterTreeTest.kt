package com.litara.core.litara

import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class FilterTreeTest {
    private fun parse(s: String) = Json.parseToJsonElement(s)

    private fun rule(field: String, operator: String, value: String = "", valueTo: String = "") =
        FilterRule(newRule().id, field, operator, value, valueTo)

    private fun group(join: String, vararg rules: FilterNode) = FilterGroup(emptyFilter().id, join, rules.toList())

    private fun wire(vararg rules: FilterNode) = toWire(group("AND", *rules))?.toString()

    /** The web and the server define the fields; the app must offer the same ones. */
    @Test fun `the fields and operators match the server's catalogue`() {
        val source = generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "apps/server/internal/catalog/titlefilter.go") }.first { it.exists() }.readText()
        val server = Regex("""(?m)^\t"([a-z_]+)":\s+\{kind""").findAll(source).map { it.groupValues[1] }.toSet()
        assertEquals(server, FILTER_FIELDS.map { it.first }.toSet())
        val web = File(source.let { generateSequence(File("").absoluteFile) { d -> d.parentFile }
            .first { d -> File(d, "apps/web/src/pages/filter/filterTree.ts").exists() } }, "apps/web/src/pages/filter/filterTree.ts").readText()
        val webFields = Regex("""\{ id: "([a-z_]+)", label: "[^"]+", kind: "([a-z]+)" }""").findAll(web)
            .map { it.groupValues[1] to it.groupValues[2].uppercase() }.toList()
        assertEquals(webFields, FILTER_FIELDS.map { it.first to it.second.name })
    }

    @Test fun `values are sent as the server takes them`() {
        assertEquals("""{"type":"group","join":"AND","rules":[{"type":"rule","field":"published","operator":"between","value":1990,"valueTo":2000}]}""",
            wire(rule("published", "between", " 1990 ", "2000")))
        assertTrue(wire(rule("rating", "gte", "4.5"))!!.contains("\"value\":4.5"))
        assertTrue(wire(rule("has_audio", "is", "false"))!!.contains("\"value\":false"))
        assertTrue(wire(rule("added", "after", "2026-02-28"))!!.contains("\"value\":\"2026-02-28\""))
        assertEquals("""{"type":"group","join":"AND","rules":[{"type":"rule","field":"tag","operator":"is_empty"}]}""",
            wire(rule("tag", "is_empty", "left over")))
    }

    @Test fun `an incomplete or impossible value keeps the filter from being saved`() {
        for (bad in listOf(rule("author", "is", "  "), rule("pages", "gt", "many"), rule("pages", "gt", "NaN"),
            rule("pages", "between", "1"), rule("added", "before", "yesterday"), rule("added", "before", "2026-02-30"))) {
            val tree = group("AND", rule("title", "contains", "x"), bad)
            assertFalse("$bad", isComplete(tree))
            assertFalse("$bad", isSavableShelfFilter(tree))
        }
        assertTrue("search may have no rules", isComplete(emptyFilter()))
        assertFalse("a shelf may not", isSavableShelfFilter(emptyFilter()))
        assertFalse("nor a shelf of empty groups", isSavableShelfFilter(group("AND", group("OR", rule("author", "is", "")))))
    }

    @Test fun `a stored filter comes back unchanged`() {
        val stored = """{"type":"group","join":"OR","rules":[{"type":"rule","field":"author","operator":"is","value":"Le Guin"},""" +
            """{"type":"group","join":"AND","rules":[{"type":"rule","field":"rating","operator":"between","value":3,"valueTo":4.5},""" +
            """{"type":"rule","field":"has_physical","operator":"is","value":true},{"type":"rule","field":"series","operator":"is_empty"}]}]}"""
        assertEquals(parse(stored), toWire(fromWire(parse(stored))!!))
        // A single rule is a valid filter; the editor shows it inside a group.
        val single = """{"type":"rule","field":"tag","operator":"is","value":"sf"}"""
        assertEquals(1, countRules(fromWire(parse(single))!!))
    }

    @Test fun `what the editor could not give back unchanged is left to the web`() {
        for (s in listOf(
            """{"type":"rule","field":"tag","operator":"is","value":["a","b"]}""",
            """{"type":"rule","field":"shoe_size","operator":"is","value":"9"}""",
            """{"type":"rule","field":"tag","operator":"rhymes_with","value":"a"}""",
            """{"type":"not","rules":[]}""",
            """{"type":"group","join":"XOR","rules":[]}""",
            """{"type":"group","join":"AND","rules":[{"type":"rule","field":"tag","operator":"is","value":["a"]}]}""",
        )) assertNull(s, fromWire(parse(s)))
    }

    @Test fun `editing finds a nested rule or group and leaves the rest alone`() {
        val inner = rule("author", "is", "A")
        val sub = group("OR", inner)
        val root = group("AND", rule("title", "contains", "B"), sub)
        assertEquals(2, filterDepth(root))
        val changed = root.updateRule(inner.id) { it.copy(value = "C") }.updateGroup(sub.id) { it.copy(join = "AND") }
        assertTrue(toWire(changed).toString().contains("\"value\":\"C\""))
        assertEquals(1, countRules(changed.removeNode(sub.id)))
        assertEquals(1, countRules(changed.removeNode(inner.id)))
    }

    @Test fun `changing the field resets what the new field cannot take`() {
        val r = rule("author", "contains", "x").withField("pages")
        assertEquals("is", r.operator)
        assertEquals("", r.value)
        assertEquals("true", r.withField("has_audio").value)
    }

    // ---- library search --------------------------------------------------------------------------------------

    private val anyOf = """{"type":"group","join":"OR","rules":[{"type":"rule","field":"tag","operator":"is","value":"a"},""" +
        """{"type":"rule","field":"tag","operator":"is","value":"b"}]}"""

    @Test fun `single filters join the rules the way the server joins them for the plain list`() {
        val q = TitleQuery(q = " dune ", author = "herbert", format = "epub", rated = "unrated", mediaKind = "ebook", rules = anyOf, descending = true)
        val body = q.toSearchBody(2, 50)
        assertEquals("dune", (body["q"] as kotlinx.serialization.json.JsonPrimitive).content)
        assertEquals(
            parse("""{"type":"group","join":"AND","rules":[{"type":"rule","field":"author","operator":"contains","value":"herbert"},""" +
                """{"type":"rule","field":"format","operator":"is","value":"epub"},{"type":"rule","field":"rating","operator":"is_empty"},$anyOf]}"""),
            body["filter"])
        assertEquals("\"desc\"", body["order"].toString())
        assertEquals("\"ebook\"", body["mediaKind"].toString())
        assertEquals(6, q.filterCount)
        assertNull(q.cleared().rules)
    }

    @Test fun `single filters join an all-of group without using up a level`() {
        val deep = """{"type":"group","join":"AND","rules":[{"type":"group","join":"OR","rules":[{"type":"group","join":"AND","rules":[""" +
            """{"type":"rule","field":"tag","operator":"is","value":"a"}]}]}]}"""
        assertTrue(TitleQuery(rules = deep, author = "x").withinFilterLimits())
        val deepAny = deep.replaceFirst("\"join\":\"AND\"", "\"join\":\"OR\"")
        assertTrue("three levels alone are allowed", TitleQuery(rules = deepAny).withinFilterLimits())
        assertFalse("but a single filter would add a fourth", TitleQuery(rules = deepAny, author = "x").withinFilterLimits())
    }

    @Test fun `the saved query survives the app being closed`() {
        val q = TitleQuery(rules = anyOf, sort = "added")
        assertEquals(q, LitaraJson.decodeFromString<TitleQuery>(LitaraJson.encodeToString(TitleQuery.serializer(), q)))
    }

    // ---- loading a whole shelf before reordering -------------------------------------------------------------

    @Test fun `load all reads every page, also while another read is under way`() = runBlocking {
        val asked = mutableListOf<Int>()
        val list = PagedList<Int>({ it }) { }
        list.reset { page -> asked += page; yield(); PageResult(listOf(page * 2, page * 2 + 1), 6) }
        val scrolling = async { list.loadMore() }
        list.loadAll()
        scrolling.await()
        assertEquals((0..5).toList(), list.state.items)
        assertEquals(listOf(0, 1, 2), asked)
    }

    @Test fun `load all stops at an error`() = runBlocking {
        var calls = 0
        val list = PagedList<Int>({ it }) { }
        list.reset { page -> calls++; if (page > 0) error("offline") else PageResult(listOf(1), 3) }
        list.loadAll()
        assertEquals(2, calls)
        assertTrue(list.state.error != null)
    }
}
