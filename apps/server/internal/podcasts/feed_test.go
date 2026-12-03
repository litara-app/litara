package podcasts

import (
	"strings"
	"testing"
	"time"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel>
  <title>The &amp; Show</title>
  <link>https://example.com/show</link>
  <description><![CDATA[<p>About <b>things</b>.</p><p>More.</p>]]></description>
  <itunes:author>Host Name</itunes:author>
  <itunes:image href="https://example.com/art.jpg"/>
  <item>
    <title>Episode 2</title>
    <guid isPermaLink="false">ep-2</guid>
    <pubDate>Tue, 03 Mar 2026 10:00:00 +0000</pubDate>
    <itunes:duration>1:02:03</itunes:duration>
    <content:encoded><![CDATA[<p>Notes<br/>line two</p><script>alert(1)</script>]]></content:encoded>
    <enclosure url="https://cdn.example.com/ep2.mp3" type="audio/mpeg" length="123"/>
  </item>
  <item>
    <title>Text only</title>
    <guid>no-audio</guid>
  </item>
  <item>
    <title>Episode 1</title>
    <pubDate>Mon, 2 Feb 2026 10:00:00 GMT</pubDate>
    <itunes:duration>754</itunes:duration>
    <enclosure url="https://cdn.example.com/ep1.m4a" type="audio/x-m4a"/>
  </item>
</channel>
</rss>`

func TestParseRSS(t *testing.T) {
	f, err := ParseFeed([]byte(sampleRSS))
	if err != nil {
		t.Fatal(err)
	}
	if f.Title != "The & Show" || f.Author != "Host Name" || f.Artwork != "https://example.com/art.jpg" || f.Website != "https://example.com/show" {
		t.Fatalf("channel: %+v", f)
	}
	if f.Description != "About things.\n\nMore." && f.Description != "About things.\nMore." {
		t.Fatalf("description: %q", f.Description)
	}
	if len(f.Episodes) != 2 {
		t.Fatalf("episodes: %+v", f.Episodes)
	}
	e2, e1 := f.Episodes[0], f.Episodes[1]
	if e2.GUID != "ep-2" || *e2.DurationMs != 3723000 || e2.Published.Format(time.RFC3339) != "2026-03-03T10:00:00Z" {
		t.Fatalf("episode 2: %+v", e2)
	}
	if strings.Contains(e2.Description, "alert") || strings.Contains(e2.Description, "<") || !strings.Contains(e2.Description, "line two") {
		t.Fatalf("notes not plain: %q", e2.Description)
	}
	if e1.GUID != "https://cdn.example.com/ep1.m4a" || *e1.DurationMs != 754000 || e1.Published == nil {
		t.Fatalf("episode 1 (guid falls back to the enclosure): %+v", e1)
	}
}

func TestParseAtomAndRejectOthers(t *testing.T) {
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><title>A</title><entry><id>x1</id><title>One</title>
	<published>2026-01-01T00:00:00Z</published><link rel="enclosure" href="https://h.example/1.mp3" type="audio/mpeg"/></entry></feed>`
	f, err := ParseFeed([]byte(atom))
	if err != nil || f.Title != "A" || len(f.Episodes) != 1 || f.Episodes[0].GUID != "x1" {
		t.Fatalf("atom: %+v %v", f, err)
	}
	for _, bad := range []string{"<html><body>hi</body></html>", "not xml", ""} {
		if _, err := ParseFeed([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestFeedRefusesNonHTTPLinks(t *testing.T) {
	doc := `<rss><channel><title>T</title><itunes:image xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" href="file:///etc/passwd"/>
	<item><guid>a</guid><enclosure url="file:///etc/shadow"/></item><item><guid>b</guid><enclosure url="javascript:x"/></item></channel></rss>`
	f, err := ParseFeed([]byte(doc))
	if err != nil || f.Artwork != "" || len(f.Episodes) != 0 {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]int64{"90": 90000, "01:30": 90000, "1:00:00": 3600000, "12.5": 12500} {
		if got := ParseDuration(in); got == nil || *got != want {
			t.Fatalf("%q: %v", in, got)
		}
	}
	for _, in := range []string{"", "abc", "1:2:3:4", "-5", "0"} {
		if got := ParseDuration(in); got != nil {
			t.Fatalf("%q: %v", in, *got)
		}
	}
}

func TestNamesMatchOldLitara(t *testing.T) {
	if got := Slug("The Daily: News & Views!"); got != "the-daily--news---views-" {
		t.Fatalf("slug %q", got)
	}
	if Slug("???") != "podcast" || Slug("") != "podcast" {
		t.Fatalf("slug of punctuation %q", Slug("???"))
	}
	if got := EpisodeFileBase("tag:Example.com,2026:Ep/42"); got != "tag-Example-com-2026-Ep-42" {
		t.Fatalf("file base %q", got)
	}
	for _, bad := range []string{"../x.mp3", ".hidden.mp3", "a/b.mp3", `a\b.mp3`, ""} {
		if safeName(bad) {
			t.Fatalf("safeName(%q)", bad)
		}
	}
}

func TestOPMLRoundTrip(t *testing.T) {
	in := `<?xml version="1.0"?><opml version="1.0"><body>
	<outline text="Group"><outline type="rss" text="One" xmlUrl="https://a.example/feed"/>
	<outline type="rss" title="Two" text="ignored" xmlUrl="https://b.example/rss"/></outline>
	<outline type="rss" text="Dup" xmlUrl="https://a.example/feed"/><outline text="no url"/>
	<outline type="rss" text="Bad" xmlUrl="ftp://c.example/x"/></body></opml>`
	feeds, err := ParseOPML([]byte(in))
	if err != nil || len(feeds) != 2 || feeds[0].Title != "One" || feeds[1].Title != "Two" {
		t.Fatalf("%+v %v", feeds, err)
	}
	out := WriteOPML("Shows & more", []OPMLSubscription{{Title: "A & B", FeedURL: "https://a.example/feed?x=1&y=2"}}, time.Unix(0, 0))
	back, err := ParseOPML(out)
	if err != nil || len(back) != 1 || back[0].URL != "https://a.example/feed?x=1&y=2" || back[0].Title != "A & B" {
		t.Fatalf("round trip: %s\n%+v %v", out, back, err)
	}
	if _, err := ParseOPML([]byte("<html/>")); err == nil {
		t.Fatal("accepted html")
	}
}
