package com.litara.core.litara

import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.SetSerializer
import kotlinx.serialization.builtins.serializer
import java.io.File

/** A place not yet accepted by the server, with when it was recorded so a late one cannot undo later listening. */
@Serializable
data class PendingPlace(val positionMs: Long, val listened: Boolean? = null, val recordedAt: String)

/** An episode copied to this phone: the episode as it was then, enough of its podcast to show and play it, and how it came. */
@Serializable
data class PhoneEpisode(
    val episode: LPodcastEpisode,
    val podcastTitle: String,
    val podcastHasArtwork: Boolean = false,
    /** Copied by automatic download; such copies are removed once finished. Copies asked for stay until removed. */
    val automatic: Boolean = false,
)

@Serializable
data class LastEpisode(val episodeId: String, val podcastId: String, val playedAtMs: Long)

/**
 * One account's podcast data on this phone (ADR-0126), under a folder of that account's scope: unsent places, episode
 * copies, which podcasts download automatically, and the episode played last. Not thread-safe: callers serialize.
 */
class PodcastStore(private val root: File) {
    private val placesFile get() = File(root, "pending-places.json")
    private val autoFile get() = File(root, "auto.json")
    private val lastFile get() = File(root, "last.json")
    private fun episodeDir(id: String) = File(root, "ep/${safe(id)}")

    // ---- places ---------------------------------------------------------------------------------

    private val placesSerializer = MapSerializer(String.serializer(), PendingPlace.serializer())

    fun places(): Map<String, PendingPlace> =
        placesFile.takeIf { it.exists() }?.let { runCatching { LitaraJson.decodeFromString(placesSerializer, it.readText()) }.getOrNull() }.orEmpty()

    /** Keeps the newest place of each episode; a finished mark survives a plain place recorded after it. */
    fun putPlace(episodeId: String, place: PendingPlace) {
        val all = places().toMutableMap()
        val earlier = all[episodeId]
        all[episodeId] = if (earlier?.listened == true && place.listened == null) place.copy(listened = true) else place
        writePlaces(all)
    }

    /** Forgets the place once sent, unless a newer one was recorded meanwhile. */
    fun removePlace(episodeId: String, sent: PendingPlace) {
        val all = places().toMutableMap()
        if (all[episodeId] == sent) {
            all.remove(episodeId)
            writePlaces(all)
        }
    }

    private fun writePlaces(all: Map<String, PendingPlace>) {
        root.mkdirs()
        if (all.isEmpty()) placesFile.delete() else AtomicFile.write(placesFile, LitaraJson.encodeToString(placesSerializer, all))
    }

    // ---- phone copies -------------------------------------------------------------------------

    fun phoneEpisodes(): List<PhoneEpisode> =
        File(root, "ep").listFiles { f -> f.isDirectory }.orEmpty().mapNotNull { d -> read(d) }.filter { audio(it) != null }

    fun phoneEpisode(episodeId: String): PhoneEpisode? = read(episodeDir(episodeId))?.takeIf { audio(it) != null }

    /** The copy's audio file, when complete. */
    fun audio(p: PhoneEpisode): File? {
        val v = p.episode.contentVersion ?: return null
        val f = File(episodeDir(p.episode.id), "${safe(v)}.bin")
        return f.takeIf { it.exists() && (p.episode.fileSize == null || it.length() == p.episode.fileSize) }
    }

    /** Where a copy of [ep] is written before [publish] makes it count. */
    fun stagingFile(ep: LPodcastEpisode): File =
        File(episodeDir(ep.id).apply { mkdirs() }, "${safe(requireNotNull(ep.contentVersion))}.bin")

    /** Records a complete copy; older versions' audio of the same episode is removed afterwards. */
    fun publish(p: PhoneEpisode) {
        val dir = episodeDir(p.episode.id).apply { mkdirs() }
        AtomicFile.write(File(dir, "episode.json"), LitaraJson.encodeToString(PhoneEpisode.serializer(), p))
        val keep = "${safe(requireNotNull(p.episode.contentVersion))}.bin"
        dir.listFiles()?.filter { it.name.endsWith(".bin") && it.name != keep }?.forEach { it.delete() }
    }

    /** Updates what is kept about a copy (its place, finished state), leaving its audio alone. */
    fun update(episodeId: String, change: (PhoneEpisode) -> PhoneEpisode) {
        val dir = episodeDir(episodeId)
        val p = read(dir) ?: return
        AtomicFile.write(File(dir, "episode.json"), LitaraJson.encodeToString(PhoneEpisode.serializer(), change(p)))
    }

    fun delete(episodeId: String) {
        episodeDir(episodeId).deleteRecursively()
    }

    private fun read(dir: File): PhoneEpisode? =
        File(dir, "episode.json").takeIf { it.exists() }?.let { runCatching { LitaraJson.decodeFromString(PhoneEpisode.serializer(), it.readText()) }.getOrNull() }

    // ---- automatic download -----------------------------------------------------------------

    private val setSerializer = SetSerializer(String.serializer())

    fun automaticPodcasts(): Set<String> =
        autoFile.takeIf { it.exists() }?.let { runCatching { LitaraJson.decodeFromString(setSerializer, it.readText()) }.getOrNull() }.orEmpty()

    fun setAutomatic(podcastId: String, on: Boolean) {
        val next = if (on) automaticPodcasts() + podcastId else automaticPodcasts() - podcastId
        root.mkdirs()
        AtomicFile.write(autoFile, LitaraJson.encodeToString(setSerializer, next))
    }

    // ---- last played --------------------------------------------------------------------------

    fun last(): LastEpisode? =
        lastFile.takeIf { it.exists() }?.let { runCatching { LitaraJson.decodeFromString(LastEpisode.serializer(), it.readText()) }.getOrNull() }

    fun setLast(last: LastEpisode?) {
        root.mkdirs()
        if (last == null) lastFile.delete() else AtomicFile.write(lastFile, LitaraJson.encodeToString(LastEpisode.serializer(), last))
    }

    private companion object {
        /** IDs come from the server; only these characters reach a file name. */
        fun safe(s: String) = s.replace(Regex("[^A-Za-z0-9-]"), "_")
    }
}

/**
 * Which of a podcast's episodes automatic download keeps on the phone: the newest [keep] not finished, from the server's
 * newest-first list. [listed] are the episodes the server has downloaded; [onPhone] the IDs already copied.
 */
fun automaticPlan(listed: List<LPodcastEpisode>, onPhone: Set<String>, keep: Int): AutomaticPlan {
    val wanted = listed.filter { !it.listened }.take(keep)
    return AutomaticPlan(
        copy = wanted.filter { it.playable && it.id !in onPhone },
        askServer = wanted.filter { !it.playable && !it.inProgress && it.downloadable },
    )
}

data class AutomaticPlan(val copy: List<LPodcastEpisode>, val askServer: List<LPodcastEpisode>)
