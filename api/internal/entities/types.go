package entities

import (
	"errors"
	"time"
)

// Domain errors
var (
	ErrTitleNotFound             = errors.New("title not found")
	ErrInvalidTitleType          = errors.New("invalid title type")
	ErrTitleTypeRequired         = errors.New("title type is required")
	ErrAmbiguousProviderID       = errors.New("provider ID is ambiguous without a title type")
	ErrProviderIDNotFound        = errors.New("provider ID not found")
	ErrExternalAPINotImplemented = errors.New("external API resolution not implemented yet")
	ErrExternalAPIFailed         = errors.New("external API request failed")
	ErrInsufficientTitleData     = errors.New("insufficient title data provided")
)

// Valid title types
const (
	TitleTypeAnime  = "anime"
	TitleTypeMovie  = "movie"
	TitleTypeSeries = "series"
)

// UnifiedTitle is the JSON-serializable response DTO
type UnifiedTitle struct {
	ID            string    `json:"id"`
	CanonicalName string    `json:"canonical_name"`
	Title         string    `json:"title,omitempty"`
	TitleType     string    `json:"title_type"`
	Year          *int32    `json:"year,omitempty"`
	PosterURL     *string   `json:"poster_url,omitempty"`
	Synopsis      *string   `json:"synopsis,omitempty"`
	Genres        []string  `json:"genres"`
	Themes        []string  `json:"themes"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// RelatedTitle is a related title suggestion for detail views.
type RelatedTitle struct {
	ID            string  `json:"id"`
	CanonicalName string  `json:"canonical_name"`
	Title         string  `json:"title,omitempty"`
	TitleType     string  `json:"title_type"`
	Year          *int32  `json:"year,omitempty"`
	PosterURL     *string `json:"poster_url,omitempty"`
	RelationType  string  `json:"relation_type"`
}

// TitleDetail is the richer title response used by discover/title sheet.
type TitleDetail struct {
	ID            string         `json:"id"`
	CanonicalName string         `json:"canonical_name"`
	Title         string         `json:"title,omitempty"`
	TitleType     string         `json:"title_type"`
	Year          *int32         `json:"year,omitempty"`
	PosterURL     *string        `json:"poster_url,omitempty"`
	Synopsis      *string        `json:"synopsis,omitempty"`
	Genres        []string       `json:"genres"`
	Themes        []string       `json:"themes"`
	BackdropURL   *string        `json:"backdrop_url,omitempty"`
	RelatedTitles []RelatedTitle `json:"related_titles"`
}

// CreateTitleBody is the request body for creating a new unified title
type CreateTitleBody struct {
	CanonicalName string   `json:"canonical_name" validate:"required,min=1,max=255"`
	TitleType     string   `json:"title_type" validate:"required,oneof=anime movie series"`
	Year          *int32   `json:"year,omitempty" validate:"omitempty,gte=1900,lte=2100"`
	PosterURL     *string  `json:"poster_url,omitempty" validate:"omitempty,url"`
	Synopsis      *string  `json:"synopsis,omitempty" validate:"omitempty,max=5000"`
	Genres        []string `json:"genres,omitempty"`
	Themes        []string `json:"themes,omitempty"`
}

// SearchParams for searching titles
type SearchParams struct {
	Query     string
	TitleType *string
	Limit     int32
}

// ProviderIDMapping represents a provider ID mapping
type ProviderIDMapping struct {
	ID            string    `json:"id"`
	Provider      string    `json:"provider"`
	ProviderID    string    `json:"provider_id"`
	TitleType     string    `json:"title_type"`
	ProviderURL   *string   `json:"provider_url,omitempty"`
	ProviderTitle *string   `json:"provider_title,omitempty"`
	Confidence    float32   `json:"confidence"`
	Source        string    `json:"source"`
	CreatedAt     time.Time `json:"created_at"`
}

// ExternalTitle represents title information from an external API
type ExternalTitle struct {
	ProviderID    string
	ProviderURL   *string
	CanonicalName string
	TitleType     string
	Year          *int32
	PosterURL     *string
	Synopsis      *string
	Genres        []string
	Themes        []string
}

// ValidTitleType checks if a title type is valid
func ValidTitleType(titleType string) bool {
	return titleType == TitleTypeAnime || titleType == TitleTypeMovie || titleType == TitleTypeSeries
}
