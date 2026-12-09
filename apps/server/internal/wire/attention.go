package wire

// AttentionBook is a book offered as, or named by, an answer (ADR-0134).
type AttentionBook struct {
	TitleID     string   `json:"titleId" format:"uuid"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Formats     []string `json:"formats,omitempty" doc:"What this title already holds, such as epub or audiobook."`
	Path        string   `json:"path,omitempty" doc:"A file of this book, relative to the library folder."`
	RecordingID string   `json:"recordingId,omitempty" format:"uuid"`
	EditionID   string   `json:"editionId,omitempty" format:"uuid"`
}

// AttentionFile is a file a question is about. Paths are relative to the library folder.
type AttentionFile struct {
	Path   string `json:"path"`
	FileID string `json:"fileId,omitempty" format:"uuid" doc:"The cataloged file, for a path that has gone missing."`
	Album  string `json:"album,omitempty"`
	Track  string `json:"track,omitempty"`
}

type AttentionChapterList struct {
	Path     string   `json:"path"`
	Chapters []string `json:"chapters" doc:"The first chapter names in the file; empty when it cannot be read."`
	Total    int      `json:"total"`
}

// AttentionItem is one question the file scanner could not settle by itself.
type AttentionItem struct {
	ID           string                 `json:"id" format:"uuid"`
	LibraryID    string                 `json:"libraryId" format:"uuid"`
	LibraryName  string                 `json:"libraryName"`
	Situation    string                 `json:"situation" enum:"same_book,moved_file,audio_order,mixed_albums,chapter_lists,sidecar_owner,sidecar_unowned,unknown"`
	CreatedAt    string                 `json:"createdAt" format:"date-time"`
	Subject      string                 `json:"subject" doc:"The folder, file or book the question is about."`
	Reason       string                 `json:"reason,omitempty"`
	Book         *AttentionBook         `json:"book,omitempty" doc:"The book being asked about."`
	Books        []AttentionBook        `json:"books,omitempty" doc:"The books that could be chosen."`
	Files        []AttentionFile        `json:"files,omitempty" doc:"Audio files in a suggested order, or the paths that went missing."`
	NewPaths     []string               `json:"newPaths,omitempty"`
	ChapterLists []AttentionChapterList `json:"chapterLists,omitempty"`
	CanSeparate  bool                   `json:"canSeparate,omitempty" doc:"Every file names an album, so each album can become its own audiobook."`
	// Recommendation is an AI agent's suggested answer, waiting for an administrator (ADR-0149).
	Recommendation *AttentionRecommendation `json:"recommendation,omitempty"`
}

// AttentionRecommendation is the answer an agent suggests for a Needs attention item. Applying it resolves the item
// with Resolution exactly as if the administrator had chosen it.
type AttentionRecommendation struct {
	Resolution ReviewResolution `json:"resolution"`
	Note       string           `json:"note,omitempty" doc:"The agent's reasoning."`
	ClientName string           `json:"clientName" doc:"The app that suggested it."`
	Username   string           `json:"username,omitempty" doc:"Whose connection it came through."`
	CreatedAt  string           `json:"createdAt" format:"date-time"`
}

// AttentionRecommendationWrite is what an agent suggests.
type AttentionRecommendationWrite struct {
	Resolution ReviewResolution `json:"resolution"`
	Note       string           `json:"note,omitempty" maxLength:"4000" doc:"Why this answer: what the agent checked."`
}

type AttentionList struct {
	Items []AttentionItem `json:"items"`
	Total int             `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}
