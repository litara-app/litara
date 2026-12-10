package wire

// Book details and personal title state (ADR-0081).

// EditionDetails is the effective descriptive metadata of one edition: the winning value per field after user
// edits, sidecar and the file's own tags (ADR-0047). A field with no value anywhere is null.
type EditionDetails struct {
	EditionID   string  `json:"editionId" format:"uuid"`
	AddedAt     string  `json:"addedAt" format:"date-time"`
	Publisher   *string `json:"publisher" maxLength:"512" nullable:"true"`
	Published   *string `json:"published" pattern:"^[0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?$" nullable:"true"`
	PageCount   *int64  `json:"pageCount" minimum:"1" maximum:"100000" nullable:"true"`
	ISBN        *string `json:"isbn" pattern:"^([0-9]{9}[0-9X]|[0-9]{13})$" nullable:"true"`
	Description *string `json:"description" maxLength:"8000" nullable:"true"`
	// Other readers' average rating and how many ratings it is from (ADR-0168), and the edition's Hardcover book id. The
	// title page shows the rating under the person's own stars, credited to Hardcover when the edition is linked there.
	PublicRating      *float64 `json:"publicRating" minimum:"0" maximum:"5" nullable:"true" doc:"Other readers' average rating, 0 to 5."`
	PublicRatingCount *int64   `json:"publicRatingCount" minimum:"0" maximum:"1000000000" nullable:"true" doc:"How many ratings publicRating is from."`
	HardcoverID       *string  `json:"hardcoverId" maxLength:"64" nullable:"true" doc:"The edition's Hardcover book id."`
}

// RecordingDetails is the same for an audiobook recording: the effective values of the title the recording belongs to,
// after user edits, sidecar, the files' own tags and providers. An audiobook has no page count.
type RecordingDetails struct {
	RecordingID string  `json:"recordingId" format:"uuid"`
	AddedAt     string  `json:"addedAt" format:"date-time"`
	Publisher   *string `json:"publisher" maxLength:"512" nullable:"true"`
	Published   *string `json:"published" pattern:"^[0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?$" nullable:"true"`
	ISBN        *string `json:"isbn" pattern:"^([0-9]{9}[0-9X]|[0-9]{13})$" nullable:"true"`
	Description *string `json:"description" maxLength:"8000" nullable:"true"`
}

// TitlePersonalData is what the signed-in person records about a title. Dates here are overrides: null means "use the
// date derived from reading history".
type TitlePersonalData struct {
	RatingHalves *int64  `json:"ratingHalves" minimum:"1" maximum:"10" nullable:"true" doc:"Half stars, 1 (half a star) to 10 (five stars); null is unrated."`
	Review       string  `json:"review" maxLength:"20000" doc:"Private to the author; empty is no review."`
	StartedAt    *string `json:"startedAt" format:"date-time" nullable:"true"`
	FinishedAt   *string `json:"finishedAt" format:"date-time" nullable:"true"`
	// ReadingStatus is the status the person picked (ADR-0163). Absent in an answer when none is picked; absent in a write
	// keeps the stored pick, so clients that predate it never clear one. "automatic" clears it.
	ReadingStatus *string `json:"readingStatus,omitempty" required:"false" enum:"automatic,unread,want_to_read,reading,on_hold,rereading,finished,abandoned" doc:"The reading status the person picked; absent is none picked. In a write, absent keeps the current pick and automatic clears it."`
}

// ReadingStatuses are a title's reading statuses (ADR-0163). "finished" is shown as Read.
var ReadingStatuses = []string{"unread", "want_to_read", "reading", "on_hold", "rereading", "finished", "abandoned"}

type TitlePersonal struct {
	TitleID           string            `json:"titleId" format:"uuid"`
	Revision          string            `json:"revision" pattern:"^(0|[1-9][0-9]*)$"`
	Data              TitlePersonalData `json:"data"`
	DerivedStartedAt  *string           `json:"derivedStartedAt" format:"date-time" nullable:"true"`
	DerivedFinishedAt *string           `json:"derivedFinishedAt" format:"date-time" nullable:"true"`
	ReadingStatus     string            `json:"readingStatus" enum:"unread,want_to_read,reading,on_hold,rereading,finished,abandoned" doc:"The caller's reading status as shelves and filters see it: the pick in data.readingStatus, or the one worked out from reading (ADR-0163)."`
	UpdatedAt         *string           `json:"updatedAt" format:"date-time" nullable:"true"`
}

type TitlePersonalWrite struct {
	OperationID  string            `json:"operationId" format:"uuid"`
	BaseRevision string            `json:"baseRevision" pattern:"^(0|[1-9][0-9]*)$"`
	CapturedAt   string            `json:"capturedAt" format:"date-time"`
	Data         TitlePersonalData `json:"data"`
}
