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

/** Devices, connected apps and sending to an e-reader against a scripted server. */
class AccountTest {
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
    fun `sessions are listed and one is signed out`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"s1","deviceName":"Pixel","client":"native","createdAt":"a","lastUsedAt":"b",
            "idleExpiresAt":"c","absoluteExpiresAt":"d","current":true}]}"""))
        server.enqueue(MockResponse().setResponseCode(204))
        assertTrue(client.sessions().single().current)
        assertEquals("/api/v1/sessions", server.takeRequest().path)
        client.revokeSession("s2")
        val r = server.takeRequest()
        assertEquals("DELETE", r.method)
        assertEquals("/api/v1/sessions/s2", r.path)
    }

    @Test
    fun `connected apps name what they may do now`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"a1","clientName":"Claude","verified":true,"userId":"u","username":"j",
            "displayName":"J","capabilities":["library:read","upkeep:scan"],"effective":["library:read"],"createdAt":"x"}],
            "capabilities":[{"name":"library:read","tier":"read","title":"Read the library","description":"","defaultOn":true},
            {"name":"upkeep:scan","tier":"act","title":"Start scans","description":"","defaultOn":false}]}"""))
        server.enqueue(MockResponse().setResponseCode(204))
        val list = client.agentConnections()
        assertEquals(listOf("Read the library"), list.allowed(list.items!!.single()))
        server.takeRequest()
        client.revokeAgentConnection("a1")
        val r = server.takeRequest()
        assertEquals("DELETE", r.method)
        assertEquals("/api/v1/agent-connections/a1", r.path)
    }

    @Test
    fun `a file is sent to the chosen recipient through the chosen transport`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"r1","revision":"2","deleted":false,"data":{"name":"Kindle","address":"k@x.com"}},
            {"id":"r2","revision":"3","deleted":true,"data":null}]}"""))
        server.enqueue(MockResponse().setBody("""{"id":"d1","revision":"1","fileId":"f1","contentVersion":"v1","recipientId":"r1",
            "recipientName":"Kindle","recipientAddress":"k@x.com","transport":"personal","state":"queued","attempts":0,
            "createdAt":"x","updatedAt":"x","code":null,"resendOf":null}"""))
        server.enqueue(MockResponse().setBody("""{"id":"d1","revision":"2","state":"cancelled"}"""))
        val recipients = client.deliveryRecipients().usable
        assertEquals(listOf("r1"), recipients.map { it.id })
        server.takeRequest()
        val d = client.createDelivery(LDeliveryCreate("op", "f1", "v1", "r1", "2", "personal", "5"))
        val r = server.takeRequest()
        assertEquals("/api/v1/deliveries", r.path)
        assertEquals("""{"operationId":"op","fileId":"f1","contentVersion":"v1","recipientId":"r1","recipientRevision":"2",""" +
            """"transport":"personal","transportRevision":"5","resendOf":null,"acknowledgePossibleDuplicate":false}""", r.body.readUtf8())
        assertTrue(d.active)
        val c = client.cancelDelivery(d, "op2")
        val cancel = server.takeRequest()
        assertEquals("/api/v1/deliveries/d1/cancel", cancel.path)
        assertEquals("""{"operationId":"op2","baseRevision":"1"}""", cancel.body.readUtf8())
        assertFalse(c.active)
    }
}
