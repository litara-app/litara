package wire

// DirectoryField is one saved or derived detail of an author or a series (ADR-0102, ADR-0103).
type DirectoryField struct {
	Field   string        `json:"field" enum:"last_name,introduction,biography,description,book_count,status"`
	Source  string        `json:"source" enum:"user,guessed,none" doc:"user is a saved edit, guessed is derived from the name, none has no value."`
	Value   MetadataValue `json:"value"`
	Cleared bool          `json:"cleared" doc:"A saved, deliberate clear."`
	Locked  bool          `json:"locked"`
	// Provider and ProviderURL credit a value applied from a provider (ADR-0106).
	Provider    *string `json:"provider,omitempty" doc:"Set for a value applied from a provider."`
	ProviderURL *string `json:"providerUrl,omitempty" format:"uri" doc:"The record it came from."`
}

// AuthorPhoto describes an author's photo; the image is at the author photo route.
type AuthorPhoto struct {
	Source      string  `json:"source" enum:"upload,url,provider,none"`
	Version     *string `json:"version" format:"uuid" nullable:"true" doc:"Changes with every new image; null without one."`
	Locked      bool    `json:"locked"`
	Provider    *string `json:"provider,omitempty"`
	ProviderURL *string `json:"providerUrl,omitempty" format:"uri"`
}

// DirectoryDetails are the details of one author or series, shared by everyone who can see it (ADR-0104). The revision
// covers every field and the photo.
type DirectoryDetails struct {
	Name     string           `json:"name"`
	Revision string           `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Fields   []DirectoryField `json:"fields" maxItems:"20"`
	Photo    *AuthorPhoto     `json:"photo,omitempty" doc:"Authors only."`
	Match    *SeriesMatch     `json:"match,omitempty" doc:"Series only: the matched provider record."`
	// MergedNames are the names an administrator merged into this author (ADR-0144).
	MergedNames []string `json:"mergedNames,omitempty" maxItems:"1000" doc:"Names merged into this author or series. Forgetting one stops books added later under it from joining; books already renamed stay (ADR-0185, ADR-0186)."`
}

// AuthorMerge makes one author part of another (ADR-0144). Both are named as the caller sees them.
type AuthorMerge struct {
	OperationID string `json:"operationId" format:"uuid"`
	From        string `json:"from" minLength:"1" maxLength:"512" doc:"The author merged away."`
	Into        string `json:"into" minLength:"1" maxLength:"512" doc:"The author it becomes part of."`
}

// AuthorUnmerge undoes the merge of one name (ADR-0144).
type AuthorUnmerge struct {
	OperationID string `json:"operationId" format:"uuid"`
	Name        string `json:"name" minLength:"1" maxLength:"512" doc:"A name from the author's mergedNames."`
}

// AuthorDuplicate is an author that is likely the same person as another (ADR-0144).
type AuthorDuplicate struct {
	Name   string `json:"name"`
	Titles int64  `json:"titles" doc:"How many titles the caller can see under this author."`
}

// AuthorDuplicates are the likely duplicates of an author, most titles first.
type AuthorDuplicates struct {
	Items []AuthorDuplicate `json:"items" maxItems:"5"`
}

// AuthorPhotoFromURL asks the server to fetch a public image and store it as the author's photo (ADR-0105).
type AuthorPhotoFromURL struct {
	OperationID  string `json:"operationId" format:"uuid"`
	BaseRevision string `json:"baseRevision" pattern:"^(0|[1-9][0-9]*)$"`
	URL          string `json:"url" minLength:"8" maxLength:"2048"`
}

// SeriesMerge renames a series, or merges it into another one when the new name is a series the caller can see
// (ADR-0185). The books move by an edit of their series name on every file.
type SeriesMerge struct {
	OperationID string `json:"operationId" format:"uuid"`
	From        string `json:"from" minLength:"1" maxLength:"512" doc:"The series renamed or merged away, as the caller sees it."`
	Into        string `json:"into" minLength:"1" maxLength:"512" doc:"The new name, or the series it becomes part of."`
}

// SeriesMergeResult is the series the books are now in.
type SeriesMergeResult struct {
	Series       DirectoryDetails `json:"series"`
	Moved        int              `json:"moved" doc:"Titles moved to the series."`
	LockedTitles []string         `json:"lockedTitles" maxItems:"1000" doc:"Titles left where they were because a file's series is locked."`
}

// SeriesForget stops a merged series name from joining the series (ADR-0185). Books already moved stay.
type SeriesForget struct {
	OperationID string `json:"operationId" format:"uuid"`
	Name        string `json:"name" minLength:"1" maxLength:"512" doc:"A name from the series' mergedNames."`
}

// SeriesDuplicate is a series whose name is likely another way of writing this one (ADR-0185).
type SeriesDuplicate struct {
	Name   string `json:"name"`
	Titles int64  `json:"titles" doc:"How many titles the caller can see in this series."`
}

// SeriesDuplicates are the likely duplicates of a series, most titles first.
type SeriesDuplicates struct {
	Items []SeriesDuplicate `json:"items" maxItems:"5"`
}
