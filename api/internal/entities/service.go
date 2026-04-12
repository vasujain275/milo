package entities

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	metadatapkg "github.com/vasujain275/milo/internal/metadata"
	"github.com/vasujain275/milo/internal/tmdb"
)

type MetadataFetcher interface {
	GetMetadata(ctx context.Context, provider, providerID, titleType string) (*metadatapkg.TitleMetadata, error)
}

// Service defines the entities service interface
type Service interface {
	GetTitleByID(ctx context.Context, id uuid.UUID) (*UnifiedTitle, error)
	GetTitleDetailByID(ctx context.Context, id uuid.UUID) (*TitleDetail, error)
	SearchTitles(ctx context.Context, query string, titleType *string, limit int32) ([]UnifiedTitle, error)
	CreateTitle(ctx context.Context, body CreateTitleBody) (*UnifiedTitle, error)
	GetOrCreateTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (*UnifiedTitle, error)
}

type service struct {
	repo     postgres.Querier
	resolver Resolver
	metadata MetadataFetcher
}

// NewService creates a new entities service.
func NewService(repo postgres.Querier, anilistClient anilist.AniListClient, tmdbClient tmdb.TMDBClient, metadata MetadataFetcher) Service {
	return &service{
		repo:     repo,
		resolver: NewResolver(anilistClient, tmdbClient),
		metadata: metadata,
	}
}

// GetTitleByID retrieves a unified title by its ID
func (s *service) GetTitleByID(ctx context.Context, id uuid.UUID) (*UnifiedTitle, error) {
	title, err := s.repo.GetUnifiedTitleByID(ctx, pgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTitleNotFound
		}
		slog.ErrorContext(ctx, "Failed to get title by ID", "error", err, "id", id)
		return nil, fmt.Errorf("get title by ID: %w", err)
	}

	return mapUnifiedTitleResponse(title), nil
}

// GetTitleDetailByID retrieves a title with related titles and optional backdrop.
func (s *service) GetTitleDetailByID(ctx context.Context, id uuid.UUID) (*TitleDetail, error) {
	title, err := s.repo.GetUnifiedTitleByID(ctx, pgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTitleNotFound
		}
		slog.ErrorContext(ctx, "Failed to get title detail by ID", "error", err, "id", id)
		return nil, fmt.Errorf("get title detail by ID: %w", err)
	}

	detail := mapTitleDetailResponse(title)
	detail.BackdropURL = s.resolveBackdropURL(ctx, title)
	detail.RelatedTitles = s.getRelatedTitles(ctx, title)
	return detail, nil
}

// SearchTitles searches for unified titles by name
func (s *service) SearchTitles(ctx context.Context, query string, titleType *string, limit int32) ([]UnifiedTitle, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var titles []postgres.UnifiedTitle
	var err error

	if titleType != nil && *titleType != "" {
		// Search with type filter
		if !ValidTitleType(*titleType) {
			return nil, ErrInvalidTitleType
		}

		titles, err = s.repo.SearchUnifiedTitlesByType(ctx, postgres.SearchUnifiedTitlesByTypeParams{
			Column1:   pgText(&query),
			TitleType: *titleType,
			Limit:     limit,
		})
	} else {
		// Search without type filter
		titles, err = s.repo.SearchUnifiedTitles(ctx, postgres.SearchUnifiedTitlesParams{
			Column1: pgText(&query),
			Limit:   limit,
		})
	}

	if err != nil {
		slog.ErrorContext(ctx, "Failed to search titles", "error", err, "query", query)
		return nil, fmt.Errorf("search titles: %w", err)
	}

	result := make([]UnifiedTitle, 0, len(titles))
	for _, title := range titles {
		result = append(result, *mapUnifiedTitleResponse(title))
	}

	return result, nil
}

// CreateTitle creates a new unified title
func (s *service) CreateTitle(ctx context.Context, body CreateTitleBody) (*UnifiedTitle, error) {
	// Validate title type
	if !ValidTitleType(body.TitleType) {
		return nil, ErrInvalidTitleType
	}

	// Prepare genres and themes (ensure non-nil slices)
	genres := body.Genres
	if genres == nil {
		genres = []string{}
	}
	themes := body.Themes
	if themes == nil {
		themes = []string{}
	}

	// Create title
	title, err := s.repo.CreateUnifiedTitle(ctx, postgres.CreateUnifiedTitleParams{
		CanonicalName: body.CanonicalName,
		TitleType:     body.TitleType,
		Year:          pgInt4(body.Year),
		PosterUrl:     pgText(body.PosterURL),
		Synopsis:      pgText(body.Synopsis),
		Genres:        genres,
		Themes:        themes,
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create unified title", "error", err, "name", body.CanonicalName)
		return nil, fmt.Errorf("create unified title: %w", err)
	}

	slog.InfoContext(ctx, "Created unified title",
		"title_id", uuidFromPgtype(title.ID),
		"name", title.CanonicalName)

	return mapUnifiedTitleResponse(title), nil
}

// GetOrCreateTitleByProviderID looks up a title by provider ID, or creates it if not found.
func (s *service) GetOrCreateTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (*UnifiedTitle, error) {
	normalizedTitleType, err := normalizeProviderTitleType(provider, titleType)
	if err != nil {
		return nil, err
	}

	// 1. Try to find existing mapping
	title, found, err := s.lookupTitleByProviderID(ctx, provider, providerID, normalizedTitleType)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to lookup title by provider ID", "error", err)
		return nil, fmt.Errorf("lookup title by provider ID: %w", err)
	}
	if found {
		slog.InfoContext(ctx, "Found existing title by provider ID",
			"provider", provider,
			"provider_id", providerID,
			"title_id", uuidFromPgtype(title.ID))
		return mapUnifiedTitleResponse(title), nil
	}

	if provider == "tmdb" && normalizedTitleType == nil {
		return nil, ErrTitleTypeRequired
	}

	// 2. Not found - resolve from external API
	slog.InfoContext(ctx, "Title not found locally, resolving from external API",
		"provider", provider,
		"provider_id", providerID)

	externalTitle, err := s.resolver.ResolveByProvider(ctx, provider, providerID, derefTitleType(normalizedTitleType))
	if err != nil {
		slog.WarnContext(ctx, "Failed to resolve title from external API", "error", err, "provider", provider)
		return nil, fmt.Errorf("resolve from external API: %w", err)
	}

	// 3. Create unified title
	genres := externalTitle.Genres
	if genres == nil {
		genres = []string{}
	}
	themes := externalTitle.Themes
	if themes == nil {
		themes = []string{}
	}

	newTitle, err := s.repo.CreateUnifiedTitle(ctx, postgres.CreateUnifiedTitleParams{
		CanonicalName: externalTitle.CanonicalName,
		TitleType:     externalTitle.TitleType,
		Year:          pgInt4(externalTitle.Year),
		PosterUrl:     pgText(externalTitle.PosterURL),
		Synopsis:      pgText(externalTitle.Synopsis),
		Genres:        genres,
		Themes:        themes,
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create unified title from external data", "error", err)
		return nil, fmt.Errorf("create unified title: %w", err)
	}

	titleID := uuidFromPgtype(newTitle.ID)

	// 4. Create provider ID mapping
	_, err = s.repo.CreateTitleProviderID(ctx, postgres.CreateTitleProviderIDParams{
		UnifiedTitleID: newTitle.ID,
		Provider:       provider,
		ProviderID:     externalTitle.ProviderID,
		TitleType:      externalTitle.TitleType,
		ProviderUrl:    pgText(externalTitle.ProviderURL),
		ProviderTitle:  pgText(&externalTitle.CanonicalName),
		Confidence:     1.0, // Direct match from provider
		Source:         "api",
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create provider ID mapping", "error", err)

		// A concurrent request may have already created the mapping. Clean up the orphan title
		// we just inserted, then return the mapped title if it now exists.
		_ = s.repo.DeleteUnifiedTitle(ctx, newTitle.ID)

		existingTitle, found, lookupErr := s.lookupTitleByProviderID(ctx, provider, providerID, normalizedTitleType)
		if lookupErr != nil {
			return nil, fmt.Errorf("lookup title after provider mapping failure: %w", lookupErr)
		}
		if found {
			return mapUnifiedTitleResponse(existingTitle), nil
		}

		return nil, fmt.Errorf("create provider ID mapping: %w", err)
	}

	slog.InfoContext(ctx, "Created new unified title from external API",
		"title_id", titleID,
		"provider", provider,
		"provider_id", providerID,
		"name", newTitle.CanonicalName)

	return mapUnifiedTitleResponse(newTitle), nil
}

// Helper functions

func mapUnifiedTitleResponse(title postgres.UnifiedTitle) *UnifiedTitle {
	var year *int32
	if title.Year.Valid {
		year = &title.Year.Int32
	}

	var posterURL *string
	if title.PosterUrl.Valid {
		posterURL = &title.PosterUrl.String
	}

	var synopsis *string
	if title.Synopsis.Valid {
		synopsis = &title.Synopsis.String
	}

	genres := title.Genres
	if genres == nil {
		genres = []string{}
	}

	themes := title.Themes
	if themes == nil {
		themes = []string{}
	}

	return &UnifiedTitle{
		ID:            uuidFromPgtype(title.ID).String(),
		CanonicalName: title.CanonicalName,
		Title:         title.CanonicalName,
		TitleType:     title.TitleType,
		Year:          year,
		PosterURL:     posterURL,
		Synopsis:      synopsis,
		Genres:        genres,
		Themes:        themes,
		CreatedAt:     title.CreatedAt.Time,
		UpdatedAt:     title.UpdatedAt.Time,
	}
}

func mapTitleDetailResponse(title postgres.UnifiedTitle) *TitleDetail {
	base := mapUnifiedTitleResponse(title)
	return &TitleDetail{
		ID:            base.ID,
		CanonicalName: base.CanonicalName,
		Title:         base.Title,
		TitleType:     base.TitleType,
		Year:          base.Year,
		PosterURL:     base.PosterURL,
		Synopsis:      base.Synopsis,
		Genres:        base.Genres,
		Themes:        base.Themes,
	}
}

func (s *service) resolveBackdropURL(ctx context.Context, title postgres.UnifiedTitle) *string {
	providerIDs, err := s.repo.GetTitleProviderIDs(ctx, title.ID)
	if err != nil {
		slog.WarnContext(ctx, "Failed to get title provider IDs for backdrop lookup", "error", err)
		return nil
	}

	for _, mapping := range providerIDs {
		if mapping.Provider != "tmdb" || mapping.ProviderID == "" {
			continue
		}
		if s.metadata != nil {
			if md, err := s.metadata.GetMetadata(ctx, "tmdb", mapping.ProviderID, mapping.TitleType); err == nil && md != nil && md.BackdropURL != "" {
				backdrop := md.BackdropURL
				return &backdrop
			}
		}
		if backdrop := s.backdropFromTMDB(ctx, mapping.TitleType, mapping.ProviderID); backdrop != nil {
			return backdrop
		}
	}

	return nil
}

func (s *service) backdropFromTMDB(ctx context.Context, titleType string, providerID string) *string {
	if s.resolver == nil {
		return nil
	}
	resolver, ok := s.resolver.(*resolver)
	if !ok {
		return nil
	}
	id, err := strconv.Atoi(providerID)
	if err != nil {
		return nil
	}

	switch titleType {
	case TitleTypeMovie:
		movie, err := resolver.tmdb.GetMovieByID(ctx, id)
		if err != nil || movie == nil || movie.BackdropPath == "" {
			return nil
		}
		url := tmdb.GetPosterURL(movie.BackdropPath)
		return &url
	case TitleTypeSeries:
		show, err := resolver.tmdb.GetTVShowByID(ctx, id)
		if err != nil || show == nil || show.BackdropPath == "" {
			return nil
		}
		url := tmdb.GetPosterURL(show.BackdropPath)
		return &url
	default:
		return nil
	}
}

func (s *service) getRelatedTitles(ctx context.Context, title postgres.UnifiedTitle) []RelatedTitle {
	titles, err := s.repo.ListRelatedTitles(ctx, postgres.ListRelatedTitlesParams{
		ID:        title.ID,
		TitleType: title.TitleType,
		Column3:   title.Genres,
		Column4:   title.Themes,
		Limit:     32,
	})
	if err != nil {
		slog.WarnContext(ctx, "Failed to load titles for related heuristic", "error", err)
		return []RelatedTitle{}
	}

	type candidate struct {
		title postgres.UnifiedTitle
		score int
	}

	baseGenres := normalizeSet(title.Genres)
	baseThemes := normalizeSet(title.Themes)
	candidates := make([]candidate, 0)
	for _, other := range titles {
		if other.ID == title.ID || other.TitleType != title.TitleType {
			continue
		}
		score := overlapScore(baseGenres, normalizeSet(other.Genres))*2 + overlapScore(baseThemes, normalizeSet(other.Themes))
		if score == 0 {
			continue
		}
		candidates = append(candidates, candidate{title: other, score: score})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].title.CanonicalName < candidates[j].title.CanonicalName
	})

	limit := 8
	if len(candidates) < limit {
		limit = len(candidates)
	}
	result := make([]RelatedTitle, 0, limit)
	for i := 0; i < limit; i++ {
		mapped := mapUnifiedTitleResponse(candidates[i].title)
		result = append(result, RelatedTitle{
			ID:            mapped.ID,
			CanonicalName: mapped.CanonicalName,
			Title:         mapped.Title,
			TitleType:     mapped.TitleType,
			Year:          mapped.Year,
			PosterURL:     mapped.PosterURL,
			RelationType:  "similar",
		})
	}
	return result
}

func normalizeSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		v := strings.ToLower(strings.TrimSpace(value))
		if v == "" {
			continue
		}
		set[v] = struct{}{}
	}
	return set
}

func overlapScore(a, b map[string]struct{}) int {
	count := 0
	for key := range a {
		if _, ok := b[key]; ok {
			count++
		}
	}
	return count
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgText(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func pgInt4(i *int32) pgtype.Int4 {
	if i == nil {
		return pgtype.Int4{Valid: false}
	}
	return pgtype.Int4{Int32: *i, Valid: true}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}

func (s *service) lookupTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (postgres.UnifiedTitle, bool, error) {
	if titleType != nil {
		title, err := s.repo.GetUnifiedTitleByProviderIDAndType(ctx, postgres.GetUnifiedTitleByProviderIDAndTypeParams{
			Provider:   provider,
			ProviderID: providerID,
			TitleType:  *titleType,
		})
		if err == nil {
			return title, true, nil
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return postgres.UnifiedTitle{}, false, nil
		}
		return postgres.UnifiedTitle{}, false, err
	}

	titles, err := s.repo.ListUnifiedTitlesByProviderID(ctx, postgres.ListUnifiedTitlesByProviderIDParams{
		Provider:   provider,
		ProviderID: providerID,
	})
	if err != nil {
		return postgres.UnifiedTitle{}, false, err
	}

	switch len(titles) {
	case 0:
		return postgres.UnifiedTitle{}, false, nil
	case 1:
		return titles[0], true, nil
	default:
		return postgres.UnifiedTitle{}, false, ErrAmbiguousProviderID
	}
}

func normalizeProviderTitleType(provider string, titleType *string) (*string, error) {
	if titleType == nil || *titleType == "" {
		return nil, nil
	}

	normalized := *titleType
	if provider == "tmdb" && (normalized == "tv" || normalized == "tv_show") {
		normalized = TitleTypeSeries
	}

	if !ValidTitleType(normalized) {
		return nil, ErrInvalidTitleType
	}

	return &normalized, nil
}

func derefTitleType(titleType *string) string {
	if titleType == nil {
		return ""
	}
	return *titleType
}
