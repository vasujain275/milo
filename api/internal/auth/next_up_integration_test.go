//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNextUpPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 821, 822)
	for _, id := range []int64{821, 822} {
		if got := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[id]); got.Code != http.StatusOK {
			t.Fatalf("refresh account %d = %d %s", id, got.Code, got.Body.String())
		}
	}
	got := nextUpRequest(h, "/api/v1/next-up", tokens[821])
	var result nextUpResponse
	if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &result) != nil || result.State != "ready" || result.Series == nil || result.Series.ID != "82101" || result.Series.Poster == nil || *result.Series.Poster != "https://simkl.in/posters/01/FixturePoster_m.jpg" || result.Episode == nil || result.Episode.Number != 1 || result.Episode.Season == nil || *result.Episode.Season != 1 || result.Episode.Numbering != "season" {
		t.Fatalf("decoded provider next episode = %d %s (%#v)", got.Code, got.Body.String(), result)
	}
	selected := nextUpRequest(h, "/api/v1/next-up?type=show&id=82101", tokens[821])
	if selected.Code != http.StatusOK || !strings.Contains(selected.Body.String(), `"id":"82101"`) {
		t.Fatalf("selected series next up = %d %s", selected.Code, selected.Body.String())
	}
	if invalid := nextUpRequest(h, "/api/v1/next-up?type=show", tokens[821]); invalid.Code != http.StatusBadRequest {
		t.Fatalf("partial selection = %d %s", invalid.Code, invalid.Body.String())
	}
	if missing := nextUpRequest(h, "/api/v1/next-up?type=show&id=99999", tokens[821]); missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "series_not_found") {
		t.Fatalf("missing scoped selection = %d %s", missing.Code, missing.Body.String())
	}
	if other := nextUpRequest(h, "/api/v1/next-up", tokens[822]); other.Code != http.StatusOK || !strings.Contains(other.Body.String(), `"id":"82201"`) || strings.Contains(other.Body.String(), `"id":"82101"`) {
		t.Fatalf("next up crossed account scope = %d %s", other.Code, other.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,last_watched_at,next_watch_marker,next_watch_state,next_watch_season,next_watch_number,next_watch_numbering) VALUES(821,'show',82103,'Later Show','watching','2026-01-02T00:00:00Z','S01E02','ready',1,2,'season'),(821,'show',82104,'Tie Show','watching','2026-01-02T00:00:00Z','S01E03','ready',1,3,'season'),(821,'show',82105,'Missing Timestamp','watching',NULL,'S01E04','ready',1,4,'season')`); err != nil {
		t.Fatal(err)
	}
	ranked := nextUpRequest(h, "/api/v1/next-up", tokens[821])
	if ranked.Code != http.StatusOK || !strings.Contains(ranked.Body.String(), `"id":"82103"`) {
		t.Fatalf("latest timestamp/numeric tie-break ranking = %d %s", ranked.Code, ranked.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,last_watched_at,next_watch_marker,next_watch_state) VALUES(821,'anime',82102,'Fixture Anime','watching',now()+interval '1 day','S01E05','unsupported')`); err != nil {
		t.Fatal(err)
	}
	unsupported := nextUpRequest(h, "/api/v1/next-up", tokens[821])
	if unsupported.Code != http.StatusOK || !strings.Contains(unsupported.Body.String(), `"state":"ready"`) || !strings.Contains(unsupported.Body.String(), `"id":"82103"`) {
		t.Fatalf("unsupported newer candidate hid the best eligible show = %d %s", unsupported.Code, unsupported.Body.String())
	}
	selectedAnime := nextUpRequest(h, "/api/v1/next-up?type=anime&id=82102", tokens[821])
	if selectedAnime.Code != http.StatusOK || !strings.Contains(selectedAnime.Body.String(), `"state":"unsupported"`) || strings.Contains(selectedAnime.Body.String(), `"episode":{`) {
		t.Fatalf("selected unverified anime = %d %s", selectedAnime.Code, selectedAnime.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_library_items WHERE simkl_user_id=821 AND media_type='show'`); err != nil {
		t.Fatal(err)
	}
	if noSupported := nextUpRequest(h, "/api/v1/next-up", tokens[821]); noSupported.Code != http.StatusOK || !strings.Contains(noSupported.Body.String(), `"state":"unsupported"`) || !strings.Contains(noSupported.Body.String(), `"type":"anime"`) {
		t.Fatalf("unsupported candidate fallback = %d %s", noSupported.Code, noSupported.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET next_watch_marker='E5',next_watch_state='ready',next_watch_number=5,next_watch_numbering='absolute',next_watch_season=NULL WHERE simkl_user_id=821 AND media_type='anime' AND simkl_item_id=82102`); err != nil {
		t.Fatal(err)
	}
	absolute := nextUpRequest(h, "/api/v1/next-up?type=anime&id=82102", tokens[821])
	if absolute.Code != http.StatusOK || !strings.Contains(absolute.Body.String(), `"numbering":"absolute"`) || !strings.Contains(absolute.Body.String(), `"season":null`) || !strings.Contains(absolute.Body.String(), `"number":5`) {
		t.Fatalf("verified absolute anime coordinate = %d %s", absolute.Code, absolute.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET next_watch_numbering='season',next_watch_season=1 WHERE simkl_user_id=821 AND media_type='anime' AND simkl_item_id=82102`); err != nil {
		t.Fatal(err)
	}
	invalidAnimeShape := nextUpRequest(h, "/api/v1/next-up?type=anime&id=82102", tokens[821])
	if invalidAnimeShape.Code != http.StatusOK || !strings.Contains(invalidAnimeShape.Body.String(), `"state":"unsupported"`) || strings.Contains(invalidAnimeShape.Body.String(), `"episode":{`) {
		t.Fatalf("anime season numbering was not rejected by serializer = %d %s", invalidAnimeShape.Code, invalidAnimeShape.Body.String())
	}
}

func nextUpRequest(h *Handler, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.NextUp(w, r)
	return w
}

func TestDecodeNextWatchInfoFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name     string
		media    string
		row      string
		want     string
		wantDate string
	}{
		{name: "verified show", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S02E04","next_to_watch_info":{"title":"Ep","season":2,"episode":4,"date":"2026-01-05"}}`, want: "ready", wantDate: "2026-01-05"},
		{name: "show offset air date retains provider calendar date", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S01E02","next_to_watch_info":{"title":"Ep","season":1,"episode":2,"date":"2008-01-27T00:00:00-05:00"}}`, want: "ready", wantDate: "2008-01-27"},
		{name: "coordinate mismatch", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S02E04","next_to_watch_info":{"title":"Ep","season":2,"episode":5,"date":"2026-01-05"}}`, want: "unsupported"},
		{name: "malformed show air date", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S02E04","next_to_watch_info":{"title":"Ep","season":2,"episode":4,"date":"2026-01-05Tbad"}}`, want: "unsupported"},
		{name: "marker-only fallback", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S02E04"}`, want: "ready"},
		{name: "trailing marker", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":"S02E04junk","next_to_watch_info":{"title":"Ep","season":2,"episode":4}}`, want: "unsupported"},
		{name: "verified absolute anime", media: "anime", row: `{"show":{"title":"Anime","ids":{"simkl":1}},"status":"watching","next_to_watch":"E5","next_to_watch_info":{"title":"Ep","episode":5,"date":"2026-01-05"}}`, want: "ready", wantDate: "2026-01-05"},
		{name: "anime offset air date retains provider calendar date", media: "anime", row: `{"show":{"title":"Anime","ids":{"simkl":1}},"status":"watching","next_to_watch":"E5","next_to_watch_info":{"title":"Ep","episode":5,"date":"2026-01-05T00:30:00+09:00"}}`, want: "ready", wantDate: "2026-01-05"},
		{name: "anime coordinate mismatch", media: "anime", row: `{"show":{"title":"Anime","ids":{"simkl":1}},"status":"watching","next_to_watch":"E5","next_to_watch_info":{"title":"Ep","episode":6}}`, want: "unsupported"},
		{name: "anime season marker unsupported", media: "anime", row: `{"show":{"title":"Anime","ids":{"simkl":1}},"status":"watching","next_to_watch":"S01E05","next_to_watch_info":{"title":"Ep","episode":5}}`, want: "unsupported"},
		{name: "provider no next", media: "shows", row: `{"show":{"title":"Show","ids":{"simkl":1}},"status":"watching","next_to_watch":null}`, want: "no_eligible_episode"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := decodeLibraryItem([]byte(test.row), test.media)
			if err != nil || got.NextWatchState != test.want {
				t.Fatalf("decode state=%q err=%v, want %q", got.NextWatchState, err, test.want)
			}
			if test.wantDate == "" {
				if got.NextWatchAirDate != nil {
					t.Fatalf("air date=%q, want nil", *got.NextWatchAirDate)
				}
			} else if got.NextWatchAirDate == nil || *got.NextWatchAirDate != test.wantDate {
				t.Fatalf("air date=%v, want %q", got.NextWatchAirDate, test.wantDate)
			}
		})
	}
}
