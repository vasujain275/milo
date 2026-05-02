package tmdb

import (
	"context"
	"encoding/json"
	"time"

	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/providercache"
)

type providerCache interface {
	GetOrFetch(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error)) (json.RawMessage, error)
}

// CachedClient wraps the TMDB Client with provider cache-backed lookups.
type CachedClient struct {
	raw    *Client
	cache  providerCache
	logger *logging.Logger
}

// NewCachedClient creates a new cached TMDB client.
func NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient {
	providercache.SetLogger(logger)
	return &CachedClient{raw: client, cache: cache, logger: logger}
}

var tmdbCacheStaleTTL = 7 * 24 * time.Hour

type genreRequestParams struct {
	GenreID int `json:"genre_id"`
}

type idRequestParams struct {
	ID int `json:"id"`
}

func (cc *CachedClient) cached(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error), target any) error {
	raw, err := cc.cache.GetOrFetch(ctx, req, fetch)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

// GetPopularMoviesByGenre fetches popular movies with provider cache lookup.
func (cc *CachedClient) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error) {
	var movies []Movie
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.movie.by_genre",
		Params:    genreRequestParams{GenreID: genreID},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularMoviesByGenre(ctx, genreID)
	}, &movies)
	return movies, err
}

// GetPopularTVShowsByGenre fetches popular TV shows with provider cache lookup.
func (cc *CachedClient) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error) {
	var shows []TVShow
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.tv.by_genre",
		Params:    genreRequestParams{GenreID: genreID},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularTVShowsByGenre(ctx, genreID)
	}, &shows)
	return shows, err
}

// GetPopularAnime fetches popular anime with provider cache lookup.
func (cc *CachedClient) GetPopularAnime(ctx context.Context) ([]TVShow, error) {
	var shows []TVShow
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.tv.anime",
		Params:    struct{}{},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularAnime(ctx)
	}, &shows)
	return shows, err
}

// GetMovieByID fetches detailed movie info with provider cache lookup.
func (cc *CachedClient) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error) {
	var movie MovieDetails
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "movie.detail",
		Params:    idRequestParams{ID: id},
		TTL:       TTLTitleMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetMovieByID(ctx, id)
	}, &movie)
	return &movie, err
}

// GetTVShowByID fetches detailed TV show info with provider cache lookup.
func (cc *CachedClient) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error) {
	var show TVShowDetails
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "tv.detail",
		Params:    idRequestParams{ID: id},
		TTL:       TTLTitleMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetTVShowByID(ctx, id)
	}, &show)
	return &show, err
}

// Search executes a TMDB search request with provider cache lookup.
func (cc *CachedClient) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	req.Page = normalizePage(req.Page)
	req.Language = normalizeLanguage(req.Language)
	var resp SearchResponse
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "search",
		Params:    req,
		TTL:       TTLSearchResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.Search(ctx, req)
	}, &resp)
	return &resp, err
}

// GetTitle fetches movie or TV title details with provider cache lookup.
func (cc *CachedClient) GetTitle(ctx context.Context, req TitleRequest) (*TitleDetails, error) {
	req.Language = normalizeLanguage(req.Language)
	req.Include = normalizeSlice(req.Include)
	var details TitleDetails
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "title.detail",
		Params:    req,
		TTL:       TTLTitleMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetTitle(ctx, req)
	}, &details)
	return &details, err
}

// GetPerson fetches person details with provider cache lookup.
func (cc *CachedClient) GetPerson(ctx context.Context, req PersonRequest) (*PersonDetails, error) {
	req.Language = normalizeLanguage(req.Language)
	req.Include = normalizeSlice(req.Include)
	var details PersonDetails
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "person.detail",
		Params:    req,
		TTL:       TTLPersonMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPerson(ctx, req)
	}, &details)
	return &details, err
}

// FindExternalID resolves external IDs with provider cache lookup.
func (cc *CachedClient) FindExternalID(ctx context.Context, req ExternalIDRequest) (*FindResults, error) {
	req.Language = normalizeLanguage(req.Language)
	var results FindResults
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "find.external_id",
		Params:    req,
		TTL:       TTLExternalIDLookup,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.FindExternalID(ctx, req)
	}, &results)
	return &results, err
}

// GetWatchProviders fetches watch provider availability with provider cache lookup.
func (cc *CachedClient) GetWatchProviders(ctx context.Context, req WatchProviderRequest) (*WatchProviderResults, error) {
	var results WatchProviderResults
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "watch_providers",
		Params:    req,
		TTL:       TTLWatchProviders,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetWatchProviders(ctx, req)
	}, &results)
	return &results, err
}

// GetRelatedTitles fetches recommendations or similar titles with provider cache lookup.
func (cc *CachedClient) GetRelatedTitles(ctx context.Context, req RelatedRequest) (*TitlePage, error) {
	req.Language = normalizeLanguage(req.Language)
	req.Page = normalizePage(req.Page)
	var page TitlePage
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "related_titles",
		Params:    req,
		TTL:       TTLRelatedTitles,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetRelatedTitles(ctx, req)
	}, &page)
	return &page, err
}

// DiscoverTitles fetches discover results with provider cache lookup.
func (cc *CachedClient) DiscoverTitles(ctx context.Context, req DiscoverRequest) (*TitlePage, error) {
	req.Language = normalizeLanguage(req.Language)
	req.Page = normalizePage(req.Page)
	req.SortBy = normalizeDiscoverSortBy(req.SortBy)
	req.WithGenres = normalizeInts(req.WithGenres)
	req.WithPeople = normalizeInts(req.WithPeople)
	req.WithKeywords = normalizeInts(req.WithKeywords)
	var page TitlePage
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.titles",
		Params:    req,
		TTL:       TTLDiscoverTitles,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.DiscoverTitles(ctx, req)
	}, &page)
	return &page, err
}

// GetReferenceData fetches reference data with provider cache lookup.
func (cc *CachedClient) GetReferenceData(ctx context.Context, req ReferenceRequest) (*ReferenceData, error) {
	req.Language = normalizeLanguage(req.Language)
	var data ReferenceData
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "reference_data",
		Params:    req,
		TTL:       TTLReferenceData,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetReferenceData(ctx, req)
	}, &data)
	return &data, err
}

// WarmCache pre-fetches critical genres to populate the cache.
func (cc *CachedClient) WarmCache(ctx context.Context) error {
	cc.logger.Info("warming TMDB cache")

	movieGenres := []int{28, 35, 18, 27, 878}
	tvGenres := []int{10759, 35, 18, 9648}

	for _, genreID := range movieGenres {
		if _, err := cc.GetPopularMoviesByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for movie genre", "genre_id", genreID, "error", err)
		}
	}

	for _, genreID := range tvGenres {
		if _, err := cc.GetPopularTVShowsByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for TV genre", "genre_id", genreID, "error", err)
		}
	}

	if _, err := cc.GetPopularAnime(ctx); err != nil {
		cc.logger.Warn("failed to warm cache for anime", "error", err)
	}

	cc.logger.Info("cache warming complete")
	return nil
}

func normalizeDiscoverSortBy(sortBy string) string {
	if sortBy == "" {
		return defaultDiscoverSortBy
	}
	return sortBy
}
