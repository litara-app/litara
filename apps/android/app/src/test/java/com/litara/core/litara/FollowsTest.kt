package com.litara.core.litara

import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** Follows, Coming soon (ADR-0150) and the notification history (ADR-0089) against a scripted server. */
class FollowsTest {
    private lateinit var server: MockWebServer
    private lateinit var client: LitaraClient

    @Before
    fun setUp() {
        server = MockWebServer().startLoopback()
        val store = InMemoryCredentialStore().also { it.save(StoredCredentials("a", "r")) }
        client = LitaraClient(server.loopbackUrl("/api/v1").toString(), OkHttpClient.Builder().retryOnConnectionFailure(false).build(), store)
    }

    @After
    fun tearDown() = server.shutdown()

    @Test
    fun `following is sent by hand and the whole list comes back`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"kind":"author","name":"Jack Campbell","following":true,"source":"chosen"},
            {"kind":"series","name":"Lost Fleet","following":false,"source":"started"}]}"""))
        val list = client.setFollow("author", "Jack Campbell", true)
        val r = server.takeRequest()
        assertEquals("POST", r.method)
        assertEquals("/api/v1/follows", r.path)
        assertEquals("""{"kind":"author","name":"Jack Campbell","follow":true}""", r.body.readUtf8())
        assertTrue(list.isFollowing("author", "jack campbell"))
        // A follow the reader turned off is listed but not followed.
        assertFalse(list.isFollowing("series", "Lost Fleet"))
        assertFalse(list.isFollowing("series", "Jack Campbell"))
    }

    @Test
    fun `coming soon asks for its scope and reads releases`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"scope":"all","following":2,"items":[{"key":"k1","title":"Book","authors":["A"],
            "released":"2027-03","state":"coming","url":"https://hardcover.app/books/x","seriesName":"S","seriesNumber":4,
            "coverPath":"/releases/cover?key=k1","followed":false,"future":1}]}"""))
        val c = client.releases("all")
        assertEquals("/api/v1/releases?scope=all", server.takeRequest().path)
        assertEquals(2L, c.following)
        assertEquals(4L, c.items.single().seriesNumber)
        assertEquals("Hardcover", releaseProvider(c.items.single().url))
    }

    @Test
    fun `releases group as on the web`() {
        fun item(key: String, released: String, state: String = "coming") = LReleaseItem(key = key, title = key, released = released, state = state)
        val groups = groupReleases(listOf(
            item("undated", ""), item("y", "2028"), item("apr", "2027-04-02"), item("mar", "2027-03"), item("new", "2026-12-01", "new"),
            item("mar2", "2027-03-20"),
        ))
        assertEquals(listOf("new", "m2027-03", "m2027-04", "y2028", "undated"), groups.map { it.key })
        assertEquals(listOf("mar", "mar2"), groups[1].items.map { it.key })
        assertEquals(3, groups[1].month)
        assertEquals(ReleaseGroup.Kind.YEAR, groups[3].kind)
    }

    @Test
    fun `notifications are read, marked read and cleared`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"n1","title":"Out today: Book","detail":"","tone":"info","source":"system",
            "read":false,"createdAt":"2026-12-09T10:00:00Z"}],"unread":1}"""))
        server.enqueue(MockResponse().setResponseCode(204))
        server.enqueue(MockResponse().setResponseCode(204))
        val n = client.notifications()
        assertEquals("/api/v1/notifications?limit=100", server.takeRequest().path)
        assertEquals(1L, n.unread)
        client.markNotificationsRead()
        val read = server.takeRequest()
        assertEquals("POST", read.method)
        assertEquals("/api/v1/notifications/read", read.path)
        client.clearNotifications()
        val clear = server.takeRequest()
        assertEquals("DELETE", clear.method)
        assertEquals("/api/v1/notifications", clear.path)
    }

    @Test
    fun `the timeline puts books out first, then coming months, years and undated, with the next book to arrive`() {
        fun r(key: String, released: String, state: String = "coming") = LReleaseItem(key, key, released = released, state = state)
        val items = listOf(r("feb", "2027-02-09"), r("y", "2027"), r("none", ""), r("oct", "2026-10-13", "new"), r("jan", "2027-01-12"), r("jan0", "2027-01"))
        val stops = releaseStops(items)
        assertEquals(listOf("n2026-10", "m2027-01", "m2027-02", "y2027", "undated"), stops.map { it.key })
        assertTrue(stops.first().out)
        assertEquals(listOf("jan0", "jan"), stops[1].items.map { it.key })
        val today = java.time.LocalDate.parse("2026-12-11")
        val next = nextRelease(items)!!
        assertEquals("jan", next.key)
        assertEquals(32L, daysUntil(next.released, today))
        assertEquals(null, daysUntil("2027-01", today))
        assertEquals("jan0", releaseAfter(items, next)?.key)
        val months = monthsAhead(items, today)
        assertEquals(7, months.size)
        assertEquals(listOf(0, 2, 1), months.take(3).map { it.count })
        assertTrue(months.first().now)
        assertEquals(12, months.first().month)
    }
}
