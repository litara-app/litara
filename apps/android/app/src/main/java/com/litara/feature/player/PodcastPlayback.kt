package com.litara.feature.player

import coil.ImageLoader
import com.litara.core.litara.LEpisodeProgress
import com.litara.core.litara.LPodcast
import com.litara.core.litara.LPodcastEpisode

/** An episode the player can reopen paused at launch, when it was the last thing played on this phone. */
data class EpisodeRestore(val episode: LPodcastEpisode, val podcast: LPodcast, val audioUrl: String, val artworkUrl: String?, val playedAtMs: Long)

/**
 * What the player needs from the podcast side (ADR-0126). Separate from recordings: episodes have no revisions, and
 * their places are kept on the phone until the server has them.
 */
interface PodcastPlayback {
    /** Saves [progress] for [episodeId]; a place that cannot be sent now is kept on the phone and sent later. */
    suspend fun save(episodeId: String, progress: LEpisodeProgress)

    /** The episode started playing: remembered so it can be reopened at launch. */
    suspend fun played(episodeId: String, podcastId: String) = Unit

    /** The episode played last on this phone, ready to load; null when there is none or it cannot be played now. */
    suspend fun lastPlayed(): EpisodeRestore? = null

    /** Loads podcast artwork from the signed-in server (it needs the bearer); null when signed out. */
    fun artworkLoader(): ImageLoader? = null
}
