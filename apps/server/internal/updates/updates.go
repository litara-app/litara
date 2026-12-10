// Package updates tells administrators which Litara version is running and whether a newer release is out
// (ADR-0171). Once a day, and when an administrator asks, it reads the repository's GitHub Releases, takes the newest
// published release by semantic version, and records it. An administrator can turn the check off; then the server
// never contacts GitHub for it.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// Repo is the repository whose releases are Litara's.
const Repo = "litara-app/litara"

// Every is how often the server checks.
const Every = 24 * time.Hour

// Channels: a release build, an edge build (main, after the last release) or a local or branch build.
const (
	ChannelRelease = "release"
	ChannelEdge    = "edge"
	ChannelDev     = "dev"
)

// Channel names the kind of build from the reported version: "2.6.0" is a release, "2.6.0+edge.<commit>" an edge
// image built from main, anything else (a branch, a local build) dev.
func Channel(current string) string {
	v, ok := Parse(current)
	switch {
	case !ok:
		return ChannelDev
	case v.Build == "":
		return ChannelRelease
	case strings.HasPrefix(v.Build, "edge."):
		return ChannelEdge
	}
	return ChannelDev
}

// Release is a published Litara release.
type Release struct {
	Version     string
	Name        string
	URL         string
	PublishedAt *time.Time
}

// Checker reads releases from GitHub.
type Checker struct {
	Client *http.Client
	// API is the GitHub API base; empty means https://api.github.com.
	API  string
	Repo string
}

type ghRelease struct {
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	HTMLURL     string     `json:"html_url"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	PublishedAt *time.Time `json:"published_at"`
}

// Newest returns the newest published release by semantic version. Drafts never count, and pre-releases count only
// when withPre is set (the running build is itself a pre-release). Tags that are not semantic versions are skipped.
// It returns nil when the repository has no such release.
func (c Checker) Newest(ctx context.Context, withPre bool) (*Release, error) {
	base := c.API
	if base == "" {
		base = "https://api.github.com"
	}
	repo := c.Repo
	if repo == "" {
		repo = Repo
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/repos/"+repo+"/releases?per_page=100", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Litara update check")
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, errors.New("GitHub could not be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %d", res.StatusCode)
	}
	var list []ghRelease
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&list); err != nil {
		return nil, errors.New("GitHub's answer could not be read")
	}
	var best *Release
	var bestV Version
	for _, r := range list {
		v, ok := Parse(r.TagName)
		if !ok || r.Draft || v.Build != "" || ((r.Prerelease || v.Prerelease()) && !withPre) {
			continue
		}
		if best != nil && v.Compare(bestV) <= 0 {
			continue
		}
		url := r.HTMLURL
		if !strings.HasPrefix(url, "https://github.com/") {
			url = "https://github.com/" + repo + "/releases/tag/" + r.TagName
		}
		best, bestV = &Release{Version: v.String(), Name: strings.TrimSpace(r.Name), URL: url, PublishedAt: r.PublishedAt}, v
	}
	return best, nil
}

// Status is what the server knows about updates.
type Status struct {
	Current   string
	Channel   string
	Enabled   bool
	CheckedAt *time.Time
	Latest    *Release
	// Available is set when Latest is newer than the running version (build metadata ignored, so an edge build of
	// 2.6.0 is offered 2.7.0 but not 2.6.0).
	Available bool
	Error     *string
}

// Service keeps the switch and the last check.
type Service struct {
	Pool    *pgxpool.Pool
	Checker Checker
	Current string
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Status reads the switch and the last check. A database without the row reads as on and never checked.
func (s *Service) Status(ctx context.Context) (Status, error) {
	st := Status{Current: s.Current, Channel: Channel(s.Current), Enabled: true}
	row, err := sqlcgen.New(s.Pool).GetUpdateCheck(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Enabled, st.CheckedAt, st.Error = row.Enabled, row.CheckedAt, row.LastError
	if row.LatestVersion != nil {
		st.Latest = &Release{Version: *row.LatestVersion, URL: deref(row.LatestUrl), Name: deref(row.LatestName), PublishedAt: row.LatestPublishedAt}
		st.Available = Newer(*row.LatestVersion, s.Current)
	}
	return st, nil
}

// Newer reports whether latest is a newer version than current. An unreadable current version is never offered one.
func Newer(latest, current string) bool {
	l, ok1 := Parse(latest)
	c, ok2 := Parse(current)
	return ok1 && ok2 && l.Compare(c) > 0
}

// SetEnabled turns the check on or off.
func (s *Service) SetEnabled(ctx context.Context, on bool, by uuid.UUID) error {
	return sqlcgen.New(s.Pool).SetUpdateCheckEnabled(ctx, sqlcgen.SetUpdateCheckEnabledParams{Enabled: on,
		UpdatedBy: uuid.NullUUID{UUID: by, Valid: by != uuid.Nil}})
}

// Check asks GitHub for the newest release and records it. It does nothing while the check is off. A failed check is
// recorded, keeps the last release found, and is returned.
func (s *Service) Check(ctx context.Context) error {
	st, err := s.Status(ctx)
	if err != nil {
		return err
	}
	if !st.Enabled {
		return nil
	}
	cur, _ := Parse(s.Current)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rel, cerr := s.Checker.Newest(ctx, cur.Prerelease())
	p := sqlcgen.RecordUpdateCheckParams{CheckedAt: s.now()}
	if cerr != nil {
		msg := cerr.Error()
		p.Error = &msg
	} else if rel != nil {
		p.LatestVersion, p.LatestUrl, p.LatestPublishedAt = &rel.Version, &rel.URL, rel.PublishedAt
		if rel.Name != "" {
			p.LatestName = &rel.Name
		}
	}
	if err := sqlcgen.New(s.Pool).RecordUpdateCheck(ctx, p); err != nil {
		return err
	}
	return cerr
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
