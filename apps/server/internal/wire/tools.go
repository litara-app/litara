package wire

// ToolMember is one book or file named by a Tools list (ADR-0137). Paths are relative to the library folder.
type ToolMember struct {
	TitleID     string   `json:"titleId,omitempty" format:"uuid"`
	Title       string   `json:"title,omitempty"`
	Authors     []string `json:"authors"`
	Format      string   `json:"format,omitempty" doc:"Such as epub, or audiobook."`
	Path        string   `json:"path,omitempty"`
	LibraryID   string   `json:"libraryId" format:"uuid"`
	LibraryName string   `json:"libraryName"`
	SizeBytes   int64    `json:"sizeBytes,omitempty"`
}

// MissingFile is a cataloged file the scanner no longer finds.
type MissingFile struct {
	FileID       string      `json:"fileId" format:"uuid"`
	LibraryID    string      `json:"libraryId" format:"uuid"`
	LibraryName  string      `json:"libraryName"`
	Path         string      `json:"path"`
	LastSeenAt   string      `json:"lastSeenAt" format:"date-time"`
	MissingScans int         `json:"missingScans" doc:"How many scans in a row have not found it."`
	Book         *ToolMember `json:"book,omitempty" doc:"The book it belonged to, when it still has one."`
}

type MissingFileList struct {
	Items []MissingFile `json:"items"`
	Total int           `json:"total"`
	Page  int           `json:"page"`
	Size  int           `json:"size"`
}

// DuplicateGroup is a set of books or files that look like one.
type DuplicateGroup struct {
	Kind    string       `json:"kind" enum:"identical_files,same_title"`
	Key     string       `json:"key" doc:"Stable within a kind: the content hash, or the normalised title and authors."`
	Members []ToolMember `json:"members"`
}

type DuplicateGroupList struct {
	Items []DuplicateGroup `json:"items"`
	Total int              `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
}

// ChapterHealthItem is one audiobook recording and what its chapters look like.
type ChapterHealthItem struct {
	RecordingID string   `json:"recordingId" format:"uuid"`
	TitleID     string   `json:"titleId" format:"uuid"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	LibraryID   string   `json:"libraryId" format:"uuid"`
	LibraryName string   `json:"libraryName"`
	Files       int      `json:"files"`
	Chapters    int      `json:"chapters"`
	Source      string   `json:"source,omitempty" enum:"user,cue,embedded" doc:"The chapter list in use; empty when there is none."`
}

type ChapterHealthCounts struct {
	None       int `json:"none"`
	OnePerFile int `json:"onePerFile"`
	Numbered   int `json:"numbered"`
	Edited     int `json:"edited"`
}

type ChapterHealthList struct {
	Items  []ChapterHealthItem `json:"items"`
	Counts ChapterHealthCounts `json:"counts"`
	Total  int                 `json:"total"`
	Page   int                 `json:"page"`
	Size   int                 `json:"size"`
}

// DetailsFile is a CUE, OPF or Litara JSON file beside the books and what became of it (ADR-0138).
type DetailsFile struct {
	Kind        string      `json:"kind" enum:"cue,json,opf"`
	Path        string      `json:"path" doc:"Relative to the library folder."`
	LibraryID   string      `json:"libraryId" format:"uuid"`
	LibraryName string      `json:"libraryName"`
	Status      string      `json:"status" enum:"in_use,several,matches_none"`
	Reason      string      `json:"reason,omitempty"`
	Book        *ToolMember `json:"book,omitempty" doc:"The book it describes, when it is in use."`
}

type DetailsFileList struct {
	Items []DetailsFile `json:"items"`
	Total int           `json:"total"`
	Page  int           `json:"page"`
	Size  int           `json:"size"`
}
