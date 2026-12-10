package wire

// SeriesSuggestion is a series or a series number that a matched series list gives for a title the library files
// differently (ADR-0155). It is only a suggestion: nothing is stored until a person saves it as an edit.
type SeriesSuggestion struct {
	TitleID string `json:"titleId" format:"uuid"`
	Title   string `json:"title"`
	// Kind is series when the title has no series and a matched list names it, number when the title is filed under the
	// matched series with another number (or none).
	Kind string `json:"kind" enum:"series,number"`
	// AddAs says where a series suggestion goes: main for a title with no series, also_in for a further series of a
	// title that has one (ADR-0163). A number suggestion is always main.
	AddAs          string   `json:"addAs" enum:"main,also_in"`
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

// AlsoInSeries is a further series a title is filed under, besides its main one (ADR-0163).
type AlsoInSeries struct {
	Series string   `json:"series" minLength:"1" maxLength:"512"`
	Number *float64 `json:"number" nullable:"true" minimum:"0" doc:"The title's number in that series; null when it has none."`
}

// TitleAlsoIn lists a title's further series, with its main series for showing them together.
type TitleAlsoIn struct {
	Main  *AlsoInSeries  `json:"main,omitempty" doc:"The title's main series, the one its files name; left out when it has none."`
	Items []AlsoInSeries `json:"items" maxItems:"100"`
}

// SeriesAlsoInBook is a title filed under a series as a further series.
type SeriesAlsoInBook struct {
	TitleID    string   `json:"titleId" format:"uuid"`
	Title      string   `json:"title"`
	Number     *float64 `json:"number" nullable:"true"`
	MainSeries *string  `json:"mainSeries" nullable:"true" doc:"The title's main series; null when it has none."`
}

// SeriesAlsoIn lists the titles filed under a series as a further series.
type SeriesAlsoIn struct {
	Items []SeriesAlsoInBook `json:"items" maxItems:"1000"`
}

// MatchedSeriesBook is one numbered book of a matched series' list, with whether the viewer has it.
type MatchedSeriesBook struct {
	Number   int      `json:"number" minimum:"1"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors" maxItems:"5"`
	Released string   `json:"released" doc:"YYYY or YYYY-MM-DD; empty when unknown."`
	Owned    bool     `json:"owned"`
}

// MatchedSeriesList is a matched series' whole list, for previewing it (ADR-0163). An unmatched series has no match
// and no items.
type MatchedSeriesList struct {
	Series string              `json:"series" doc:"The series as this library names it."`
	Match  *SeriesMatch        `json:"match,omitempty"`
	Items  []MatchedSeriesBook `json:"items" maxItems:"1000"`
}
