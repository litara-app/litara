package metadata

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
)

// Settings are the online metadata settings of the whole server (ADR-0133). Which libraries may use them is each
// library's own switch.
type Settings struct {
	ProviderOrder []string
	TitleMatch    bool
	// Rules holds one rule for every field a full scan can set, in ScanFields order.
	Rules []FieldRule
}

// FieldRule says what a full metadata scan may do with one field.
type FieldRule struct {
	Field string
	Mode  string
	// Providers are the sources to try, first to last. Empty means every source that is on, in the server's order.
	Providers []string
}

// What a rule may replace. No mode ever replaces a user edit, a lock or a deliberate clear.
const (
	ModeOff           = "off"
	ModeFill          = "fill"
	ModeReplaceOnline = "replace_online"
	ModeReplaceFile   = "replace_file"
)

// EditionScanFields are the ebook fields a provider result may set.
var EditionScanFields = []string{FieldTitle, FieldSubtitle, FieldAuthors, FieldSeriesName, FieldSeriesIndex, FieldPublisher, FieldPublished,
	FieldLanguage, FieldISBN, FieldPageCount, FieldDescription, FieldGenres, FieldTags, FieldAgeRating,
	FieldOpenLibraryID, FieldGoogleBooksID, FieldHardcoverID, FieldPublicRating, FieldPublicRatingCount}

// ScanFields are every field a full scan has a rule for: the ebook fields and the audiobook narrators.
var ScanFields = append([]string{FieldNarrators}, EditionScanFields...)

func checkProviders(names []string) error {
	seen := map[string]bool{}
	for _, n := range names {
		if !knownProviders[n] || seen[n] {
			return apperr.Validation("unknown or repeated provider " + n)
		}
		seen[n] = true
	}
	return nil
}

// GetSettings returns the stored settings; with none stored every source is off and every field is filled when empty.
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	out := Settings{ProviderOrder: []string{}}
	err := s.Pool.QueryRow(ctx, `SELECT provider_order, autofill_title_match FROM metadata_settings`).Scan(&out.ProviderOrder, &out.TitleMatch)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT field, mode, providers FROM metadata_field_rules`)
	if err != nil {
		return Settings{}, err
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FieldRule])
	if err != nil {
		return Settings{}, err
	}
	for _, f := range ScanFields {
		r := FieldRule{Field: f, Mode: ModeFill, Providers: []string{}}
		if i := slices.IndexFunc(stored, func(x FieldRule) bool { return x.Field == f }); i >= 0 {
			r = stored[i]
		}
		out.Rules = append(out.Rules, r)
	}
	return out, nil
}

// PutSettings replaces the sources and the title-and-author setting, and the rules of the fields named. Rules of other
// fields stay as they are.
func (s *Service) PutSettings(ctx context.Context, in Settings) (Settings, error) {
	if in.ProviderOrder == nil {
		in.ProviderOrder = []string{}
	}
	if err := checkProviders(in.ProviderOrder); err != nil {
		return Settings{}, err
	}
	for _, r := range in.Rules {
		if !slices.Contains(ScanFields, r.Field) {
			return Settings{}, apperr.Validation("unknown field " + r.Field)
		}
		if !slices.Contains([]string{ModeOff, ModeFill, ModeReplaceOnline, ModeReplaceFile}, r.Mode) {
			return Settings{}, apperr.Validation("unknown mode " + r.Mode)
		}
		if err := checkProviders(r.Providers); err != nil {
			return Settings{}, err
		}
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO metadata_settings (provider_order, autofill_title_match) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET provider_order = EXCLUDED.provider_order, autofill_title_match = EXCLUDED.autofill_title_match, updated_at = now()`,
			in.ProviderOrder, in.TitleMatch); err != nil {
			return err
		}
		for _, r := range in.Rules {
			providers := r.Providers
			if providers == nil {
				providers = []string{}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO metadata_field_rules (field, mode, providers) VALUES ($1, $2, $3)
				ON CONFLICT (field) DO UPDATE SET mode = EXCLUDED.mode, providers = EXCLUDED.providers`, r.Field, r.Mode, providers); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx)
}
