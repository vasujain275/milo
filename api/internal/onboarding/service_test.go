package onboarding

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/tmdb"
)

type posterFeedTMDBClient struct {
	moviesByGenre map[int][]tmdb.Movie
	showsByGenre  map[int][]tmdb.TVShow
}

func (f *posterFeedTMDBClient) GetPopularMoviesByGenre(_ context.Context, genreID int) ([]tmdb.Movie, error) {
	return append([]tmdb.Movie(nil), f.moviesByGenre[genreID]...), nil
}

func (f *posterFeedTMDBClient) GetPopularTVShowsByGenre(_ context.Context, genreID int) ([]tmdb.TVShow, error) {
	return append([]tmdb.TVShow(nil), f.showsByGenre[genreID]...), nil
}

func (f *posterFeedTMDBClient) GetPopularAnime(context.Context) ([]tmdb.TVShow, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetMovieByID(context.Context, int) (*tmdb.MovieDetails, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetTVShowByID(context.Context, int) (*tmdb.TVShowDetails, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) Search(context.Context, tmdb.SearchRequest) (*tmdb.SearchResponse, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetTitle(context.Context, tmdb.TitleRequest) (*tmdb.TitleDetails, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetPerson(context.Context, tmdb.PersonRequest) (*tmdb.PersonDetails, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) FindExternalID(context.Context, tmdb.ExternalIDRequest) (*tmdb.FindResults, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetWatchProviders(context.Context, tmdb.WatchProviderRequest) (*tmdb.WatchProviderResults, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetRelatedTitles(context.Context, tmdb.RelatedRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) DiscoverTitles(context.Context, tmdb.DiscoverRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *posterFeedTMDBClient) GetReferenceData(context.Context, tmdb.ReferenceRequest) (*tmdb.ReferenceData, error) {
	return nil, nil
}

type posterFeedAniListClient struct {
	trending *anilist.Page
	popular  *anilist.Page
	seasonal *anilist.Page
}

type providerConcurrencyTracker struct {
	mu        sync.Mutex
	active    int
	maxActive int
	started   chan struct{}
	release   chan struct{}
}

func newProviderConcurrencyTracker(expected int) *providerConcurrencyTracker {
	return &providerConcurrencyTracker{
		started: make(chan struct{}, expected),
		release: make(chan struct{}),
	}
}

func (t *providerConcurrencyTracker) call() {
	t.mu.Lock()
	t.active++
	if t.active > t.maxActive {
		t.maxActive = t.active
	}
	t.mu.Unlock()

	t.started <- struct{}{}
	runtime.Gosched()
	<-t.release

	t.mu.Lock()
	t.active--
	t.mu.Unlock()
}

func (t *providerConcurrencyTracker) max() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.maxActive
}

type boundedTMDBClient struct {
	tracker *providerConcurrencyTracker
}

func (f *boundedTMDBClient) GetPopularMoviesByGenre(context.Context, int) ([]tmdb.Movie, error) {
	f.tracker.call()
	return nil, nil
}

func (f *boundedTMDBClient) GetPopularTVShowsByGenre(context.Context, int) ([]tmdb.TVShow, error) {
	f.tracker.call()
	return nil, nil
}

func (f *boundedTMDBClient) GetPopularAnime(context.Context) ([]tmdb.TVShow, error) { return nil, nil }
func (f *boundedTMDBClient) GetMovieByID(context.Context, int) (*tmdb.MovieDetails, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetTVShowByID(context.Context, int) (*tmdb.TVShowDetails, error) {
	return nil, nil
}
func (f *boundedTMDBClient) Search(context.Context, tmdb.SearchRequest) (*tmdb.SearchResponse, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetTitle(context.Context, tmdb.TitleRequest) (*tmdb.TitleDetails, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetPerson(context.Context, tmdb.PersonRequest) (*tmdb.PersonDetails, error) {
	return nil, nil
}
func (f *boundedTMDBClient) FindExternalID(context.Context, tmdb.ExternalIDRequest) (*tmdb.FindResults, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetWatchProviders(context.Context, tmdb.WatchProviderRequest) (*tmdb.WatchProviderResults, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetRelatedTitles(context.Context, tmdb.RelatedRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *boundedTMDBClient) DiscoverTitles(context.Context, tmdb.DiscoverRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *boundedTMDBClient) GetReferenceData(context.Context, tmdb.ReferenceRequest) (*tmdb.ReferenceData, error) {
	return nil, nil
}

type boundedAniListClient struct {
	tracker *providerConcurrencyTracker
}

func (f *boundedAniListClient) GetAnimeByID(context.Context, int) (*anilist.Media, error) {
	return nil, nil
}
func (f *boundedAniListClient) SearchAnime(context.Context, string, int, int) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetPopularAnime(context.Context, int, int) (*anilist.Page, error) {
	f.tracker.call()
	return &anilist.Page{}, nil
}
func (f *boundedAniListClient) GetSeasonalAnime(context.Context, int, string, int, int) (*anilist.Page, error) {
	f.tracker.call()
	return &anilist.Page{}, nil
}
func (f *boundedAniListClient) GetTrendingAnime(context.Context, int, int) (*anilist.Page, error) {
	f.tracker.call()
	return &anilist.Page{}, nil
}
func (f *boundedAniListClient) SearchMedia(context.Context, anilist.MediaSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetMedia(context.Context, anilist.MediaRequest) (*anilist.Media, error) {
	return nil, nil
}
func (f *boundedAniListClient) BrowseMedia(context.Context, anilist.BrowseRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) SearchCharacters(context.Context, anilist.CharacterSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetCharacter(context.Context, anilist.CharacterRequest) (*anilist.Character, error) {
	return nil, nil
}
func (f *boundedAniListClient) SearchStaff(context.Context, anilist.StaffSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetStaff(context.Context, anilist.StaffRequest) (*anilist.Staff, error) {
	return nil, nil
}
func (f *boundedAniListClient) SearchStudios(context.Context, anilist.StudioSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetStudio(context.Context, anilist.StudioRequest) (*anilist.Studio, error) {
	return nil, nil
}
func (f *boundedAniListClient) GetPublicUserList(context.Context, anilist.PublicUserListRequest) (*anilist.Page, error) {
	return nil, nil
}

func (f *posterFeedAniListClient) GetAnimeByID(context.Context, int) (*anilist.Media, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) SearchAnime(context.Context, string, int, int) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetPopularAnime(context.Context, int, int) (*anilist.Page, error) {
	return f.popular, nil
}
func (f *posterFeedAniListClient) GetSeasonalAnime(context.Context, int, string, int, int) (*anilist.Page, error) {
	return f.seasonal, nil
}
func (f *posterFeedAniListClient) GetTrendingAnime(context.Context, int, int) (*anilist.Page, error) {
	return f.trending, nil
}
func (f *posterFeedAniListClient) SearchMedia(context.Context, anilist.MediaSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetMedia(context.Context, anilist.MediaRequest) (*anilist.Media, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) BrowseMedia(context.Context, anilist.BrowseRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) SearchCharacters(context.Context, anilist.CharacterSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetCharacter(context.Context, anilist.CharacterRequest) (*anilist.Character, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) SearchStaff(context.Context, anilist.StaffSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetStaff(context.Context, anilist.StaffRequest) (*anilist.Staff, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) SearchStudios(context.Context, anilist.StudioSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetStudio(context.Context, anilist.StudioRequest) (*anilist.Studio, error) {
	return nil, nil
}
func (f *posterFeedAniListClient) GetPublicUserList(context.Context, anilist.PublicUserListRequest) (*anilist.Page, error) {
	return nil, nil
}

func TestGetPosterFeedMixedDedupesAndCapsLimit(t *testing.T) {
	service := &Service{
		tmdb: &posterFeedTMDBClient{
			moviesByGenre: map[int][]tmdb.Movie{
				28:  {{ID: 1, Title: "Movie One", PosterPath: "/movie-1.jpg"}},
				18:  {{ID: 2, Title: "Movie Two", PosterPath: "/movie-2.jpg"}},
				878: {{ID: 3, Title: "Movie Three", PosterPath: "/movie-3.jpg"}},
			},
			showsByGenre: map[int][]tmdb.TVShow{
				28:  {{ID: 10, Name: "Show One", PosterPath: "/show-1.jpg"}},
				18:  {{ID: 11, Name: "Show Two", PosterPath: "/show-2.jpg"}},
				878: {{ID: 12, Name: "Show Three", PosterPath: "/show-3.jpg"}},
			},
		},
		anilist: &posterFeedAniListClient{
			trending: &anilist.Page{Media: []anilist.Media{{ID: 100, Title: anilist.Title{English: "Anime One"}, CoverImage: anilist.CoverImage{ExtraLarge: "https://img/anime-1-xl.jpg"}}}},
			popular:  &anilist.Page{Media: []anilist.Media{{ID: 100, Title: anilist.Title{English: "Anime One"}, CoverImage: anilist.CoverImage{Large: "https://img/anime-1-lg.jpg"}}, {ID: 101, Title: anilist.Title{Romaji: "Anime Two"}, CoverImage: anilist.CoverImage{Large: "https://img/anime-2-lg.jpg"}}}},
			seasonal: &anilist.Page{Media: []anilist.Media{{ID: 102, Title: anilist.Title{Native: "Anime Three"}, CoverImage: anilist.CoverImage{ExtraLarge: "https://img/anime-3-xl.jpg"}}}},
		},
		logger: logging.New("test"),
	}

	items, err := service.GetPosterFeed(context.Background(), ContentIntentMixed, 5)
	if err != nil {
		t.Fatalf("GetPosterFeed returned error: %v", err)
	}
	if len(items) != 5 {
		t.Fatalf("len(items) = %d, want 5", len(items))
	}

	seen := map[string]struct{}{}
	hasMovie := false
	hasSeries := false
	hasAnime := false
	for _, item := range items {
		if _, ok := seen[item.ID]; ok {
			t.Fatalf("duplicate item returned: %s", item.ID)
		}
		seen[item.ID] = struct{}{}
		switch item.ContentType {
		case "movie":
			hasMovie = true
		case "series":
			hasSeries = true
		case "anime":
			hasAnime = true
		}
	}

	if !hasMovie || !hasSeries || !hasAnime {
		t.Fatalf("expected mixed feed to include movie, series, and anime; got %+v", items)
	}

	for _, item := range items {
		if item.Provider == "anilist" && item.ID == "anilist:100" && !strings.Contains(item.PosterURL, "xl") {
			t.Fatalf("expected extraLarge cover to be preferred, got %q", item.PosterURL)
		}
	}
}

func TestGetPosterFeedAnimeOnlyUsesAnimeSources(t *testing.T) {
	service := &Service{
		tmdb: &posterFeedTMDBClient{},
		anilist: &posterFeedAniListClient{
			trending: &anilist.Page{Media: []anilist.Media{{ID: 200, Title: anilist.Title{English: "Anime Only"}, CoverImage: anilist.CoverImage{Large: "https://img/anime-only.jpg"}}}},
			popular:  &anilist.Page{},
			seasonal: &anilist.Page{},
		},
		logger: logging.New("test"),
	}

	items, err := service.GetPosterFeed(context.Background(), ContentIntentAnimeOnly, 10)
	if err != nil {
		t.Fatalf("GetPosterFeed returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].ContentType != "anime" {
		t.Fatalf("content type = %q, want anime", items[0].ContentType)
	}
}

func TestGetMixedContentOptionsBoundsProviderConcurrency(t *testing.T) {
	tracker := newProviderConcurrencyTracker(16)
	service := &Service{
		tmdb:    &boundedTMDBClient{tracker: tracker},
		anilist: &boundedAniListClient{tracker: tracker},
		logger:  logging.New("test"),
	}

	done := make(chan struct{})
	var err error
	go func() {
		_, err = service.GetMixedContentOptions(context.Background(), "action", ContentIntentMixed, []string{"movies", "series", "anime"})
		close(done)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-tracker.started:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for provider calls to start")
		}
	}

	if got := tracker.max(); got != 2 {
		t.Fatalf("max concurrent provider calls = %d, want 2", got)
	}

	close(tracker.release)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for GetMixedContentOptions to finish")
	}
	if err != nil {
		t.Fatalf("GetMixedContentOptions returned error: %v", err)
	}
}

func TestGetPosterFeedBoundsProviderConcurrency(t *testing.T) {
	tracker := newProviderConcurrencyTracker(16)
	service := &Service{
		tmdb:    &boundedTMDBClient{tracker: tracker},
		anilist: &boundedAniListClient{tracker: tracker},
		logger:  logging.New("test"),
	}

	done := make(chan struct{})
	var err error
	go func() {
		_, err = service.GetPosterFeed(context.Background(), ContentIntentMixed, 5)
		close(done)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-tracker.started:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for provider calls to start")
		}
	}

	if got := tracker.max(); got != 2 {
		t.Fatalf("max concurrent provider calls = %d, want 2", got)
	}

	close(tracker.release)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for GetPosterFeed to finish")
	}
	if err != nil {
		t.Fatalf("GetPosterFeed returned error: %v", err)
	}
}
