package com.litara.feature.litara

import android.content.Context
import android.net.Uri
import android.util.Log
import androidx.hilt.work.HiltWorker
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.litara.core.litara.EpisodeShow
import com.litara.core.litara.LEpisodeProgress
import com.litara.core.litara.LPodcast
import com.litara.core.litara.LPodcastEpisode
import com.litara.core.litara.LastEpisode
import com.litara.core.litara.LitaraHttpException
import com.litara.core.litara.PendingPlace
import com.litara.core.litara.PhoneEpisode
import com.litara.core.litara.PodcastStore
import com.litara.core.litara.automaticPlan
import com.litara.feature.player.EpisodeRestore
import com.litara.feature.player.PodcastPlayback
import dagger.assisted.Assisted
import dagger.assisted.AssistedInject
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import java.time.Instant
import java.util.concurrent.TimeUnit
import javax.inject.Inject
import javax.inject.Singleton

/** What the podcast pages show about copies on this phone. */
data class PhoneCopies(
    val onPhone: Map<String, PhoneEpisode> = emptyMap(),
    val copying: Set<String> = emptySet(),
    /** Episode ID to why its copy failed; cleared on the next try. */
    val failed: Map<String, String> = emptyMap(),
    val automatic: Set<String> = emptySet(),
)

/**
 * Podcasts on this phone (ADR-0126): places kept until the server has them, episode copies for listening without a
 * network, automatic copying of new episodes on Wi-Fi, and the episode to reopen at launch. Everything is kept per
 * account, in that account's scope.
 */
@Singleton
class PodcastLocal @Inject constructor(
    @ApplicationContext private val context: Context,
    private val repo: LitaraRepository,
) : PodcastPlayback {
    private val lock = Mutex()
    private val copyLock = Mutex()
    private val _saved = MutableSharedFlow<String>(extraBufferCapacity = 8)
    private val _copies = MutableStateFlow(PhoneCopies())

    /** Emits an episode's ID after the server accepted its place, so open pages can show it. */
    val saved: SharedFlow<String> = _saved.asSharedFlow()

    val copies: StateFlow<PhoneCopies> = _copies.asStateFlow()

    private fun store(): PodcastStore? = runCatching { repo.podcastStore() }.getOrNull()

    /** Reads again what is on the phone, for the active account. */
    suspend fun reload() {
        val s = lock.withLock { store()?.let { it.phoneEpisodes().associateBy { p -> p.episode.id } to it.automaticPodcasts() } }
        _copies.update { it.copy(onPhone = s?.first.orEmpty(), automatic = s?.second.orEmpty()) }
    }

    // ---- places ------------------------------------------------------------------------------------

    override suspend fun save(episodeId: String, progress: LEpisodeProgress) {
        val place = PendingPlace(progress.positionMs, progress.listened, Instant.now().toString())
        lock.withLock {
            val s = store() ?: return
            s.putPlace(episodeId, place)
            // The copy shows where listening stopped even without a network.
            s.update(episodeId) { p -> p.copy(episode = p.episode.copy(positionMs = place.positionMs, listened = place.listened ?: p.episode.listened)) }
        }
        if (flushPlaces()) LitaraSyncWorker.schedule(context)
    }

    /** Sends every waiting place, oldest knowledge first. True while some remain. */
    suspend fun flushPlaces(): Boolean {
        val client = repo.clientOrNull()
        val waiting = lock.withLock { store()?.places() }.orEmpty()
        if (client == null) return waiting.isNotEmpty()
        for ((id, p) in waiting) {
            try {
                val now = client.putEpisodeProgress(id, LEpisodeProgress(p.positionMs, p.listened, p.recordedAt))
                lock.withLock {
                    val s = store() ?: return@withLock
                    s.removePlace(id, p)
                    // The server's answer is the kept place, which may be newer than this one.
                    s.update(id) { copy -> copy.copy(episode = copy.episode.copy(positionMs = now.positionMs, listened = now.listened)) }
                }
                _saved.tryEmit(id)
                if (now.listened) removeFinishedAutomatic(id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: LitaraHttpException) {
                // The episode is gone or no longer this account's: there is nothing to keep the place for.
                Log.w(TAG, "episode place refused: ${e.status} ${e.problem.code}")
                lock.withLock { store()?.removePlace(id, p) }
            } catch (e: Exception) {
                Log.i(TAG, "episode places kept to send later: ${e.javaClass.simpleName}")
                return true
            }
        }
        return lock.withLock { store()?.places()?.isNotEmpty() ?: false }
    }

    // ---- last played --------------------------------------------------------------------------------

    override suspend fun played(episodeId: String, podcastId: String) {
        lock.withLock { store()?.setLast(LastEpisode(episodeId, podcastId, System.currentTimeMillis())) }
    }

    override suspend fun lastPlayed(): EpisodeRestore? {
        val (last, copy, pending) = lock.withLock {
            val s = store() ?: return null
            val l = s.last() ?: return null
            Triple(l, s.phoneEpisode(l.episodeId), s.places()[l.episodeId])
        }
        val client = repo.clientOrNull()
        val fresh = client?.let { c -> withTimeoutOrNull(LOOKUP_MS) { runCatching { c.podcastEpisode(last.episodeId) }.getOrNull() } }
        var ep = fresh ?: copy?.episode ?: return null
        // A place still waiting on the phone is newer than what the server has.
        if (pending != null) ep = ep.copy(positionMs = pending.positionMs, listened = pending.listened ?: ep.listened)
        if (ep.listened) return null
        val podcast = client?.let { c -> withTimeoutOrNull(LOOKUP_MS) { runCatching { c.podcast(last.podcastId) }.getOrNull() } }
            ?: copy?.let { LPodcast(id = last.podcastId, libraryId = "", title = it.podcastTitle, hasArtwork = it.podcastHasArtwork) }
            ?: return null
        val audio = localAudioUri(ep.id) ?: ep.contentVersion?.takeIf { ep.playable }?.let { v -> client?.episodeAudioUrl(ep.id, v) } ?: return null
        val art = if (podcast.hasArtwork) client?.podcastArtworkUrl(podcast.id) else null
        return EpisodeRestore(ep, podcast, audio, art, last.playedAtMs)
    }

    override fun artworkLoader(): coil.ImageLoader? = repo.clientOrNull()?.let { repo.coverLoader() }

    // ---- copies on the phone ----------------------------------------------------------------------

    /** A file URI for the episode's copy on this phone, when it is complete. */
    suspend fun localAudioUri(episodeId: String): String? = lock.withLock {
        store()?.let { s -> s.phoneEpisode(episodeId)?.let { s.audio(it) } }?.let { Uri.fromFile(it).toString() }
    }

    /** Copies a downloaded episode to the phone. False when it could not be copied now (the reason is in [copies]). */
    suspend fun copyToPhone(ep: LPodcastEpisode, podcast: LPodcast, automatic: Boolean): Boolean {
        if (!ep.playable) return false
        _copies.update { it.copy(copying = it.copying + ep.id, failed = it.failed - ep.id) }
        return try {
            copyLock.withLock {
                val s = lock.withLock { store() } ?: return false
                val existing = lock.withLock { s.phoneEpisode(ep.id) }
                if (existing != null && existing.episode.contentVersion == ep.contentVersion) {
                    // Asked for by hand: the copy now stays even after it is finished.
                    if (!automatic && existing.automatic) lock.withLock { s.update(ep.id) { it.copy(automatic = false) } }
                    return true
                }
                repo.copyEpisode(ep, s.stagingFile(ep), automatic)
                lock.withLock { s.publish(PhoneEpisode(ep, podcast.title, podcast.hasArtwork, automatic)) }
                true
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "episode copy failed: ${e.javaClass.simpleName}")
            val why = when (e) {
                is MeteredNetworkException -> "wifi"
                is LitaraHttpException -> e.problem.code.ifEmpty { "HTTP ${e.status}" }
                else -> e.javaClass.simpleName
            }
            _copies.update { it.copy(failed = it.failed + (ep.id to why)) }
            false
        } finally {
            _copies.update { it.copy(copying = it.copying - ep.id) }
            reload()
        }
    }

    suspend fun removeFromPhone(episodeId: String) {
        copyLock.withLock { lock.withLock { store()?.delete(episodeId) } }
        reload()
    }

    private suspend fun removeFinishedAutomatic(episodeId: String) {
        val removed = copyLock.withLock {
            lock.withLock {
                val s = store() ?: return@withLock false
                val copy = s.phoneEpisode(episodeId)
                if (copy?.automatic == true) { s.delete(episodeId); true } else false
            }
        }
        if (removed) reload()
    }

    // ---- automatic download --------------------------------------------------------------------------

    suspend fun setAutomatic(podcastId: String, on: Boolean) {
        val any = lock.withLock {
            val s = store() ?: return
            s.setAutomatic(podcastId, on)
            s.automaticPodcasts().isNotEmpty()
        }
        PodcastAutoDownloadWorker.schedule(context, any)
        if (on) PodcastAutoDownloadWorker.runSoon(context)
        reload()
    }

    /**
     * For each podcast set to download automatically: asks the server for its newest unfinished episodes it lacks,
     * copies the ones it has to the phone, and removes automatic copies that were finished or have fallen out of the
     * newest and were never started. True when it should be tried again.
     */
    suspend fun runAutomatic(): Boolean {
        val client = repo.clientOrNull() ?: return false
        val podcasts = lock.withLock { store()?.automaticPodcasts() }.orEmpty()
        var again = false
        for (podcastId in podcasts) {
            try {
                val podcast = client.podcast(podcastId)
                val listed = client.podcastEpisodes(podcastId, 0, LIST_SIZE, EpisodeShow.ALL).items
                val mine = lock.withLock { store()?.phoneEpisodes() }.orEmpty().filter { it.episode.podcastId == podcastId }
                val plan = automaticPlan(listed, mine.map { it.episode.id }.toSet(), KEEP_NEWEST)
                for (ep in plan.askServer) runCatching { client.downloadEpisode(ep.id) }
                if (plan.askServer.isNotEmpty()) again = true // copied on a later run, once the server has them
                for (ep in plan.copy) if (!copyToPhone(ep, podcast, automatic = true)) again = true
                val keep = listed.filter { !it.listened }.take(KEEP_NEWEST).map { it.id }.toSet()
                val byId = listed.associateBy { it.id }
                for (copy in mine.filter { it.automatic }) {
                    val now = byId[copy.episode.id]
                    val finished = now?.listened ?: copy.episode.listened
                    val started = (now?.positionMs ?: copy.episode.positionMs) > 0
                    if (finished || (copy.episode.id !in keep && !started)) removeFromPhone(copy.episode.id)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: LitaraHttpException) {
                if (e.status == 404 || e.status == 403) setAutomatic(podcastId, false) // gone, or no longer this account's
            } catch (e: Exception) {
                Log.i(TAG, "automatic podcast download stopped: ${e.javaClass.simpleName}")
                again = true
            }
        }
        return again
    }

    companion object {
        private const val TAG = "LitaraPodcasts"
        private const val LOOKUP_MS = 4_000L
        /** How many of a podcast's newest unfinished episodes automatic download keeps on the phone. */
        const val KEEP_NEWEST = 3
        private const val LIST_SIZE = 20
    }
}

/**
 * Copies new episodes of podcasts set to download automatically, only on an unmetered network (Wi-Fi) and when the
 * battery is not low. Runs about every hour while any podcast is set to; the server checks feeds on its own schedule.
 */
@HiltWorker
class PodcastAutoDownloadWorker @AssistedInject constructor(
    @Assisted appContext: Context,
    @Assisted params: WorkerParameters,
    private val podcasts: PodcastLocal,
) : CoroutineWorker(appContext, params) {
    override suspend fun doWork(): Result {
        podcasts.flushPlaces()
        val again = podcasts.runAutomatic()
        // The periodic run comes back by itself; a one-off run retries with backoff.
        return if (again && tags.contains(ONCE)) Result.retry() else Result.success()
    }

    companion object {
        private const val PERIODIC = "litara-podcast-auto"
        private const val ONCE = "litara-podcast-auto-once"

        private fun constraints() = Constraints.Builder()
            .setRequiredNetworkType(NetworkType.UNMETERED)
            .setRequiresBatteryNotLow(true)
            .setRequiresStorageNotLow(true)
            .build()

        fun schedule(context: Context, any: Boolean) {
            val wm = WorkManager.getInstance(context)
            if (!any) {
                wm.cancelUniqueWork(PERIODIC)
                return
            }
            val request = PeriodicWorkRequestBuilder<PodcastAutoDownloadWorker>(1, TimeUnit.HOURS)
                .setConstraints(constraints())
                .build()
            wm.enqueueUniquePeriodicWork(PERIODIC, ExistingPeriodicWorkPolicy.KEEP, request)
        }

        /** A run as soon as there is Wi-Fi, after a podcast was set to download automatically. */
        fun runSoon(context: Context) {
            val request = OneTimeWorkRequestBuilder<PodcastAutoDownloadWorker>()
                .setConstraints(constraints())
                .addTag(ONCE)
                .setBackoffCriteria(androidx.work.BackoffPolicy.EXPONENTIAL, 5, TimeUnit.MINUTES)
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork(ONCE, ExistingWorkPolicy.REPLACE, request)
        }
    }
}
