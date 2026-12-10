package hardcover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// Pushing a person's reading to their own Hardcover account (ADR-0170).
//
// Litara looks at the titles the person has something for (a status, a rating, dates or a place), matches each to a
// Hardcover book by the edition's Hardcover id or else an ISBN, and sends only the kinds the person turned on whose
// value changed since the last push. It never clears or deletes anything on Hardcover.

const (
	// PushEvery is how often the scheduled push runs.
	PushEvery = 15 * time.Minute
	// defaultBatch caps the titles sent for one person in one run, so a first push spreads over several runs.
	defaultBatch = 100
	// defaultPace keeps under Hardcover's 60 requests a minute.
	defaultPace = 1100 * time.Millisecond
	// recheckAfter is how long a title Hardcover did not have waits before it is looked up again.
	recheckAfter = 7 * 24 * time.Hour
)

var (
	errRateLimited = errors.New("Hardcover asked Litara to slow down; the rest is sent on the next run.")
	errRefused     = errors.New("Hardcover refused Litara's sign-in.")
)

// Hardcover's reading statuses (user_books.status_id).
var statusIDs = map[string]int{
	"want_to_read": 1, "reading": 2, "rereading": 2, "finished": 3, "on_hold": 4, "abandoned": 5,
}

// pushed is what Litara sent for one title, per kind. Equal values are not sent again.
type pushed struct {
	Status   *int     `json:"status,omitempty"`
	Rating   *float64 `json:"rating,omitempty"`
	Started  *string  `json:"started,omitempty"`
	Finished *string  `json:"finished,omitempty"`
	Progress *int     `json:"progress,omitempty"` // whole percent, below 100
}

func (p pushed) empty() bool {
	return p.Status == nil && p.Rating == nil && p.Started == nil && p.Finished == nil && p.Progress == nil
}

func eqInt(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func eqStr(a, b *string) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}
func eqFloat(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// PushResult counts one person's run.
type PushResult struct {
	Sent, Failed, NotFound int
}

// LastSync is the outcome of the person's last push.
type LastSync struct {
	At                *time.Time
	Sent, Failed      int
	Error             string
	Running           bool
	Matched, NotFound int
}

// Unmatched is a title Hardcover did not have.
type Unmatched struct {
	TitleID uuid.UUID
	Title   string
	Authors []string
}

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format("2006-01-02")
	return &v
}

// desired is what the person's choices say to send for one title.
func desired(c Sync, r sqlcgen.HardcoverPushCandidatesRow) pushed {
	var p pushed
	if id, ok := statusIDs[r.Status]; ok && c.PushStatus {
		p.Status = &id
	}
	if c.PushRating && r.RatingHalves != nil && *r.RatingHalves > 0 {
		v := float64(*r.RatingHalves) / 2
		p.Rating = &v
	}
	if c.PushDates {
		p.Started, p.Finished = day(r.StartedAt), day(r.FinishedAt)
	}
	if c.PushProgress && (r.Status == "reading" || r.Status == "rereading") && r.Fraction >= 0 {
		v := int(math.Floor(math.Min(r.Fraction, 1) * 100))
		if v > 99 {
			v = 99 // 100% would finish the read on Hardcover; finishing is the status's job
		}
		p.Progress = &v
	}
	return p
}

// toSend keeps the kinds whose value differs from what was last sent.
func toSend(want, last pushed) pushed {
	var out pushed
	if want.Status != nil && !eqInt(want.Status, last.Status) {
		out.Status = want.Status
	}
	if want.Rating != nil && !eqFloat(want.Rating, last.Rating) {
		out.Rating = want.Rating
	}
	if want.Started != nil && !eqStr(want.Started, last.Started) {
		out.Started = want.Started
	}
	if want.Finished != nil && !eqStr(want.Finished, last.Finished) {
		out.Finished = want.Finished
	}
	if want.Progress != nil && !eqInt(want.Progress, last.Progress) {
		out.Progress = want.Progress
	}
	return out
}

// ---- running ------------------------------------------------------------------

type pushRuns struct {
	mu      sync.Mutex
	running map[uuid.UUID]bool
}

func (s *Service) begin(user uuid.UUID) bool {
	s.runs.mu.Lock()
	defer s.runs.mu.Unlock()
	if s.runs.running == nil {
		s.runs.running = map[uuid.UUID]bool{}
	}
	if s.runs.running[user] {
		return false
	}
	s.runs.running[user] = true
	return true
}

func (s *Service) end(user uuid.UUID) {
	s.runs.mu.Lock()
	delete(s.runs.running, user)
	s.runs.mu.Unlock()
}

func (s *Service) isRunning(user uuid.UUID) bool {
	s.runs.mu.Lock()
	defer s.runs.mu.Unlock()
	return s.runs.running[user]
}

// RunHardcoverPush pushes for every connected person with a push kind on. It is the scheduled job.
func (s *Service) RunHardcoverPush(ctx context.Context) (int, error) {
	if !s.Available() {
		return 0, nil
	}
	users, err := sqlcgen.New(s.pool).ListHardcoverPushAccounts(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, u := range users {
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		r, err := s.Push(ctx, u)
		sent += r.Sent
		if err != nil && s.Log != nil {
			s.Log.Warn("hardcover push stopped", "user", u, "error", err)
		}
	}
	return sent, nil
}

// PushSoon starts the person's push in the background, unless one is running. The page shows its outcome.
func (s *Service) PushSoon(user uuid.UUID) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := s.Push(ctx, user); err != nil && s.Log != nil {
			s.Log.Warn("hardcover push stopped", "user", user, "error", err)
		}
	}()
}

// Push sends the person's changes to Hardcover.
func (s *Service) Push(ctx context.Context, user uuid.UUID) (PushResult, error) {
	var res PushResult
	if !s.Available() || !s.begin(user) {
		return res, nil
	}
	defer s.end(user)
	q := sqlcgen.New(s.pool)
	choices, err := s.sync(ctx, q, user)
	if err != nil {
		return res, err
	}
	if !(choices.PushStatus || choices.PushProgress || choices.PushDates || choices.PushRating) {
		return res, nil
	}
	row, err := s.row(ctx, q, user)
	if err != nil || row == nil || row.State != StateConnected {
		return res, err
	}
	token, err := s.AccessToken(ctx, user)
	if err != nil {
		return res, s.noteRun(ctx, q, user, res, err)
	}
	c := &gqlClient{s: s, token: token}
	hcUser := row.HardcoverUserID
	if hcUser == nil {
		id, name := s.me(ctx, token)
		if id == nil {
			return res, s.noteRun(ctx, q, user, res, errors.New("Hardcover did not say which account Litara is signed in to."))
		}
		if err := q.SetHardcoverUserID(ctx, sqlcgen.SetHardcoverUserIDParams{UserID: user, HardcoverUserID: id, HardcoverUsername: name}); err != nil {
			return res, err
		}
		hcUser = id
	}
	rows, err := q.HardcoverPushCandidates(ctx, user)
	if err != nil {
		return res, err
	}
	batch := s.PushBatch
	if batch <= 0 {
		batch = defaultBatch
	}
	now := s.Now()
	worked := 0
	var stop error
	for _, r := range rows {
		if worked >= batch || ctx.Err() != nil {
			break
		}
		want := desired(choices, r)
		if want.empty() {
			continue
		}
		var last pushed
		if len(r.Pushed) > 0 {
			_ = json.Unmarshal(r.Pushed, &last)
		}
		link := sqlcgen.PutHardcoverLinkParams{UserID: user, TitleID: r.TitleID, MatchedBy: r.MatchedBy, BookID: r.BookID,
			EditionID: r.EditionID, UserBookID: r.UserBookID, Pushed: r.Pushed, CheckedAt: now}
		if r.CheckedAt != nil {
			link.CheckedAt = *r.CheckedAt
		}
		if len(link.Pushed) == 0 {
			link.Pushed = []byte("{}")
		}
		matched := r.LinkState != nil && *r.LinkState == "matched"
		if !matched {
			if r.LinkState != nil && r.CheckedAt != nil && now.Sub(*r.CheckedAt) < recheckAfter {
				continue // not on Hardcover when last looked
			}
			worked++
			book, edition, by, err := c.match(ctx, r)
			if err != nil {
				stop = err
				break
			}
			link.CheckedAt = now
			if book == 0 {
				link.State = "not_found"
				link.MatchedBy, link.BookID, link.EditionID, link.UserBookID = nil, nil, nil, nil
				res.NotFound++
				if err := q.PutHardcoverLink(ctx, link); err != nil {
					return res, err
				}
				continue
			}
			link.MatchedBy, link.BookID, link.EditionID = &by, &book, edition
			last = pushed{}
			link.Pushed = []byte("{}")
		} else if toSend(want, last).empty() {
			continue
		} else {
			worked++
		}
		link.State = "matched"
		send := toSend(want, last)
		ub, err := c.pushTitle(ctx, *hcUser, *link.BookID, link.EditionID, send)
		if ub > 0 {
			link.UserBookID = &ub
		}
		if err != nil {
			if errors.Is(err, errRateLimited) || errors.Is(err, errRefused) || errors.Is(err, errUpstream) {
				stop = err
				break
			}
			msg := clip(err.Error(), 300)
			link.LastError = &msg
			res.Failed++
		} else {
			merged := merge(last, send)
			b, _ := json.Marshal(merged)
			link.Pushed, link.PushedAt, link.LastError = b, &now, nil
			res.Sent++
		}
		if err := q.PutHardcoverLink(ctx, link); err != nil {
			return res, err
		}
	}
	if errors.Is(stop, errRefused) {
		_ = s.needReconnect(ctx, q, user, "Hardcover no longer accepts Litara's sign-in. Connect again.")
	}
	return res, s.noteRun(ctx, q, user, res, stop)
}

func merge(last, sent pushed) pushed {
	if sent.Status != nil {
		last.Status = sent.Status
	}
	if sent.Rating != nil {
		last.Rating = sent.Rating
	}
	if sent.Started != nil {
		last.Started = sent.Started
	}
	if sent.Finished != nil {
		last.Finished = sent.Finished
	}
	if sent.Progress != nil {
		last.Progress = sent.Progress
	}
	return last
}

func (s *Service) noteRun(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, res PushResult, runErr error) error {
	var msg *string
	if runErr != nil {
		m := clip(runErr.Error(), 300)
		msg = &m
	}
	now := s.Now()
	if err := q.NoteHardcoverSync(ctx, sqlcgen.NoteHardcoverSyncParams{UserID: user, At: &now, Sent: int32(res.Sent),
		Failed: int32(res.Failed), LastError: msg}); err != nil {
		return err
	}
	return runErr
}

// lastSync reads the outcome shown on the page.
func (s *Service) lastSync(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, row *sqlcgen.HardcoverAccount) (*LastSync, error) {
	if row == nil || row.State == StatePending {
		return nil, nil
	}
	counts, err := q.HardcoverLinkCounts(ctx, user)
	if err != nil {
		return nil, err
	}
	out := &LastSync{At: row.LastSyncAt, Sent: int(row.LastSyncSent), Failed: int(row.LastSyncFailed), Running: s.isRunning(user),
		Matched: int(counts.Matched), NotFound: int(counts.NotFound)}
	if row.LastSyncError != nil {
		out.Error = *row.LastSyncError
	}
	return out, nil
}

// Unmatched lists the person's titles that Hardcover did not have.
func (s *Service) Unmatched(ctx context.Context, user uuid.UUID) ([]Unmatched, error) {
	rows, err := sqlcgen.New(s.pool).HardcoverUnmatched(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]Unmatched, 0, len(rows))
	for _, r := range rows {
		out = append(out, Unmatched{TitleID: r.TitleID, Title: r.Title, Authors: r.Authors})
	}
	return out, nil
}

// ---- Hardcover calls ----------------------------------------------------------------

var errUpstream = errors.New("Hardcover could not be reached; the rest is sent on the next run.")

type gqlClient struct {
	s     *Service
	token string
	last  time.Time
}

type gqlError struct{ msg string }

func (e gqlError) Error() string { return e.msg }

// do runs one GraphQL request, paced under Hardcover's limit.
func (c *gqlClient) do(ctx context.Context, query string, vars map[string]any, out any) error {
	pace := c.s.Pace
	if pace == 0 {
		pace = defaultPace
	}
	if pace > 0 && !c.last.IsZero() {
		if wait := pace - time.Since(c.last); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
	}
	c.last = time.Now()
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.s.GraphQL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.s.HTTP.Do(req)
	if err != nil {
		return errUpstream
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errRefused
	case resp.StatusCode == http.StatusTooManyRequests:
		return errRateLimited
	case resp.StatusCode >= 500:
		return errUpstream
	case resp.StatusCode != http.StatusOK:
		return gqlError{fmt.Sprintf("Hardcover answered %d.", resp.StatusCode)}
	}
	var reply struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Code string `json:"code"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&reply); err != nil {
		return errUpstream
	}
	if len(reply.Errors) > 0 {
		e := reply.Errors[0]
		if strings.Contains(strings.ToLower(e.Extensions.Code), "jwt") || strings.Contains(strings.ToLower(e.Message), "jwt") {
			return errRefused
		}
		if strings.Contains(strings.ToLower(e.Message), "throttl") || strings.Contains(strings.ToLower(e.Message), "rate limit") {
			return errRateLimited
		}
		return gqlError{"Hardcover refused the change: " + clip(e.Message, 200)}
	}
	if out != nil {
		if err := json.Unmarshal(reply.Data, out); err != nil {
			return errUpstream
		}
	}
	return nil
}

const qEditionByISBN = `query LitaraEditionByISBN($isbns: [String!]) {
  editions(where: {_or: [{isbn_13: {_in: $isbns}}, {isbn_10: {_in: $isbns}}]}, order_by: {users_count: desc_nulls_last}, limit: 1) { id book_id }
}`

const qUserBook = `query LitaraUserBook($user: Int!, $book: Int!) {
  user_books(where: {user_id: {_eq: $user}, book_id: {_eq: $book}}, limit: 1) {
    id status_id
    edition { pages audio_seconds }
    book { pages audio_seconds }
    user_book_reads(order_by: {id: desc}, limit: 1) { id started_at finished_at edition { pages audio_seconds } }
  }
}`

const mInsertUserBook = `mutation LitaraAddBook($object: UserBookCreateInput!) { insert_user_book(object: $object) { id error } }`
const mUpdateUserBook = `mutation LitaraUpdateBook($id: Int!, $object: UserBookUpdateInput!) { update_user_book(id: $id, object: $object) { id error } }`
const mInsertRead = `mutation LitaraAddRead($id: Int!, $read: DatesReadInput!) { insert_user_book_read(user_book_id: $id, user_book_read: $read) { id error } }`
const mUpdateRead = `mutation LitaraUpdateRead($id: Int!, $read: DatesReadInput!) { update_user_book_read(id: $id, object: $read) { id error } }`

// isbns keeps ISBN-10 and ISBN-13 values, digits only.
func isbns(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		var b strings.Builder
		for _, r := range strings.ToUpper(v) {
			if (r >= '0' && r <= '9') || r == 'X' {
				b.WriteRune(r)
			}
		}
		s := b.String()
		if (len(s) == 10 || len(s) == 13) && !seen[s] && !strings.Contains(s[:len(s)-1], "X") {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// match finds the Hardcover book: the edition's Hardcover id first, else an ISBN. Zero means not found.
func (c *gqlClient) match(ctx context.Context, r sqlcgen.HardcoverPushCandidatesRow) (int64, *int64, string, error) {
	if id, err := strconv.ParseInt(strings.TrimSpace(r.HardcoverID), 10, 64); err == nil && id > 0 {
		return id, nil, "hardcover_id", nil
	}
	list := isbns(r.Isbns)
	if len(list) == 0 {
		return 0, nil, "", nil
	}
	var out struct {
		Editions []struct {
			ID     int64 `json:"id"`
			BookID int64 `json:"book_id"`
		} `json:"editions"`
	}
	if err := c.do(ctx, qEditionByISBN, map[string]any{"isbns": list}, &out); err != nil {
		var ge gqlError
		if errors.As(err, &ge) {
			return 0, nil, "", nil
		}
		return 0, nil, "", err
	}
	if len(out.Editions) == 0 || out.Editions[0].BookID <= 0 {
		return 0, nil, "", nil
	}
	ed := out.Editions[0].ID
	return out.Editions[0].BookID, &ed, "isbn", nil
}

type hcLength struct {
	Pages        *int `json:"pages"`
	AudioSeconds *int `json:"audio_seconds"`
}

type hcUserBook struct {
	ID       int64     `json:"id"`
	StatusID *int      `json:"status_id"`
	Edition  *hcLength `json:"edition"`
	Book     *hcLength `json:"book"`
	Reads    []struct {
		ID         int64     `json:"id"`
		StartedAt  *string   `json:"started_at"`
		FinishedAt *string   `json:"finished_at"`
		Edition    *hcLength `json:"edition"`
	} `json:"user_book_reads"`
}

func (c *gqlClient) userBook(ctx context.Context, hcUser, book int64) (*hcUserBook, error) {
	var out struct {
		UserBooks []hcUserBook `json:"user_books"`
	}
	if err := c.do(ctx, qUserBook, map[string]any{"user": hcUser, "book": book}, &out); err != nil {
		return nil, err
	}
	if len(out.UserBooks) == 0 {
		return nil, nil
	}
	return &out.UserBooks[0], nil
}

type idReply struct {
	ID    *int64  `json:"id"`
	Error *string `json:"error"`
}

func (c *gqlClient) mutate(ctx context.Context, doc, field string, vars map[string]any) (int64, error) {
	var out map[string]idReply
	if err := c.do(ctx, doc, vars, &out); err != nil {
		return 0, err
	}
	r := out[field]
	if r.Error != nil && *r.Error != "" {
		return 0, gqlError{"Hardcover refused the change: " + clip(*r.Error, 200)}
	}
	if r.ID == nil {
		return 0, gqlError{"Hardcover did not confirm the change."}
	}
	return *r.ID, nil
}

// pushTitle sends one title's changes and returns the Hardcover library entry id.
func (c *gqlClient) pushTitle(ctx context.Context, hcUser, book int64, edition *int64, send pushed) (int64, error) {
	ub, err := c.userBook(ctx, hcUser, book)
	if err != nil {
		return 0, err
	}
	var id int64
	statusChanged := false
	if ub == nil {
		obj := map[string]any{"book_id": book}
		if edition != nil {
			obj["edition_id"] = *edition
		}
		if send.Status != nil {
			obj["status_id"] = *send.Status
			statusChanged = true
		} else {
			obj["status_id"] = 1 // a library entry needs a shelf; Want to read changes nothing else
		}
		if send.Rating != nil {
			obj["rating"] = *send.Rating
		}
		if id, err = c.mutate(ctx, mInsertUserBook, "insert_user_book", map[string]any{"object": obj}); err != nil {
			return 0, err
		}
	} else {
		id = ub.ID
		obj := map[string]any{}
		// The same status again would start another read on Hardcover; send it only when it differs.
		if send.Status != nil && (ub.StatusID == nil || *ub.StatusID != *send.Status) {
			obj["status_id"] = *send.Status
			statusChanged = true
		}
		if send.Rating != nil {
			obj["rating"] = *send.Rating
		}
		if len(obj) > 0 {
			if _, err := c.mutate(ctx, mUpdateUserBook, "update_user_book", map[string]any{"id": id, "object": obj}); err != nil {
				return id, err
			}
		}
	}
	if send.Started == nil && send.Finished == nil && send.Progress == nil {
		return id, nil
	}
	// A new entry or a status change starts or finishes reads on Hardcover; read them as they are now.
	if ub == nil || statusChanged {
		if ub, err = c.userBook(ctx, hcUser, book); err != nil {
			return id, err
		}
	}
	read := map[string]any{}
	if send.Started != nil {
		read["started_at"] = *send.Started
	}
	if send.Finished != nil {
		read["finished_at"] = *send.Finished
	}
	if send.Progress != nil && ub != nil && len(ub.Reads) > 0 && ub.Reads[0].FinishedAt == nil {
		length := ub.Reads[0].Edition
		if length == nil {
			length = ub.Edition
		}
		if length == nil {
			length = ub.Book
		}
		if length != nil && length.Pages != nil && *length.Pages > 0 {
			read["progress_pages"] = *length.Pages * *send.Progress / 100
		} else if length != nil && length.AudioSeconds != nil && *length.AudioSeconds > 0 {
			read["progress_seconds"] = *length.AudioSeconds * *send.Progress / 100
		}
	}
	if len(read) == 0 {
		return id, nil
	}
	if ub != nil && len(ub.Reads) > 0 {
		_, err = c.mutate(ctx, mUpdateRead, "update_user_book_read", map[string]any{"id": ub.Reads[0].ID, "read": read})
		return id, err
	}
	delete(read, "progress_pages")
	delete(read, "progress_seconds")
	if len(read) == 0 {
		return id, nil
	}
	_, err = c.mutate(ctx, mInsertRead, "insert_user_book_read", map[string]any{"id": id, "read": read})
	return id, err
}
