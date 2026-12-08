-- Podcasts (ADR-0126). A podcast is visible to an account granted its library.

-- name: GetLibraryContent :one
SELECT content FROM libraries WHERE id = $1;

-- name: InsertPodcast :one
INSERT INTO podcasts (id, library_id, feed_url, title, description, author, website_url, artwork_url, dir_name,
                      subscribed, subscribed_by, next_refresh_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetPodcast :one
SELECT * FROM podcasts WHERE id = $1;

-- name: GetPodcastForUser :one
SELECT p.* FROM podcasts p
JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = sqlc.arg(user_id)
WHERE p.id = sqlc.arg(id);

-- name: GetPodcastByFeed :one
SELECT * FROM podcasts WHERE library_id = $1 AND feed_url = $2;

-- name: GetPodcastByDir :one
SELECT * FROM podcasts WHERE library_id = $1 AND dir_name = $2;

-- name: PodcastDirTaken :one
SELECT EXISTS (SELECT 1 FROM podcasts WHERE library_id = $1 AND dir_name = $2);

-- name: ListPodcastsForUser :many
SELECT p.*,
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = p.id)::bigint AS episode_count,
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = p.id AND e.download_status = 'downloaded')::bigint AS downloaded_count,
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = p.id AND e.download_status = 'downloaded'
        AND NOT EXISTS (SELECT 1 FROM podcast_episode_progress pr WHERE pr.episode_id = e.id AND pr.user_id = sqlc.arg(user_id) AND pr.listened))::bigint AS unlistened_count
FROM podcasts p
JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = sqlc.arg(user_id)
WHERE (sqlc.narg(library_id)::uuid IS NULL OR p.library_id = sqlc.narg(library_id)::uuid)
  AND (p.subscribed OR sqlc.arg(include_unsubscribed)::boolean)
ORDER BY lower(p.title), p.id;

-- name: PodcastCounts :one
SELECT
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = sqlc.arg(podcast_id))::bigint AS episode_count,
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = sqlc.arg(podcast_id) AND e.download_status = 'downloaded')::bigint AS downloaded_count,
    (SELECT count(*) FROM podcast_episodes e WHERE e.podcast_id = sqlc.arg(podcast_id) AND e.download_status = 'downloaded'
        AND NOT EXISTS (SELECT 1 FROM podcast_episode_progress pr WHERE pr.episode_id = e.id AND pr.user_id = sqlc.arg(user_id) AND pr.listened))::bigint AS unlistened_count;

-- name: ListPodcastsInLibrary :many
SELECT * FROM podcasts WHERE library_id = $1 ORDER BY lower(title), id;

-- name: UpdatePodcastFromFeed :one
UPDATE podcasts SET title = $2, description = $3, author = $4, website_url = $5, artwork_url = $6,
    last_refreshed_at = sqlc.arg(now)::timestamptz, next_refresh_at = sqlc.arg(next_refresh_at)::timestamptz,
    last_error = NULL, updated_at = sqlc.arg(now)::timestamptz
WHERE id = $1 RETURNING *;

-- name: SetPodcastRefreshFailed :exec
UPDATE podcasts SET last_error = $2, next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, updated_at = now()
WHERE id = $1;

-- name: UpdatePodcastSettings :one
UPDATE podcasts SET refresh_interval_minutes = $2, download_policy = $3, retention_policy = $4, keep_latest_n = $5,
    next_refresh_at = CASE WHEN subscribed THEN LEAST(COALESCE(next_refresh_at, now()), COALESCE(last_refreshed_at, now()) + make_interval(mins => $2)) END,
    updated_at = now()
WHERE id = $1 RETURNING *;

-- name: SetPodcastSubscribed :one
UPDATE podcasts SET subscribed = $2, next_refresh_at = sqlc.narg(next_refresh_at)::timestamptz, updated_at = now()
WHERE id = $1 RETURNING *;

-- name: SetPodcastFeedURL :one
UPDATE podcasts SET feed_url = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetPodcastArtworkFile :exec
UPDATE podcasts SET artwork_file = $2, updated_at = now() WHERE id = $1;

-- name: DeletePodcast :exec
DELETE FROM podcasts WHERE id = $1;

-- name: ListDuePodcasts :many
SELECT p.id FROM podcasts p
JOIN libraries l ON l.id = p.library_id AND l.content = 'podcasts'
WHERE p.subscribed AND p.feed_url IS NOT NULL AND p.next_refresh_at <= sqlc.arg(now)::timestamptz
ORDER BY p.next_refresh_at LIMIT sqlc.arg(max_rows);

-- name: PostponePodcastRefresh :exec
-- Claims a due refresh so the next tick does not queue it again while it runs.
UPDATE podcasts SET next_refresh_at = sqlc.arg(until)::timestamptz WHERE id = $1;

-- ---- episodes ---------------------------------------------------------------

-- name: UpsertEpisodeFromFeed :one
INSERT INTO podcast_episodes (podcast_id, guid, title, description, published_at, duration_ms, audio_url)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (podcast_id, guid) DO UPDATE SET
    title = EXCLUDED.title, description = EXCLUDED.description, published_at = EXCLUDED.published_at,
    duration_ms = COALESCE(EXCLUDED.duration_ms, podcast_episodes.duration_ms), audio_url = EXCLUDED.audio_url,
    updated_at = now()
WHERE (podcast_episodes.title, podcast_episodes.description, podcast_episodes.published_at, podcast_episodes.audio_url)
      IS DISTINCT FROM (EXCLUDED.title, EXCLUDED.description, EXCLUDED.published_at, EXCLUDED.audio_url)
   OR (EXCLUDED.duration_ms IS NOT NULL AND podcast_episodes.duration_ms IS DISTINCT FROM EXCLUDED.duration_ms)
RETURNING id, (xmax = 0)::boolean AS inserted;

-- name: InsertStoredEpisode :one
INSERT INTO podcast_episodes (podcast_id, guid, title, published_at, download_status, file_name, file_size, mime, content_version, downloaded_at)
VALUES ($1, $2, $3, $4, 'downloaded', $5, $6, $7, $8, now())
ON CONFLICT (podcast_id, guid) DO NOTHING
RETURNING *;

-- name: GetEpisode :one
SELECT * FROM podcast_episodes WHERE id = $1;

-- name: GetEpisodeByFile :one
SELECT * FROM podcast_episodes WHERE podcast_id = $1 AND file_name = $2;

-- name: GetEpisodeForUser :one
SELECT e.*, p.library_id, p.dir_name, pr.position_ms AS progress_ms, pr.listened, pr.updated_at AS progress_updated_at
FROM podcast_episodes e
JOIN podcasts p ON p.id = e.podcast_id
JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = sqlc.arg(user_id)
LEFT JOIN podcast_episode_progress pr ON pr.episode_id = e.id AND pr.user_id = sqlc.arg(user_id)
WHERE e.id = sqlc.arg(id);

-- name: ListEpisodesForUser :many
SELECT e.*, pr.position_ms AS progress_ms, pr.listened, pr.updated_at AS progress_updated_at
FROM podcast_episodes e
LEFT JOIN podcast_episode_progress pr ON pr.episode_id = e.id AND pr.user_id = sqlc.arg(user_id)
WHERE e.podcast_id = sqlc.arg(podcast_id)
  AND (sqlc.arg(show)::text = 'all'
       OR (sqlc.arg(show)::text = 'downloaded' AND e.download_status = 'downloaded')
       OR (sqlc.arg(show)::text = 'unlistened' AND NOT COALESCE(pr.listened, false)))
ORDER BY e.published_at DESC NULLS LAST, e.created_at DESC, e.id
LIMIT sqlc.arg(max_rows) OFFSET sqlc.arg(skip_rows);

-- name: CountEpisodesForUser :one
SELECT count(*) FROM podcast_episodes e
LEFT JOIN podcast_episode_progress pr ON pr.episode_id = e.id AND pr.user_id = sqlc.arg(user_id)
WHERE e.podcast_id = sqlc.arg(podcast_id)
  AND (sqlc.arg(show)::text = 'all'
       OR (sqlc.arg(show)::text = 'downloaded' AND e.download_status = 'downloaded')
       OR (sqlc.arg(show)::text = 'unlistened' AND NOT COALESCE(pr.listened, false)));

-- name: ListEpisodesByNewest :many
SELECT * FROM podcast_episodes WHERE podcast_id = $1
ORDER BY published_at DESC NULLS LAST, created_at DESC, id;

-- name: ListStoredEpisodes :many
SELECT * FROM podcast_episodes WHERE podcast_id = $1 AND file_name IS NOT NULL;

-- name: MarkEpisodePending :one
-- Queues a download unless one is already queued, running or done.
UPDATE podcast_episodes SET download_status = 'pending', download_error = NULL, updated_at = now()
WHERE id = $1 AND download_status IN ('not_downloaded', 'failed') AND audio_url IS NOT NULL
RETURNING *;

-- name: MarkEpisodeDownloading :one
UPDATE podcast_episodes SET download_status = 'downloading', updated_at = now()
WHERE id = $1 AND download_status IN ('pending', 'downloading', 'failed') RETURNING *;

-- name: MarkEpisodeDownloaded :one
UPDATE podcast_episodes SET download_status = 'downloaded', download_error = NULL, file_name = $2, file_size = $3,
    mime = $4, content_version = $5, duration_ms = COALESCE(sqlc.narg(duration_ms), duration_ms), downloaded_at = now(), updated_at = now()
WHERE id = $1 RETURNING *;

-- name: MarkEpisodeFailed :exec
UPDATE podcast_episodes SET download_status = 'failed', download_error = $2, updated_at = now()
WHERE id = $1 AND download_status IN ('pending', 'downloading');

-- name: ClearEpisodeFile :exec
UPDATE podcast_episodes SET download_status = 'not_downloaded', download_error = NULL, file_name = NULL, file_size = NULL,
    mime = NULL, content_version = NULL, downloaded_at = NULL, updated_at = now()
WHERE id = $1;

-- name: DeleteEpisode :exec
DELETE FROM podcast_episodes WHERE id = $1;

-- ---- progress ---------------------------------------------------------------

-- name: GetEpisodeProgress :one
SELECT * FROM podcast_episode_progress WHERE user_id = $1 AND episode_id = $2;

-- name: UpsertEpisodeProgress :execrows
-- A place recorded before the one kept changes nothing: a device sending late cannot undo later listening.
INSERT INTO podcast_episode_progress (user_id, episode_id, position_ms, listened, listened_at, recorded_at, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(episode_id), sqlc.arg(position_ms), sqlc.arg(listened)::boolean,
    CASE WHEN sqlc.arg(listened)::boolean THEN now() END, sqlc.arg(recorded_at), now())
ON CONFLICT (user_id, episode_id) DO UPDATE SET
    position_ms = EXCLUDED.position_ms, listened = EXCLUDED.listened,
    listened_at = CASE WHEN EXCLUDED.listened THEN COALESCE(podcast_episode_progress.listened_at, now()) END,
    recorded_at = EXCLUDED.recorded_at,
    updated_at = now()
WHERE podcast_episode_progress.recorded_at <= EXCLUDED.recorded_at;

-- name: EpisodeListenedByAll :one
-- delete_after_listened: every account granted the library that has started the episode has finished it.
SELECT (EXISTS (
    SELECT 1 FROM podcast_episode_progress pr
    JOIN user_library_grants g ON g.user_id = pr.user_id AND g.library_id = sqlc.arg(library_id)
    WHERE pr.episode_id = sqlc.arg(episode_id) AND pr.listened)
AND NOT EXISTS (
    SELECT 1 FROM podcast_episode_progress pr
    JOIN user_library_grants g ON g.user_id = pr.user_id AND g.library_id = sqlc.arg(library_id)
    WHERE pr.episode_id = sqlc.arg(episode_id) AND NOT pr.listened))::boolean AS done;

-- name: SetPodcastFeed :one
-- Gives a podcast made from a storage folder its feed (ADR-0143). Only a podcast with no feed can take one.
UPDATE podcasts SET feed_url = sqlc.arg(feed_url), subscribed = true, subscribed_by = sqlc.arg(subscribed_by),
    next_refresh_at = now(), last_error = NULL, updated_at = now()
WHERE id = sqlc.arg(id) AND feed_url IS NULL
RETURNING *;

-- name: SetEpisodeGuid :exec
-- Ties an episode made from a stored file to the feed item it was matched to (ADR-0143).
UPDATE podcast_episodes SET guid = $2, updated_at = now() WHERE id = $1;
