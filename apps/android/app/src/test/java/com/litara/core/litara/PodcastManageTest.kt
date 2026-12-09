package com.litara.core.litara

import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

/** Managing podcasts (ADR-0126, ADR-0143) against a scripted server: paths, bodies and the settings rules. */
class PodcastManageTest {
    private lateinit var server: MockWebServer
    private lateinit var client: LitaraClient

    @Before
    fun setUp() {
        server = MockWebServer().also { it.start() }
        val store = InMemoryCredentialStore().also { it.save(StoredCredentials("access", "refresh")) }
        client = LitaraClient(server.url("/api/v1").toString(), OkHttpClient(), store)
    }

    @After
    fun tearDown() = server.shutdown()

    private val podcast = """{"id":"p1","libraryId":"l1","feedUrl":"https://x/feed","title":"Show","subscribed":true,"canManage":true,
        "refreshIntervalMinutes":60,"downloadPolicy":"latest_n","retentionPolicy":"keep_all","keepLatestN":5}"""

    @Test
    fun `unsubscribe says whether to delete files`() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(204))
        client.unsubscribePodcast("p1", deleteFiles = true)
        val r = server.takeRequest()
        assertEquals("POST", r.method)
        assertEquals("/api/v1/podcasts/p1/unsubscribe", r.path)
        assertEquals("""{"deleteFiles":true}""", r.body.readUtf8())
    }

    @Test
    fun `a folder podcast gets its feed`() = runBlocking {
        server.enqueue(MockResponse().setBody(podcast))
        val p = client.addPodcastFeed("p1", "https://x/feed")
        val r = server.takeRequest()
        assertEquals("/api/v1/podcasts/p1/feed", r.path)
        assertEquals("""{"feedUrl":"https://x/feed"}""", r.body.readUtf8())
        assertEquals("https://x/feed", p.feedUrl)
    }

    @Test
    fun `settings send the count only where a policy uses it`() = runBlocking {
        val s = LPodcastSettings(60, "manual", "keep_all", 5)
        assertEquals(null, s.forSending()!!.keepLatestN)
        assertNull(LPodcastSettings(60, "latest_n", "keep_all", null).forSending())
        assertNull(LPodcastSettings(60, "all", "keep_latest_n", 0).forSending())
        assertNull(LPodcastSettings(5, "all", "keep_all").forSending())
        server.enqueue(MockResponse().setBody(podcast))
        val back = client.setPodcastSettings("p1", LPodcastSettings(60, "latest_n", "keep_all", 5).forSending()!!)
        val r = server.takeRequest()
        assertEquals("PUT", r.method)
        assertEquals("/api/v1/podcasts/p1/settings", r.path)
        assertEquals("""{"refreshIntervalMinutes":60,"downloadPolicy":"latest_n","retentionPolicy":"keep_all","keepLatestN":5}""", r.body.readUtf8())
        assertEquals(LPodcastSettings(60, "latest_n", "keep_all", 5), back.settings)
        server.enqueue(MockResponse().setBody(podcast))
        client.setPodcastSettings("p1", s.forSending()!!)
        assertEquals("""{"refreshIntervalMinutes":60,"downloadPolicy":"manual","retentionPolicy":"keep_all"}""", server.takeRequest().body.readUtf8())
    }

    @Test
    fun `opml goes to the chosen library and reports what happened`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"subscribed":2,"alreadySubscribed":1,"failed":[{"url":"https://bad","reason":"not a feed"}]}"""))
        val r = client.importOpml("l 2", "<opml/>".toByteArray())
        val req = server.takeRequest()
        assertEquals("/api/v1/podcasts/opml?libraryId=l%202", req.path)
        assertEquals("text/x-opml", req.getHeader("Content-Type")?.substringBefore(';'))
        assertEquals("<opml/>", req.body.readUtf8())
        assertEquals(2L, r.subscribed)
        assertEquals("not a feed", r.failed!!.single().reason)
    }

    @Test
    fun `removing a server download deletes it`() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(204))
        client.deleteEpisodeDownload("e1")
        val r = server.takeRequest()
        assertEquals("DELETE", r.method)
        assertEquals("/api/v1/podcast-episodes/e1/download", r.path)
    }

    @Test
    fun `the library filter keeps that library's podcasts`() {
        val a = LPodcast(id = "a", libraryId = "l1", title = "A")
        val b = LPodcast(id = "b", libraryId = "l2", title = "B")
        assertEquals(listOf(a, b), podcastsIn(listOf(a, b), null))
        assertEquals(listOf(b), podcastsIn(listOf(a, b), "l2"))
    }
}
