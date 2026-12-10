package agents

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Tools that change something. Each sets c.targets and c.summary for the audit log before calling Litara.

// resolution mirrors the resolveReview body (wire.ReviewResolution).
type resolution struct {
	Action        string   `json:"action" jsonschema:"move, keep_separate, order, link, group_as_one, choose, apply, reject, separate, assign or ignore"`
	MissingFileID string   `json:"missingFileId,omitempty" jsonschema:"for move: the file that went missing (uuid)"`
	NewPath       string   `json:"newPath,omitempty" jsonschema:"for move: where it is now, relative to the library folder"`
	Files         []string `json:"files,omitempty" jsonschema:"for order: every audio file path in listening order"`
	TitleID       string   `json:"titleId,omitempty" jsonschema:"for link: the title it is the same book as (uuid)"`
	Path          string   `json:"path,omitempty" jsonschema:"for choose: the file whose chapter list wins"`
	Index         *int     `json:"index,omitempty" jsonschema:"for a provider match: which candidate, 0 to 4"`
	RecordingID   string   `json:"recordingId,omitempty" jsonschema:"for assign: the audiobook a sidecar belongs to (uuid)"`
	EditionID     string   `json:"editionId,omitempty" jsonschema:"for assign: the ebook a sidecar belongs to (uuid)"`
}

type recommendArgs struct {
	ItemID     string     `json:"itemId" jsonschema:"the Needs attention item's id, from list_attention"`
	Resolution resolution `json:"resolution"`
	Note       string     `json:"note" jsonschema:"why this answer: what you checked, in a sentence or two, for the administrator"`
}

func recommendAttention(ctx context.Context, c *call, a recommendArgs) (any, error) {
	c.targets = map[string]string{"attentionItem": a.ItemID}
	c.summary = "suggest " + a.Resolution.Action
	if err := needUUID("itemId", a.ItemID); err != nil {
		return nil, err
	}
	err := c.do(ctx, http.MethodPut, "/admin/attention/"+a.ItemID+"/recommendation", nil,
		map[string]any{"resolution": a.Resolution, "note": a.Note}, nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{"suggested": true, "itemId": a.ItemID, "next": "An administrator applies or dismisses it in Upkeep, Needs attention."}, nil
}

type resolveArgs struct {
	ItemID     string     `json:"itemId" jsonschema:"the Needs attention item's id, from list_attention"`
	LibraryID  string     `json:"libraryId" jsonschema:"the item's libraryId, from list_attention"`
	Resolution resolution `json:"resolution"`
}

func resolveAttention(ctx context.Context, c *call, a resolveArgs) (any, error) {
	c.targets = map[string]string{"attentionItem": a.ItemID, "library": a.LibraryID}
	c.summary = a.Resolution.Action
	if err := errors.Join(needUUID("itemId", a.ItemID), needUUID("libraryId", a.LibraryID)); err != nil {
		return nil, err
	}
	if err := c.do(ctx, http.MethodPost, "/admin/libraries/"+a.LibraryID+"/reviews/"+a.ItemID+"/resolve", nil, a.Resolution, nil); err != nil {
		return nil, err
	}
	return map[string]any{"resolved": true, "itemId": a.ItemID}, nil
}

type libraryScanArgs struct {
	LibraryID string `json:"libraryId" jsonschema:"the library to scan (uuid)"`
	Verify    bool   `json:"verify,omitempty" jsonschema:"also re-hash every file; slow on a large library"`
}

func startLibraryScan(ctx context.Context, c *call, a libraryScanArgs) (any, error) {
	c.targets = map[string]string{"library": a.LibraryID}
	c.summary = "scan"
	if a.Verify {
		c.summary = "scan with verify"
	}
	if err := needUUID("libraryId", a.LibraryID); err != nil {
		return nil, err
	}
	var out json.RawMessage
	err := c.do(ctx, http.MethodPost, "/admin/libraries/"+a.LibraryID+"/scans", nil, map[string]any{"verify": a.Verify}, &out)
	return out, err
}

type metadataScanArgs struct {
	LibraryID string `json:"libraryId,omitempty" jsonschema:"one library (uuid); left out, every library allowed online lookup"`
}

func startMetadataScan(ctx context.Context, c *call, a metadataScanArgs) (any, error) {
	body := map[string]any{}
	c.summary = "metadata scan of every library"
	if a.LibraryID != "" {
		if err := needUUID("libraryId", a.LibraryID); err != nil {
			return nil, err
		}
		c.targets = map[string]string{"library": a.LibraryID}
		c.summary = "metadata scan"
		body["libraryId"] = a.LibraryID
	}
	var out json.RawMessage
	err := c.do(ctx, http.MethodPost, "/admin/metadata/scans", nil, body, &out)
	return out, err
}

type scanIDArgs struct {
	ScanID string `json:"scanId" jsonschema:"the metadata scan's id, from list_scans"`
}

func cancelMetadataScan(ctx context.Context, c *call, a scanIDArgs) (any, error) {
	c.targets = map[string]string{"metadataScan": a.ScanID}
	c.summary = "cancel"
	if err := needUUID("scanId", a.ScanID); err != nil {
		return nil, err
	}
	if err := c.do(ctx, http.MethodPost, "/admin/metadata/scans/"+a.ScanID+"/cancel", nil, nil, nil); err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": true}, nil
}

type podcastArgs struct {
	PodcastID string `json:"podcastId" jsonschema:"the podcast's id (uuid)"`
}

func refreshPodcast(ctx context.Context, c *call, a podcastArgs) (any, error) {
	c.targets = map[string]string{"podcast": a.PodcastID}
	c.summary = "refresh"
	if err := needUUID("podcastId", a.PodcastID); err != nil {
		return nil, err
	}
	var out json.RawMessage
	err := c.do(ctx, http.MethodPost, "/podcasts/"+a.PodcastID+"/refresh", nil, nil, &out)
	return out, err
}

type shelfArgs struct {
	ShelfID      string   `json:"shelfId,omitempty" jsonschema:"the shelf to change (uuid); leave out to create a manual shelf"`
	Name         string   `json:"name,omitempty" jsonschema:"new name; required when creating"`
	Shared       *bool    `json:"shared,omitempty" jsonschema:"true lets others with the same libraries see it; false keeps it private"`
	AddTitles    []string `json:"addTitleIds,omitempty" jsonschema:"titles to add to the end (manual shelves only)"`
	RemoveTitles []string `json:"removeTitleIds,omitempty" jsonschema:"titles to take off (manual shelves only)"`
}

type shelfState struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Data     *struct {
		Name       string          `json:"name"`
		Visibility string          `json:"visibility"`
		Kind       string          `json:"kind"`
		Filter     json.RawMessage `json:"filter"`
	} `json:"data"`
}

func saveShelf(ctx context.Context, c *call, a shelfArgs) (any, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	var sh shelfState
	creating := a.ShelfID == ""
	if creating {
		if strings.TrimSpace(a.Name) == "" {
			return nil, errors.New("name is required to create a shelf")
		}
		a.ShelfID = uuid.NewString()
		sh.Revision = "0"
	} else {
		if err := needUUID("shelfId", a.ShelfID); err != nil {
			return nil, err
		}
		if err := c.get(ctx, "/shelves/"+a.ShelfID, nil, &sh); err != nil {
			return nil, err
		}
		if sh.Data == nil {
			return nil, errors.New("that shelf was deleted")
		}
	}
	c.targets = map[string]string{"shelf": a.ShelfID}
	parts := []string{}
	if creating || a.Name != "" || a.Shared != nil {
		data := map[string]any{"name": a.Name, "visibility": "private", "kind": "manual", "filter": nil}
		if !creating {
			data = map[string]any{"name": sh.Data.Name, "visibility": sh.Data.Visibility, "kind": sh.Data.Kind, "filter": sh.Data.Filter}
			if a.Name != "" {
				data["name"] = a.Name
			}
		}
		if a.Shared != nil {
			data["visibility"] = map[bool]string{true: "shared", false: "private"}[*a.Shared]
		}
		parts = append(parts, map[bool]string{true: "create", false: "update"}[creating])
		if err := c.do(ctx, http.MethodPut, "/shelves/"+a.ShelfID, nil, map[string]any{"operationId": uuid.NewString(),
			"baseRevision": sh.Revision, "capturedAt": now, "data": data}, &sh); err != nil {
			return nil, err
		}
	}
	change := func(method string, ids []string) error {
		for _, t := range ids {
			if err := needUUID("titleId", t); err != nil {
				return err
			}
			if err := c.do(ctx, method, "/shelves/"+a.ShelfID+"/titles/"+t, nil, map[string]any{"operationId": uuid.NewString(),
				"baseRevision": sh.Revision, "capturedAt": now}, &sh); err != nil {
				return err
			}
		}
		return nil
	}
	if len(a.AddTitles) > 0 {
		parts = append(parts, "add titles")
	}
	if len(a.RemoveTitles) > 0 {
		parts = append(parts, "remove titles")
	}
	c.summary = strings.Join(parts, ", ")
	if err := errors.Join(change(http.MethodPut, a.AddTitles), change(http.MethodDelete, a.RemoveTitles)); err != nil {
		return nil, err
	}
	var out json.RawMessage
	err := c.get(ctx, "/shelves/"+a.ShelfID, nil, &out)
	return out, err
}

type personalArgs struct {
	TitleID    string   `json:"titleId" jsonschema:"the title (uuid)"`
	Stars      *float64 `json:"stars,omitempty" jsonschema:"rating from 0.5 to 5 in half stars; 0 removes the rating"`
	Review     *string  `json:"review,omitempty" jsonschema:"private review text; empty removes it"`
	StartedAt  *string  `json:"startedAt,omitempty" jsonschema:"when the person started, RFC 3339; empty removes it"`
	FinishedAt *string  `json:"finishedAt,omitempty" jsonschema:"when the person finished, RFC 3339; empty removes it"`
	Status     *string  `json:"status,omitempty" jsonschema:"reading status: unread, want_to_read, reading, on_hold, rereading, finished (read) or abandoned; automatic goes back to the status worked out from reading"`
}

func setTitlePersonal(ctx context.Context, c *call, a personalArgs) (any, error) {
	c.targets = map[string]string{"title": a.TitleID}
	if err := needUUID("titleId", a.TitleID); err != nil {
		return nil, err
	}
	var cur struct {
		Revision string         `json:"revision"`
		Data     map[string]any `json:"data"`
	}
	if err := c.get(ctx, "/titles/"+a.TitleID+"/personal", nil, &cur); err != nil {
		return nil, err
	}
	if cur.Data == nil {
		cur.Data = map[string]any{}
	}
	// Sending the stored pick back would pick it again now (ADR-0162); leave it out unless it is being changed.
	delete(cur.Data, "readingStatus")
	set := []string{}
	if a.Status != nil {
		set = append(set, "status")
		cur.Data["readingStatus"] = *a.Status
	}
	if a.Stars != nil {
		set = append(set, "rating")
		halves := int(*a.Stars*2 + 0.5)
		if *a.Stars < 0 || *a.Stars > 5 {
			return nil, errors.New("stars must be from 0 to 5")
		}
		if halves == 0 {
			cur.Data["ratingHalves"] = nil
		} else {
			cur.Data["ratingHalves"] = halves
		}
	}
	if a.Review != nil {
		set = append(set, "review")
		cur.Data["review"] = *a.Review
	}
	for _, d := range []struct {
		k string
		v *string
	}{{"startedAt", a.StartedAt}, {"finishedAt", a.FinishedAt}} {
		k, v := d.k, d.v
		if v == nil {
			continue
		}
		set = append(set, k)
		if *v == "" {
			cur.Data[k] = nil
		} else {
			cur.Data[k] = *v
		}
	}
	if len(set) == 0 {
		return nil, errors.New("give at least one of stars, review, startedAt, finishedAt or status")
	}
	c.summary = "set " + strings.Join(set, ", ")
	var out json.RawMessage
	err := c.do(ctx, http.MethodPut, "/titles/"+a.TitleID+"/personal", nil, map[string]any{"operationId": uuid.NewString(),
		"baseRevision": cur.Revision, "capturedAt": time.Now().UTC().Format(time.RFC3339), "data": cur.Data}, &out)
	return out, err
}

func needUUID(name, v string) error {
	if _, err := uuid.Parse(v); err != nil {
		return errors.New(name + " must be a uuid")
	}
	return nil
}
