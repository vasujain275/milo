package tmdb

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// MediaType identifies TMDB title media kinds.
type MediaType string

const (
	MediaTypeMovie  MediaType = "movie"
	MediaTypeTV     MediaType = "tv"
	MediaTypeMulti  MediaType = "multi"
	MediaTypePerson MediaType = "person"
)

const (
	relatedRecommendations = "recommendations"
	relatedSimilar         = "similar"

	referenceGenres        = "genres"
	referenceConfiguration = "configuration"
	defaultLanguage        = "en-US"
	defaultDiscoverSortBy  = "popularity.desc"
)

// SearchRequest describes a TMDB search query.
type SearchRequest struct {
	Query        string    `json:"query"`
	MediaType    MediaType `json:"media_type"`
	Page         int       `json:"page"`
	Language     string    `json:"language"`
	IncludeAdult bool      `json:"include_adult"`
	Year         *int      `json:"year,omitempty"`
}

// SearchResponse is a broad TMDB search payload.
type SearchResponse struct {
	Page         int            `json:"page"`
	Results      []SearchResult `json:"results"`
	TotalPages   int            `json:"total_pages"`
	TotalResults int            `json:"total_results"`
}

// SearchResult captures common movie, TV, and person search fields.
type SearchResult struct {
	MediaType          MediaType `json:"media_type,omitempty"`
	ID                 int       `json:"id"`
	Title              string    `json:"title,omitempty"`
	Name               string    `json:"name,omitempty"`
	Overview           string    `json:"overview,omitempty"`
	PosterPath         string    `json:"poster_path,omitempty"`
	BackdropPath       string    `json:"backdrop_path,omitempty"`
	ReleaseDate        string    `json:"release_date,omitempty"`
	FirstAirDate       string    `json:"first_air_date,omitempty"`
	Popularity         float64   `json:"popularity,omitempty"`
	VoteAverage        float64   `json:"vote_average,omitempty"`
	GenreIDs           []int     `json:"genre_ids,omitempty"`
	KnownForDepartment string    `json:"known_for_department,omitempty"`
	ProfilePath        string    `json:"profile_path,omitempty"`
}

// TitleRequest fetches movie or TV title details.
type TitleRequest struct {
	MediaType MediaType `json:"media_type"`
	ID        int       `json:"id"`
	Language  string    `json:"language"`
	Region    string    `json:"region"`
	Include   []string  `json:"include,omitempty"`
}

// PersonRequest fetches person details.
type PersonRequest struct {
	ID       int      `json:"id"`
	Language string   `json:"language"`
	Include  []string `json:"include,omitempty"`
}

// ExternalIDRequest resolves external IDs through TMDB find.
type ExternalIDRequest struct {
	ExternalID     string    `json:"external_id"`
	ExternalSource string    `json:"external_source"`
	MediaType      MediaType `json:"media_type,omitempty"`
	Language       string    `json:"language"`
}

// WatchProviderRequest fetches watch provider availability.
type WatchProviderRequest struct {
	MediaType MediaType `json:"media_type"`
	ID        int       `json:"id"`
	Region    string    `json:"region"`
}

// RelatedRequest fetches recommendations or similar titles.
type RelatedRequest struct {
	MediaType MediaType `json:"media_type"`
	ID        int       `json:"id"`
	Relation  string    `json:"relation"`
	Language  string    `json:"language"`
	Page      int       `json:"page"`
}

// DiscoverRequest fetches discover results.
type DiscoverRequest struct {
	MediaType    MediaType `json:"media_type"`
	Page         int       `json:"page"`
	Language     string    `json:"language"`
	Region       string    `json:"region"`
	SortBy       string    `json:"sort_by"`
	IncludeAdult bool      `json:"include_adult"`
	Year         *int      `json:"year,omitempty"`
	WithGenres   []int     `json:"with_genres,omitempty"`
	WithPeople   []int     `json:"with_people,omitempty"`
	WithKeywords []int     `json:"with_keywords,omitempty"`
}

// ReferenceRequest fetches reference data.
type ReferenceRequest struct {
	Kind      string    `json:"kind"`
	MediaType MediaType `json:"media_type,omitempty"`
	Language  string    `json:"language"`
}

// TitlePage is a generic TMDB paged title payload.
type TitlePage struct {
	Page         int            `json:"page"`
	Results      []SearchResult `json:"results"`
	TotalPages   int            `json:"total_pages"`
	TotalResults int            `json:"total_results"`
}

// TitleDetails captures broad movie and TV details plus common append-to-response payloads.
type TitleDetails struct {
	MediaType        MediaType             `json:"media_type,omitempty"`
	ID               int                   `json:"id"`
	Title            string                `json:"title,omitempty"`
	Name             string                `json:"name,omitempty"`
	Overview         string                `json:"overview,omitempty"`
	PosterPath       string                `json:"poster_path,omitempty"`
	BackdropPath     string                `json:"backdrop_path,omitempty"`
	ReleaseDate      string                `json:"release_date,omitempty"`
	FirstAirDate     string                `json:"first_air_date,omitempty"`
	Genres           []Genre               `json:"genres,omitempty"`
	Runtime          int                   `json:"runtime,omitempty"`
	EpisodeRunTime   []int                 `json:"episode_run_time,omitempty"`
	Status           string                `json:"status,omitempty"`
	VoteAverage      float64               `json:"vote_average,omitempty"`
	Popularity       float64               `json:"popularity,omitempty"`
	NumberOfSeasons  int                   `json:"number_of_seasons,omitempty"`
	NumberOfEpisodes int                   `json:"number_of_episodes,omitempty"`
	Budget           int                   `json:"budget,omitempty"`
	Revenue          int                   `json:"revenue,omitempty"`
	Homepage         string                `json:"homepage,omitempty"`
	OriginalTitle    string                `json:"original_title,omitempty"`
	OriginalName     string                `json:"original_name,omitempty"`
	OriginalLanguage string                `json:"original_language,omitempty"`
	Credits          *CreditCollection     `json:"credits,omitempty"`
	Videos           *VideoCollection      `json:"videos,omitempty"`
	Images           *ImageCollection      `json:"images,omitempty"`
	ExternalIDs      *ExternalIDs          `json:"external_ids,omitempty"`
	WatchProviders   *WatchProviderResults `json:"watch/providers,omitempty"`
	Recommendations  *TitlePage            `json:"recommendations,omitempty"`
	Similar          *TitlePage            `json:"similar,omitempty"`
}

// PersonDetails captures broad person details plus append-to-response payloads.
type PersonDetails struct {
	ID                 int               `json:"id"`
	Name               string            `json:"name,omitempty"`
	AlsoKnownAs        []string          `json:"also_known_as,omitempty"`
	Biography          string            `json:"biography,omitempty"`
	Birthday           string            `json:"birthday,omitempty"`
	Deathday           string            `json:"deathday,omitempty"`
	Gender             int               `json:"gender,omitempty"`
	Homepage           string            `json:"homepage,omitempty"`
	ImdbID             string            `json:"imdb_id,omitempty"`
	KnownForDepartment string            `json:"known_for_department,omitempty"`
	PlaceOfBirth       string            `json:"place_of_birth,omitempty"`
	Popularity         float64           `json:"popularity,omitempty"`
	ProfilePath        string            `json:"profile_path,omitempty"`
	CombinedCredits    *CreditCollection `json:"combined_credits,omitempty"`
	MovieCredits       *TitlePage        `json:"movie_credits,omitempty"`
	TVCredits          *TitlePage        `json:"tv_credits,omitempty"`
	ExternalIDs        *ExternalIDs      `json:"external_ids,omitempty"`
	Images             *ImageCollection  `json:"images,omitempty"`
}

// FindResults captures /find response payloads.
type FindResults struct {
	MovieResults  []SearchResult `json:"movie_results,omitempty"`
	TVResults     []SearchResult `json:"tv_results,omitempty"`
	PersonResults []SearchResult `json:"person_results,omitempty"`
}

// WatchProviderResults captures /watch/providers payloads.
type WatchProviderResults struct {
	ID      int                             `json:"id"`
	Results map[string]WatchProviderCountry `json:"results,omitempty"`
}

// WatchProviderCountry captures availability for a region.
type WatchProviderCountry struct {
	Link     string          `json:"link,omitempty"`
	Flatrate []WatchProvider `json:"flatrate,omitempty"`
	Buy      []WatchProvider `json:"buy,omitempty"`
	Rent     []WatchProvider `json:"rent,omitempty"`
}

// WatchProvider describes a streaming or retail provider.
type WatchProvider struct {
	ID               int    `json:"provider_id"`
	ProviderName     string `json:"provider_name"`
	ProviderLogoPath string `json:"logo_path,omitempty"`
	DisplayPriority  int    `json:"display_priority,omitempty"`
}

// ReferenceData captures genres and configuration payloads.
type ReferenceData struct {
	Genres     []Genre              `json:"genres,omitempty"`
	Images     *ConfigurationImages `json:"images,omitempty"`
	ChangeKeys []string             `json:"change_keys,omitempty"`
}

// ConfigurationImages captures TMDB configuration image metadata.
type ConfigurationImages struct {
	BaseURL       string   `json:"base_url,omitempty"`
	SecureBaseURL string   `json:"secure_base_url,omitempty"`
	BackdropSizes []string `json:"backdrop_sizes,omitempty"`
	LogoSizes     []string `json:"logo_sizes,omitempty"`
	PosterSizes   []string `json:"poster_sizes,omitempty"`
	ProfileSizes  []string `json:"profile_sizes,omitempty"`
	StillSizes    []string `json:"still_sizes,omitempty"`
}

// CreditCollection captures cast and crew arrays.
type CreditCollection struct {
	Cast []CreditPerson `json:"cast,omitempty"`
	Crew []CreditPerson `json:"crew,omitempty"`
}

// CreditPerson captures common cast and crew fields.
type CreditPerson struct {
	ID           int     `json:"id"`
	CreditID     string  `json:"credit_id,omitempty"`
	Name         string  `json:"name,omitempty"`
	Title        string  `json:"title,omitempty"`
	Character    string  `json:"character,omitempty"`
	Job          string  `json:"job,omitempty"`
	Department   string  `json:"department,omitempty"`
	MediaType    string  `json:"media_type,omitempty"`
	Order        int     `json:"order,omitempty"`
	ProfilePath  string  `json:"profile_path,omitempty"`
	PosterPath   string  `json:"poster_path,omitempty"`
	BackdropPath string  `json:"backdrop_path,omitempty"`
	ReleaseDate  string  `json:"release_date,omitempty"`
	FirstAirDate string  `json:"first_air_date,omitempty"`
	Popularity   float64 `json:"popularity,omitempty"`
	VoteAverage  float64 `json:"vote_average,omitempty"`
	Overview     string  `json:"overview,omitempty"`
}

// VideoCollection captures append-to-response videos.
type VideoCollection struct {
	Results []Video `json:"results,omitempty"`
}

// Video captures common TMDB video fields.
type Video struct {
	ID          string `json:"id,omitempty"`
	Key         string `json:"key,omitempty"`
	Name        string `json:"name,omitempty"`
	Site        string `json:"site,omitempty"`
	Type        string `json:"type,omitempty"`
	Official    bool   `json:"official,omitempty"`
	PublishedAt string `json:"published_at,omitempty"`
}

// ImageCollection captures append-to-response images.
type ImageCollection struct {
	Backdrops []Image `json:"backdrops,omitempty"`
	Logos     []Image `json:"logos,omitempty"`
	Posters   []Image `json:"posters,omitempty"`
	Profiles  []Image `json:"profiles,omitempty"`
	Stills    []Image `json:"stills,omitempty"`
}

// Image captures common TMDB image fields.
type Image struct {
	AspectRatio float64 `json:"aspect_ratio,omitempty"`
	FilePath    string  `json:"file_path,omitempty"`
	Height      int     `json:"height,omitempty"`
	Width       int     `json:"width,omitempty"`
	VoteAverage float64 `json:"vote_average,omitempty"`
	VoteCount   int     `json:"vote_count,omitempty"`
}

// ExternalIDs captures /external_ids payloads.
type ExternalIDs struct {
	IMDbID      string `json:"imdb_id,omitempty"`
	TVDBID      int    `json:"tvdb_id,omitempty"`
	TVRageID    int    `json:"tvrage_id,omitempty"`
	FacebookID  string `json:"facebook_id,omitempty"`
	InstagramID string `json:"instagram_id,omitempty"`
	TwitterID   string `json:"twitter_id,omitempty"`
}

func normalizeLanguage(language string) string {
	if language == "" {
		return defaultLanguage
	}
	return language
}

func normalizePage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func normalizeSlice(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func normalizeInts(values []int) []int {
	if len(values) == 0 {
		return nil
	}
	out := append([]int(nil), values...)
	sort.Ints(out)
	return out
}

func validateMediaType(mt MediaType, allowed ...MediaType) error {
	for _, want := range allowed {
		if mt == want {
			return nil
		}
	}
	return fmt.Errorf("invalid media type %q", mt)
}

func validateRelation(relation string) error {
	switch relation {
	case relatedRecommendations, relatedSimilar:
		return nil
	default:
		return fmt.Errorf("invalid relation %q", relation)
	}
}

func validateReferenceKind(kind string) error {
	switch kind {
	case referenceGenres, referenceConfiguration:
		return nil
	default:
		return fmt.Errorf("invalid reference kind %q", kind)
	}
}

func queryWithIntList(values url.Values, key string, list []int) {
	if len(list) == 0 {
		return
	}
	parts := make([]string, 0, len(list))
	for _, v := range list {
		parts = append(parts, fmt.Sprintf("%d", v))
	}
	values.Set(key, strings.Join(parts, ","))
}
