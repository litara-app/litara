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

/** A podcast's own settings (ADR-0126); [keepLatestN] is needed by latest_n and keep_latest_n and dropped otherwise. */
@Serializable
data class LPodcastSettings(
    val refreshIntervalMinutes: Int,
    val downloadPolicy: String,
    val retentionPolicy: String,
    val keepLatestN: Int? = null,
) {
    val needsCount: Boolean get() = downloadPolicy == "latest_n" || retentionPolicy == "keep_latest_n"

    /** What is sent: the count only where a policy uses it. Null when a policy needs a count that is missing or out of range. */
    fun forSending(): LPodcastSettings? = when {
        refreshIntervalMinutes !in 15..10_080 -> null
        needsCount && (keepLatestN == null || keepLatestN !in 1..1000) -> null
        needsCount -> this
        else -> copy(keepLatestN = null)
    }
}

val LPodcast.settings: LPodcastSettings get() = LPodcastSettings(refreshIntervalMinutes, downloadPolicy, retentionPolicy, keepLatestN)

/** How often a podcast's feed is read, in minutes, as the web offers it. */
val PODCAST_REFRESH_CHOICES = listOf(15, 30, 60, 180, 360, 720, 1440, 10_080)

@Serializable
data class LUnsubscribe(val deleteFiles: Boolean)

@Serializable
data class LAddPodcastFeed(val feedUrl: String)

@Serializable
data class LOpmlFailure(val url: String = "", val reason: String = "")

@Serializable
data class LOpmlImport(val subscribed: Long = 0, val alreadySubscribed: Long = 0, val failed: List<LOpmlFailure>? = null)

/** The podcasts shown for a chosen library; null shows every podcast library. */
fun podcastsIn(all: List<LPodcast>, libraryId: String?): List<LPodcast> =
    if (libraryId == null) all else all.filter { it.libraryId == libraryId }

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
