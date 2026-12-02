package reading

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// The years a goal can be set for, and the largest goal (ADR-0124).
const (
	firstGoalYear = 1970
	lastGoalYear  = 2100
	maxGoalBooks  = 10_000
)

// goalZone checks the year and the time zone that says where it starts and ends.
func goalZone(year int, timeZone string) (*time.Location, error) {
	if year < firstGoalYear || year > lastGoalYear {
		return nil, apperr.Validation("year must be from 1970 to 2100.")
	}
	loc, err := time.LoadLocation(timeZone)
	if err != nil || timeZone == "" || timeZone == "Local" {
		return nil, apperr.Validation("timeZone must be an IANA time zone such as Europe/Berlin.")
	}
	return loc, nil
}

// ReadingGoal returns the caller's goal for a year and how many books they have finished in it. Nobody else's goal or
// finishes are ever read.
func (s *Service) ReadingGoal(ctx context.Context, userID uuid.UUID, year int, timeZone string) (wire.ReadingGoal, error) {
	loc, err := goalZone(year, timeZone)
	if err != nil {
		return wire.ReadingGoal{}, err
	}
	return readGoal(ctx, s.q, userID, year, loc, timeZone)
}

func readGoal(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, year int, loc *time.Location, timeZone string) (wire.ReadingGoal, error) {
	out := wire.ReadingGoal{Year: int64(year), TimeZone: timeZone, Revision: "0"}
	row, err := q.GetReadingGoal(ctx, sqlcgen.GetReadingGoalParams{UserID: userID, Year: int32(year)})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return wire.ReadingGoal{}, dbErr(err)
	default:
		out.Revision = strconv.FormatInt(row.Revision, 10)
		if row.Books != nil {
			books := int64(*row.Books)
			out.Books = &books
		}
		changed := rfc(row.ChangedAt)
		out.ChangedAt = &changed
	}
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	out.Completed, err = q.CountBooksFinished(ctx, sqlcgen.CountBooksFinishedParams{UserID: userID, FromTime: from, ToTime: from.AddDate(1, 0, 0)})
	if err != nil {
		return wire.ReadingGoal{}, dbErr(err)
	}
	return out, nil
}

// PutReadingGoal sets, changes or removes the caller's goal for a year. Replays of the same operation return the first
// answer; a stale base is refused with the current revision and changes nothing.
func (s *Service) PutReadingGoal(ctx context.Context, a Actor, year int, timeZone string, w wire.ReadingGoalWrite) (wire.ReadingGoal, error) {
	loc, err := goalZone(year, timeZone)
	if err != nil {
		return wire.ReadingGoal{}, err
	}
	op, err := parseUUID("operationId", w.OperationID)
	if err != nil {
		return wire.ReadingGoal{}, err
	}
	base, err := parseRev(w.BaseRevision)
	if err != nil {
		return wire.ReadingGoal{}, err
	}
	if _, err = parseTime("capturedAt", w.CapturedAt); err != nil {
		return wire.ReadingGoal{}, err
	}
	var books *int32
	if w.Books != nil {
		if *w.Books < 1 || *w.Books > maxGoalBooks {
			return wire.ReadingGoal{}, apperr.Validation("books must be 1 to 10000, or null to remove the goal.")
		}
		v := int32(*w.Books)
		books = &v
	}
	path := "/reading-goals/" + strconv.Itoa(year)
	fp := fingerprint(http.MethodPut, path, w)
	body, err := s.run(ctx, a, op, fp, func(q *sqlcgen.Queries) error {
		return q.LockPersonalKey(ctx, "goal:"+a.UserID.String()+":"+strconv.Itoa(year))
	}, func(q *sqlcgen.Queries) ([]byte, *apperr.Error, error) {
		cur, err := q.GetReadingGoal(ctx, sqlcgen.GetReadingGoalParams{UserID: a.UserID, Year: int32(year)})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		current := cur.Revision // zero when there is no row
		if base != current {
			return nil, apperr.New(http.StatusConflict, "stale_revision", "The base revision is not current; reload and try again.").
				With("currentRevision", strconv.FormatInt(current, 10)), nil
		}
		if err := q.UpsertReadingGoal(ctx, sqlcgen.UpsertReadingGoalParams{UserID: a.UserID, Year: int32(year), Books: books,
			Revision: current + 1, ChangedAt: s.now()}); err != nil {
			return nil, nil, err
		}
		out, err := readGoal(ctx, q, a.UserID, year, loc, timeZone)
		if err != nil {
			return nil, nil, err
		}
		return wire.Raw(out), nil, nil
	})
	if err != nil {
		return wire.ReadingGoal{}, err
	}
	var out wire.ReadingGoal
	return out, json.Unmarshal(body, &out)
}
