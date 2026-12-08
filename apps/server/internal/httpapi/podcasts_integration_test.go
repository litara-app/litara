package httpapi_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// feedServer serves a podcast feed, its artwork and two episodes. episodes counts how many items the feed lists.
type feedServer struct {
	*httptest.Server
	episodes atomic.Int32
	audio    []byte
}

func newFeedServer(t *testing.T) *feedServer {
	t.Helper()
	f := &feedServer{audio: bytes.Repeat([]byte("ID3-podcast-audio-"), 400)}
	f.episodes.Store(2)
	var art bytes.Buffer
	_ = png.Encode(&art, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		var items strings.Builder
		for i := int(f.episodes.Load()); i >= 1; i-- {
			fmt.Fprintf(&items, `<item><title>Episode %d</title><guid>show-ep-%d</guid><pubDate>Mon, 0%d Feb 2026 10:00:00 +0000</pubDate>
<itunes:duration>100</itunes:duration><description>&lt;p&gt;Notes %d&lt;/p&gt;</description>
<enclosure url="%s/audio/%d.mp3" type="audio/mpeg"/></item>`, i, i, i, i, f.URL, i)
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
<title>Test Show</title><link>https://example.com</link><description>A show.</description><itunes:author>Host</itunes:author>
<itunes:image href="%s/art.png"/>%s</channel></rss>`, f.URL, items.String())
	})
	mux.HandleFunc("/art.png", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(art.Bytes()) })
	mux.HandleFunc("/audio/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(f.audio)
	})
	mux.HandleFunc("/gone.xml", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "gone", http.StatusGone) })
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

type podcastEnv struct {
	e                   *apitest.Env
	admin, userA, userB string
	lib, root           string
	feed                *feedServer
}

func newPodcastEnv(t *testing.T) *podcastEnv {
	t.Helper()
	e := apitest.New(t)
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "podcasts"))
	_ = os.MkdirAll(root, 0o755)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	r := e.Do("POST", "/admin/libraries", admin, map[string]any{"name": "Podcasts", "content": "podcasts", "config": map[string]any{
		"mode": "managed", "rootPath": root, "followSymlinks": false, "writebackBackups": false, "providerOrder": []string{}}})
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", r.StatusCode, r.Body)
	}
	var d wire.LibraryDetail
	r.JSON(t, &d)
	if d.Library.Content != "podcasts" {
		t.Fatalf("content: %+v", d.Library)
	}
	for _, u := range []uuid.UUID{e.Fix.AdminID, e.Fix.UserAID} {
		if r := e.Do("PUT", "/admin/users/"+u.String()+"/libraries/"+d.Library.ID, admin, nil); r.StatusCode != http.StatusNoContent {
			t.Fatalf("grant: %d %s", r.StatusCode, r.Body)
		}
	}
	return &podcastEnv{e: e, admin: admin, userA: e.Login(seed.UserAName, "phone").AccessToken,
		userB: e.Login(seed.UserBName, "tablet").AccessToken, lib: d.Library.ID, root: root, feed: newFeedServer(t)}
}

func (p *podcastEnv) subscribe(t *testing.T, token string) (wire.Podcast, apitest.Response) {
	t.Helper()
	r := p.e.Do("POST", "/podcasts", token, map[string]any{"libraryId": p.lib, "feedUrl": p.feed.URL + "/feed.xml"})
	var pod wire.Podcast
	if r.StatusCode == http.StatusCreated {
		r.JSON(t, &pod)
	}
	return pod, r
}

func (p *podcastEnv) episodes(t *testing.T, token, podcast string) []wire.PodcastEpisode {
	t.Helper()
	var l wire.PodcastEpisodeList
	r := p.e.Do("GET", "/podcasts/"+podcast+"/episodes", token, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("episodes: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &l)
	return l.Items
}

func (p *podcastEnv) download(t *testing.T, token, episode string) wire.PodcastEpisode {
	t.Helper()
	r := p.e.Do("POST", "/podcast-episodes/"+episode+"/download", token, nil)
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("download: %d %s", r.StatusCode, r.Body)
	}
	for _, id := range p.e.Queue.TakeDownloads() {
		if err := p.e.Podcasts.RunDownload(t.Context(), id); err != nil {
			t.Fatalf("run download: %v", err)
		}
	}
	var ep wire.PodcastEpisode
	p.e.Do("GET", "/podcast-episodes/"+episode, token, nil).JSON(t, &ep)
	return ep
}

// ADR-0126: a granted account subscribes, downloads, streams and keeps its place; grants hide podcasts from others.
func TestPodcastSubscribeDownloadAndListen(t *testing.T) {
	p := newPodcastEnv(t)
	e := p.e

	if _, r := p.subscribe(t, p.userB); r.StatusCode != http.StatusForbidden {
		t.Fatalf("ungranted subscribe: %d %s", r.StatusCode, r.Body)
	}
	pod, r := p.subscribe(t, p.userA)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("subscribe: %d %s", r.StatusCode, r.Body)
	}
	if pod.Title != "Test Show" || pod.EpisodeCount != 2 || !pod.HasArtwork || pod.Author == nil || *pod.Author != "Host" || pod.CanManage {
		t.Fatalf("podcast: %+v", pod)
	}
	if _, r := p.subscribe(t, p.userA); r.StatusCode != http.StatusConflict || r.Code() != "already_subscribed" {
		t.Fatalf("second subscribe: %d %s", r.StatusCode, r.Body)
	}
	if r := e.Do("POST", "/admin/libraries/"+p.lib+"/scans", p.admin, map[string]any{}); r.StatusCode != http.StatusConflict {
		t.Fatalf("book scan of a podcast library: %d %s", r.StatusCode, r.Body)
	}
	if r := e.Do("GET", "/podcasts/"+pod.ID, p.userB, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("ungranted read: %d", r.StatusCode)
	}
	var list wire.PodcastList
	e.Do("GET", "/podcasts", p.userB, nil).JSON(t, &list)
	if len(list.Items) != 0 {
		t.Fatalf("ungranted list: %+v", list)
	}
	if r := e.Do("GET", "/podcasts/"+pod.ID+"/artwork", p.userA, nil); r.StatusCode != http.StatusOK || r.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("artwork: %d", r.StatusCode)
	}

	eps := p.episodes(t, p.userA, pod.ID)
	if len(eps) != 2 || eps[0].Title != "Episode 2" || eps[0].Description == nil || *eps[0].Description != "Notes 2" || *eps[0].DurationMs != 100000 {
		t.Fatalf("episodes: %+v", eps)
	}
	if eps[0].DownloadStatus != "not_downloaded" || !eps[0].Downloadable {
		t.Fatalf("status: %+v", eps[0])
	}
	ep := p.download(t, p.userA, eps[0].ID)
	if ep.DownloadStatus != "downloaded" || ep.ContentVersion == nil || *ep.FileSize != int64(len(p.feed.audio)) || *ep.MIME != "audio/mpeg" {
		t.Fatalf("downloaded: %+v", ep)
	}
	if _, err := os.Stat(filepath.Join(p.root, "test-show", "show-ep-2.mp3")); err != nil {
		t.Fatalf("stored file (old Litara layout): %v", err)
	}
	content := "/podcast-episodes/" + ep.ID + "/versions/" + *ep.ContentVersion + "/content"
	r = e.Do("GET", content, p.userA, nil, "Range", "bytes=0-9")
	if r.StatusCode != http.StatusPartialContent || string(r.Body) != string(p.feed.audio[:10]) {
		t.Fatalf("range: %d %q", r.StatusCode, r.Body)
	}
	if r := e.Do("GET", content, p.userB, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("ungranted stream: %d", r.StatusCode)
	}
	if r := e.Do("GET", "/podcast-episodes/"+ep.ID+"/versions/"+uuid.NewString()+"/content", p.userA, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("other version: %d", r.StatusCode)
	}

	// Progress: the last write wins, and 95% marks it finished.
	var got wire.PodcastEpisode
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 40000}).JSON(t, &got)
	if got.PositionMs != 40000 || got.Listened {
		t.Fatalf("progress: %+v", got)
	}
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 96000}).JSON(t, &got)
	if !got.Listened {
		t.Fatalf("not finished at 96%%: %+v", got)
	}
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 0, "listened": false}).JSON(t, &got)
	if got.Listened || got.PositionMs != 0 {
		t.Fatalf("mark unplayed: %+v", got)
	}
	// A place recorded offline and sent late does not undo listening done since; a newer one is kept.
	past := e.Clock.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 30000, "recordedAt": past}).JSON(t, &got)
	if got.PositionMs != 0 {
		t.Fatalf("a place older than the kept one was applied: %+v", got)
	}
	soon := e.Clock.Now().Add(time.Hour).UTC().Format(time.RFC3339) // a device clock ahead counts as now
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 2000, "recordedAt": soon}).JSON(t, &got)
	e.Do("PUT", "/podcast-episodes/"+ep.ID+"/progress", p.userA, map[string]any{"positionMs": 0}).JSON(t, &got)
	if got.PositionMs != 0 {
		t.Fatalf("a clock ahead blocked later places: %+v", got)
	}
	var mine wire.Podcast
	e.Do("GET", "/podcasts/"+pod.ID, p.userA, nil).JSON(t, &mine)
	if mine.DownloadedCount != 1 || mine.UnlistenedCount != 1 {
		t.Fatalf("counts: %+v", mine)
	}

	// A new episode in the feed arrives with a refresh.
	p.feed.episodes.Store(3)
	if r := e.Do("POST", "/podcasts/"+pod.ID+"/refresh", p.userA, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("refresh: %d %s", r.StatusCode, r.Body)
	}
	if eps := p.episodes(t, p.userA, pod.ID); len(eps) != 3 || eps[0].Title != "Episode 3" {
		t.Fatalf("after refresh: %+v", eps)
	}
}

// ADR-0126: only an administrator with a grant changes settings, unsubscribes or deletes files; policies download and
// retention removes files.
func TestPodcastManagementAndPolicies(t *testing.T) {
	p := newPodcastEnv(t)
	e := p.e
	pod, r := p.subscribe(t, p.userA)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("subscribe: %d %s", r.StatusCode, r.Body)
	}
	settings := map[string]any{"refreshIntervalMinutes": 30, "downloadPolicy": "latest_n", "retentionPolicy": "keep_latest_n", "keepLatestN": 1}
	if r := e.Do("PUT", "/podcasts/"+pod.ID+"/settings", p.userA, settings); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user settings: %d %s", r.StatusCode, r.Body)
	}
	if r := e.Do("PUT", "/podcasts/"+pod.ID+"/settings", p.admin, map[string]any{"refreshIntervalMinutes": 30,
		"downloadPolicy": "latest_n", "retentionPolicy": "keep_all"}); r.StatusCode != http.StatusBadRequest && r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("latest_n without a count: %d %s", r.StatusCode, r.Body)
	}
	var got wire.Podcast
	r = e.Do("PUT", "/podcasts/"+pod.ID+"/settings", p.admin, settings)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("settings: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &got)
	if got.DownloadPolicy != "latest_n" || got.KeepLatestN == nil || *got.KeepLatestN != 1 || got.RefreshIntervalMinutes != 30 {
		t.Fatalf("settings: %+v", got)
	}
	// latest_n queued the newest episode only.
	queued := e.Queue.TakeDownloads()
	if len(queued) != 1 {
		t.Fatalf("queued %d", len(queued))
	}
	for _, id := range queued {
		if err := e.Podcasts.RunDownload(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	eps := p.episodes(t, p.userA, pod.ID)
	if eps[0].DownloadStatus != "downloaded" || eps[1].DownloadStatus != "not_downloaded" {
		t.Fatalf("latest_n: %+v", eps)
	}
	// Downloading an older one by hand, then keep_latest_n keeps only the newest.
	old := p.download(t, p.userA, eps[1].ID)
	if old.DownloadStatus != "not_downloaded" {
		t.Fatalf("keep_latest_n kept the older episode: %+v", old)
	}

	// delete_after_listened: the file goes once every account that started it has finished.
	settings["retentionPolicy"], settings["downloadPolicy"] = "delete_after_listened", "manual"
	if r := e.Do("PUT", "/podcasts/"+pod.ID+"/settings", p.admin, settings); r.StatusCode != http.StatusOK {
		t.Fatalf("settings: %d %s", r.StatusCode, r.Body)
	}
	newest := eps[0].ID
	e.Do("PUT", "/podcast-episodes/"+newest+"/progress", p.admin, map[string]any{"positionMs": 1000})
	var ep wire.PodcastEpisode
	e.Do("PUT", "/podcast-episodes/"+newest+"/progress", p.userA, map[string]any{"positionMs": 99000}).JSON(t, &ep)
	if ep.DownloadStatus != "downloaded" {
		t.Fatalf("deleted while another account is part way: %+v", ep)
	}
	e.Do("PUT", "/podcast-episodes/"+newest+"/progress", p.admin, map[string]any{"positionMs": 1000, "listened": true}).JSON(t, &ep)
	if ep.DownloadStatus != "not_downloaded" {
		t.Fatalf("kept after everyone finished: %+v", ep)
	}

	// Deleting one file and unsubscribing are for managers.
	ep = p.download(t, p.userA, newest)
	if r := e.Do("DELETE", "/podcast-episodes/"+newest+"/download", p.userA, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user delete: %d", r.StatusCode)
	}
	if r := e.Do("DELETE", "/podcast-episodes/"+newest+"/download", p.admin, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("admin delete: %d %s", r.StatusCode, r.Body)
	}
	p.download(t, p.userA, newest)
	if r := e.Do("POST", "/podcasts/"+pod.ID+"/unsubscribe", p.userA, map[string]any{"deleteFiles": true}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user unsubscribe: %d", r.StatusCode)
	}
	if r := e.Do("POST", "/podcasts/"+pod.ID+"/unsubscribe", p.admin, map[string]any{"deleteFiles": true}); r.StatusCode != http.StatusNoContent {
		t.Fatalf("unsubscribe: %d %s", r.StatusCode, r.Body)
	}
	if _, err := os.Stat(filepath.Join(p.root, "test-show")); !os.IsNotExist(err) {
		t.Fatalf("podcast folder left behind: %v", err)
	}
	var list wire.PodcastList
	e.Do("GET", "/podcasts", p.userA, nil).JSON(t, &list)
	if len(list.Items) != 0 {
		t.Fatalf("unsubscribed still listed: %+v", list)
	}
	e.Do("GET", "/podcasts?includeUnsubscribed=true", p.userA, nil).JSON(t, &list)
	if len(list.Items) != 1 || list.Items[0].Subscribed {
		t.Fatalf("unsubscribed list: %+v", list)
	}
	// Subscribing again brings it back.
	if again, r := p.subscribe(t, p.userA); r.StatusCode != http.StatusCreated || again.ID != pod.ID || !again.Subscribed {
		t.Fatalf("resubscribe: %d %s", r.StatusCode, r.Body)
	}
}

// ADR-0126: a feed that cannot be used is refused at once; a refresh failure is recorded on the podcast.
func TestPodcastFeedFailures(t *testing.T) {
	p := newPodcastEnv(t)
	e := p.e
	for _, url := range []string{p.feed.URL + "/gone.xml", p.feed.URL + "/art.png", "ftp://example.com/feed"} {
		r := e.Do("POST", "/podcasts", p.userA, map[string]any{"libraryId": p.lib, "feedUrl": url})
		if r.StatusCode != http.StatusUnprocessableEntity && r.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", url, r.StatusCode, r.Body)
		}
	}
	// A books library is not a podcast library.
	books, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "books"))
	d := setupLibrary(t, e, p.admin, books)
	if r := e.Do("POST", "/podcasts", p.admin, map[string]any{"libraryId": d.Library.ID, "feedUrl": p.feed.URL + "/feed.xml"}); r.Code() != "not_a_podcast_library" {
		t.Fatalf("books library: %d %s", r.StatusCode, r.Body)
	}
	pod, _ := p.subscribe(t, p.userA)
	if _, err := e.Pool.Exec(t.Context(), `UPDATE podcasts SET feed_url = $2 WHERE id = $1`, pod.ID, p.feed.URL+"/gone.xml"); err != nil {
		t.Fatal(err)
	}
	if r := e.Do("POST", "/podcasts/"+pod.ID+"/refresh", p.userA, nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("refresh of a gone feed: %d %s", r.StatusCode, r.Body)
	}
	var got wire.Podcast
	e.Do("GET", "/podcasts/"+pod.ID, p.userA, nil).JSON(t, &got)
	if got.LastError == nil || !strings.Contains(*got.LastError, "410") || got.EpisodeCount != 2 {
		t.Fatalf("recorded failure: %+v", got)
	}
}

// ADR-0126: OPML export and import, and the storage scan that brings in old Litara downloads.
func TestPodcastOPMLAndStorageScan(t *testing.T) {
	p := newPodcastEnv(t)
	e := p.e
	pod, _ := p.subscribe(t, p.userA)
	r := e.Do("GET", "/podcasts/opml?libraryId="+p.lib, p.userA, nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(string(r.Body), p.feed.URL+"/feed.xml") || !strings.Contains(r.Header.Get("Content-Disposition"), "opml") {
		t.Fatalf("export: %d %s", r.StatusCode, r.Body)
	}
	opml := `<opml version="2.0"><body><outline type="rss" text="Test Show" xmlUrl="` + p.feed.URL + `/feed.xml"/>
		<outline type="rss" text="Other" xmlUrl="https://other.example/rss"/><outline type="rss" text="Bad" xmlUrl="file:///etc/passwd"/></body></opml>`
	var res wire.OPMLImportResult
	r = e.Do("POST", "/podcasts/opml?libraryId="+p.lib, p.userA, []byte(opml), "Content-Type", "text/x-opml")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("import: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &res)
	if res.Subscribed != 1 || res.AlreadySubscribed != 1 || len(res.Failed) != 0 {
		t.Fatalf("import result: %+v", res)
	}
	var list wire.PodcastList
	e.Do("GET", "/podcasts", p.userA, nil).JSON(t, &list)
	if len(list.Items) != 2 {
		t.Fatalf("after import: %+v", list)
	}
	// The scheduler picks the imported feed up.
	if n, err := e.Podcasts.Tick(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick: %d %v", n, err)
	}

	// Old Litara downloads: an episode file named after its GUID, and a folder with no podcast.
	if err := os.MkdirAll(filepath.Join(p.root, "test-show"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.root, "test-show", "show-ep-1.mp3"), []byte("old audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.root, "old-favourite"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"first-one.mp3", "second-one.m4a", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(p.root, "old-favourite", n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(p.root, "Not A Slug"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := e.Do("POST", "/admin/libraries/"+p.lib+"/podcast-storage-scan", p.userA, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user scan: %d", r.StatusCode)
	}
	var scan wire.PodcastStorageScan
	r = e.Do("POST", "/admin/libraries/"+p.lib+"/podcast-storage-scan", p.admin, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("scan: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &scan)
	if scan.NewPodcasts != 1 || scan.NewEpisodes != 2 || scan.LinkedEpisodes != 1 || scan.SkippedFolders != 1 {
		t.Fatalf("scan: %+v", scan)
	}
	eps := p.episodes(t, p.userA, pod.ID)
	if eps[1].Title != "Episode 1" || eps[1].DownloadStatus != "downloaded" {
		t.Fatalf("linked: %+v", eps[1])
	}
	e.Do("GET", "/podcasts?includeUnsubscribed=true", p.userA, nil).JSON(t, &list)
	var found bool
	for _, it := range list.Items {
		if it.Title == "Old Favourite" && it.FeedURL == nil && it.DownloadedCount == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("imported folder: %+v", list.Items)
	}
	// A file that disappears is marked missing.
	if err := os.Remove(filepath.Join(p.root, "test-show", "show-ep-1.mp3")); err != nil {
		t.Fatal(err)
	}
	e.Do("POST", "/admin/libraries/"+p.lib+"/podcast-storage-scan", p.admin, nil).JSON(t, &scan)
	if scan.MissingEpisodes != 1 || scan.NewEpisodes != 0 {
		t.Fatalf("rescan: %+v", scan)
	}
}

// A folder named the way a person names it becomes a podcast, and giving it a feed matches its files (ADR-0143).
func TestPodcastAddFeedToStoredFolder(t *testing.T) {
	p := newPodcastEnv(t)
	e := p.e
	dir := filepath.Join(p.root, "Dan Carlin's Hardcore History")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Test Show - Episode 1.mp3", "Bonus extra.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"Empty Folder", "Season 1 only"} {
		if err := os.MkdirAll(filepath.Join(p.root, d, "Season 1"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var scan wire.PodcastStorageScan
	r := e.Do("POST", "/admin/libraries/"+p.lib+"/podcast-storage-scan", p.admin, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("scan: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &scan)
	if scan.NewPodcasts != 1 || scan.NewEpisodes != 2 || scan.SkippedFolders != 2 || len(scan.Skipped) != 2 ||
		scan.Skipped[0] != (wire.SkippedPodcastFolder{Name: "Empty Folder", Reason: "no_audio"}) {
		t.Fatalf("scan: %+v", scan)
	}
	var list wire.PodcastList
	e.Do("GET", "/podcasts?includeUnsubscribed=true", p.admin, nil).JSON(t, &list)
	if len(list.Items) != 1 || list.Items[0].Title != "Dan Carlin's Hardcore History" || list.Items[0].FeedURL != nil {
		t.Fatalf("list: %+v", list.Items)
	}
	id := list.Items[0].ID
	body := map[string]any{"feedUrl": p.feed.URL + "/feed.xml"}
	if r := e.Do("POST", "/podcasts/"+id+"/feed", p.userA, body); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user add feed: %d %s", r.StatusCode, r.Body)
	}
	r = e.Do("POST", "/podcasts/"+id+"/feed", p.admin, body)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("add feed: %d %s", r.StatusCode, r.Body)
	}
	var added wire.PodcastFeedAdded
	r.JSON(t, &added)
	if added.MatchedEpisodes != 1 || added.UnmatchedFiles != 1 || added.Podcast.FeedURL == nil || !added.Podcast.Subscribed {
		t.Fatalf("added: %+v", added)
	}
	eps := p.episodes(t, p.admin, id)
	byTitle := map[string]wire.PodcastEpisode{}
	for _, ep := range eps {
		byTitle[ep.Title] = ep
	}
	if len(eps) != 3 || byTitle["Episode 1"].DownloadStatus != "downloaded" || byTitle["Episode 2"].DownloadStatus != "not_downloaded" ||
		byTitle["Bonus extra"].DownloadStatus != "downloaded" {
		t.Fatalf("episodes: %+v", eps)
	}
	if r := e.Do("POST", "/podcasts/"+id+"/feed", p.admin, body); r.StatusCode != http.StatusConflict {
		t.Fatalf("second add: %d %s", r.StatusCode, r.Body)
	}
	// A file for a feed episode dropped in later is matched by title on the next scan.
	if err := os.WriteFile(filepath.Join(dir, "02 Episode 2.mp3"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Do("POST", "/admin/libraries/"+p.lib+"/podcast-storage-scan", p.admin, nil).JSON(t, &scan)
	if scan.LinkedEpisodes != 1 || scan.NewEpisodes != 0 {
		t.Fatalf("rescan: %+v", scan)
	}
}
