package watchlist

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/entities"
)

// Store is the subset of postgres needed by the watchlist service.
type Store interface {
	ListWatchlist(ctx context.Context, userID pgtype.UUID) ([]postgres.Watchlist, error)
	DeleteWatchlistEntry(ctx context.Context, arg postgres.DeleteWatchlistEntryParams) error
}

// TitleLookup resolves title metadata for watchlist entries.
type TitleLookup interface {
	GetTitleByID(ctx context.Context, id uuid.UUID) (*entities.UnifiedTitle, error)
}

// Service exposes watchlist access.
type Service interface {
	GetWatchlist(ctx context.Context, userID uuid.UUID) ([]Entry, error)
	RemoveFromWatchlist(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) error
}

type service struct {
	repo   Store
	titles TitleLookup
}

// NewService creates a watchlist service.
func NewService(repo Store, titles TitleLookup) Service {
	return &service{repo: repo, titles: titles}
}

func (s *service) GetWatchlist(ctx context.Context, userID uuid.UUID) ([]Entry, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("watchlist store is not configured")
	}
	if s.titles == nil {
		return nil, fmt.Errorf("watchlist title lookup is not configured")
	}

	entries, err := s.repo.ListWatchlist(ctx, pgUUID(userID))
	if err != nil {
		return nil, fmt.Errorf("list watchlist: %w", err)
	}

	result := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		titleID := uuidFromPgtype(entry.UnifiedTitleID)
		title, err := s.titles.GetTitleByID(ctx, titleID)
		if err != nil {
			if errors.Is(err, entities.ErrTitleNotFound) || errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, fmt.Errorf("get title info: %w", err)
		}
		if title == nil {
			continue
		}

		result = append(result, mapEntry(entry, title))
	}

	return result, nil
}

func (s *service) RemoveFromWatchlist(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) error {
	if s.repo == nil {
		return fmt.Errorf("watchlist store is not configured")
	}

	if err := s.repo.DeleteWatchlistEntry(ctx, postgres.DeleteWatchlistEntryParams{UserID: pgUUID(userID), UnifiedTitleID: pgUUID(titleID)}); err != nil {
		return fmt.Errorf("delete watchlist entry: %w", err)
	}

	return nil
}

func mapEntry(entry postgres.Watchlist, title *entities.UnifiedTitle) Entry {
	var notes *string
	if entry.Notes.Valid {
		notes = &entry.Notes.String
	}

	return Entry{
		ID:             uuidFromPgtype(entry.ID).String(),
		UnifiedTitleID: uuidFromPgtype(entry.UnifiedTitleID).String(),
		TitleName:      title.CanonicalName,
		TitleType:      title.TitleType,
		PosterURL:      title.PosterURL,
		Priority:       entry.Priority,
		Notes:          notes,
		Source:         entry.Source,
		AddedAt:        entry.AddedAt.Time.Format(time.RFC3339),
		CreatedAt:      entry.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:      entry.UpdatedAt.Time.Format(time.RFC3339),
	}
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}
