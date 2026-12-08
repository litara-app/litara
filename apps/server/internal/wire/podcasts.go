package wire

import "time"

// Podcasts (ADR-0126).

type Podcast struct {
	ID          string  `json:"id" format:"uuid"`
	LibraryID   string  `json:"libraryId" format:"uuid"`
	FeedURL     *string `json:"feedUrl" nullable:"true" doc:"Null for a podcast found only in storage."`
	Title       string  `json:"title"`
	Description *string `json:"description" nullable:"true" doc:"Plain text."`
	Author      *string `json:"author" nullable:"true"`
	WebsiteURL  *string `json:"websiteUrl" nullable:"true"`
	HasArtwork  bool    `json:"hasArtwork" doc:"Artwork is served at /podcasts/{podcastId}/artwork."`
	// Settings.
	RefreshIntervalMinutes int    `json:"refreshIntervalMinutes" minimum:"15" maximum:"10080"`
	DownloadPolicy         string `json:"downloadPolicy" enum:"manual,all,latest_n"`
	RetentionPolicy        string `json:"retentionPolicy" enum:"keep_all,keep_latest_n,delete_after_listened"`
	KeepLatestN            *int   `json:"keepLatestN" nullable:"true" minimum:"1" maximum:"1000"`
	// State.
	Subscribed      bool    `json:"subscribed"`
	LastRefreshedAt *string `json:"lastRefreshedAt" nullable:"true" format:"date-time"`
	NextRefreshAt   *string `json:"nextRefreshAt" nullable:"true" format:"date-time"`
	LastError       *string `json:"lastError" nullable:"true" doc:"Why the last refresh failed; null after a successful one."`
	EpisodeCount    int64   `json:"episodeCount"`
	DownloadedCount int64   `json:"downloadedCount"`
	UnlistenedCount int64   `json:"unlistenedCount" doc:"Downloaded episodes the caller has not finished."`
	CanManage       bool    `json:"canManage" doc:"The caller may change settings, unsubscribe and delete files."`
}

type PodcastList struct {
	Items []Podcast `json:"items"`
}

type SubscribePodcast struct {
	LibraryID string `json:"libraryId" format:"uuid"`
	FeedURL   string `json:"feedUrl" minLength:"1" maxLength:"4096"`
}

type PodcastSettings struct {
	RefreshIntervalMinutes int    `json:"refreshIntervalMinutes" minimum:"15" maximum:"10080"`
	DownloadPolicy         string `json:"downloadPolicy" enum:"manual,all,latest_n"`
	RetentionPolicy        string `json:"retentionPolicy" enum:"keep_all,keep_latest_n,delete_after_listened"`
	KeepLatestN            *int   `json:"keepLatestN,omitempty" minimum:"1" maximum:"1000" doc:"Required by latest_n and keep_latest_n."`
}

type Unsubscribe struct {
	DeleteFiles bool `json:"deleteFiles" doc:"Also delete the downloaded episode files and artwork."`
}

type PodcastEpisode struct {
	ID             string  `json:"id" format:"uuid"`
	PodcastID      string  `json:"podcastId" format:"uuid"`
	Title          string  `json:"title"`
	Description    *string `json:"description" nullable:"true" doc:"Plain text show notes."`
	PublishedAt    *string `json:"publishedAt" nullable:"true" format:"date-time"`
	DurationMs     *int64  `json:"durationMs" nullable:"true"`
	DownloadStatus string  `json:"downloadStatus" enum:"not_downloaded,pending,downloading,downloaded,failed"`
	DownloadError  *string `json:"downloadError" nullable:"true"`
	Downloadable   bool    `json:"downloadable" doc:"The feed gives an address to download it from."`
	FileSize       *int64  `json:"fileSize" nullable:"true"`
	MIME           *string `json:"mime" nullable:"true"`
	ContentVersion *string `json:"contentVersion" nullable:"true" format:"uuid" doc:"Set when downloaded; the audio is at /podcast-episodes/{episodeId}/versions/{contentVersion}/content."`
	// The caller's own progress.
	PositionMs        int64   `json:"positionMs"`
	Listened          bool    `json:"listened"`
	ProgressUpdatedAt *string `json:"progressUpdatedAt" nullable:"true" format:"date-time"`
}

type PodcastEpisodeList struct {
	Items []PodcastEpisode `json:"items"`
	Total int64            `json:"total"`
	Page  int64            `json:"page"`
	Size  int64            `json:"size"`
}

type EpisodeProgress struct {
	PositionMs int64      `json:"positionMs" minimum:"0"`
	Listened   *bool      `json:"listened,omitempty" doc:"Set to mark finished or not; when left out, reaching 95% of the duration marks it finished."`
	RecordedAt *time.Time `json:"recordedAt,omitempty" format:"date-time" doc:"When the client recorded this place, for a place sent later (offline). A place recorded before the one kept is ignored and the kept one is returned. A time in the future counts as now. Left out, the server's time is used."`
}

type OPMLImportFailure struct {
	URL    string `json:"url"`
	Reason string `json:"reason"`
}

type OPMLImportResult struct {
	Subscribed        int                 `json:"subscribed" doc:"New subscriptions; their episodes arrive with the first refresh."`
	AlreadySubscribed int                 `json:"alreadySubscribed"`
	Failed            []OPMLImportFailure `json:"failed"`
}

type PodcastStorageScan struct {
	NewPodcasts      int                    `json:"newPodcasts"`
	NewEpisodes      int                    `json:"newEpisodes"`
	LinkedEpisodes   int                    `json:"linkedEpisodes" doc:"Episodes from a feed matched to a file already in storage."`
	MissingEpisodes  int                    `json:"missingEpisodes" doc:"Downloaded episodes whose file is gone; they are marked not downloaded."`
	SkippedFolders   int                    `json:"skippedFolders" doc:"Folders that did not become or match a podcast; skipped lists them."`
	UnreadableFiles  int                    `json:"unreadableFiles"`
	AlreadyCataloged int                    `json:"alreadyCataloged"`
	Skipped          []SkippedPodcastFolder `json:"skipped" doc:"The skipped folders, at most 100, with why each was skipped."`
}

type SkippedPodcastFolder struct {
	Name   string `json:"name"`
	Reason string `json:"reason" enum:"name,no_audio,unreadable,old_database_rule" doc:"name: the folder name has a slash, colon, control character or is too long; no_audio: no audio files directly inside it (audio in subfolders is not read); unreadable: the folder could not be listed; old_database_rule: the database was created before podcast folders could keep their own names and still refuses this one (ADR-0143)."`
}

type AddPodcastFeed struct {
	FeedURL string `json:"feedUrl" minLength:"1" maxLength:"4096" doc:"The RSS or Atom address for a podcast made from a storage folder."`
}

type PodcastFeedAdded struct {
	Podcast         Podcast `json:"podcast"`
	MatchedEpisodes int     `json:"matchedEpisodes" doc:"Stored files matched to a feed episode by file name or title."`
	UnmatchedFiles  int     `json:"unmatchedFiles" doc:"Stored files no feed episode matched; they stay listed as local episodes."`
}
