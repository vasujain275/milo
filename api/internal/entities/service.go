package entities

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/tmdb"
)

// Service defines the entities service interface
type Service interface {
	GetTitleByID(ctx context.Context, id uuid.UUID) (*UnifiedTitle, error)
	SearchTitles(ctx context.Context, query string, titleType *string, limit int32) ([]UnifiedTitle, error)
	CreateTitle(ctx context.Context, body CreateTitleBody) (*UnifiedTitle, error)
	GetOrCreateTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (*UnifiedTitle, error)
}

type service struct {
	repo     postgres.Querier
	resolver Resolver
}

// NewService creates a new entities service.
func NewService(repo postgres.Querier, anilistClient anilist.AniListClient, tmdbClient tmdb.TMDBClient) Service {
	return &service{
		repo:     repo,
		resolver: NewResolver(anilistClient, tmdbClient),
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
