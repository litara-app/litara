package metadata

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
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

// RecommendedProviders is the source order a field rule uses when it names no sources (ADR-0141, ADR-0156). Each list
// holds only sources whose results can set that field, best first; a field with no entry is set by no online source.
// Hardcover leads every field it can set; Goodreads, unofficial and often blocked, comes last wherever it appears.
var RecommendedProviders = map[string][]string{
	FieldTitle:             {ProviderHardcover, ProviderGoogleBooks, ProviderAudnexus, ProviderOpenLibrary, ProviderGoodreads},
	FieldAuthors:           {ProviderHardcover, ProviderGoogleBooks, ProviderAudnexus, ProviderOpenLibrary, ProviderGoodreads},
	FieldSubtitle:          {ProviderHardcover, ProviderGoogleBooks, ProviderOpenLibrary},
	FieldNarrators:         {ProviderAudnexus},
	FieldSeriesName:        {ProviderHardcover, ProviderAudnexus, ProviderGoodreads},
	FieldSeriesIndex:       {ProviderHardcover, ProviderGoodreads},
	FieldPublisher:         {ProviderHardcover, ProviderGoogleBooks, ProviderOpenLibrary, ProviderGoodreads},
	FieldPublished:         {ProviderHardcover, ProviderGoogleBooks, ProviderOpenLibrary, ProviderGoodreads},
	FieldPageCount:         {ProviderHardcover, ProviderGoogleBooks, ProviderOpenLibrary, ProviderGoodreads},
	FieldLanguage:          {ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads},
	FieldISBN:              {ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads},
	FieldDescription:       {ProviderHardcover, ProviderGoogleBooks, ProviderOpenLibrary, ProviderGoodreads},
	FieldGenres:            {ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads},
	FieldPublicRating:      {ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads},
	FieldPublicRatingCount: {ProviderHardcover, ProviderGoogleBooks, ProviderGoodreads},
	FieldOpenLibraryID:     {ProviderOpenLibrary},
	FieldGoogleBooksID:     {ProviderGoogleBooks},
	FieldHardcoverID:       {ProviderHardcover},
}

// DefaultOrder is the order a rule that names no sources tries: the field's recommended order, keeping only the
// sources that are on (ADR-0141).
func DefaultOrder(field string, on []string) []string {
	out := []string{}
	for _, p := range RecommendedProviders[field] {
		if slices.Contains(on, p) {
			out = append(out, p)
		}
	}
	return out
}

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

func checkRules(rules []FieldRule) error {
	seen := map[string]bool{}
	for _, r := range rules {
		if !slices.Contains(ScanFields, r.Field) || seen[r.Field] {
			return apperr.Validation("unknown or repeated field " + r.Field)
		}
		seen[r.Field] = true
		if !slices.Contains([]string{ModeOff, ModeFill, ModeReplaceOnline, ModeReplaceFile}, r.Mode) {
			return apperr.Validation("unknown mode " + r.Mode)
		}
		if err := checkProviders(r.Providers); err != nil {
			return err
		}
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
	if err := checkRules(in.Rules); err != nil {
		return Settings{}, err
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

// WithOverrides returns the rules with a library's overrides in place: an override replaces that field's whole rule
// (ADR-0139). The result keeps the order of rules.
func WithOverrides(rules, overrides []FieldRule) []FieldRule {
	out := make([]FieldRule, len(rules))
	for i, r := range rules {
		if j := slices.IndexFunc(overrides, func(o FieldRule) bool { return o.Field == r.Field }); j >= 0 {
			r = overrides[j]
		}
		out[i] = r
	}
	return out
}

// LibraryRules returns a library's overrides of the server's field rules, in ScanFields order (ADR-0139).
func (s *Service) LibraryRules(ctx context.Context, library uuid.UUID) ([]FieldRule, error) {
	rows, err := s.Pool.Query(ctx, `SELECT field, mode, providers FROM library_field_rules WHERE library_id = $1`, library)
	if err != nil {
		return nil, err
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FieldRule])
	if err != nil {
		return nil, err
	}
	out := []FieldRule{}
	for _, f := range ScanFields {
		if i := slices.IndexFunc(stored, func(x FieldRule) bool { return x.Field == f }); i >= 0 {
			out = append(out, stored[i])
		}
	}
	return out, nil
}

// PutLibraryRules replaces a library's overrides with rules; an empty list returns every field to the server's rules.
func (s *Service) PutLibraryRules(ctx context.Context, library uuid.UUID, rules []FieldRule) ([]FieldRule, error) {
	if err := checkRules(rules); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM library_field_rules WHERE library_id = $1`, library); err != nil {
			return err
		}
		for _, r := range rules {
			providers := r.Providers
			if providers == nil {
				providers = []string{}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO library_field_rules (library_id, field, mode, providers) VALUES ($1, $2, $3, $4)`,
				library, r.Field, r.Mode, providers); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.LibraryRules(ctx, library)
}
