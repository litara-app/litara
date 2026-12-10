package wire

import "encoding/json"

// ---- scans ---------------------------------------------------------------

type ScanRun struct {
	ID          string  `json:"id" format:"uuid"`
	LibraryID   string  `json:"libraryId" format:"uuid"`
	Trigger     string  `json:"trigger" enum:"schedule,event,manual,verify"`
	State       string  `json:"state" enum:"queued,running,completed,failed,skipped"`
	Health      *string `json:"health,omitempty" enum:"healthy,unavailable,identity_mismatch"`
	FilesSeen   int     `json:"filesSeen"`
	CreatedAt   string  `json:"createdAt" format:"date-time"`
	CompletedAt *string `json:"completedAt,omitempty" format:"date-time"`
	Failure     *string `json:"failure,omitempty"`
}

type ScanRunList struct {
	Items []ScanRun `json:"items"`
}

type StartScan struct {
	Verify bool `json:"verify,omitempty" doc:"Also re-hash every file to detect changed bytes with unchanged size and time."`
}

// ---- reviews ---------------------------------------------------------------

type Review struct {
	ID         string         `json:"id" format:"uuid"`
	Kind       string         `json:"kind" enum:"move,grouping,ordering,association,provider,import,write"`
	SubjectKey string         `json:"subjectKey"`
	Candidates map[string]any `json:"candidates"`
	CreatedAt  string         `json:"createdAt" format:"date-time"`
}

type ReviewList struct {
	Items []Review `json:"items"`
}

// ReviewResolution is the reviewer's decision; the allowed actions depend on the item kind.
type ReviewResolution struct {
	Action        string   `json:"action" enum:"move,keep_separate,order,link,group_as_one,choose,apply,reject,separate,assign,ignore"`
	MissingFileID string   `json:"missingFileId,omitempty" format:"uuid"`
	NewPath       string   `json:"newPath,omitempty" maxLength:"4096"`
	Files         []string `json:"files,omitempty" maxItems:"10000"`
	TitleID       string   `json:"titleId,omitempty" format:"uuid"`
	Path          string   `json:"path,omitempty" maxLength:"4096"`
	Index         *int     `json:"index,omitempty" minimum:"0" maximum:"4"`
	RecordingID   string   `json:"recordingId,omitempty" format:"uuid" doc:"The audiobook a sidecar belongs to (assign)."`
	EditionID     string   `json:"editionId,omitempty" format:"uuid" doc:"The ebook a sidecar belongs to (assign)."`
}

// ---- metadata ------------------------------------------------------------------

type MetadataConflict struct {
	Source string          `json:"source" enum:"user,scan,sidecar,embedded,provider"`
	Value  json.RawMessage `json:"value" doc:"The suppressed value." type:"object" additionalProperties:"true"`
}

type MetadataField struct {
	Field     string             `json:"field" enum:"title,authors,series_name,series_index,narrators,publisher,published,isbn,description"`
	Source    string             `json:"source" enum:"user,scan,sidecar,embedded,provider"`
	Cleared   bool               `json:"cleared"`
	Value     json.RawMessage    `json:"value,omitempty" doc:"Absent when the field was deliberately cleared." type:"object" additionalProperties:"true"`
	Conflicts []MetadataConflict `json:"conflicts,omitempty"`
	// Locked is the person's lock (ADR-0097). It is separate from the source: an edit is not locked unless locked.
	Locked bool `json:"locked"`
}

type MetadataReport struct {
	// Revision is the title's metadata revision. A save sends it back as baseRevision (ADR-0095 decision 4).
	Revision string          `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Fields   []MetadataField `json:"fields"`
}

// SetMetadata stores a protected edit (value) or a protected clear (clear=true).
type SetMetadata struct {
	Value json.RawMessage `json:"value,omitempty" type:"object" additionalProperties:"true"`
	Clear bool            `json:"clear,omitempty"`
}

// ---- imports ---------------------------------------------------------------------

type PlanImport struct {
	SourcePath string `json:"sourcePath" minLength:"1" maxLength:"4096" doc:"Absolute directory on the server; read-only and never modified."`
}

type ImportItem struct {
	ID          string  `json:"id" format:"uuid"`
	SourceRel   string  `json:"sourceRel"`
	SizeBytes   int64   `json:"sizeBytes"`
	TargetRel   string  `json:"targetRel"`
	Suffixed    bool    `json:"suffixed" doc:"The target name was changed to avoid overwriting an existing file."`
	DuplicateOf *string `json:"duplicateOf,omitempty" format:"uuid"`
	Decision    string  `json:"decision" enum:"pending,import,skip"`
	State       string  `json:"state" enum:"planned,copying,verified,published,failed,skipped"`
	Detail      *string `json:"detail,omitempty"`
}

type ImportPlan struct {
	ID         string       `json:"id" format:"uuid"`
	LibraryID  string       `json:"libraryId" format:"uuid"`
	SourcePath string       `json:"sourcePath"`
	Origin     string       `json:"origin" enum:"folder,drop" doc:"drop: from the book drop, whose files are removed once their copies are verified (ADR-0140)"`
	State      string       `json:"state" enum:"planned,approved,running,completed,failed,cancelled"`
	Items      []ImportItem `json:"items"`
}

// BookDrop is the server's book drop folder (ADR-0140).
type BookDrop struct {
	Enabled bool           `json:"enabled" doc:"false when the server has no LITARA_BOOK_DROP_PATH or an administrator has turned the book drop off (ADR-0157)"`
	Files   []BookDropFile `json:"files"`
}

// BookDropSettings is the book drop switch and what the server can tell about its folder (ADR-0157).
type BookDropSettings struct {
	Enabled bool   `json:"enabled" doc:"The administrator's switch. The book drop works only when this is on and the folder state is ok"`
	Path    string `json:"path,omitempty" doc:"LITARA_BOOK_DROP_PATH as configured; absent when it is not set"`
	Folder  string `json:"folder" enum:"unset,missing,not_folder,not_writable,inside_library,ok" doc:"The drop folder's state, checked on each read"`
	Message string `json:"message" doc:"What the folder state means for the administrator, and what to change"`
}

type BookDropSettingsWrite struct {
	Enabled bool `json:"enabled"`
}

type BookDropFile struct {
	Path       string `json:"path" doc:"Relative to the drop folder, slash-separated"`
	SizeBytes  int64  `json:"sizeBytes"`
	ModifiedAt string `json:"modifiedAt" format:"date-time"`
	Ready      bool   `json:"ready" doc:"false while the file may still be arriving; it cannot be imported yet"`
	// Search and Match are absent while the file is arriving (ADR-0161).
	Search *BookDropSearch `json:"search,omitempty" doc:"What an online lookup of this file sends; absent while it is arriving"`
	Match  *BookDropMatch  `json:"match,omitempty" doc:"The match that will be applied once the file is imported; absent while it is arriving"`
}

// BookDropSearch is what an online lookup of a drop file sends (ADR-0161).
type BookDropSearch struct {
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	ISBN    string   `json:"isbn,omitempty"`
	ASIN    string   `json:"asin,omitempty"`
	From    string   `json:"from" enum:"file,name,edited" doc:"file: the book's own metadata; name: its file or folder name; edited: typed by an administrator"`
}

// BookDropSearchWrite replaces a drop file's search terms, or with reset reads them from the file again.
type BookDropSearchWrite struct {
	Title   string   `json:"title,omitempty" maxLength:"512"`
	Authors []string `json:"authors,omitempty" maxItems:"20" items.maxLength:"256"`
	ISBN    string   `json:"isbn,omitempty" maxLength:"20"`
	ASIN    string   `json:"asin,omitempty" maxLength:"20"`
	Reset   bool     `json:"reset,omitempty" doc:"Read the terms from the file again; the other fields are ignored"`
}

// BookDropMatch is a drop file's match (ADR-0161).
type BookDropMatch struct {
	State     string   `json:"state" enum:"none,matched,choose,no_match,failed" doc:"none: not looked up, or imported with the file's own details; choose: results need a person; failed: the sources could not be reached"`
	Rule      string   `json:"rule,omitempty" enum:"identifier,title_author,chosen"`
	Provider  string   `json:"provider,omitempty" doc:"The source shown; a match by rule may hold several"`
	Title     string   `json:"title,omitempty"`
	Authors   []string `json:"authors,omitempty"`
	Published string   `json:"published,omitempty"`
}

// BookDropAutoMatch asks for auto-match of some drop files with a library's sources.
type BookDropAutoMatch struct {
	Files []string `json:"files" minItems:"1" maxItems:"20" doc:"Paths from the book drop listing"`
}

// BookDropProviderSearch searches a library's sources with a drop file's terms, for a person to choose a result.
type BookDropProviderSearch struct {
	Path  string `json:"path" minLength:"1" maxLength:"4096"`
	Fresh bool   `json:"fresh,omitempty"`
}

type BookDropProviderResults struct {
	Path      string           `json:"path"`
	Enabled   bool             `json:"enabled"`
	Providers []string         `json:"providers" maxItems:"5"`
	Query     ProviderQuery    `json:"query"`
	Results   []ProviderResult `json:"results" maxItems:"8"`
}

// BookDropChoose takes one result of a BookDropProviderSearch as the file's match.
type BookDropChoose struct {
	Path        string `json:"path" minLength:"1" maxLength:"4096"`
	Provider    string `json:"provider" enum:"open_library,google_books,audnexus,hardcover,goodreads"`
	CandidateID string `json:"candidateId" maxLength:"256"`
}

type BookDropUploaded struct {
	Paths []string `json:"paths" doc:"The names the files were saved under, in upload order"`
}

type PlanBookDropImport struct {
	Files []string `json:"files" minItems:"1" maxItems:"1000" doc:"Paths from the book drop listing"`
}

type ImportDecision struct {
	Decision string `json:"decision" enum:"import,skip"`
}

// ---- write-back --------------------------------------------------------------------

type PlanInFile struct {
	Changes map[string]json.RawMessage `json:"changes" minProperties:"1" doc:"Fields to write: title, authors, series_name, series_index, narrators, publisher, published, isbn, description. An EPUB cannot hold narrators or a page count."`
}

// PlanCoverInFile asks to embed the title's stored cover in one ebook file (ADR-0086).
type PlanCoverInFile struct {
	Medium string `json:"medium" enum:"ebook,audio"`
}

type Writeback struct {
	ID        string          `json:"id" format:"uuid"`
	LibraryID string          `json:"libraryId" format:"uuid"`
	Kind      string          `json:"kind" enum:"sidecar,in_file"`
	Format    *string         `json:"format,omitempty"`
	Target    string          `json:"target"`
	Stage     string          `json:"stage" enum:"planned,approved,staged,validated,backed_up,published,recovered,abandoned,refused"`
	Detail    *string         `json:"detail,omitempty"`
	BackedUp  bool            `json:"backedUp"`
	Diff      json.RawMessage `json:"diff" type:"object" additionalProperties:"true"`
}

type WriterCapability struct {
	Format  string `json:"format" enum:"epub,mp3,flac,m4a,m4b"`
	Enabled bool   `json:"enabled"`
	// Reason is present while Enabled is false: why in-file writing is not available for the format.
	Reason string `json:"reason,omitempty" maxLength:"512"`
}

type WriterCapabilityList struct {
	Items []WriterCapability `json:"items"`
}

// CoverWritebacks is one plan per file of an audiobook.
type CoverWritebacks struct {
	Items []Writeback `json:"items" maxItems:"500"`
}
