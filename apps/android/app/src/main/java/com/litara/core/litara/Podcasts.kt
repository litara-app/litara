package com.litara.core.litara

import kotlinx.serialization.Serializable

// Podcasts (ADR-0126). Podcasts live in libraries that hold podcasts; the server downloads every episode it plays.

@Serializable
data class LPodcast(
    val id: String,
    val libraryId: String,
    val feedUrl: String? = null,
    val title: String,
    val description: String? = null,
    val author: String? = null,
    val websiteUrl: String? = null,
    val hasArtwork: Boolean = false,
    val refreshIntervalMinutes: Int = 60,
    val downloadPolicy: String = "manual",
    val retentionPolicy: String = "keep_all",
    val keepLatestN: Int? = null,
    val subscribed: Boolean = true,
    val lastRefreshedAt: String? = null,
    val nextRefreshAt: String? = null,
    val lastError: String? = null,
    val episodeCount: Long = 0,
    val downloadedCount: Long = 0,
    val unlistenedCount: Long = 0,
    val canManage: Boolean = false,
)

/** Whether the server checks a podcast's feed: subscribed, made from a folder with no feed (ADR-0143), or unsubscribed. */
enum class PodcastSubscription { SUBSCRIBED, NO_FEED, NOT_SUBSCRIBED }

val LPodcast.subscription: PodcastSubscription
    get() = when {
        subscribed -> PodcastSubscription.SUBSCRIBED
        feedUrl.isNullOrBlank() -> PodcastSubscription.NO_FEED
        else -> PodcastSubscription.NOT_SUBSCRIBED
    }

@Serializable
data class LPodcastList(val items: List<LPodcast> = emptyList())

@Serializable
data class LSubscribePodcast(val libraryId: String, val feedUrl: String)

@Serializable
data class LPodcastEpisode(
    val id: String,
    val podcastId: String,
    val title: String,
    val description: String? = null,
    val publishedAt: String? = null,
    val durationMs: Long? = null,
    val downloadStatus: String = "not_downloaded",
    val downloadError: String? = null,
    val downloadable: Boolean = false,
    val fileSize: Long? = null,
    val mime: String? = null,
    val contentVersion: String? = null,
    val positionMs: Long = 0,
    val listened: Boolean = false,
    val progressUpdatedAt: String? = null,
) {
    /** Only a downloaded episode can be played: the server keeps every episode it plays (ADR-0126). */
    val playable: Boolean get() = downloadStatus == "downloaded" && contentVersion != null
    val inProgress: Boolean get() = downloadStatus == "pending" || downloadStatus == "downloading"
}

@Serializable
data class LPodcastEpisodeList(val items: List<LPodcastEpisode> = emptyList(), val total: Long = 0, val page: Long = 0, val size: Long = 0)

/**
 * [listened] left null lets the server mark it finished at 95% of the duration. [recordedAt] (ISO-8601) is when the
 * place was recorded on the phone: the server ignores a place older than the one it keeps.
 */
@Serializable
data class LEpisodeProgress(val positionMs: Long, val listened: Boolean? = null, val recordedAt: String? = null)

@Serializable
data class LLibraryContent(val id: String, val name: String, val content: String? = null)

@Serializable
data class LLibraryContents(val items: List<LLibraryContent> = emptyList())

/** Episodes to list: every one, only downloaded ones, or downloaded ones not yet finished. */
enum class EpisodeShow(val wire: String) { ALL("all"), DOWNLOADED("downloaded"), UNLISTENED("unlistened") }
