package com.litara.core.litara

import com.litara.feature.litara.browse.formatLength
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

/** The podcast calls (ADR-0126) against a scripted server: paths, bodies and what the app reads back. */
class PodcastClientTest {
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

    private val episode = """{"id":"e1","podcastId":"p1","title":"One","description":null,"publishedAt":"2026-03-03T10:00:00Z",
        "durationMs":3723000,"downloadStatus":"downloaded","downloadError":null,"downloadable":true,"fileSize":12,"mime":"audio/mpeg",
        "contentVersion":"v1","positionMs":5000,"listened":false,"progressUpdatedAt":null,"futureField":1}"""

    @Test
    fun `only podcast libraries are offered for subscribing`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"b","name":"Books"},{"id":"p","name":"Shows","content":"podcasts"}],"total":2}"""))
        val libraries = client.podcastLibraries()
        assertEquals(listOf("p"), libraries.map { it.id })
        assertEquals("/api/v1/libraries?size=200", server.takeRequest().path)
    }

    @Test
    fun `folder podcasts and unsubscribed ones are listed with their state`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[
            {"id":"a","libraryId":"l","title":"Fed","feedUrl":"https://example.com/a.xml","subscribed":true},
            {"id":"b","libraryId":"l","title":"From a folder","feedUrl":null,"subscribed":false},
            {"id":"c","libraryId":"l","title":"Dropped","feedUrl":"https://example.com/c.xml","subscribed":false}]}"""))
        val list = client.podcasts().items
        assertEquals("/api/v1/podcasts?includeUnsubscribed=true", server.takeRequest().path)
        assertEquals(
            listOf(PodcastSubscription.SUBSCRIBED, PodcastSubscription.NO_FEED, PodcastSubscription.NOT_SUBSCRIBED),
            list.map { it.subscription },
        )
    }

    @Test
    fun `episodes are listed by page and filter, and unknown fields are ignored`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[$episode],"total":1,"page":0,"size":50}"""))
        val list = client.podcastEpisodes("p1", 2, show = EpisodeShow.UNLISTENED)
        assertEquals("/api/v1/podcasts/p1/episodes?page=2&size=50&show=unlistened", server.takeRequest().path)
        val ep = list.items.single()
        assertTrue(ep.playable)
        assertFalse(ep.inProgress)
        assertEquals(server.url("/api/v1/podcast-episodes/e1/versions/v1/content").toString(), client.episodeAudioUrl(ep.id, ep.contentVersion!!))
    }

    @Test
    fun `a place is sent with the bearer, and finished only when asked`() = runBlocking {
        server.enqueue(MockResponse().setBody(episode))
        server.enqueue(MockResponse().setBody(episode))
        client.putEpisodeProgress("e1", LEpisodeProgress(61_000))
        client.putEpisodeProgress("e1", LEpisodeProgress(3_723_000, listened = true))
        val plain = server.takeRequest()
        assertEquals("PUT", plain.method)
        assertEquals("/api/v1/podcast-episodes/e1/progress", plain.path)
        assertEquals("Bearer access", plain.getHeader("Authorization"))
        assertEquals("""{"positionMs":61000}""", plain.body.readUtf8())
        assertEquals("""{"positionMs":3723000,"listened":true}""", server.takeRequest().body.readUtf8())
    }

    @Test
    fun `a pending download is not playable`() {
        val ep = LitaraJson.decodeFromString<LPodcastEpisode>(episode.replace("\"downloaded\"", "\"downloading\"").replace("\"v1\"", "null"))
        assertFalse(ep.playable)
        assertTrue(ep.inProgress)
    }

    @Test
    fun `lengths read as a clock`() {
        assertEquals("1:02:03", formatLength(3_723_000))
        assertEquals("12:05", formatLength(725_000))
        assertEquals("0:00", formatLength(0))
    }
}
