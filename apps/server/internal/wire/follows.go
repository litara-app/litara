package wire

// Follows and the Coming soon page (ADR-0150 points 7 and 8).

// Follow is an author or series a reader follows, or has unfollowed.
type Follow struct {
	Kind      string `json:"kind" enum:"author,series"`
	Name      string `json:"name"`
	Following bool   `json:"following"`
	Source    string `json:"source" enum:"started,chosen" doc:"started: from a book the reader started or finished; chosen: set by hand."`
}

// FollowList holds a reader's follows, and the started authors and series they unfollowed so they can follow again.
type FollowList struct {
	Items []Follow `json:"items" maxItems:"100000"`
}

// FollowChange follows or unfollows an author or series the reader can see.
type FollowChange struct {
	Kind   string `json:"kind" enum:"author,series"`
	Name   string `json:"name" minLength:"1" maxLength:"512"`
	Follow bool   `json:"follow"`
}

// Coming soon scopes.
const (
	ScopeFollowed = "followed"
	ScopeAll      = "all"
)

// ComingSoon lists new and coming books, soonest first; undated ones last.
type ComingSoon struct {
	Scope     string        `json:"scope" enum:"followed,all"`
	Following int           `json:"following" minimum:"0" doc:"How many authors and series the reader follows."`
	Items     []ReleaseItem `json:"items" maxItems:"2000"`
}

// ReleaseItem is a book out within the last 60 days, or announced, that none of the viewer's libraries holds. It is
// display information only, not a catalog title.
type ReleaseItem struct {
	Key          string   `json:"key" doc:"Stable within a list, for keys in the UI."`
	Title        string   `json:"title"`
	Authors      []string `json:"authors" maxItems:"5"`
	Released     string   `json:"released" doc:"YYYY, YYYY-MM or YYYY-MM-DD; empty when not announced."`
	State        string   `json:"state" enum:"new,coming"`
	URL          string   `json:"url" doc:"The book on the provider's site; empty when unknown."`
	SeriesName   string   `json:"seriesName" doc:"Empty when the book is in no numbered series."`
	SeriesNumber int      `json:"seriesNumber" minimum:"0" doc:"0 when unknown."`
	CoverPath    string   `json:"coverPath" doc:"The stored cover, as a path under the API base; empty when none."`
	Followed     bool     `json:"followed" doc:"Whether the reader follows its author or series."`
}
