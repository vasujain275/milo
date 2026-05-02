package anilist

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

// CachedClient wraps the AniList Client with provider cache-backed lookups.
type CachedClient struct {
	raw    *Client
	cache  providerCache
	logger *logging.Logger
}

// Ensure CachedClient implements AniListClient.
var _ AniListClient = (*CachedClient)(nil)

var anilistCacheStaleTTL = 7 * 24 * time.Hour

// NewCachedClient creates a new cached AniList client.
func NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient {
	providercache.SetLogger(logger)
	return &CachedClient{raw: client, cache: cache, logger: logger}
}

type animeDetailRequestParams struct {
	ID int `json:"id"`
}

type animeSearchRequestParams struct {
	Query       string `json:"query"`
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

type animeSeasonalRequestParams struct {
	Year        int    `json:"year"`
	Season      string `json:"season"`
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

type animeListRequestParams struct {
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

type mediaSearchRequestParams struct {
	Type           string   `json:"type"`
	Query          string   `json:"query,omitempty"`
	Page           int      `json:"page"`
	PerPage        int      `json:"per_page"`
	Format         string   `json:"format,omitempty"`
	Status         string   `json:"status,omitempty"`
	Season         string   `json:"season,omitempty"`
	SeasonYear     *int     `json:"season_year,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	ExcludedGenres []string `json:"excluded_genres,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Sort           []string `json:"sort,omitempty"`
	AdultPolicy    string   `json:"adult_policy"`
}

type mediaRequestParams struct {
	Type        string `json:"type"`
	ID          *int   `json:"id,omitempty"`
	IDMal       *int   `json:"idMal,omitempty"`
	AdultPolicy string `json:"adult_policy"`
}

type browseRequestParams struct {
	Type           string   `json:"type"`
	Kind           string   `json:"kind"`
	Page           int      `json:"page"`
	PerPage        int      `json:"per_page"`
	Season         string   `json:"season,omitempty"`
	SeasonYear     *int     `json:"season_year,omitempty"`
	Format         string   `json:"format,omitempty"`
	Status         string   `json:"status,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	ExcludedGenres []string `json:"excluded_genres,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Sort           []string `json:"sort,omitempty"`
	AdultPolicy    string   `json:"adult_policy"`
}

type characterSearchRequestParams struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

type characterRequestParams struct {
	ID int `json:"id"`
}

type staffSearchRequestParams struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

type staffRequestParams struct {
	ID int `json:"id"`
}

type studioSearchRequestParams struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

type studioRequestParams struct {
	ID int `json:"id"`
}

type publicUserListRequestParams struct {
	Username string `json:"username,omitempty"`
	UserID   *int   `json:"user_id,omitempty"`
	Type     string `json:"type"`
	Status   string `json:"status,omitempty"`
	Limit    int    `json:"limit"`
}

func normalizeLimit(limit int) int {
	if limit < 1 || limit > 50 {
		return 20
	}
	return limit
}

func (cc *CachedClient) cached(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error), target any) error {
	raw, err := cc.cache.GetOrFetch(ctx, req, fetch)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

// GetAnimeByID fetches anime metadata by AniList ID with provider cache lookup.
func (cc *CachedClient) GetAnimeByID(ctx context.Context, id int) (*Media, error) {
	var media Media
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.detail",
		Params:    animeDetailRequestParams{ID: id},
		TTL:       TTLAnimeMetadata,
		StaleTTL:  &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetAnimeByID(ctx, id)
	}, &media)
	return &media, err
}

// SearchAnime searches for anime by query string with provider cache lookup.
func (cc *CachedClient) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.search",
		Params: animeSearchRequestParams{
			Query:       query,
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLSearchResults,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchAnime(ctx, query, page, perPage)
	}, &pageData)
	return &pageData, err
}

// GetPopularAnime fetches popular anime with provider cache lookup.
func (cc *CachedClient) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.popular",
		Params: animeListRequestParams{
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLPopularAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularAnime(ctx, page, perPage)
	}, &pageData)
	return &pageData, err
}

// GetSeasonalAnime fetches anime for a specific season with provider cache lookup.
func (cc *CachedClient) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.seasonal",
		Params: animeSeasonalRequestParams{
			Year:        year,
			Season:      season,
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLSeasonalAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetSeasonalAnime(ctx, year, season, page, perPage)
	}, &pageData)
	return &pageData, err
}

// GetTrendingAnime fetches currently trending anime with provider cache lookup.
func (cc *CachedClient) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.trending",
		Params: animeListRequestParams{
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLTrendingAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetTrendingAnime(ctx, page, perPage)
	}, &pageData)
	return &pageData, err
}

// SearchMedia searches AniList media with provider cache lookup.
func (cc *CachedClient) SearchMedia(ctx context.Context, req MediaSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	req.Type = normalizeMediaType(req.Type)
	req.AdultPolicy = "allow"
	if len(req.Sort) == 0 {
		req.Sort = []string{"POPULARITY_DESC"}
	}

	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "media.search",
		Params: mediaSearchRequestParams{
			Type:           req.Type,
			Query:          req.Query,
			Page:           req.Page,
			PerPage:        req.PerPage,
			Format:         req.Format,
			Status:         req.Status,
			Season:         req.Season,
			SeasonYear:     req.SeasonYear,
			Genres:         req.Genres,
			ExcludedGenres: req.ExcludedGenres,
			Tags:           req.Tags,
			Sort:           req.Sort,
			AdultPolicy:    req.AdultPolicy,
		},
		TTL:      TTLMediaSearch,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchMedia(ctx, req)
	}, &pageData)
	return &pageData, err
}

// GetMedia fetches AniList media with provider cache lookup.
func (cc *CachedClient) GetMedia(ctx context.Context, req MediaRequest) (*Media, error) {
	req.Type = normalizeMediaType(req.Type)
	req.AdultPolicy = "allow"
	var media Media
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "media.detail",
		Params: mediaRequestParams{
			Type:        req.Type,
			ID:          req.ID,
			IDMal:       req.IDMal,
			AdultPolicy: req.AdultPolicy,
		},
		TTL:      TTLMediaDetail,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetMedia(ctx, req)
	}, &media)
	return &media, err
}

// BrowseMedia fetches AniList browse results with provider cache lookup.
func (cc *CachedClient) BrowseMedia(ctx context.Context, req BrowseRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	req.Type = normalizeMediaType(req.Type)
	req.Kind = normalizeBrowseKind(req.Kind)
	req.AdultPolicy = "allow"
	if len(req.Sort) == 0 {
		switch req.Kind {
		case BrowseTrending:
			req.Sort = []string{"TRENDING_DESC"}
		case BrowseTopRated:
			req.Sort = []string{"SCORE_DESC"}
		default:
			req.Sort = []string{"POPULARITY_DESC"}
		}
	}

	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "media.browse",
		Params: browseRequestParams{
			Type:           req.Type,
			Kind:           req.Kind,
			Page:           req.Page,
			PerPage:        req.PerPage,
			Season:         req.Season,
			SeasonYear:     req.SeasonYear,
			Format:         req.Format,
			Status:         req.Status,
			Genres:         req.Genres,
			ExcludedGenres: req.ExcludedGenres,
			Tags:           req.Tags,
			Sort:           req.Sort,
			AdultPolicy:    req.AdultPolicy,
		},
		TTL:      TTLMediaBrowse,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.BrowseMedia(ctx, req)
	}, &pageData)
	return &pageData, err
}

// SearchCharacters searches AniList characters with provider cache lookup.
func (cc *CachedClient) SearchCharacters(ctx context.Context, req CharacterSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "character.search",
		Params: characterSearchRequestParams{
			Query:   req.Query,
			Page:    req.Page,
			PerPage: req.PerPage,
		},
		TTL:      TTLCharacterSearch,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchCharacters(ctx, req)
	}, &pageData)
	return &pageData, err
}

// GetCharacter fetches a character with provider cache lookup.
func (cc *CachedClient) GetCharacter(ctx context.Context, req CharacterRequest) (*Character, error) {
	var character Character
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "character.detail",
		Params:    characterRequestParams{ID: req.ID},
		TTL:       TTLCharacterDetail,
		StaleTTL:  &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetCharacter(ctx, req)
	}, &character)
	return &character, err
}

// SearchStaff searches AniList staff with provider cache lookup.
func (cc *CachedClient) SearchStaff(ctx context.Context, req StaffSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "staff.search",
		Params: staffSearchRequestParams{
			Query:   req.Query,
			Page:    req.Page,
			PerPage: req.PerPage,
		},
		TTL:      TTLStaffSearch,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchStaff(ctx, req)
	}, &pageData)
	return &pageData, err
}

// GetStaff fetches a staff member with provider cache lookup.
func (cc *CachedClient) GetStaff(ctx context.Context, req StaffRequest) (*Staff, error) {
	var staff Staff
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "staff.detail",
		Params:    staffRequestParams{ID: req.ID},
		TTL:       TTLStaffDetail,
		StaleTTL:  &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetStaff(ctx, req)
	}, &staff)
	return &staff, err
}

// SearchStudios searches AniList studios with provider cache lookup.
func (cc *CachedClient) SearchStudios(ctx context.Context, req StudioSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "studio.search",
		Params: studioSearchRequestParams{
			Query:   req.Query,
			Page:    req.Page,
			PerPage: req.PerPage,
		},
		TTL:      TTLStudioSearch,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchStudios(ctx, req)
	}, &pageData)
	return &pageData, err
}

// GetStudio fetches a studio with provider cache lookup.
func (cc *CachedClient) GetStudio(ctx context.Context, req StudioRequest) (*Studio, error) {
	var studio Studio
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "studio.detail",
		Params:    studioRequestParams{ID: req.ID},
		TTL:       TTLStudioDetail,
		StaleTTL:  &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetStudio(ctx, req)
	}, &studio)
	return &studio, err
}

// GetPublicUserList fetches a public user list snapshot with provider cache lookup.
func (cc *CachedClient) GetPublicUserList(ctx context.Context, req PublicUserListRequest) (*Page, error) {
	req.Type = normalizeMediaType(req.Type)
	req.Limit = normalizeLimit(req.Limit)
	var pageData Page
	err := cc.cached(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "user.media_list",
		Params: publicUserListRequestParams{
			Username: req.Username,
			UserID:   req.UserID,
			Type:     req.Type,
			Status:   req.Status,
			Limit:    req.Limit,
		},
		TTL:      TTLUserMediaList,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPublicUserList(ctx, req)
	}, &pageData)
	return &pageData, err
}

func CurrentSeason() (int, string) {
	now := time.Now().UTC()
	year := now.Year()
	switch m := now.Month(); {
	case m >= 1 && m <= 3:
		return year, SeasonWinter
	case m >= 4 && m <= 6:
		return year, SeasonSpring
	case m >= 7 && m <= 9:
		return year, SeasonSummer
	default:
		return year, SeasonFall
	}
}
