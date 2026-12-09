package com.litara.core.litara

import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.File
import java.nio.file.Files

/** The Notes tab's book filter and edits, and deciding kept changes on the phone, against a scripted server. */
class NotesConflictsTest {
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

    private fun conflict(kind: String, candidate: String) = LPersonalConflict("c1", kind, "r1", "e1", "stale_revision", "1", "2",
        if (candidate == "null") JsonNull else Json.parseToJsonElement(candidate) as JsonElement, "2026-12-09T10:00:00Z", null)

    @Test
    fun `kept changes are read for every kind`() {
        val edit = keptChange(conflict("annotation", """{"operationId":"o","baseRevision":"1","capturedAt":"t",
            "data":{"kind":"note","quote":"Q","text":"mine","anchor":{}}}"""))
        assertEquals(KeptChange.What.ANNOTATION_EDIT, edit.what)
        assertEquals("Q", edit.quote)
        assertEquals("mine", edit.text)
        assertEquals(KeptChange.What.ANNOTATION_DELETE, keptChange(conflict("annotation", """{"operationId":"o","baseRevision":"1","capturedAt":"t"}""")).what)
        assertEquals("Sci-fi", keptChange(conflict("shelf", """{"data":{"name":"Sci-fi"}}""")).name)
        assertEquals(KeptChange.What.SHELF_DELETE, keptChange(conflict("shelf", """{"baseRevision":"1"}""")).what)
        assertEquals(KeptChange.What.MEMBERSHIP_REMOVE, keptChange(conflict("membership", """{"action":"remove","titleId":"t"}""")).what)
        assertEquals(KeptChange.What.MEMBERSHIP_ADD, keptChange(conflict("membership", """{"action":"add","titleId":"t"}""")).what)
        assertEquals(KeptChange.What.SHELF_ORDER, keptChange(conflict("shelf-order", """{"visibleTitleIds":[]}""")).what)
        assertEquals(KeptChange.What.OTHER, keptChange(conflict("future-kind", "null")).what)
        assertTrue(needsContentVersion(conflict("annotation", "null")))
        assertFalse(needsContentVersion(conflict("shelf", "null")))
    }

    @Test
    fun `notes filter by book and list the books`() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[],"total":0,"page":0,"size":50}"""))
        server.enqueue(MockResponse().setBody("""{"items":[{"titleId":"t1","title":"Dauntless","authors":["Jack Campbell"],"annotations":3}]}"""))
        client.notes(0, kind = "note", titleId = "t1")
        assertEquals("/api/v1/annotations?page=0&size=50&kind=note&titleId=t1", server.takeRequest().path)
        val books = client.annotatedTitles()
        assertEquals("/api/v1/annotations/titles", server.takeRequest().path)
        assertEquals(3L, books.single().annotations)
    }

    @Test
    fun `a note edit changes only its words`() {
        val data = LAnnotationData("note", LEditionAnchor("f1", "v1", LLocator.FoliateCfi("epubcfi(/6/2)")), null, "old", "Quote", "yellow")
        val a = LAnnotation("a1", "e1", "4", false, data, "2026-12-09T10:00:00Z")
        val w = noteTextWrite(a, "new", now = "2026-12-09T11:00:00Z", id = "op")!!
        assertEquals("4", w.baseRevision)
        assertEquals(data.copy(text = "new"), w.data)
    }

    @Test
    fun `a kept bookmark change is settled with the bookmark's current revision`() = runBlocking {
        val dir = Files.createTempDirectory("bm").toFile()
        val store = AudioBookmarkStore(dir)
        val data = LAudioBookmarkData("f1", "v1", 1000, "l1", "Mine")
        store.put(LocalAudioBookmark("b1", data, "2026-12-09T10:00:00Z", false, "3", null, "stale_revision"))
        server.enqueue(MockResponse().setBody("""{"items":[{"id":"k1","bookmarkId":"b1","reason":"stale_revision","candidate":null,
            "baseRevision":"2","currentRevision":"3","createdAt":"2026-12-09T10:00:00Z"}]}"""))
        server.enqueue(MockResponse().setBody("""{"id":"b1","recordingId":"r1","revision":"4","deleted":false,"data":null,"available":true,"createdAt":"x","updatedAt":"x"}"""))
        server.enqueue(MockResponse().setResponseCode(204))
        server.enqueue(MockResponse().setBody("""{"items":[],"total":0,"page":0,"size":200}"""))
        AudioBookmarkSync(client, "r1", store).resolve("b1", useMine = true)
        assertEquals("/api/v1/recordings/r1/bookmark-conflicts", server.takeRequest().path)
        assertEquals("/api/v1/recordings/r1/bookmarks/b1", server.takeRequest().path)
        val r = server.takeRequest()
        assertEquals("/api/v1/recordings/r1/bookmark-conflicts/k1/resolve", r.path)
        val body = Json.parseToJsonElement(r.body.readUtf8()).toString()
        assertTrue(body, body.contains("\"choice\":\"use_candidate\"") && body.contains("\"baseRevision\":\"4\""))
        assertEquals(null, store.get("b1")?.conflict)
        File(dir.path).deleteRecursively()
        Unit
    }
}
