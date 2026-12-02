package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/reading"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// writeOp is readOp plus the browser CSRF requirement for unsafe methods.
func writeOp(o huma.Operation) huma.Operation {
	o = readOp(o)
	o.Security = []map[string][]string{{"browserSession": {}, "csrf": {}}, {"bearer": {}}}
	return o
}

func (a *API) readingActor(ctx context.Context) reading.Actor {
	p := principal(ctx)
	return reading.Actor{UserID: p.UserID, SessionID: p.SessionID, DeviceName: p.DeviceName}
}

func (a *API) registerReading(api huma.API) {
	huma.Register(api, readOp(op("getReadingPosition", http.MethodGet, "/editions/{editionId}/position", "Current reading position state", "reading")),
		func(ctx context.Context, in *EditionIn) (*bodyOut[wire.ReadingPositionState], error) {
			st, err := a.Reading.GetPosition(ctx, principal(ctx).UserID, mustUUID(in.EditionID))
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingPositionState]{Body: st}, nil
		})

	huma.Register(api, writeOp(op("writeReadingPosition", http.MethodPut, "/editions/{editionId}/position", "Write the reading position", "reading")),
		func(ctx context.Context, in *struct {
			EditionIn
			Body wire.ReadingPositionWrite
		}) (*bodyOut[wire.ReadingPositionState], error) {
			st, err := a.Reading.WritePosition(ctx, a.readingActor(ctx), mustUUID(in.EditionID), in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingPositionState]{Body: st}, nil
		})

	huma.Register(api, readOp(op("getReadingCompletion", http.MethodGet, "/editions/{editionId}/completion", "Current completion state", "reading")),
		func(ctx context.Context, in *EditionIn) (*bodyOut[wire.ReadingCompletion], error) {
			st, err := a.Reading.GetCompletion(ctx, principal(ctx).UserID, mustUUID(in.EditionID))
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingCompletion]{Body: st}, nil
		})

	huma.Register(api, writeOp(op("writeReadingCompletion", http.MethodPut, "/editions/{editionId}/completion", "Manually finish or unfinish an edition", "reading")),
		func(ctx context.Context, in *struct {
			EditionIn
			Body wire.ReadingCompletionWrite
		}) (*bodyOut[wire.ReadingCompletion], error) {
			st, err := a.Reading.WriteCompletion(ctx, a.readingActor(ctx), mustUUID(in.EditionID), in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingCompletion]{Body: st}, nil
		})

	huma.Register(api, readOp(op("getReadingHistory", http.MethodGet, "/titles/{titleId}/reading-history", "Ebook completion history for a title", "reading")),
		func(ctx context.Context, in *struct {
			TitleIn
			PageQuery
		}) (*bodyOut[wire.ReadingHistory], error) {
			page, size := in.normalized()
			h, err := a.Reading.History(ctx, principal(ctx).UserID, mustUUID(in.TitleID), page, size)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingHistory]{Body: h}, nil
		})

	huma.Register(api, writeOp(op("putReadingSession", http.MethodPut, "/editions/{editionId}/reading-sessions/{sessionId}", "Record or extend one reading session", "reading")),
		func(ctx context.Context, in *struct {
			EditionIn
			SessionID string `path:"sessionId" format:"uuid"`
			Body      wire.ReadingSessionWrite
		}) (*struct{}, error) {
			if err := a.Reading.PutSession(ctx, principal(ctx).UserID, mustUUID(in.EditionID), mustUUID(in.SessionID), in.Body); err != nil {
				return nil, a.fail(ctx, err)
			}
			return &struct{}{}, nil
		})

	huma.Register(api, readOp(op("getReadingGoal", http.MethodGet, "/reading-goals/{year}", "The caller's own reading goal for a year and the books finished toward it (ADR-0124)", "reading")),
		func(ctx context.Context, in *struct {
			Year     int    `path:"year" minimum:"1970" maximum:"2100"`
			TimeZone string `query:"timeZone" required:"true" minLength:"1" maxLength:"64" doc:"IANA time zone that defines where the year starts and ends, such as Europe/Berlin."`
		}) (*bodyOut[wire.ReadingGoal], error) {
			out, err := a.Reading.ReadingGoal(ctx, principal(ctx).UserID, in.Year, in.TimeZone)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingGoal]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("putReadingGoal", http.MethodPut, "/reading-goals/{year}", "Set, change or remove the caller's reading goal for a year (ADR-0124)", "reading")),
		func(ctx context.Context, in *struct {
			Year     int    `path:"year" minimum:"1970" maximum:"2100"`
			TimeZone string `query:"timeZone" required:"true" minLength:"1" maxLength:"64" doc:"IANA time zone that defines the year."`
			Body     wire.ReadingGoalWrite
		}) (*bodyOut[wire.ReadingGoal], error) {
			out, err := a.Reading.PutReadingGoal(ctx, a.readingActor(ctx), in.Year, in.TimeZone, in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingGoal]{Body: out}, nil
		})

	huma.Register(api, readOp(op("getReadingStats", http.MethodGet, "/stats/reading", "The caller's own reading stats: active time per local day, totals and streaks (ADR-0098)", "reading")),
		func(ctx context.Context, in *struct {
			From     string `query:"from" required:"true" format:"date" doc:"First local date, inclusive."`
			To       string `query:"to" required:"true" format:"date" doc:"Last local date, inclusive; at most 366 days after from."`
			TimeZone string `query:"timeZone" required:"true" minLength:"1" maxLength:"64" doc:"IANA time zone that defines the days, such as Europe/Berlin."`
		}) (*bodyOut[wire.ReadingStats], error) {
			st, err := a.Reading.Stats(ctx, principal(ctx).UserID, in.From, in.To, in.TimeZone)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingStats]{Body: st}, nil
		})

	huma.Register(api, readOp(op("listReadingSessions", http.MethodGet, "/titles/{titleId}/reading-sessions", "The caller's own reading sessions for a title", "reading")),
		func(ctx context.Context, in *struct {
			TitleIn
			PageQuery
		}) (*bodyOut[wire.ReadingSessions], error) {
			page, size := in.normalized()
			s, err := a.Reading.Sessions(ctx, principal(ctx).UserID, mustUUID(in.TitleID), page, size)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ReadingSessions]{Body: s}, nil
		})

	huma.Register(api, readOp(op("listPersonalConflicts", http.MethodGet, "/personal-conflicts", "The caller own unresolved personal-state conflicts", "reading")),
		func(ctx context.Context, in *struct {
			PageQuery
			ResourceID      string `query:"resourceId" format:"uuid"`
			IncludeResolved bool   `query:"includeResolved" default:"false"`
		}) (*bodyOut[wire.PersonalConflicts], error) {
			page, size := in.normalized()
			var rid *uuid.UUID
			if in.ResourceID != "" {
				id := mustUUID(in.ResourceID)
				rid = &id
			}
			c, err := a.Reading.Conflicts(ctx, principal(ctx).UserID, rid, in.IncludeResolved, page, size)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PersonalConflicts]{Body: c}, nil
		})

	huma.Register(api, writeOp(op("resolvePersonalConflict", http.MethodPost, "/personal-conflicts/{conflictId}/resolve", "Resolve a personal-state conflict", "reading")),
		func(ctx context.Context, in *struct {
			ConflictID string `path:"conflictId" format:"uuid"`
			Body       wire.ResolvePersonalConflict
		}) (*bodyOut[wire.ResolvedPersonalConflict], error) {
			r, err := a.Reading.Resolve(ctx, a.readingActor(ctx), mustUUID(in.ConflictID), in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ResolvedPersonalConflict]{Body: r}, nil
		})
}
