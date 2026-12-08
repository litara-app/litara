package wire

// MetadataSettings are the server's online metadata settings (ADR-0133).
type MetadataSettings struct {
	ProviderOrder      []string            `json:"providerOrder" uniqueItems:"true" maxItems:"8" doc:"The sources that are on, in the order they are tried."`
	AutoFillTitleMatch bool                `json:"autoFillTitleMatch" doc:"Lets one clear title-and-author match be used when a book has no identifier (ADR-0090)."`
	FieldRules         []MetadataFieldRule `json:"fieldRules,omitempty" maxItems:"40" doc:"What a full scan may do per field. On a write, fields left out keep their rule."`
}

// MetadataFieldRule says what a full metadata scan may do with one field. No rule replaces a user edit, a lock or a deliberate clear.
type MetadataFieldRule struct {
	Field     string   `json:"field" maxLength:"64"`
	Mode      string   `json:"mode" enum:"off,fill,replace_online,replace_file"`
	Providers []string `json:"providers" uniqueItems:"true" maxItems:"8" doc:"Sources to try, first to last. Empty uses the field's recommended order among the sources that are on (ADR-0141)."`
	// Read only: ignored on a write.
	RecommendedProviders []string `json:"recommendedProviders,omitempty" maxItems:"8" doc:"Read only. The order this field tries when providers is empty, before sources that are off are skipped (ADR-0141)."`
}

// LibraryFieldRules are one library's overrides of the server's field rules (ADR-0139). A field left out follows the
// server's rule.
type LibraryFieldRules struct {
	LibraryID  string              `json:"libraryId" format:"uuid"`
	FieldRules []MetadataFieldRule `json:"fieldRules" doc:"The library's own rules, in the server's field order."`
}

// PutLibraryFieldRules replaces every override of a library; an empty list removes them all.
type PutLibraryFieldRules struct {
	FieldRules []MetadataFieldRule `json:"fieldRules" maxItems:"40"`
}

type StartMetadataScan struct {
	LibraryID string `json:"libraryId,omitempty" format:"uuid" doc:"One library; left out, every library you manage that is allowed online lookup."`
}

type MetadataScan struct {
	ID          string   `json:"id" format:"uuid"`
	State       string   `json:"state" enum:"running,completed,cancelled"`
	LibraryIDs  []string `json:"libraryIds"`
	CreatedAt   string   `json:"createdAt" format:"date-time"`
	FinishedAt  *string  `json:"finishedAt,omitempty" format:"date-time"`
	Total       int      `json:"total"`
	Done        int      `json:"done"`
	Updated     int      `json:"updated"`
	NeedsReview int      `json:"needsReview"`
	NoMatch     int      `json:"noMatch"`
	Failed      int      `json:"failed"`
}

type MetadataScanList struct {
	Items []MetadataScan `json:"items"`
}

type MetadataScanItem struct {
	Kind      string `json:"kind" enum:"edition,recording"`
	SubjectID string `json:"subjectId" format:"uuid"`
	TitleID   string `json:"titleId" format:"uuid"`
	LibraryID string `json:"libraryId" format:"uuid"`
	Title     string `json:"title"`
	Outcome   string `json:"outcome" enum:"needs_review,failed"`
}

type MetadataScanItemList struct {
	Items []MetadataScanItem `json:"items"`
}
