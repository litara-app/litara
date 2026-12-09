package wire

// SeriesSuggestion is a series or a series number that a matched series list gives for a title the library files
// differently (ADR-0154). It is only a suggestion: nothing is stored until a person saves it as an edit.
type SeriesSuggestion struct {
	TitleID string `json:"titleId" format:"uuid"`
	Title   string `json:"title"`
	// Kind is series when the title has no series and a matched list names it, number when the title is filed under the
	// matched series with another number (or none).
	Kind           string   `json:"kind" enum:"series,number"`
	Series         string   `json:"series" doc:"The series as this library names it."`
	Number         float64  `json:"number" minimum:"1" doc:"The title's number in the matched list."`
	CurrentNumber  *float64 `json:"currentNumber" nullable:"true" doc:"The number the title has now; null when it has none."`
	Provider       string   `json:"provider" doc:"Where the matched list comes from."`
	ProviderSeries string   `json:"providerSeries" doc:"The provider's name for the matched series."`
}

// SeriesSuggestions lists the suggestions for one title or for the titles of one series.
type SeriesSuggestions struct {
	Items []SeriesSuggestion `json:"items" maxItems:"1000"`
}
