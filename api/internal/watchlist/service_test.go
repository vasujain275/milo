package watchlist

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/entities"
)

type fakeStore struct {
	userID      pgtype.UUID
	titleID     pgtype.UUID
	entries     []postgres.Watchlist
	listErr     error
	deleteErr   error
	deleteCalls int
}

func (f *fakeStore) ListWatchlist(_ context.Context, userID pgtype.UUID) ([]postgres.Watchlist, error) {
	f.userID = userID
	return append([]postgres.Watchlist(nil), f.entries...), f.listErr
}

func (f *fakeStore) DeleteWatchlistEntry(_ context.Context, arg postgres.DeleteWatchlistEntryParams) error {
	f.deleteCalls++
	f.userID = arg.UserID
	f.titleID = arg.UnifiedTitleID
	return f.deleteErr
}

type fakeTitleLookup struct {
	id    uuid.UUID
	title *entities.UnifiedTitle
	err   error
}

func (f *fakeTitleLookup) GetTitleByID(_ context.Context, id uuid.UUID) (*entities.UnifiedTitle, error) {
	f.id = id
	return f.title, f.err
}

func TestGetWatchlist(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	notes := "watch later"
	store := &fakeStore{entries: []postgres.Watchlist{{
		ID:             pgUUID(uuid.New()),
		UserID:         pgUUID(userID),
		UnifiedTitleID: pgUUID(titleID),
		Priority:       7,
		Notes:          pgtype.Text{String: notes, Valid: true},
		Source:         "recommendation",
		AddedAt:        pgtype.Timestamptz{Time: now, Valid: true},
		CreatedAt:      pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:      pgtype.Timestamptz{Time: now, Valid: true},
	}}}
	titles := &fakeTitleLookup{title: &entities.UnifiedTitle{ID: titleID.String(), CanonicalName: "Inception", TitleType: entities.TitleTypeMovie, PosterURL: ptr("https://example.com/poster.jpg")}}

	svc := NewService(store, titles)
	items, err := svc.GetWatchlist(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetWatchlist() error = %v", err)
	}
	if store.userID.Bytes != userID {
		t.Fatalf("userID = %s, want %s", uuid.UUID(store.userID.Bytes), userID)
	}
	if titles.id != titleID {
		t.Fatalf("title lookup id = %s, want %s", titles.id, titleID)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	got := items[0]
	if got.ID == "" || got.UnifiedTitleID != titleID.String() || got.TitleName != "Inception" || got.TitleType != entities.TitleTypeMovie {
		t.Fatalf("item = %+v", got)
	}
	if got.PosterURL == nil || *got.PosterURL != "https://example.com/poster.jpg" {
		t.Fatalf("poster_url = %#v", got.PosterURL)
	}
	if got.Notes == nil || *got.Notes != notes || got.Priority != 7 || got.Source != "recommendation" {
		t.Fatalf("item fields = %+v", got)
	}
	if got.AddedAt != now.Format(time.RFC3339) || got.CreatedAt != now.Format(time.RFC3339) || got.UpdatedAt != now.Format(time.RFC3339) {
		t.Fatalf("timestamps = %+v", got)
	}
}

func TestGetWatchlistSkipsMissingTitles(t *testing.T) {
	store := &fakeStore{entries: []postgres.Watchlist{{UnifiedTitleID: pgUUID(uuid.New())}}}
	svc := NewService(store, &fakeTitleLookup{err: entities.ErrTitleNotFound})
	items, err := svc.GetWatchlist(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("GetWatchlist() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("len(items) = %d, want 0", len(items))
	}
}

func TestGetWatchlistPropagatesErrors(t *testing.T) {
	wantErr := errors.New("boom")
	svc := NewService(&fakeStore{listErr: wantErr}, &fakeTitleLookup{})
	if _, err := svc.GetWatchlist(context.Background(), uuid.New()); !errors.Is(err, wantErr) {
		t.Fatalf("GetWatchlist() error = %v, want %v", err, wantErr)
	}
}

func TestGetWatchlistRequiresDependencies(t *testing.T) {
	if _, err := NewService(nil, &fakeTitleLookup{}).GetWatchlist(context.Background(), uuid.New()); err == nil {
		t.Fatal("GetWatchlist() error = nil, want missing store error")
	}
	if _, err := NewService(&fakeStore{}, nil).GetWatchlist(context.Background(), uuid.New()); err == nil {
		t.Fatal("GetWatchlist() error = nil, want missing title lookup error")
	}
}

func TestGetWatchlistSkipsNilTitles(t *testing.T) {
	store := &fakeStore{entries: []postgres.Watchlist{{UnifiedTitleID: pgUUID(uuid.New())}}}
	svc := NewService(store, &fakeTitleLookup{})
	items, err := svc.GetWatchlist(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("GetWatchlist() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("len(items) = %d, want 0", len(items))
	}
}

func TestRemoveFromWatchlist(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	store := &fakeStore{}
	svc := NewService(store, &fakeTitleLookup{})
	if err := svc.RemoveFromWatchlist(context.Background(), userID, titleID); err != nil {
		t.Fatalf("RemoveFromWatchlist() error = %v", err)
	}
	if store.deleteCalls != 1 {
		t.Fatalf("deleteCalls = %d, want 1", store.deleteCalls)
	}
	if uuid.UUID(store.userID.Bytes) != userID || uuid.UUID(store.titleID.Bytes) != titleID {
		t.Fatalf("delete args = user %s title %s", uuid.UUID(store.userID.Bytes), uuid.UUID(store.titleID.Bytes))
	}
}

func TestRemoveFromWatchlistPropagatesErrors(t *testing.T) {
	wantErr := errors.New("boom")
	svc := NewService(&fakeStore{deleteErr: wantErr}, &fakeTitleLookup{})
	if err := svc.RemoveFromWatchlist(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, wantErr) {
		t.Fatalf("RemoveFromWatchlist() error = %v, want %v", err, wantErr)
	}
}

func TestRemoveFromWatchlistRequiresStore(t *testing.T) {
	if err := NewService(nil, &fakeTitleLookup{}).RemoveFromWatchlist(context.Background(), uuid.New(), uuid.New()); err == nil {
		t.Fatal("RemoveFromWatchlist() error = nil, want missing store error")
	}
}

func ptr(s string) *string { return &s }
