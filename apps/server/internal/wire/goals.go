package wire

// ReadingGoal is the caller's own goal for one year and how far they are toward it (ADR-0124).
type ReadingGoal struct {
	Year     int64  `json:"year" minimum:"1970" maximum:"2100"`
	TimeZone string `json:"timeZone"`
	// Books is the goal; null when no goal is set.
	Books     *int64  `json:"books" minimum:"1" maximum:"10000" nullable:"true"`
	Completed int64   `json:"completed" minimum:"0" doc:"Distinct titles finished in the year: ebooks, audiobooks and paper books together."`
	Revision  string  `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	ChangedAt *string `json:"changedAt" format:"date-time" nullable:"true"`
}

// ReadingGoalWrite sets, changes or removes a year's goal at the stated revision.
type ReadingGoalWrite struct {
	OperationID  string `json:"operationId" format:"uuid"`
	BaseRevision string `json:"baseRevision" pattern:"^(0|[1-9][0-9]*)$"`
	CapturedAt   string `json:"capturedAt" format:"date-time"`
	Books        *int64 `json:"books" minimum:"1" maximum:"10000" nullable:"true" doc:"Null removes the goal."`
}
