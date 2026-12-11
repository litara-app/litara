package wire

// DirectoryAuthor is one author in the author directory (ADR-0100): a name, matched ignoring case, with the number of
// titles the viewer can see. Name is the most common spelling among those titles.
type DirectoryAuthor struct {
	Name         string `json:"name"`
	Titles       int64  `json:"titles" minimum:"1"`
	CoverTitleID string `json:"coverTitleId" format:"uuid" doc:"A title of this author whose cover can stand for them."`
	SeriesCount  int64  `json:"seriesCount" minimum:"0" doc:"How many series this author's visible titles belong to."`
	// LastName is the saved correction, or the guess from the name (ADR-0101).
	LastName     string  `json:"lastName" doc:"The last name used for sorting and letters: a saved correction, or a guess."`
	PhotoVersion *string `json:"photoVersion" format:"uuid" nullable:"true" doc:"Set when the author has a stored photo; changes with it."`
	// Covers lets a client show a few of the author's books beside them (ADR-0178).
	Covers []DirectoryCover `json:"covers" maxItems:"3" doc:"Up to three of the author's titles, by title, for a fan of covers."`
}

type DirectoryAuthors struct {
	Items []DirectoryAuthor `json:"items" maxItems:"200"`
	// Letters ignores the letter filter, so the A to Z row keeps its other choices.
	Letters []string `json:"letters" maxItems:"26" doc:"The A to Z letters with authors matching the search under this sort."`
	// Starts says where each letter begins when no letter filter is set, so the web can jump to it (ADR-0152).
	Starts []LetterStart `json:"starts,omitempty" maxItems:"27" doc:"Without a letter filter: each letter with authors, in list order, and the position of its first author. # holds names that start with anything other than A to Z."`
	Total  int64         `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page   int64         `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size   int64         `json:"size" minimum:"1" maximum:"200"`
}

// DirectorySeries is one series in the series directory (ADR-0100).
type DirectorySeries struct {
	Name         string           `json:"name"`
	Titles       int64            `json:"titles" minimum:"1"`
	CoverTitleID string           `json:"coverTitleId" format:"uuid" doc:"The earliest title in series order."`
	Authors      []string         `json:"authors" maxItems:"3" doc:"Up to three first authors of the series' titles."`
	Covers       []DirectoryCover `json:"covers" maxItems:"5" doc:"Up to five titles in series order, for a stack of covers."`
	Finished     int64            `json:"finished" minimum:"0" doc:"How many of the visible titles the caller has finished."`
	SeriesCompletion
	Matched bool `json:"matched" doc:"Whether the series is matched with an online record, which lists its books (ADR-0103)."`
}

// SeriesCompletion counts the books of a matched series that the caller lacks, by state (ADR-0150). All are zero for
// a series that is not matched.
type SeriesCompletion struct {
	Missing     int64  `json:"missing" minimum:"0" doc:"Books that are out, new ones included."`
	New         int64  `json:"new" minimum:"0" doc:"Books out within the last 60 days."`
	Coming      int64  `json:"coming" minimum:"0" doc:"Books announced and not out yet."`
	NextRelease string `json:"nextRelease,omitempty" doc:"The earliest date (YYYY, YYYY-MM or YYYY-MM-DD) of a coming book; empty when none has a date."`
}

// DirectoryCover names one title whose cover stands in a series stack.
type DirectoryCover struct {
	TitleID string `json:"titleId" format:"uuid"`
	Title   string `json:"title" maxLength:"2048"`
	Medium  string `json:"medium" enum:"ebook,audio" doc:"Which cover to show: the ebook one when the caller can see an ebook."`
}

// ContinueReading is the title an author or series page offers to continue (ADR-0104). Every field is null when there
// is nothing left to read.
type ContinueReading struct {
	TitleID *string `json:"titleId" format:"uuid" nullable:"true"`
	Title   *string `json:"title" maxLength:"2048" nullable:"true"`
	Medium  *string `json:"medium" enum:"ebook,audio" nullable:"true" doc:"What to open: the one used most recently, or the ebook of an unread title."`
	State   *string `json:"state" enum:"reading,unread" nullable:"true"`
}

type DirectorySeriesPage struct {
	Items []DirectorySeries `json:"items" maxItems:"200"`
	Total int64             `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page  int64             `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size  int64             `json:"size" minimum:"1" maximum:"200"`
}
