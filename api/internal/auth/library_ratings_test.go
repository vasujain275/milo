package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDecodeLibraryUserRatingNullableAndPrivate(t *testing.T) {
	for _, test := range []struct {
		name        string
		field       string
		wantPresent bool
		wantRating  *int
		wantErr     bool
	}{
		{name: "integer", field: `"user_rating":7`, wantPresent: true, wantRating: libraryRatingIntPointer(7)},
		{name: "null", field: `"user_rating":null`, wantPresent: true},
		{name: "omitted", field: `"memo":{}`, wantPresent: false},
		{name: "out of range", field: `"user_rating":11`, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := []byte(`{"show":{"title":"Fixture","ids":{"simkl":1}},"status":"watching",` + test.field + `}`)
			item, err := decodeLibraryItem(row, "shows")
			if (err != nil) != test.wantErr {
				t.Fatalf("decode error = %v, wantErr %v", err, test.wantErr)
			}
			if err != nil {
				return
			}
			if item.ratingPresent != test.wantPresent || !sameIntPointer(item.UserRating, test.wantRating) {
				t.Fatalf("rating present=%v value=%v, want present=%v value=%v", item.ratingPresent, item.UserRating, test.wantPresent, test.wantRating)
			}
			encoded, err := json.Marshal(item)
			if err != nil || string(encoded) == "" || json.Valid(encoded) == false {
				t.Fatalf("marshal library item: %s, %v", encoded, err)
			}
			if json.Valid(encoded) && containsJSONKey(encoded, "user_rating") {
				t.Fatalf("internal rating leaked in library JSON: %s", encoded)
			}
		})
	}
}

func TestDecodeLibraryRatingTimestampIsPrivateAndOptional(t *testing.T) {
	row := []byte(`{"show":{"title":"Fixture","ids":{"simkl":1}},"status":"completed","user_rating":8,"user_rated_at":"2026-06-01T12:30:00.123Z","last_watched_at":"2026-06-01T12:00:00Z"}`)
	item, err := decodeLibraryItem(row, "shows")
	if err != nil || item.UserRatedAt == nil || !item.UserRatedAt.Equal(time.Date(2026, 6, 1, 12, 30, 0, 123000000, time.UTC)) || item.LastWatchedAt == nil {
		t.Fatalf("decode event timestamps = %#v, %v", item, err)
	}
	encoded, err := json.Marshal(item)
	if err != nil || containsJSONKey(encoded, "user_rated_at") || containsJSONKey(encoded, "last_watched_at") {
		t.Fatalf("private provider event timestamp leaked: %s (%v)", encoded, err)
	}
	legacy, err := decodeLibraryItem([]byte(`{"show":{"title":"Fixture","ids":{"simkl":2}},"status":"completed","user_rating":8}`), "shows")
	if err != nil || legacy.UserRatedAt != nil {
		t.Fatalf("legacy rating row with missing user_rated_at = %#v, %v", legacy, err)
	}
}

func TestRatingActivityChangedUsesGlobalCursorWindow(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	current := old.Add(2 * time.Hour)
	activities := libraryActivities{
		"movies":   json.RawMessage(`{"rated_at":"2026-01-01T01:00:00Z"}`),
		"tv_shows": json.RawMessage(`{"rated_at":"2026-01-01T02:00:00Z"}`),
		"anime":    json.RawMessage(`{}`),
	}
	changed, err := ratingActivityChanged(activities, old, current)
	if err != nil || !changed {
		t.Fatalf("rating activity change = %v, %v; want true", changed, err)
	}
	changed, err = ratingActivityChanged(activities, current, current.Add(time.Hour))
	if err != nil || changed {
		t.Fatalf("old rating activity change = %v, %v; want false", changed, err)
	}
	activities["anime"] = json.RawMessage(`{"rated_at":"invalid"}`)
	if _, err := ratingActivityChanged(activities, old, current); err == nil {
		t.Fatal("invalid rated_at was accepted")
	}
}

func TestFetchLibraryRatingsRejectsUnknownBucketsAndUsesGlobalCursor(t *testing.T) {
	for _, test := range []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "valid buckets", body: `{"movies":[],"shows":[],"anime":[]}`},
		{name: "unknown bucket", body: `{"movies":[],"shows":[],"anime":[],"books":[]}`, wantErr: true},
		{name: "missing bucket", body: `{"movies":[],"shows":[]}`, wantErr: true},
		{name: "wrong bucket shape", body: `{"movies":{},"shows":[],"anime":[]}`, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/sync/ratings" || r.URL.Query().Get("date_from") != "2026-01-01T00:00:00Z" {
					t.Errorf("ratings request = %s?%s", r.URL.Path, r.URL.RawQuery)
				}
				_, _ = fmt.Fprint(w, test.body)
			}))
			defer server.Close()
			h := &Handler{provider: provider{apiBase: server.URL, client: server.Client()}}
			cursor := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			items, _, err := h.fetchLibraryRatings(context.Background(), "fixture", cursor)
			if (err != nil) != test.wantErr {
				t.Fatalf("fetchLibraryRatings() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && len(items) != 0 {
				t.Fatalf("fetchLibraryRatings() returned %d items for empty buckets", len(items))
			}
		})
	}
}

func libraryRatingIntPointer(value int) *int { return &value }

func sameIntPointer(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func containsJSONKey(raw []byte, key string) bool {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	if _, exists := value[key]; exists {
		return true
	}
	for _, child := range value {
		if json.Valid(child) && containsJSONKey(child, key) {
			return true
		}
	}
	return false
}
