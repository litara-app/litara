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
import java.time.ZoneId

/** Title details, your review and dates, the reading log and paper reading (ADR-0116) against a scripted server. */
class TitleDetailsTest {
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
    fun `typed dates are kept as noon in the reader's zone`() {
        val ny = ZoneId.of("America/New_York")
        assertEquals("2026-11-03T17:00:00Z", typedDateToIso("2026-11-03", ny))
        assertEquals("2026-11-03", isoToTypedDate("2026-11-03T17:00:00Z", ny))
        assertNull(typedDateToIso("3 Nov", ny))
        assertNull(typedDateToIso("", ny))
        assertEquals("", isoToTypedDate(null, ny))
    }

    @Test
    fun `your own dates win over the ones from your reading`() {
        val p = LTitlePersonal("t", "1", LTitlePersonalData(startedAt = "2026-01-01T12:00:00Z"),
            derivedStartedAt = "2025-12-01T12:00:00Z", derivedFinishedAt = "2026-02-01T12:00:00Z")
        assertEquals("2026-01-01T12:00:00Z", p.startedAt)
        assertEquals("2026-02-01T12:00:00Z", p.finishedAt)
    }

    @Test
    fun `sessions and finishes come newest first with paper words mapped`() {
        val sessions = sessionLog(
            listOf(LReadingSession(id = "r1", editionId = "e1", startedAt = "2026-12-01T10:00:00Z", activeSeconds = 600)),
            listOf(LListeningSession(id = "l1", recordingId = "a1", startedAt = "2026-12-02T10:00:00Z", listenedSeconds = 900)),
            { "EPUB" }, { "M4B" })
        assertEquals(listOf("l1", "r1"), sessions.map { it.key })
        assertEquals(LogLine.Kind.LISTENED, sessions.first().what)
        val events = historyLog(
            listOf(LHistoryEntry("h1", "manual_finish", "2026-12-01T00:00:00Z", editionId = "e1")),
            emptyList(),
            listOf(LHistoryEntry("p1", "finished", "2026-12-05T00:00:00Z", copyId = "c1"),
                LHistoryEntry("p2", "unfinished", "2026-12-06T00:00:00Z", copyId = "c1")),
            { "EPUB" }, { "M4B" }, "Paper copy")
        assertEquals(listOf("p2", "p1", "h1"), events.map { it.key })
        assertEquals(listOf("manual_unfinish", "manual_finish", "manual_finish"), events.map { it.event })
        assertEquals("Paper copy", events.first().source)
    }

    @Test
    fun `title details carry the synopsis`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"title":{"id":"t1","title":"Dauntless","editionCount":1,"recordingCount":0,"lastActivityAt":null,
            "physicalCopyCount":1},"description":"Black Jack returns.","publisher":"Ace","published":"2006-06-27",
            "editionsPath":"/x","recordingsPath":"/y"}"""))
        val d = client.title("t1")
        assertEquals("Black Jack returns.", d.description)
        assertEquals("Ace", d.publisher)
    }

    @Test
    fun `paper reading is read and written with its revision`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"c1","titleId":"t1","libraryId":"l","binding":"paperback","location":"Den"}],"total":1}"""))
        server.enqueue(MockResponse().setBody("""{"copyId":"c1","revision":"3","status":"not_started"}"""))
        server.enqueue(MockResponse().setBody("""{"copyId":"c1","revision":"4","status":"reading"}"""))
        val copies = client.physicalCopies("t1")
        assertEquals("/api/v1/titles/t1/physical-copies?size=100", server.takeRequest().path)
        assertEquals("Den", copies.items.single().location)
        val reading = client.paperReading("c1")
        assertEquals("/api/v1/physical-copies/c1/reading", server.takeRequest().path)
        val edits = PersonalEdits(now = { "2026-12-09T15:00:00Z" }, newId = { "00000000-0000-0000-0000-000000000001" })
        val saved = edits.setPaperReading(client, reading, "reading")
        val put = server.takeRequest()
        assertEquals("PUT", put.method)
        assertEquals("/api/v1/physical-copies/c1/reading", put.path)
        assertEquals("""{"operationId":"00000000-0000-0000-0000-000000000001","baseRevision":"3","status":"reading",""" +
            """"capturedAt":"2026-12-09T15:00:00Z","page":null}""", put.body.readUtf8())
        assertEquals("4", saved.revision)
    }

    @Test
    fun `the reading log asks for each history`() = runBlocking {
        repeat(5) { server.enqueue(MockResponse().setBody("""{"items":[],"total":0}""")) }
        client.readingSessions("t1"); client.listeningSessions("t1"); client.readingHistory("t1"); client.listeningHistory("t1"); client.paperHistory("t1")
        assertEquals(listOf("/api/v1/titles/t1/reading-sessions?size=50", "/api/v1/titles/t1/listening-sessions?size=50",
            "/api/v1/titles/t1/reading-history?size=100", "/api/v1/titles/t1/history?size=100", "/api/v1/titles/t1/paper-history?size=100"),
            List(5) { server.takeRequest().path })
    }

    @Test
    fun `a status pick is sent only when it changes, and other writes leave the stored pick alone`() = runBlocking {
        val answer = """{"titleId":"t1","revision":"5","data":{"ratingHalves":null,"review":"","startedAt":null,"finishedAt":null,"readingStatus":"on_hold"},""" +
            """"readingStatus":"on_hold"}"""
        repeat(3) { server.enqueue(MockResponse().setBody(answer)) }
        val edits = PersonalEdits(now = { "2026-12-14T15:00:00Z" }, newId = { "00000000-0000-0000-0000-000000000001" })
        val current = LTitlePersonal("t1", "4", LTitlePersonalData(readingStatus = "want_to_read"), readingStatus = "reading")
        assertEquals(false, current.statusPicked) // reading moved the pick on
        val saved = edits.setStatus(client, current, "on_hold")
        assertEquals(""""readingStatus":"on_hold"""", Regex(""""readingStatus":"[a-z_]+"""").find(server.takeRequest().body.readUtf8())?.value)
        assertEquals(true, saved.statusPicked)
        edits.rate(client, saved, 8)
        assertEquals(false, server.takeRequest().body.readUtf8().contains("readingStatus"))
        edits.setStatus(client, saved, "automatic")
        assertEquals(true, server.takeRequest().body.readUtf8().contains(""""readingStatus":"automatic""""))
    }

    @Test
    fun `book facts take the first value any book has, and the rating from a rated edition`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"editionId":"e1","addedAt":"2026-01-01T00:00:00Z","publisher":null,"published":null,"pageCount":null,""" +
            """"isbn":null,"description":null,"publicRating":4.060975609756097,"publicRatingCount":1234,"hardcoverId":"hc1"}"""))
        server.enqueue(MockResponse().setBody("""{"recordingId":"r1","addedAt":"2026-01-01T00:00:00Z","isbn":"9780000000001"}"""))
        val e = client.editionDetails("e1")
        assertEquals("/api/v1/editions/e1/details", server.takeRequest().path)
        val r = client.recordingDetails("r1")
        assertEquals("/api/v1/recordings/r1/details", server.takeRequest().path)
        val facts = BookFacts.of(listOf(e, LEditionDetails("e2", pageCount = 320)), listOf(r))
        assertEquals(BookFacts(320, "9780000000001", 4.060975609756097, 1234, hardcover = true), facts)
        assertEquals("4.061", averageWords(facts.rating!!))
        assertEquals("4.5", averageWords(4.5))
        assertEquals("4", averageWords(4.0))
    }
}
