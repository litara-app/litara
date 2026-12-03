package wire

// LibraryStatsBucket is one bar of a library chart: a label and how many titles fall in it (ADR-0125).
type LibraryStatsBucket struct {
	Label string `json:"label"`
	Count int64  `json:"count" minimum:"1"`
}

// LibraryStatsYear is the number of titles first published in one year (ADR-0125).
type LibraryStatsYear struct {
	Year  int64 `json:"year"`
	Count int64 `json:"count" minimum:"1"`
}

// LibraryStats describes the collection the caller can see (ADR-0125). Every chart counts titles, and a title with
// no value for a chart is left out of it and counted in that chart's "without" figure.
type LibraryStats struct {
	Titles int64 `json:"titles" minimum:"0" doc:"Visible titles with an ebook, comic, recording or paper copy."`
	// Genres are the most common genres, comparing ignoring case; genreCount is how many different ones there are.
	Genres           []LibraryStatsBucket `json:"genres"`
	GenreCount       int64                `json:"genreCount" minimum:"0"`
	WithoutGenre     int64                `json:"withoutGenre" minimum:"0"`
	Formats          []LibraryStatsBucket `json:"formats" doc:"Titles per format; a title with two formats counts under both. Includes audio and paper."`
	Decades          []LibraryStatsBucket `json:"decades" doc:"Titles per publication decade, oldest first, such as 1990s."`
	Years            []LibraryStatsYear   `json:"years" doc:"Titles per publication year, oldest first. Years with no title are omitted."`
	WithoutPublished int64                `json:"withoutPublished" minimum:"0"`
	PageCounts       []LibraryStatsBucket `json:"pageCounts" doc:"Titles per page-count band, smallest first. Bands with no title are omitted."`
	WithoutPageCount int64                `json:"withoutPageCount" minimum:"0"`
}
