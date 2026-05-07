package watchlist

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
)

type fakeService struct {
	items      []Entry
	itemsErr   error
	removeErr  error
	userID     uuid.UUID
	titleID    uuid.UUID
	getCalls   int
	removeCalls int
}

func (f *fakeService) GetWatchlist(_ context.Context, userID uuid.UUID) ([]Entry, error) {
	f.getCalls++
	f.userID = userID
	return append([]Entry(nil), f.items...), f.itemsErr
}

func (f *fakeService) RemoveFromWatchlist(_ context.Context, userID uuid.UUID, titleID uuid.UUID) error {
	f.removeCalls++
	f.userID = userID
	f.titleID = titleID
	return f.removeErr
}

func TestHandlerWatchlistEndpoints(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	service := &fakeService{items: []Entry{{ID: "entry-1", UnifiedTitleID: titleID.String(), TitleName: "Inception", TitleType: "movie", Priority: 9, Source: "recommendation", AddedAt: "2026-01-02T03:04:05Z", CreatedAt: "2026-01-02T03:04:05Z", UpdatedAt: "2026-01-02T03:04:05Z"}}}
	handler := NewHandler(service)
	ctx := auth.WithUserID(context.Background(), userID)

	t.Run("get watchlist", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/watchlist", nil).WithContext(ctx)
		w := httptest.NewRecorder()

		handler.GetWatchlist(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if service.getCalls != 1 || service.userID != userID {
			t.Fatalf("service call = %+v, want user %s", service, userID)
		}
		var resp struct {
			Success bool   `json:"success"`
			Data    []Entry `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !resp.Success || len(resp.Data) != 1 || resp.Data[0].UnifiedTitleID != titleID.String() {
			t.Fatalf("response = %+v", resp)
		}
	})

	t.Run("remove watchlist item", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/watchlist/"+titleID.String(), nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("titleId", titleID.String())
		req = req.WithContext(context.WithValue(ctx, chi.RouteCtxKey, rctx))
		w := httptest.NewRecorder()

		handler.RemoveWatchlistItem(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if service.removeCalls != 1 || service.userID != userID || service.titleID != titleID {
			t.Fatalf("service call = %+v, want user %s title %s", service, userID, titleID)
		}
		if body := w.Body.String(); body != "{\"success\":true,\"data\":{\"deleted\":true}}\n" {
			t.Fatalf("response body = %q", body)
		}
	})
}

func TestHandlerRequiresAuthAndValidTitleID(t *testing.T) {
	handler := NewHandler(&fakeService{})

	t.Run("get requires auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/watchlist", nil)
		w := httptest.NewRecorder()

		handler.GetWatchlist(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
		}
	})

	t.Run("remove requires auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/watchlist/"+uuid.NewString(), nil)
		req.SetPathValue("titleId", uuid.NewString())
		w := httptest.NewRecorder()

		handler.RemoveWatchlistItem(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
		}
	})

	t.Run("remove validates title id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/watchlist/not-a-uuid", nil)
		req.SetPathValue("titleId", "not-a-uuid")
		req = req.WithContext(auth.WithUserID(context.Background(), uuid.New()))
		w := httptest.NewRecorder()

		handler.RemoveWatchlistItem(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
	})
}
