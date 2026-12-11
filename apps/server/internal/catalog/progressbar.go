package catalog

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ProgressBarMode is how the person's covers show a title read and heard at once (ADR-0176): their own choice, else
// the administrator's default.
func (s *Service) ProgressBarMode(ctx context.Context, userID uuid.UUID) (string, error) {
	mine, err := s.q.GetUserProgressBar(ctx, userID)
	if err != nil {
		return "", unavailable(err)
	}
	if mine != "" {
		return mine, nil
	}
	def, err := s.q.GetProgressBarDefault(ctx)
	if err != nil {
		return "", unavailable(err)
	}
	return def, nil
}

// Progress is where the person is in each of the titles, for the bar on its cover. Titles they are not reading (by
// their reading status) or have no place in are left out.
func (s *Service) Progress(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*wire.TitleProgress, error) {
	out := map[uuid.UUID]*wire.TitleProgress{}
	if len(ids) == 0 {
		return out, nil
	}
	mode, err := s.ProgressBarMode(ctx, userID)
	if err != nil || mode == "off" {
		return out, err
	}
	rows, err := s.q.TitlesProgress(ctx, sqlcgen.TitlesProgressParams{UserID: userID, TitleIds: ids})
	if err != nil {
		return nil, unavailable(err)
	}
	for _, r := range rows {
		if p := progressFor(mode, r); p != nil {
			out[r.TitleID] = p
		}
	}
	return out, nil
}

type place struct {
	medium   string
	fraction float64
	at       time.Time
}

// progressFor picks the bars for one title. Reading is the ebook or the paper copy, whichever moved last; listening is
// the audiobook. With only one of them there is one bar whatever the mode; with both the mode decides.
func progressFor(mode string, r sqlcgen.TitlesProgressRow) *wire.TitleProgress {
	switch r.Status {
	case "reading", "rereading", "on_hold":
	default:
		return nil
	}
	opt := func(f float64) *float64 {
		if f < 0 {
			return nil
		}
		return &f
	}
	var read, listen *place
	if r.Ebook >= 0 {
		read = &place{"ebook", r.Ebook, r.EbookAt}
	}
	if r.Paper >= 0 && (read == nil || r.PaperAt.After(read.at)) {
		read = &place{"paper", r.Paper, r.PaperAt}
	}
	if r.Audio >= 0 {
		listen = &place{"audio", r.Audio, r.AudioAt}
	}
	var shown []*place
	switch {
	case read == nil && listen == nil:
		return nil
	case listen == nil:
		shown = []*place{read}
	case read == nil:
		shown = []*place{listen}
	default:
		switch mode {
		case "ebook":
			shown = []*place{read}
		case "audio":
			shown = []*place{listen}
		case "recent":
			if listen.at.After(read.at) {
				shown = []*place{listen}
			} else {
				shown = []*place{read}
			}
		case "both":
			shown = []*place{read, listen}
		default: // ahead
			if listen.fraction > read.fraction {
				shown = []*place{listen}
			} else {
				shown = []*place{read}
			}
		}
	}
	p := &wire.TitleProgress{Bars: make([]wire.ProgressBar, 0, len(shown)), Ebook: opt(r.Ebook), Audio: opt(r.Audio), Paper: opt(r.Paper)}
	for _, x := range shown {
		p.Bars = append(p.Bars, wire.ProgressBar{Medium: x.medium, Fraction: x.fraction})
	}
	return p
}
