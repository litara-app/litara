package com.litara.core.litara

import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** The administrator's glance: the Needs attention count and Scan now, against a scripted server. */
class AdminGlanceTest {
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

    @Test
    fun `the count reads one row and the total`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"x"}],"page":0,"size":1,"total":12}"""))
        assertEquals(12L, client.attentionCount())
        assertEquals("/api/v1/admin/attention?page=0&size=1", server.takeRequest().path)
    }

    @Test
    fun `scan now starts a scan and the newest run is shown`() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(202).setBody("""{"id":"s2","libraryId":"l1","state":"queued","trigger":"manual",
            "filesSeen":0,"createdAt":"2026-12-09T15:00:00Z"}"""))
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"s1","state":"completed","createdAt":"2026-12-08T10:00:00Z"},
            {"id":"s2","state":"running","filesSeen":40,"createdAt":"2026-12-09T15:00:00Z"}]}"""))
        val run = client.startScan("l1")
        val r = server.takeRequest()
        assertEquals("POST", r.method)
        assertEquals("/api/v1/admin/libraries/l1/scans", r.path)
        assertEquals("""{"verify":false}""", r.body.readUtf8())
        assertTrue(run.active)
        val latest = client.libraryScans("l1").latest!!
        assertEquals("s2", latest.id)
        assertTrue(latest.active)
    }
}
