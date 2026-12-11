package wire

// T005 edition/title wire shapes (contracts/t005/openapi.json). Go names omit
// the contract's T005 prefix only where noted; JSON shapes are exact.

type EditionIssue struct {
	Code   string `json:"code" maxLength:"128"`
	Detail string `json:"detail" maxLength:"2048"`
}

type Capability struct {
	State  string         `json:"state" enum:"supported,incomplete,unsupported"`
	Issues []EditionIssue `json:"issues" maxItems:"100"`
}

type EditionFile struct {
	ID             string `json:"id" format:"uuid"`
	ContentVersion string `json:"contentVersion" format:"uuid"`
	Format         string `json:"format" enum:"epub,kepub,mobi,azw,azw3,fb2,pdf,cbz,cbr,cb7"`
	MimeType       string `json:"mimeType" maxLength:"128"`
	// Filename is the file's own name on disk, without its folder (for example "Dune.epub").
	Filename     string  `json:"filename" maxLength:"1024" doc:"The file's name on disk, without its folder."`
	SizeBytes    *int64  `json:"sizeBytes" minimum:"0" maximum:"9007199254740991" nullable:"true"`
	Availability string  `json:"availability" enum:"available,missing,unavailable,unverified"`
	ContentPath  *string `json:"contentPath" pattern:"^/api/v1/files/[0-9a-f-]+/versions/[0-9a-f-]+/content$" nullable:"true"`
}

type ReadingCompletion struct {
	Revision  string  `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Finished  bool    `json:"finished"`
	ChangedAt *string `json:"changedAt" format:"date-time" nullable:"true"`
}

type EditionCapabilities struct {
	Read          Capability `json:"read"`
	Download      Capability `json:"download"`
	Resume        Capability `json:"resume"`
	TextSelection Capability `json:"textSelection"`
	TextHighlight Capability `json:"textHighlight"`
	PageNote      Capability `json:"pageNote"`
	Bookmark      Capability `json:"bookmark"`
}

type Edition struct {
	ID           string              `json:"id" format:"uuid"`
	TitleID      string              `json:"titleId" format:"uuid"`
	LibraryID    string              `json:"libraryId" format:"uuid"`
	Revision     string              `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Label        string              `json:"label" maxLength:"1024"`
	Language     *string             `json:"language" maxLength:"128" nullable:"true"`
	File         EditionFile         `json:"file"`
	Readiness    string              `json:"readiness" enum:"ready,incomplete,unsupported"`
	Issues       []EditionIssue      `json:"issues" maxItems:"100"`
	Completion   ReadingCompletion   `json:"completion"`
	Capabilities EditionCapabilities `json:"capabilities"`
}

type Editions struct {
	Items []Edition `json:"items" maxItems:"200"`
	Total int64     `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page  int64     `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size  int64     `json:"size" minimum:"1" maximum:"200"`
}

type Title struct {
	ID                string   `json:"id" format:"uuid"`
	Title             string   `json:"title" maxLength:"2048"`
	Authors           []Str512 `json:"authors" maxItems:"100"`
	Series            []Str512 `json:"series" maxItems:"100"`
	Languages         []Str128 `json:"languages" maxItems:"100"`
	EditionCount      int64    `json:"editionCount" minimum:"0" maximum:"9007199254740991"`
	RecordingCount    int64    `json:"recordingCount" minimum:"0" maximum:"9007199254740991"`
	PhysicalCopyCount int64    `json:"physicalCopyCount" minimum:"0" maximum:"9007199254740991" doc:"Paper copies in granted libraries (ADR-0116)."`
	LastActivityAt    *string  `json:"lastActivityAt" format:"date-time" nullable:"true"`
}

// TitleRow is one row of the library table: the title plus what the table shows and sorts by.
type TitleRow struct {
	Title
	LibraryIDs   []string       `json:"libraryIds" maxItems:"200" doc:"Granted libraries that hold the title." items:"format:uuid"`
	Formats      []string       `json:"formats" maxItems:"32" doc:"Ebook formats such as epub or pdf, audio when there is a recording and paper when there is a paper copy."`
	AudioFormats []string       `json:"audioFormats" maxItems:"32" doc:"File extensions of the title's audiobook recordings, such as m4b or mp3, lower case (ADR-0176). Empty when it has none."`
	AddedAt      string         `json:"addedAt" format:"date-time" doc:"When the title first appeared in a granted library."`
	SeriesIndex  *float64       `json:"seriesIndex" minimum:"0" nullable:"true"`
	Publisher    *string        `json:"publisher" maxLength:"512" nullable:"true"`
	Published    *string        `json:"published" pattern:"^[0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?$" nullable:"true"`
	PageCount    *int64         `json:"pageCount" minimum:"1" maximum:"100000" nullable:"true"`
	RatingHalves *int64         `json:"ratingHalves" minimum:"1" maximum:"10" nullable:"true" doc:"The caller's own rating in half stars."`
	Status       string         `json:"status" enum:"unread,want_to_read,reading,on_hold,rereading,finished,abandoned" doc:"The caller's own reading status (ADR-0163); finished is shown as Read."`
	Progress     *TitleProgress `json:"progress,omitempty" doc:"Where the caller is in the title, for a progress bar on its cover (ADR-0177). Left out when there is no bar to show."`
}

type TitleRows struct {
	Items []TitleRow `json:"items" maxItems:"200"`
	Total int64      `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page  int64      `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size  int64      `json:"size" minimum:"1" maximum:"200"`
	// Letters is filled on the first page of a list sorted by title, author or series (ADR-0152).
	Letters []LetterStart `json:"letters,omitempty" maxItems:"27" doc:"On the first page of a list sorted by title, author or series: each letter with titles, in list order, and the position of its first title. # holds names that start with anything other than A to Z."`
}

// LetterStart is where the titles filed under one letter begin in a sorted list.
type LetterStart struct {
	Letter string `json:"letter" pattern:"^[A-Z#]$"`
	Offset int64  `json:"offset" minimum:"0" maximum:"9007199254740991" doc:"Zero-based position of the first title under this letter."`
}

type Titles struct {
	Items []Title `json:"items" maxItems:"200"`
	Total int64   `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page  int64   `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size  int64   `json:"size" minimum:"1" maximum:"200"`
}

type TitleDetail struct {
	Title          Title  `json:"title"`
	EditionsPath   string `json:"editionsPath" maxLength:"1024"`
	RecordingsPath string `json:"recordingsPath" maxLength:"1024"`
	// The title's own details (ADR-0116), else those of its oldest edition the caller can see.
	Publisher   *string        `json:"publisher" maxLength:"512" nullable:"true"`
	Published   *string        `json:"published" maxLength:"32" nullable:"true"`
	Description *string        `json:"description" maxLength:"8000" nullable:"true"`
	Progress    *TitleProgress `json:"progress,omitempty" doc:"Where the caller is in the title, for a progress bar on its cover (ADR-0177). Left out when there is no bar to show."`
}

// TitleProgress is where one person is in a title they are reading (ADR-0177). Bars is what the cover shows: one bar,
// or two (reading and listening) when the person chose to see both. A title that is not being read has no progress.
type TitleProgress struct {
	Bars  []ProgressBar `json:"bars" maxItems:"2" doc:"The bars to draw on the cover, top to bottom."`
	Ebook *float64      `json:"ebook" minimum:"0" maximum:"1" nullable:"true" doc:"How far through the ebook, from the latest reading session."`
	Audio *float64      `json:"audio" minimum:"0" maximum:"1" nullable:"true" doc:"How far through the audiobook, from the saved listening place."`
	Paper *float64      `json:"paper" minimum:"0" maximum:"1" nullable:"true" doc:"How far through a paper copy, from the page reached."`
}

// ProgressBar is one bar on a cover.
type ProgressBar struct {
	Medium   string  `json:"medium" enum:"ebook,audio,paper" doc:"Which reading the bar shows."`
	Fraction float64 `json:"fraction" minimum:"0" maximum:"1"`
}

// ProgressBarModes are the ways a cover can show a title read and heard at the same time (ADR-0177).
var ProgressBarModes = []string{"ahead", "ebook", "audio", "recent", "both", "off"}

// ProgressBarSettings is how covers show progress for the caller: the server default, their own choice and the result.
type ProgressBarSettings struct {
	Default   string `json:"default" enum:"ahead,ebook,audio,recent,both,off" doc:"The administrator's default for everyone."`
	Choice    string `json:"choice" enum:"default,ahead,ebook,audio,recent,both,off" doc:"The caller's own choice; default follows the administrator's."`
	Effective string `json:"effective" enum:"ahead,ebook,audio,recent,both,off" doc:"What the caller's covers show."`
}

// ProgressBarChoice sets the caller's own choice.
type ProgressBarChoice struct {
	Choice string `json:"choice" enum:"default,ahead,ebook,audio,recent,both,off" doc:"ahead: whichever of the ebook and audiobook is further along; ebook or audio: always that one; recent: the one used last; both: two bars; off: no bar; default: follow the administrator."`
}

// ProgressBarDefault sets the server default.
type ProgressBarDefault struct {
	Default string `json:"default" enum:"ahead,ebook,audio,recent,both,off"`
}

type RecordingLink struct {
	ID           string `json:"id" format:"uuid"`
	LibraryID    string `json:"libraryId" format:"uuid"`
	Label        string `json:"label" maxLength:"1024"`
	SnapshotPath string `json:"snapshotPath" maxLength:"1024"`
}

type RecordingLinks struct {
	Items []RecordingLink `json:"items" maxItems:"200"`
	Total int64           `json:"total" minimum:"0" maximum:"9007199254740991"`
	Page  int64           `json:"page" minimum:"0" maximum:"9007199254740991"`
	Size  int64           `json:"size" minimum:"1" maximum:"200"`
}

// ReadingPositionState: the typed position arrives with the reading-state slice;
// until then Position is always JSON null.
type ReadingPositionState struct {
	Revision                string                    `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Position                Nullable[ReadingPosition] `json:"position"`
	UnresolvedConflictCount int64                     `json:"unresolvedConflictCount" minimum:"0" maximum:"9007199254740991"`
	ConflictsPath           string                    `json:"conflictsPath" maxLength:"1024"`
}

type ReaderSnapshot struct {
	SchemaVersion int                  `json:"schemaVersion" enum:"1"`
	Edition       Edition              `json:"edition"`
	Position      ReadingPositionState `json:"position"`
	Engine        string               `json:"engine" enum:"foliate,pdfjs,image-pages,none"`
	EngineProfile string               `json:"engineProfile" maxLength:"128"`
	PageManifest  *string              `json:"pageManifestPath" maxLength:"1024" nullable:"true"`
}

// TitleFilter is one node of a filter tree (ADR-0085): a group joins its rules with AND or OR, a rule tests one field.
// A group may hold rules and other groups, to the depth and size the server enforces.
type TitleFilter struct {
	Type     string        `json:"type" enum:"group,rule"`
	Join     string        `json:"join,omitempty" enum:"AND,OR" doc:"For a group: how its rules combine."`
	Rules    []TitleFilter `json:"rules,omitempty" maxItems:"30" doc:"For a group: its rules and nested groups."`
	Field    string        `json:"field,omitempty" enum:"title,author,series,publisher,language,format,tag,genre,status,library,rating,published,added,pages,series_index,has_ebook,has_audio,has_description,has_physical" doc:"For a rule: what to test."`
	Operator string        `json:"operator,omitempty" enum:"is,is_not,contains,not_contains,is_empty,not_empty,gt,gte,lt,lte,between,before,after" doc:"For a rule; which operators a field accepts is checked by the server."`
	Value    any           `json:"value,omitempty" doc:"A string, a number, a boolean or a list of up to 20 strings, by field and operator."`
	ValueTo  any           `json:"valueTo,omitempty" doc:"The upper end for between."`
}

// TitleSearchRequest asks for a page of titles matching a filter tree.
type TitleSearchRequest struct {
	Filter    *TitleFilter `json:"filter,omitempty"`
	Q         string       `json:"q,omitempty" maxLength:"512" doc:"Literal substring over title, authors and series, applied in addition to the tree."`
	LibraryID string       `json:"libraryId,omitempty" format:"uuid"`
	MediaKind string       `json:"mediaKind,omitempty" enum:"ebook,audio"`
	Sort      string       `json:"sort,omitempty" enum:"title,author,series,series_index,publisher,published,language,status,pages,rating,editions,added" doc:"Default title."`
	Order     string       `json:"order,omitempty" enum:"asc,desc" doc:"Default asc."`
	Page      int64        `json:"page,omitempty" minimum:"0" maximum:"9007199254740991"`
	Size      int64        `json:"size,omitempty" minimum:"1" maximum:"200" doc:"Default 24."`
}
