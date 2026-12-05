package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
)

// Resolution is a reviewer's decision for one open review item.
type Resolution struct {
	Action  string   `json:"action"`
	Missing string   `json:"missingFileId,omitempty"` // move
	NewPath string   `json:"newPath,omitempty"`       // move
	Files   []string `json:"files,omitempty"`         // ordering: the chosen order
	TitleID string   `json:"titleId,omitempty"`       // grouping/title link
	Path    string   `json:"path,omitempty"`          // association: chosen sidecar
	// association: the owner of a metadata sidecar
	RecordingID string `json:"recordingId,omitempty"`
	EditionID   string `json:"editionId,omitempty"`
}

func bad(msg string) error { return apperr.Validation(msg) }

// ResolveReview applies a reviewer's choice. Provider reviews are resolved by
// the metadata layer; everything here changes catalog structure only through
// the same paths the scanner uses, so identities and history are preserved.
func (s *Scanner) ResolveReview(ctx context.Context, lib, id, by uuid.UUID, in Resolution) error {
	q := sqlcgen.New(s.Pool)
	item, err := q.GetReviewItem(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && item.LibraryID != lib) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return apperr.ErrUnavailable
	}
	if item.State != "open" {
		return apperr.New(http.StatusConflict, "review_closed", "This review item is already resolved.")
	}
	if in.Action == "ignore" {
		return s.dismiss(ctx, id, by)
	}
	var applyErr error
	switch item.Kind {
	case "move":
		applyErr = s.resolveMove(ctx, lib, item, in)
	case "ordering":
		applyErr = s.resolveOrdering(ctx, lib, item, in)
	case "grouping":
		applyErr = s.resolveGrouping(ctx, lib, item, in)
	case "association":
		applyErr = s.resolveAssociation(ctx, lib, item, in)
	default:
		return bad("this kind of review item is resolved elsewhere")
	}
	if applyErr != nil {
		return applyErr
	}
	payload := map[string]any{"action": in.Action}
	if item.Kind == "move" && in.Action == "keep_separate" {
		payload["keepSeparate"] = true
	}
	if in.Path != "" {
		payload["path"] = in.Path
	}
	if in.TitleID != "" {
		payload["titleId"] = in.TitleID
	}
	if in.RecordingID != "" {
		payload["recordingId"] = in.RecordingID
	}
	if in.EditionID != "" {
		payload["editionId"] = in.EditionID
	}
	if len(in.Files) > 0 {
		payload["files"] = in.Files
	}
	if err := s.CloseReview(ctx, id, by, payload); err != nil {
		return err
	}
	if in.Action == "assign" {
		// The assigned sidecar is read now rather than at the next scan.
		if err := s.applyEditionSidecars(ctx, lib); err != nil {
			return apperr.ErrUnavailable
		}
		if err := metadata.New(s.Pool).Refresh(ctx, lib); err != nil {
			return apperr.ErrUnavailable
		}
	}
	return nil
}

// dismiss ignores a question: nothing in the catalog changes, and it is not asked again about the same files.
func (s *Scanner) dismiss(ctx context.Context, id, by uuid.UUID) error {
	_, err := sqlcgen.New(s.Pool).DismissReviewItem(ctx, sqlcgen.DismissReviewItemParams{ID: id, ResolvedBy: uuid.NullUUID{UUID: by, Valid: by != uuid.Nil}, Now: s.now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(http.StatusConflict, "review_closed", "This review item is already resolved.")
	}
	if err != nil {
		return apperr.ErrUnavailable
	}
	return nil
}

// CloseReview records the reviewer's resolution. If applying the decision
// already closed the item as an automatic resolution (the same code path the
// scanner uses), the audit record is replaced by the reviewer's decision.
func (s *Scanner) CloseReview(ctx context.Context, id, by uuid.UUID, in any) error {
	raw, _ := json.Marshal(in)
	q := sqlcgen.New(s.Pool)
	byID := uuid.NullUUID{UUID: by, Valid: by != uuid.Nil}
	_, err := q.ResolveReviewItem(ctx, sqlcgen.ResolveReviewItemParams{ID: id, Resolution: raw, ResolvedBy: byID, Now: s.now()})
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = q.RecordResolution(ctx, sqlcgen.RecordResolutionParams{ID: id, Resolution: raw, ResolvedBy: byID, Now: s.now()})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(http.StatusConflict, "review_closed", "This review item is already resolved.")
	}
	if err != nil {
		return apperr.ErrUnavailable
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Scanner) resolveMove(ctx context.Context, lib uuid.UUID, item sqlcgen.ReviewItem, in Resolution) error {
	switch in.Action {
	case "keep_separate":
		// Recorded on the item; later scans treat these paths as new files.
		return nil
	case "move":
	default:
		return bad("action must be move or keep_separate")
	}
	var c moveCandidates
	if json.Unmarshal(item.Candidates, &c) != nil {
		return apperr.ErrUnavailable
	}
	if !contains(c.MissingFiles, in.Missing) || !contains(c.NewPaths, in.NewPath) {
		return bad("missingFileId and newPath must be among the candidates")
	}
	q := sqlcgen.New(s.Pool)
	known, err := q.ListObservations(ctx, lib)
	if err != nil {
		return apperr.ErrUnavailable
	}
	var old *obs
	for i := range known {
		if known[i].FileID.String() == in.Missing {
			old = &known[i]
		}
	}
	if old == nil || old.Sha256 == nil || *old.Sha256 != c.SHA256 {
		return apperr.New(http.StatusConflict, "review_stale", "The candidate file changed; wait for the next scan.")
	}
	cfg, err := q.GetLibraryConfig(ctx, lib)
	if err != nil {
		return apperr.ErrUnavailable
	}
	root, err := CanonicalRoot(cfg.RootPath)
	if err != nil {
		return apperr.New(http.StatusServiceUnavailable, "library_unavailable", "The library root is not accessible.")
	}
	abs := filepath.Join(root, filepath.FromSlash(in.NewPath))
	if !within(root, abs) {
		return bad("newPath escapes the library root")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return apperr.New(http.StatusConflict, "review_stale", "The new path no longer exists.")
	}
	sum, _, err := HashFile(ctx, abs)
	if err != nil || sum != c.SHA256 {
		return apperr.New(http.StatusConflict, "review_stale", "The file at the new path changed.")
	}
	e := Entry{Rel: in.NewPath, Abs: abs, Size: info.Size(), Mtime: micro(info.ModTime()), Mime: mediaTypes[strings.ToLower(filepath.Ext(abs))]}
	return s.move(ctx, lib, *old, e, s.now())
}

// inOrder returns the members in the order a person gave their paths, which must list each exactly once.
func inOrder(ms []member, paths []string) ([]member, error) {
	by := map[string]member{}
	for _, m := range ms {
		by[m.Rel] = m
	}
	if len(paths) != len(ms) {
		return nil, bad("files must list every file of the recording exactly once")
	}
	out := make([]member, 0, len(ms))
	for _, rel := range paths {
		m, ok := by[rel]
		if !ok {
			return nil, bad("files must list every file of the recording exactly once")
		}
		delete(by, rel)
		out = append(out, m)
	}
	return out, nil
}

// waiting returns what a folder question is about: the recording at the key, if there is one, its files, and all files
// including those still waiting to join it.
func (s *Scanner) waiting(ctx context.Context, lib uuid.UUID, key string) (sqlcgen.Recording, bool, []member, []member, error) {
	q := sqlcgen.New(s.Pool)
	buckets, err := s.ungrouped(ctx, q, lib)
	if err != nil {
		return sqlcgen.Recording{}, false, nil, nil, apperr.ErrUnavailable
	}
	if len(buckets[key]) == 0 {
		return sqlcgen.Recording{}, false, nil, nil, apperr.New(http.StatusConflict, "review_stale", "No unassigned files remain.")
	}
	rec, has, prior, err := s.recordingAt(ctx, q, lib, key)
	if err != nil {
		return sqlcgen.Recording{}, false, nil, nil, apperr.ErrUnavailable
	}
	return rec, has, prior, append(append([]member(nil), prior...), buckets[key]...), nil
}

func (s *Scanner) resolveOrdering(ctx context.Context, lib uuid.UUID, item sqlcgen.ReviewItem, in Resolution) error {
	if in.Action != "order" {
		return bad("action must be order")
	}
	existing, has, prior, all, err := s.waiting(ctx, lib, item.SubjectKey)
	if err != nil {
		return err
	}
	ordered, err := inOrder(all, in.Files)
	if err != nil {
		return err
	}
	var out GroupOutcome
	return s.persistGroup(ctx, lib, item.SubjectKey, existing, has, prior, ordered, &out)
}

func (s *Scanner) resolveGrouping(ctx context.Context, lib uuid.UUID, item sqlcgen.ReviewItem, in Resolution) error {
	q := sqlcgen.New(s.Pool)
	// An ebook or comic edition that shares title and authors with an existing title but no identifier.
	if fid, isEdition := strings.CutPrefix(item.SubjectKey, "edition-title:"); isEdition {
		fileID, perr := uuid.Parse(fid)
		if perr != nil {
			return apperr.New(http.StatusConflict, "review_stale", "The edition no longer exists.")
		}
		ed, err := q.GetEditionByFileID(ctx, fileID)
		if err != nil {
			return apperr.New(http.StatusConflict, "review_stale", "The edition no longer exists.")
		}
		switch in.Action {
		case "keep_separate":
			return q.ConfirmEditionLink(ctx, ed.ID)
		case "link":
			var c struct {
				Existing []string `json:"existingTitles"`
			}
			_ = json.Unmarshal(item.Candidates, &c)
			target, perr := uuid.Parse(in.TitleID)
			if perr != nil || !contains(c.Existing, in.TitleID) {
				return bad("titleId must be one of the candidate titles")
			}
			old := ed.TitleID
			if err := q.SetEditionTitle(ctx, sqlcgen.SetEditionTitleParams{ID: ed.ID, TitleID: target}); err != nil {
				return apperr.ErrUnavailable
			}
			return q.DeleteTitleIfUnused(ctx, old)
		}
		return bad("action must be link or keep_separate")
	}
	if key, isTitle := strings.CutPrefix(item.SubjectKey, "title:"); isTitle {
		rec, err := q.GetRecordingByGroupKey(ctx, sqlcgen.GetRecordingByGroupKeyParams{LibraryID: lib, GroupKey: &key})
		if err != nil {
			return apperr.New(http.StatusConflict, "review_stale", "The recording no longer exists.")
		}
		switch in.Action {
		case "keep_separate":
			return q.ConfirmRecordingLink(ctx, rec.ID)
		case "link":
			var c struct {
				Existing []string `json:"existingTitles"`
			}
			_ = json.Unmarshal(item.Candidates, &c)
			target, perr := uuid.Parse(in.TitleID)
			if perr != nil || !contains(c.Existing, in.TitleID) {
				return bad("titleId must be one of the candidate titles")
			}
			old := rec.TitleID
			if err := q.SetRecordingTitle(ctx, sqlcgen.SetRecordingTitleParams{ID: rec.ID, TitleID: target}); err != nil {
				return apperr.ErrUnavailable
			}
			return q.DeleteTitleIfUnused(ctx, old)
		}
		return bad("action must be link or keep_separate")
	}
	// Mixed albums in one folder: one recording, or one for each album.
	switch in.Action {
	case "group_as_one":
		existing, has, prior, all, err := s.waiting(ctx, lib, item.SubjectKey)
		if err != nil {
			return err
		}
		var ordered []member
		if len(in.Files) > 0 {
			if ordered, err = inOrder(all, in.Files); err != nil {
				return err
			}
		} else {
			ord := OrderMembers(all)
			if ord.Conflict != "" {
				return apperr.New(http.StatusConflict, "ordering_unresolved", "Order the files first: "+ord.Conflict)
			}
			ordered = ord.Order
		}
		var out GroupOutcome
		return s.persistGroup(ctx, lib, item.SubjectKey, existing, has, prior, ordered, &out)
	case "separate":
		return s.separate(ctx, lib, item.SubjectKey)
	}
	return bad("action must be group_as_one or separate")
}

// separate makes one recording for each album of a folder. An album whose files have no certain order gets its own
// order question instead.
func (s *Scanner) separate(ctx context.Context, lib uuid.UUID, key string) error {
	_, _, prior, all, err := s.waiting(ctx, lib, key)
	if err != nil {
		return err
	}
	fresh := all[len(prior):]
	for _, m := range fresh {
		if tagOf(m.Tags, "album") == "" {
			return apperr.New(http.StatusConflict, "album_missing", "Some files name no album, so they cannot be separated by album: "+m.Rel)
		}
	}
	parts := splitByAlbum(key, fresh, albumsOf(prior))
	keys := make([]string, 0, len(parts))
	for k := range parts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	q := sqlcgen.New(s.Pool)
	var out GroupOutcome
	for _, k := range keys {
		existing, has, before, err := s.recordingAt(ctx, q, lib, k)
		if err != nil {
			return apperr.ErrUnavailable
		}
		members := append(append([]member(nil), before...), parts[k]...)
		ord := OrderMembers(members)
		if ord.Conflict != "" {
			if err := s.review(ctx, lib, "ordering", k, folderQuestion(ord.Conflict, members)); err != nil {
				return apperr.ErrUnavailable
			}
			continue
		}
		if err := s.persistGroup(ctx, lib, k, existing, has, before, ord.Order, &out); err != nil {
			return apperr.ErrUnavailable
		}
	}
	return nil
}

func (s *Scanner) resolveAssociation(ctx context.Context, lib uuid.UUID, item sqlcgen.ReviewItem, in Resolution) error {
	var c associationCandidates
	if json.Unmarshal(item.Candidates, &c) != nil {
		return apperr.ErrUnavailable
	}
	if c.Sidecar != "" {
		return s.assignSidecar(ctx, lib, c, in)
	}
	if in.Action != "choose" {
		return bad("action must be choose")
	}
	if c.Kind != "cue" || !contains(c.Candidates, in.Path) {
		return bad("path must be one of the candidate CUE files")
	}
	recID, err := uuid.Parse(c.Recording)
	if err != nil {
		return apperr.ErrUnavailable
	}
	q := sqlcgen.New(s.Pool)
	cfg, err := q.GetLibraryConfig(ctx, lib)
	if err != nil {
		return apperr.ErrUnavailable
	}
	root, err := CanonicalRoot(cfg.RootPath)
	if err != nil {
		return apperr.New(http.StatusServiceUnavailable, "library_unavailable", "The library root is not accessible.")
	}
	abs := filepath.Join(root, filepath.FromSlash(in.Path))
	data, err := os.ReadFile(abs)
	if err != nil || !within(root, abs) {
		return apperr.New(http.StatusConflict, "review_stale", "The CUE file is not readable.")
	}
	tracks, err := ParseCue(data)
	if err != nil {
		return bad("the chosen CUE is invalid: " + err.Error())
	}
	members, err := q.ListRecordingMembers(ctx, []uuid.UUID{recID})
	if err != nil {
		return apperr.ErrUnavailable
	}
	rec := &recInfo{ID: recID}
	for _, m := range members {
		rec.Members = append(rec.Members, toMember(m.FileID, m.ContentVersion, m.RelPath, m.DurationMs, m.Result))
	}
	dir := path.Dir(in.Path)
	if dir == "." {
		dir = ""
	}
	if err := s.writeCue(ctx, q, rec, dir, tracks); err != nil {
		return apperr.ErrUnavailable
	}
	for _, p := range c.Candidates {
		if p == in.Path {
			if err := q.SetAssociationState(ctx, sqlcgen.SetAssociationStateParams{LibraryID: lib, RelPath: p, State: "associated", RecordingID: uuid.NullUUID{UUID: recID, Valid: true}}); err != nil {
				return apperr.ErrUnavailable
			}
			continue
		}
		d := "another CUE was chosen"
		if err := q.SetAssociationState(ctx, sqlcgen.SetAssociationStateParams{LibraryID: lib, RelPath: p, State: "invalid", Detail: &d}); err != nil {
			return apperr.ErrUnavailable
		}
	}
	return nil
}

// associationCandidates is either a recording with several CUE files, or a metadata sidecar and its possible owners.
type associationCandidates struct {
	Kind       string   `json:"kind"`
	Recording  string   `json:"recording"`
	Candidates []string `json:"candidates"`
	Sidecar    string   `json:"sidecar"`
	Recordings []string `json:"recordings"`
	Editions   []string `json:"editions"`
}

func (s *Scanner) assignSidecar(ctx context.Context, lib uuid.UUID, c associationCandidates, in Resolution) error {
	if in.Action != "assign" {
		return bad("action must be assign")
	}
	q := sqlcgen.New(s.Pool)
	var err error
	switch {
	case in.RecordingID != "" && in.EditionID == "" && contains(c.Recordings, in.RecordingID):
		id := uuid.MustParse(in.RecordingID)
		err = s.setAssoc(ctx, q, lib, c.Kind, c.Sidecar, &id, "associated", "")
	case in.EditionID != "" && in.RecordingID == "" && contains(c.Editions, in.EditionID):
		err = s.setEditionAssoc(ctx, q, lib, c.Kind, c.Sidecar, uuid.MustParse(in.EditionID), "associated", "")
	default:
		return bad("recordingId or editionId must be one of the offered books")
	}
	if err != nil {
		// A book offered when the question was raised may be gone by now.
		return apperr.New(http.StatusConflict, "review_stale", "That book can no longer take this file.")
	}
	return nil
}
