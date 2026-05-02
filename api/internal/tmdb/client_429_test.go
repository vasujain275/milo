package tmdb

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestClientGetMovieByIDRetriesOn429(t *testing.T) {
	var calls int
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/3/movie/42" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		_, _ = w.Write([]byte(`{"id":42,"title":"The Answer","overview":"Everything","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg","release_date":"2024-01-01","genres":[{"id":1,"name":"Drama"}],"runtime":123,"status":"Released","vote_average":8.4,"popularity":99.1}`))
	})

	start := time.Now()
	movie, err := client.GetMovieByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetMovieByID returned error: %v", err)
	}
	if movie.ID != 42 || movie.Title != "The Answer" {
		t.Fatalf("movie = %+v", movie)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("expected retry delay, got %s", elapsed)
	}
}
