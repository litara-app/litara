package com.litara.core.litara

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Podcast data kept on the phone (ADR-0126): unsent places, copies, automatic choices and the last episode. */
class PodcastStoreTest {
    @get:Rule val tmp = TemporaryFolder()

    private fun ep(id: String, listened: Boolean = false, status: String = "downloaded", version: String? = "v1", size: Long? = 4, position: Long = 0) =
        LPodcastEpisode(id = id, podcastId = "p", title = id, downloadStatus = status, downloadable = true, contentVersion = version,
            fileSize = size, listened = listened, positionMs = position)

    @Test
    fun `places survive a restart, keep a finished mark, and are removed only when the sent one is still the newest`() {
        val root = tmp.newFolder()
        val a = PodcastStore(root)
        a.putPlace("e", PendingPlace(1000, listened = true, recordedAt = "2026-12-03T10:00:00Z"))
        a.putPlace("e", PendingPlace(2000, recordedAt = "2026-12-03T10:00:05Z"))
        val b = PodcastStore(root) // the app was restarted
        val kept = b.places()["e"]!!
        assertEquals(2000, kept.positionMs)
        assertEquals(true, kept.listened)
        b.removePlace("e", kept.copy(positionMs = 1)) // an older send answering late
        assertNotNull(b.places()["e"])
        b.removePlace("e", kept)
        assertTrue(b.places().isEmpty())
    }

    @Test
    fun `a copy counts only when published and complete, and a new version replaces the old audio`() {
        val s = PodcastStore(tmp.newFolder())
        val first = ep("e")
        s.stagingFile(first).writeBytes(byteArrayOf(1, 2, 3, 4))
        assertNull(s.phoneEpisode("e"))
        s.publish(PhoneEpisode(first, "Show"))
        assertNotNull(s.audio(s.phoneEpisode("e")!!))

        val second = ep("e", version = "v2", size = 2)
        val v2 = s.stagingFile(second).apply { writeBytes(byteArrayOf(9, 9)) }
        s.publish(PhoneEpisode(second, "Show", automatic = true))
        assertEquals(listOf(v2.name), v2.parentFile!!.listFiles()!!.filter { it.name.endsWith(".bin") }.map { it.name })
        assertEquals(1, s.phoneEpisodes().size)

        s.update("e") { it.copy(episode = it.episode.copy(positionMs = 500)) }
        assertEquals(500, s.phoneEpisode("e")!!.episode.positionMs)
        s.delete("e")
        assertTrue(s.phoneEpisodes().isEmpty())
    }

    @Test
    fun `an id from the server never leaves the podcast folder`() {
        val root = tmp.newFolder()
        val f = PodcastStore(root).stagingFile(ep("../../escape", version = "../x"))
        assertTrue(f.canonicalPath.startsWith(root.canonicalPath))
    }

    @Test
    fun `automatic download copies the newest unfinished episodes and asks the server for the rest`() {
        val listed = listOf(
            ep("new1", status = "not_downloaded", version = null),
            ep("new2", listened = true),
            ep("new3", status = "downloading", version = null),
            ep("new4"),
            ep("new5"),
            ep("old"),
        )
        val plan = automaticPlan(listed, onPhone = setOf("new4"), keep = 3)
        assertEquals(listOf("new1"), plan.askServer.map { it.id })
        assertEquals(emptyList<String>(), plan.copy.map { it.id }) // new3 is downloading on the server; new4 is already here
        val later = automaticPlan(listed.map { if (it.id == "new3") ep("new3") else it }, onPhone = setOf("new4"), keep = 3)
        assertEquals(listOf("new3"), later.copy.map { it.id })
    }

    @Test
    fun `automatic choices and the last episode are kept`() {
        val root = tmp.newFolder()
        PodcastStore(root).apply {
            setAutomatic("p1", true)
            setAutomatic("p2", true)
            setAutomatic("p1", false)
            setLast(LastEpisode("e", "p2", 42))
        }
        val s = PodcastStore(root)
        assertEquals(setOf("p2"), s.automaticPodcasts())
        assertEquals(LastEpisode("e", "p2", 42), s.last())
    }
}
