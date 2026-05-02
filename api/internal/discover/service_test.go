package discover

import (
	"context"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/metadata"
	"github.com/vasujain275/milo/internal/onboarding"
	"github.com/vasujain275/milo/internal/tmdb"
)

type fakeStore struct {
	operations        []string
	createActionArg   postgres.CreateDiscoverActionParams
	watchEntryArg     postgres.UpsertWatchEntryParams
	watchlistEntryArg postgres.UpsertWatchlistEntryParams
	blockedTitleArg   postgres.UpsertBlockedTitleParams
	createActionResp  postgres.DiscoverAction

	user          postgres.User
	memoryFacts   []postgres.MemoryFact
	watchHistory  []postgres.WatchHistory
	watchlist     []postgres.Watchlist
	blocked       []postgres.BlockedTitle
	hidden        []postgres.DiscoverAction
	recentActions []postgres.DiscoverAction
	titles        map[uuid.UUID]postgres.UnifiedTitle
	localTitles   []postgres.UnifiedTitle
}

func (f *fakeStore) CreateDiscoverAction(_ context.Context, arg postgres.CreateDiscoverActionParams) (postgres.DiscoverAction, error) {
	f.operations = append(f.operations, "create_discover_action")
	f.createActionArg = arg
	resp := f.createActionResp
	resp.UserID = arg.UserID
	resp.UnifiedTitleID = arg.UnifiedTitleID
	resp.ActionType = arg.ActionType
	resp.FeedID = arg.FeedID
	resp.SectionID = arg.SectionID
	resp.ExpiresAt = arg.ExpiresAt
	if !resp.ID.Valid {
		resp.ID = pgUUID(uuid.New())
	}
	if !resp.CreatedAt.Valid {
		resp.CreatedAt = pgTimestamptz(time.Now().UTC())
	}
	return resp, nil
}

func (f *fakeStore) ListMemoryFactsForUser(context.Context, pgtype.UUID) ([]postgres.MemoryFact, error) {
	return append([]postgres.MemoryFact(nil), f.memoryFacts...), nil
}

func (f *fakeStore) GetUnifiedTitleByID(_ context.Context, id pgtype.UUID) (postgres.UnifiedTitle, error) {
	return f.titles[uuidFromPgtype(id)], nil
}

func (f *fakeStore) GetUserByID(context.Context, pgtype.UUID) (postgres.User, error) {
	return f.user, nil
}

func (f *fakeStore) ListActiveHiddenDiscoverActions(context.Context, pgtype.UUID) ([]postgres.DiscoverAction, error) {
	return append([]postgres.DiscoverAction(nil), f.hidden...), nil
}

func (f *fakeStore) ListBlockedTitles(context.Context, pgtype.UUID) ([]postgres.BlockedTitle, error) {
	return append([]postgres.BlockedTitle(nil), f.blocked...), nil
}

func (f *fakeStore) ListRecentDiscoverActions(context.Context, postgres.ListRecentDiscoverActionsParams) ([]postgres.DiscoverAction, error) {
	return append([]postgres.DiscoverAction(nil), f.recentActions...), nil
}

func (f *fakeStore) ListRecentTitles(context.Context, postgres.ListRecentTitlesParams) ([]postgres.UnifiedTitle, error) {
	return append([]postgres.UnifiedTitle(nil), f.localTitles...), nil
}

func (f *fakeStore) ListWatchHistory(context.Context, postgres.ListWatchHistoryParams) ([]postgres.WatchHistory, error) {
	return append([]postgres.WatchHistory(nil), f.watchHistory...), nil
}

func (f *fakeStore) ListWatchlist(context.Context, pgtype.UUID) ([]postgres.Watchlist, error) {
	return append([]postgres.Watchlist(nil), f.watchlist...), nil
}

func (f *fakeStore) UpsertWatchEntry(_ context.Context, arg postgres.UpsertWatchEntryParams) (postgres.WatchHistory, error) {
	f.operations = append(f.operations, "upsert_watch_entry")
	f.watchEntryArg = arg
	return postgres.WatchHistory{}, nil
}

func (f *fakeStore) UpsertWatchlistEntry(_ context.Context, arg postgres.UpsertWatchlistEntryParams) (postgres.Watchlist, error) {
	f.operations = append(f.operations, "upsert_watchlist_entry")
	f.watchlistEntryArg = arg
	return postgres.Watchlist{}, nil
}

func (f *fakeStore) UpsertBlockedTitle(_ context.Context, arg postgres.UpsertBlockedTitleParams) (postgres.BlockedTitle, error) {
	f.operations = append(f.operations, "upsert_blocked_title")
	f.blockedTitleArg = arg
	return postgres.BlockedTitle{}, nil
}

type fakeTxRunner struct {
	store discoverStore
	calls int
}

func (f *fakeTxRunner) WithinTx(ctx context.Context, fn func(store discoverStore) error) error {
	f.calls++
	return fn(f.store)
}

type fakeEntitiesResolver struct {
	calls []string
}

func (f *fakeEntitiesResolver) GetOrCreateTitleByProviderID(_ context.Context, provider, providerID string, titleType *string) (*entities.UnifiedTitle, error) {
	value := provider + ":" + providerID + ":"
	if titleType != nil {
		value += *titleType
	}
	f.calls = append(f.calls, value)
	return &entities.UnifiedTitle{ID: uuid.NewString()}, nil
}

type fakeMetadataWarmer struct {
	calls []string
}

func (f *fakeMetadataWarmer) GetMetadata(_ context.Context, provider, providerID, titleType string) (*metadata.TitleMetadata, error) {
	f.calls = append(f.calls, provider+":"+providerID+":"+titleType)
	return &metadata.TitleMetadata{Provider: provider, ProviderID: providerID, TitleType: titleType}, nil
}

type blockingEntitiesResolver struct {
	mu        sync.Mutex
	active    int
	maxActive int
	release   <-chan struct{}
}

func (f *blockingEntitiesResolver) GetOrCreateTitleByProviderID(_ context.Context, provider, providerID string, titleType *string) (*entities.UnifiedTitle, error) {
	f.mu.Lock()
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	f.mu.Unlock()

	<-f.release

	f.mu.Lock()
	f.active--
	f.mu.Unlock()

	return &entities.UnifiedTitle{ID: uuid.NewString()}, nil
}

func (f *blockingEntitiesResolver) MaxActive() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxActive
}

type fakeAniListClient struct {
	trending *anilist.Page
	popular  *anilist.Page
	seasonal *anilist.Page
}

func (f *fakeAniListClient) GetAnimeByID(context.Context, int) (*anilist.Media, error) {
	return nil, nil
}
func (f *fakeAniListClient) SearchAnime(context.Context, string, int, int) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetPopularAnime(context.Context, int, int) (*anilist.Page, error) {
	return f.popular, nil
}
func (f *fakeAniListClient) GetSeasonalAnime(context.Context, int, string, int, int) (*anilist.Page, error) {
	return f.seasonal, nil
}
func (f *fakeAniListClient) GetTrendingAnime(context.Context, int, int) (*anilist.Page, error) {
	return f.trending, nil
}
func (f *fakeAniListClient) SearchMedia(context.Context, anilist.MediaSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetMedia(context.Context, anilist.MediaRequest) (*anilist.Media, error) {
	return nil, nil
}
func (f *fakeAniListClient) BrowseMedia(context.Context, anilist.BrowseRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) SearchCharacters(context.Context, anilist.CharacterSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetCharacter(context.Context, anilist.CharacterRequest) (*anilist.Character, error) {
	return nil, nil
}
func (f *fakeAniListClient) SearchStaff(context.Context, anilist.StaffSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetStaff(context.Context, anilist.StaffRequest) (*anilist.Staff, error) {
	return nil, nil
}
func (f *fakeAniListClient) SearchStudios(context.Context, anilist.StudioSearchRequest) (*anilist.Page, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetStudio(context.Context, anilist.StudioRequest) (*anilist.Studio, error) {
	return nil, nil
}
func (f *fakeAniListClient) GetPublicUserList(context.Context, anilist.PublicUserListRequest) (*anilist.Page, error) {
	return nil, nil
}

type fakeTMDBClient struct {
	moviesByGenre map[int][]tmdb.Movie
	showsByGenre  map[int][]tmdb.TVShow
}

func (f *fakeTMDBClient) GetPopularMoviesByGenre(_ context.Context, genreID int) ([]tmdb.Movie, error) {
	return append([]tmdb.Movie(nil), f.moviesByGenre[genreID]...), nil
}
func (f *fakeTMDBClient) GetPopularTVShowsByGenre(_ context.Context, genreID int) ([]tmdb.TVShow, error) {
	return append([]tmdb.TVShow(nil), f.showsByGenre[genreID]...), nil
}
func (f *fakeTMDBClient) GetPopularAnime(context.Context) ([]tmdb.TVShow, error) { return nil, nil }
func (f *fakeTMDBClient) GetMovieByID(context.Context, int) (*tmdb.MovieDetails, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetTVShowByID(context.Context, int) (*tmdb.TVShowDetails, error) {
	return nil, nil
}
func (f *fakeTMDBClient) Search(context.Context, tmdb.SearchRequest) (*tmdb.SearchResponse, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetTitle(context.Context, tmdb.TitleRequest) (*tmdb.TitleDetails, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetPerson(context.Context, tmdb.PersonRequest) (*tmdb.PersonDetails, error) {
	return nil, nil
}
func (f *fakeTMDBClient) FindExternalID(context.Context, tmdb.ExternalIDRequest) (*tmdb.FindResults, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetWatchProviders(context.Context, tmdb.WatchProviderRequest) (*tmdb.WatchProviderResults, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetRelatedTitles(context.Context, tmdb.RelatedRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *fakeTMDBClient) DiscoverTitles(context.Context, tmdb.DiscoverRequest) (*tmdb.TitlePage, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetReferenceData(context.Context, tmdb.ReferenceRequest) (*tmdb.ReferenceData, error) {
	return nil, nil
}

func TestGetFeedBuildsDeterministicDBBackedSections(t *testing.T) {
	userID := uuid.New()
	base := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	store := seededStore(userID, string(onboarding.ContentIntentMixed), base)
	service := &Service{store: store, now: func() time.Time { return base }}

	ctx := auth.WithUserID(context.Background(), userID)
	feed, err := service.GetFeed(ctx)
	if err != nil {
		t.Fatalf("GetFeed returned error: %v", err)
	}

	if feed.FeedVersion != feedVersion {
		t.Fatalf("FeedVersion = %q, want %q", feed.FeedVersion, feedVersion)
	}
	if !strings.HasPrefix(feed.FeedID, feedIDPrefix+"-") {
		t.Fatalf("FeedID = %q, want prefix %q", feed.FeedID, feedIDPrefix+"-")
	}
	if len(feed.Sections) != sectionCount {
		t.Fatalf("section count = %d, want %d", len(feed.Sections), sectionCount)
	}

	wantTypes := []string{"picked_for_you", "based_on_your_taste", "outside_your_usual"}
	gotTypes := []string{feed.Sections[0].SectionType, feed.Sections[1].SectionType, feed.Sections[2].SectionType}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Fatalf("section types = %v, want %v", gotTypes, wantTypes)
	}

	seen := map[string]struct{}{}
	for _, section := range feed.Sections {
		if len(section.Cards) != cardsPerRail {
			t.Fatalf("section %q card count = %d, want %d", section.SectionID, len(section.Cards), cardsPerRail)
		}
		if section.Narration == "" {
			t.Fatalf("section %q narration is empty", section.SectionID)
		}
		for _, card := range section.Cards {
			if _, ok := seen[card.UnifiedTitleID]; ok {
				t.Fatalf("duplicate title across sections: %s", card.UnifiedTitleID)
			}
			seen[card.UnifiedTitleID] = struct{}{}
			if card.UnifiedTitleID == store.mustID("blocked-drama").String() || card.UnifiedTitleID == store.mustID("hidden-scifi").String() || card.UnifiedTitleID == store.mustID("watched-anime").String() || card.UnifiedTitleID == store.mustID("watchlist-series").String() {
				t.Fatalf("excluded title leaked into feed: %s", card.UnifiedTitleID)
			}
			if len(card.AvailableActions) == 0 {
				t.Fatalf("card %s missing actions", card.UnifiedTitleID)
			}
		}
	}

	if got := feed.Sections[0].Cards[0].CanonicalName; got != "Quiet Orbit" {
		t.Fatalf("first picked_for_you card = %q, want Quiet Orbit", got)
	}
}

func TestGetFeedFallsBackToPopularWhenSectionTooSparse(t *testing.T) {
	userID := uuid.New()
	base := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	store := seededStore(userID, string(onboarding.ContentIntentAnimeOnly), base)
	service := &Service{store: store, now: func() time.Time { return base }}

	feed, err := service.GetFeed(auth.WithUserID(context.Background(), userID))
	if err != nil {
		t.Fatalf("GetFeed returned error: %v", err)
	}

	if feed.Sections[1].SectionType != "popular_now" || feed.Sections[2].SectionType != "popular_now" {
		t.Fatalf("expected sparse sections to fall back to popular_now, got %q and %q", feed.Sections[1].SectionType, feed.Sections[2].SectionType)
	}
	for _, card := range feed.Sections[0].Cards {
		if card.TitleType != "anime" {
			t.Fatalf("anime_only feed returned non-anime card: %+v", card)
		}
	}
}

func TestBuildSectionFallbackDoesNotLeakTentativeUsedTitles(t *testing.T) {
	makeCandidate := func(name string) candidateScore {
		return candidateScore{title: postgres.UnifiedTitle{ID: pgUUID(uuid.New()), CanonicalName: name}}
	}

	ranked := []candidateScore{
		makeCandidate("Tentative One"),
		makeCandidate("Tentative Two"),
		makeCandidate("Tentative Three"),
	}
	popularPool := []candidateScore{
		ranked[0],
		ranked[1],
		ranked[2],
		makeCandidate("Popular Four"),
		makeCandidate("Popular Five"),
		makeCandidate("Popular Six"),
	}

	section := (&Service{}).buildSection("section-1", "picked_for_you", "Picked for you", popularPool, map[uuid.UUID]struct{}{}, ranked)

	if section.SectionType != "popular_now" {
		t.Fatalf("SectionType = %q, want popular_now", section.SectionType)
	}
	if len(section.Cards) != cardsPerRail {
		t.Fatalf("card count = %d, want %d", len(section.Cards), cardsPerRail)
	}
	got := []string{section.Cards[0].CanonicalName, section.Cards[1].CanonicalName, section.Cards[2].CanonicalName}
	want := []string{"Tentative One", "Tentative Two", "Tentative Three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback retained cards = %v, want %v", got, want)
	}
}

func TestRefreshFeedPerformsBoundedProviderRefresh(t *testing.T) {
	userID := uuid.New()
	base := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	store := seededStore(userID, string(onboarding.ContentIntentMixed), base)
	entitiesResolver := &fakeEntitiesResolver{}
	metadataWarmer := &fakeMetadataWarmer{}
	anilistClient := &fakeAniListClient{
		trending: mediaPage(101, 102, 103, 104, 105, 106, 107),
		popular:  mediaPage(103, 104, 105, 108, 109, 110),
		seasonal: mediaPage(111, 112, 113, 114, 115, 116),
	}
	tmdbClient := &fakeTMDBClient{
		moviesByGenre: map[int][]tmdb.Movie{18: movies(201, 202, 203, 204, 205, 206), 878: movies(207, 208, 209, 210, 211, 212)},
		showsByGenre:  map[int][]tmdb.TVShow{18: shows(301, 302, 303, 304, 305, 306), 878: shows(307, 308, 309, 310, 311, 312)},
	}
	service := &Service{
		store:          store,
		entities:       entitiesResolver,
		metadata:       metadataWarmer,
		anilist:        anilistClient,
		tmdb:           tmdbClient,
		now:            func() time.Time { return base },
		seasonProvider: func(time.Time) (int, string) { return 2026, anilist.SeasonSpring },
	}

	feed, err := service.RefreshFeed(auth.WithUserID(context.Background(), userID))
	if err != nil {
		t.Fatalf("RefreshFeed returned error: %v", err)
	}
	if len(feed.Sections) != sectionCount {
		t.Fatalf("section count = %d, want %d", len(feed.Sections), sectionCount)
	}
	if len(entitiesResolver.calls) == 0 || len(metadataWarmer.calls) == 0 {
		t.Fatal("expected refresh to invoke entity resolution and metadata warming")
	}
	if len(entitiesResolver.calls) != len(metadataWarmer.calls) {
		t.Fatalf("entity calls = %d, metadata calls = %d, want equal", len(entitiesResolver.calls), len(metadataWarmer.calls))
	}
	if len(entitiesResolver.calls) > refreshWorkCap {
		t.Fatalf("entity calls = %d, want <= %d", len(entitiesResolver.calls), refreshWorkCap)
	}
	joined := append([]string(nil), entitiesResolver.calls...)
	sort.Strings(joined)
	if !containsPrefix(joined, "anilist:101:anime") {
		t.Fatalf("expected AniList candidate in refresh calls: %v", joined)
	}
	if !containsPrefix(joined, "tmdb:207:movie") {
		t.Fatalf("expected TMDB movie candidate in refresh calls: %v", joined)
	}
	if !containsPrefix(joined, "tmdb:307:series") {
		t.Fatalf("expected TMDB series candidate in refresh calls: %v", joined)
	}
}

func TestRefreshCandidatesUsesBoundedConcurrency(t *testing.T) {
	release := make(chan struct{})
	resolver := &blockingEntitiesResolver{release: release}
	service := &Service{
		entities: resolver,
		metadata: &fakeMetadataWarmer{},
	}
	candidates := make([]refreshCandidate, 0, refreshProviderConcurrency+2)
	for i := 0; i < refreshProviderConcurrency+2; i++ {
		candidates = append(candidates, refreshCandidate{
			provider:          "anilist",
			providerID:        strconv.Itoa(i),
			entityTitleType:   "anime",
			metadataTitleType: "anime",
		})
	}

	done := make(chan []string, 1)
	go func() {
		done <- service.refreshCandidates(context.Background(), candidates)
	}()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if resolver.MaxActive() >= refreshProviderConcurrency {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := resolver.MaxActive(); got < refreshProviderConcurrency {
		t.Fatalf("max active refreshes = %d, want at least %d", got, refreshProviderConcurrency)
	}

	close(release)
	if errs := <-done; len(errs) != 0 {
		t.Fatalf("refreshCandidates returned errors: %v", errs)
	}
}

func TestRecordActionAddToWatchlistPersistsActionAndWatchlist(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	store := &fakeStore{}
	txRunner := &fakeTxRunner{store: store}
	service := &Service{store: store, txRunner: txRunner}

	resp, err := service.RecordAction(context.Background(), userID, ActionRequest{ActionType: ActionAddToWatchlist, UnifiedTitleID: titleID.String(), FeedID: "feed-1", SectionID: "picked-for-you"})
	if err != nil {
		t.Fatalf("RecordAction returned error: %v", err)
	}
	if txRunner.calls != 1 {
		t.Fatalf("tx runner calls = %d, want 1", txRunner.calls)
	}
	if got, want := store.operations, []string{"upsert_watchlist_entry", "create_discover_action"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("operations = %v, want %v", got, want)
	}
	if store.watchlistEntryArg.Source != "recommendation" {
		t.Fatalf("watchlist source = %q, want recommendation", store.watchlistEntryArg.Source)
	}
	if !resp.Persisted || resp.ActionType != ActionAddToWatchlist || resp.UnifiedTitleID != titleID.String() {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestRecordActionMarkWatchedUpsertsCompletedHistory(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	store := &fakeStore{}
	service := &Service{store: store, txRunner: &fakeTxRunner{store: store}}

	before := time.Now().UTC()
	_, err := service.RecordAction(context.Background(), userID, ActionRequest{ActionType: ActionMarkWatched, UnifiedTitleID: titleID.String(), FeedID: "feed-1", SectionID: "picked-for-you"})
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("RecordAction returned error: %v", err)
	}
	if got, want := store.operations, []string{"upsert_watch_entry", "create_discover_action"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("operations = %v, want %v", got, want)
	}
	if store.watchEntryArg.Status != "completed" {
		t.Fatalf("status = %q, want completed", store.watchEntryArg.Status)
	}
	if store.watchEntryArg.Source != "manual_ui" {
		t.Fatalf("source = %q, want manual_ui", store.watchEntryArg.Source)
	}
	if !store.watchEntryArg.CompletedAt.Valid || store.watchEntryArg.CompletedAt.Time.Before(before) || store.watchEntryArg.CompletedAt.Time.After(after) {
		t.Fatalf("completed_at = %v, want between %v and %v", store.watchEntryArg.CompletedAt.Time, before, after)
	}
}

func TestRecordActionHideOnlyLogsWithCooldown(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	store := &fakeStore{}
	service := &Service{store: store, txRunner: &fakeTxRunner{store: store}}

	before := time.Now().UTC()
	resp, err := service.RecordAction(context.Background(), userID, ActionRequest{ActionType: ActionHide, UnifiedTitleID: titleID.String(), FeedID: "feed-1", SectionID: "outside-your-usual"})
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("RecordAction returned error: %v", err)
	}
	if got, want := store.operations, []string{"create_discover_action"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("operations = %v, want %v", got, want)
	}
	if !store.createActionArg.ExpiresAt.Valid {
		t.Fatal("expected hide action to set expires_at")
	}
	minExpiry := before.Add(hideCooldown - time.Minute)
	maxExpiry := after.Add(hideCooldown + time.Minute)
	if store.createActionArg.ExpiresAt.Time.Before(minExpiry) || store.createActionArg.ExpiresAt.Time.After(maxExpiry) {
		t.Fatalf("expires_at = %v, want between %v and %v", store.createActionArg.ExpiresAt.Time, minExpiry, maxExpiry)
	}
	if resp.ExpiresAt == nil {
		t.Fatal("expected response expires_at to be set")
	}
}

func TestRecordActionRejectsInvalidActionType(t *testing.T) {
	service := &Service{store: &fakeStore{}}
	_, err := service.RecordAction(context.Background(), uuid.New(), ActionRequest{ActionType: "not-real", UnifiedTitleID: uuid.New().String(), FeedID: "feed-1", SectionID: "picked-for-you"})
	if err == nil {
		t.Fatal("expected error for invalid action type")
	}
}

type seedStore struct {
	*fakeStore
	ids map[string]uuid.UUID
}

func seededStore(userID uuid.UUID, intent string, base time.Time) *seedStore {
	makeTitle := func(id uuid.UUID, name, titleType string, year int32, createdAt time.Time, genres, themes []string) postgres.UnifiedTitle {
		return postgres.UnifiedTitle{ID: pgUUID(id), CanonicalName: name, TitleType: titleType, Year: pgtype.Int4{Int32: year, Valid: true}, PosterUrl: pgtype.Text{String: "https://example.com/" + id.String(), Valid: true}, Genres: genres, Themes: themes, CreatedAt: pgTimestamptz(createdAt), UpdatedAt: pgTimestamptz(createdAt)}
	}
	ids := map[string]uuid.UUID{}
	titles := map[uuid.UUID]postgres.UnifiedTitle{}
	localTitles := make([]postgres.UnifiedTitle, 0, 24)
	add := func(key, name, titleType string, year int32, offset int, genres, themes []string) uuid.UUID {
		id := uuid.New()
		ids[key] = id
		title := makeTitle(id, name, titleType, year, base.Add(-time.Duration(offset)*time.Hour), genres, themes)
		titles[id] = title
		localTitles = append(localTitles, title)
		return id
	}
	add("quiet-orbit", "Quiet Orbit", "series", 2024, 1, []string{"sci-fi", "drama"}, []string{"character_driven", "slow_burn"})
	add("city-pulse", "City Pulse", "movie", 2023, 2, []string{"drama", "thriller"}, []string{"grounded", "tense"})
	add("ember-files", "Ember Files", "series", 2022, 3, []string{"mystery", "drama"}, []string{"slow_burn", "mind_bending"})
	add("gentle-garden", "Gentle Garden", "anime", 2024, 4, []string{"fantasy", "drama"}, []string{"gentle", "reflective"})
	add("steel-horizon", "Steel Horizon", "movie", 2021, 5, []string{"sci-fi", "action"}, []string{"big_ideas", "tense"})
	add("paper-moons", "Paper Moons", "anime", 2023, 6, []string{"drama", "mystery"}, []string{"character_driven", "gentle"})
	add("velvet-case", "Velvet Case", "series", 2022, 7, []string{"mystery", "thriller"}, []string{"dialogue_driven", "grounded"})
	add("lumen-lane", "Lumen Lane", "movie", 2020, 8, []string{"drama", "fantasy"}, []string{"reflective", "gentle"})
	add("cinder-choir", "Cinder Choir", "anime", 2021, 9, []string{"fantasy", "mystery"}, []string{"mind_bending", "slow_burn"})
	add("aurora-run", "Aurora Run", "movie", 2024, 10, []string{"action", "sci-fi"}, []string{"adrenaline", "big_ideas"})
	add("after-rain", "After Rain", "series", 2021, 11, []string{"drama", "romance"}, []string{"gentle", "character_driven"})
	add("signal-house", "Signal House", "anime", 2022, 12, []string{"mystery", "sci-fi"}, []string{"slow_burn", "mind_bending"})
	add("wild-card", "Wild Card", "movie", 2022, 13, []string{"comedy", "crime"}, []string{"offbeat", "fast"})
	add("sunset-archive", "Sunset Archive", "series", 2019, 14, []string{"history", "drama"}, []string{"reflective", "grounded"})
	add("kinetic-drift", "Kinetic Drift", "movie", 2021, 15, []string{"sports", "comedy"}, []string{"fast", "uplifting"})
	add("sea-glass", "Sea Glass", "anime", 2020, 16, []string{"slice_of_life", "drama"}, []string{"gentle", "calm"})
	blockedID := add("blocked-drama", "Blocked Drama", "movie", 2024, 17, []string{"drama"}, []string{"grounded"})
	hiddenID := add("hidden-scifi", "Hidden Sci-Fi", "series", 2024, 18, []string{"sci-fi"}, []string{"slow_burn"})
	watchedID := add("watched-anime", "Watched Anime", "anime", 2022, 19, []string{"fantasy"}, []string{"gentle"})
	watchlistID := add("watchlist-series", "Watchlist Series", "series", 2021, 20, []string{"drama"}, []string{"character_driven"})
	likedID := add("liked-anchor", "Liked Anchor", "series", 2023, 21, []string{"sci-fi", "drama"}, []string{"character_driven", "slow_burn"})
	add("disliked-anchor", "Disliked Anchor", "movie", 2023, 22, []string{"horror"}, []string{"chaotic"})

	store := &fakeStore{
		user: postgres.User{ID: pgUUID(userID), ContentIntent: pgtype.Text{String: intent, Valid: true}},
		memoryFacts: []postgres.MemoryFact{
			seedMemoryFact(userID, "genre", "sci-fi", 0.95),
			seedMemoryFact(userID, "genre", "drama", 0.9),
			seedMemoryFact(userID, "theme", "character_driven", 0.85),
			seedMemoryFact(userID, "theme", "gentle", 0.6),
		},
		watchHistory: []postgres.WatchHistory{{UnifiedTitleID: pgUUID(watchedID)}},
		watchlist:    []postgres.Watchlist{{UnifiedTitleID: pgUUID(watchlistID)}},
		blocked:      []postgres.BlockedTitle{{UnifiedTitleID: pgUUID(blockedID)}},
		hidden:       []postgres.DiscoverAction{{UnifiedTitleID: pgUUID(hiddenID), ActionType: ActionHide}},
		recentActions: []postgres.DiscoverAction{
			{UnifiedTitleID: pgUUID(likedID), ActionType: ActionMoreLikeThis, CreatedAt: pgTimestamptz(base.Add(-time.Hour))},
			{UnifiedTitleID: pgUUID(ids["disliked-anchor"]), ActionType: ActionLessLikeThis, CreatedAt: pgTimestamptz(base.Add(-2 * time.Hour))},
		},
		titles:      titles,
		localTitles: localTitles,
	}
	return &seedStore{fakeStore: store, ids: ids}
}

func (s *seedStore) mustID(key string) uuid.UUID {
	id, ok := s.ids[key]
	if !ok {
		panic("missing seed id for " + key)
	}
	return id
}

func mediaPage(ids ...int) *anilist.Page {
	page := &anilist.Page{Media: make([]anilist.Media, 0, len(ids))}
	for _, id := range ids {
		page.Media = append(page.Media, anilist.Media{ID: id})
	}
	return page
}

func movies(ids ...int) []tmdb.Movie {
	items := make([]tmdb.Movie, 0, len(ids))
	for _, id := range ids {
		items = append(items, tmdb.Movie{ID: id})
	}
	return items
}

func shows(ids ...int) []tmdb.TVShow {
	items := make([]tmdb.TVShow, 0, len(ids))
	for _, id := range ids {
		items = append(items, tmdb.TVShow{ID: id})
	}
	return items
}

func seedMemoryFact(userID uuid.UUID, typedKey, normalizedValue string, confidence float32) postgres.MemoryFact {
	now := time.Now().UTC()
	return postgres.MemoryFact{
		UserID:           pgUUID(userID),
		Category:         "entertainment_taste",
		TypedKey:         pgtype.Text{String: typedKey, Valid: true},
		NormalizedValue:  pgtype.Text{String: normalizedValue, Valid: true},
		Sensitivity:      postgres.MemorySensitivityNormal,
		SourceType:       postgres.MemorySourceTypeExplicit,
		Confidence:       confidence,
		Importance:       confidence,
		FirstObservedAt:  pgTimestamptz(now),
		LastReinforcedAt: pgTimestamptz(now),
		CreatedAt:        pgTimestamptz(now),
		UpdatedAt:        pgTimestamptz(now),
	}
}

func containsPrefix(items []string, prefix string) bool {
	for _, item := range items {
		if item == prefix {
			return true
		}
	}
	return false
}
