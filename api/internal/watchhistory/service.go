package watchhistory

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/stream"
)

// TitleInfo represents basic title information
type TitleInfo struct {
	ID            uuid.UUID
	CanonicalName string
	TitleType     string
	PosterURL     *string
}

// EntitiesService defines the interface for title resolution
// This will be implemented by the entities module
type EntitiesService interface {
	GetTitleByID(ctx context.Context, titleID uuid.UUID) (*TitleInfo, error)
}

// Service defines the watch history service interface
type Service interface {
	// LogWatch creates or updates a watch history entry
	LogWatch(ctx context.Context, userID uuid.UUID, body LogWatchBody) (*WatchEntry, error)

	// GetHistory returns paginated watch history
	GetHistory(ctx context.Context, userID uuid.UUID, filters HistoryFilters) ([]WatchEntry, error)

	// GetTitleStatus returns watch status for a specific title
	GetTitleStatus(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) (*WatchEntry, error)

	// UpdateProgress updates watch progress/status
	UpdateProgress(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, body UpdateProgressBody) (*WatchEntry, error)

	// UpdateRating sets user rating for a title
	UpdateRating(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, rating int) (*WatchEntry, error)

	// RemoveFromHistory deletes a watch entry
	RemoveFromHistory(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) error

	// ImportFromProvider imports watch history from external provider
	ImportFromProvider(ctx context.Context, userID uuid.UUID, provider string) (*ImportResult, error)
}

// watchHistoryService is the private implementation
type watchHistoryService struct {
	repo     postgres.Querier
	entities EntitiesService
	stream   stream.Producer
}

// NewService creates a new watch history service
func NewService(repo postgres.Querier, entities EntitiesService, stream stream.Producer) Service {
	return &watchHistoryService{
		repo:     repo,
		entities: entities,
		stream:   stream,
	}
}

// LogWatch creates or updates a watch history entry
func (s *watchHistoryService) LogWatch(ctx context.Context, userID uuid.UUID, body LogWatchBody) (*WatchEntry, error) {
	// Parse title ID
	titleID, err := uuid.Parse(body.TitleID)
	if err != nil {
		return nil, fmt.Errorf("invalid title ID: %w", err)
	}

	// Verify title exists and get info
	titleInfo, err := s.entities.GetTitleByID(ctx, titleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTitleNotFound
		}
		return nil, fmt.Errorf("get title info: %w", err)
	}

	// Validate progress against total episodes
	if body.Progress != nil && body.TotalEpisodes != nil {
		if *body.Progress > *body.TotalEpisodes {
			return nil, ErrInvalidProgress
		}
	}

	// Determine status if not provided
	status := "watching"
	if body.Status != "" {
		status = body.Status
	}

	// Prepare parameters
	progress := int32(0)
	if body.Progress != nil {
		progress = int32(*body.Progress)
	}

	var totalEpisodes pgtype.Int4
	if body.TotalEpisodes != nil {
		totalEpisodes = pgtype.Int4{Int32: int32(*body.TotalEpisodes), Valid: true}
	}

	var rating pgtype.Int4
	if body.Rating != nil {
		rating = pgtype.Int4{Int32: int32(*body.Rating), Valid: true}
	}

	now := time.Now()

	// Upsert watch entry
	entry, err := s.repo.UpsertWatchEntry(ctx, postgres.UpsertWatchEntryParams{
		UserID:          pgUUID(userID),
		UnifiedTitleID:  pgUUID(titleID),
		Source:          "manual_ui",
		ProviderEntryID: pgtype.Text{Valid: false},
		Status:          status,
		Progress:        progress,
		TotalEpisodes:   totalEpisodes,
		Rating:          rating,
		StartedAt:       pgTimestamptz(now),
		CompletedAt:     pgtype.Timestamptz{Valid: false},
		LastWatchedAt:   pgTimestamptz(now),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to upsert watch entry", "error", err)
		return nil, fmt.Errorf("upsert watch entry: %w", err)
	}

	return toWatchEntry(entry, titleInfo), nil
}

// GetHistory returns paginated watch history
func (s *watchHistoryService) GetHistory(ctx context.Context, userID uuid.UUID, filters HistoryFilters) ([]WatchEntry, error) {
	var entries []postgres.WatchHistory
	var err error

	if filters.Status != nil {
		// Filter by status
		entries, err = s.repo.ListWatchHistoryByStatus(ctx, postgres.ListWatchHistoryByStatusParams{
			UserID: pgUUID(userID),
			Status: *filters.Status,
			Limit:  filters.Limit,
			Offset: filters.Offset,
		})
	} else {
		// Get all
		entries, err = s.repo.ListWatchHistory(ctx, postgres.ListWatchHistoryParams{
			UserID: pgUUID(userID),
			Limit:  filters.Limit,
			Offset: filters.Offset,
		})
	}

	if err != nil {
		slog.ErrorContext(ctx, "Failed to list watch history", "error", err)
		return nil, fmt.Errorf("list watch history: %w", err)
	}

	// Enrich with title information
	result := make([]WatchEntry, 0, len(entries))
	for _, entry := range entries {
		titleID := uuidFromPgtype(entry.UnifiedTitleID)
		titleInfo, err := s.entities.GetTitleByID(ctx, titleID)
		if err != nil {
			slog.WarnContext(ctx, "Failed to get title info", "title_id", titleID, "error", err)
			// Skip entries with missing titles or use placeholder
			continue
		}

		result = append(result, *toWatchEntry(entry, titleInfo))
	}

	return result, nil
}

// GetTitleStatus returns watch status for a specific title
func (s *watchHistoryService) GetTitleStatus(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) (*WatchEntry, error) {
	entry, err := s.repo.GetWatchEntry(ctx, postgres.GetWatchEntryParams{
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEntryNotFound
		}
		slog.ErrorContext(ctx, "Failed to get watch entry", "error", err)
		return nil, fmt.Errorf("get watch entry: %w", err)
	}

	// Get title info
	titleInfo, err := s.entities.GetTitleByID(ctx, titleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTitleNotFound
		}
		return nil, fmt.Errorf("get title info: %w", err)
	}

	return toWatchEntry(entry, titleInfo), nil
}

// UpdateProgress updates watch progress/status
func (s *watchHistoryService) UpdateProgress(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, body UpdateProgressBody) (*WatchEntry, error) {
	// Get existing entry to validate
	existing, err := s.repo.GetWatchEntry(ctx, postgres.GetWatchEntryParams{
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEntryNotFound
		}
		return nil, fmt.Errorf("get watch entry: %w", err)
	}

	// Validate progress
	if existing.TotalEpisodes.Valid && int32(body.Progress) > existing.TotalEpisodes.Int32 {
		return nil, ErrInvalidProgress
	}

	// Determine status
	status := existing.Status
	if body.Status != nil {
		status = *body.Status
	}

	// Update
	updated, err := s.repo.UpdateWatchProgress(ctx, postgres.UpdateWatchProgressParams{
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
		Progress:       int32(body.Progress),
		Status:         status,
		LastWatchedAt:  pgTimestamptz(time.Now()),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to update progress", "error", err)
		return nil, fmt.Errorf("update progress: %w", err)
	}

	// Get title info
	titleInfo, err := s.entities.GetTitleByID(ctx, titleID)
	if err != nil {
		return nil, fmt.Errorf("get title info: %w", err)
	}

	return toWatchEntry(updated, titleInfo), nil
}

// UpdateRating sets user rating for a title
func (s *watchHistoryService) UpdateRating(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, rating int) (*WatchEntry, error) {
	// Validate rating
	if rating < 0 || rating > 100 {
		return nil, fmt.Errorf("rating must be between 0 and 100")
	}

	updated, err := s.repo.UpdateWatchRating(ctx, postgres.UpdateWatchRatingParams{
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
		Rating:         pgtype.Int4{Int32: int32(rating), Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEntryNotFound
		}
		slog.ErrorContext(ctx, "Failed to update rating", "error", err)
		return nil, fmt.Errorf("update rating: %w", err)
	}

	// Get title info
	titleInfo, err := s.entities.GetTitleByID(ctx, titleID)
	if err != nil {
		return nil, fmt.Errorf("get title info: %w", err)
	}

	return toWatchEntry(updated, titleInfo), nil
}

// RemoveFromHistory deletes a watch entry
func (s *watchHistoryService) RemoveFromHistory(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) error {
	err := s.repo.DeleteWatchEntry(ctx, postgres.DeleteWatchEntryParams{
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to delete watch entry", "error", err)
		return fmt.Errorf("delete watch entry: %w", err)
	}

	return nil
}

// ImportFromProvider imports watch history from external provider
func (s *watchHistoryService) ImportFromProvider(ctx context.Context, userID uuid.UUID, provider string) (*ImportResult, error) {
	// Verify provider is linked
	_, err := s.repo.GetProviderToken(ctx, postgres.GetProviderTokenParams{
		UserID:   pgUUID(userID),
		Provider: provider,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrProviderNotLinked
		}
		slog.ErrorContext(ctx, "Failed to get provider token", "error", err)
		return nil, fmt.Errorf("get provider token: %w", err)
	}

	// Enqueue async import job (can be long-running)
	err = s.stream.Enqueue(ctx, stream.Job{
		Type: stream.JobTypeProviderImport,
		Data: map[string]any{
			"user_id":  userID.String(),
			"provider": provider,
		},
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to enqueue import job", "error", err)
		return nil, fmt.Errorf("enqueue import job: %w", err)
	}

	// Return immediately - import runs in background
	return &ImportResult{
		Provider: provider,
		// Actual counts populated via webhook/polling
	}, nil
}

// Helper functions

func toWatchEntry(entry postgres.WatchHistory, titleInfo *TitleInfo) *WatchEntry {
	var totalEpisodes *int
	if entry.TotalEpisodes.Valid {
		val := int(entry.TotalEpisodes.Int32)
		totalEpisodes = &val
	}

	var rating *int
	if entry.Rating.Valid {
		val := int(entry.Rating.Int32)
		rating = &val
	}

	var lastWatchedAt *string
	if entry.LastWatchedAt.Valid {
		val := entry.LastWatchedAt.Time.Format(time.RFC3339)
		lastWatchedAt = &val
	}

	return &WatchEntry{
		ID:            uuidFromPgtype(entry.ID).String(),
		TitleID:       titleInfo.ID.String(),
		TitleName:     titleInfo.CanonicalName,
		TitleType:     titleInfo.TitleType,
		PosterURL:     titleInfo.PosterURL,
		Status:        entry.Status,
		Progress:      int(entry.Progress),
		TotalEpisodes: totalEpisodes,
		Rating:        rating,
		Source:        entry.Source,
		LastWatchedAt: lastWatchedAt,
		CreatedAt:     entry.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:     entry.UpdatedAt.Time.Format(time.RFC3339),
	}
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}
