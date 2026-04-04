package watchhistory

import "errors"

// LogWatchBody - request to log a watch
type LogWatchBody struct {
	TitleID       string `json:"title_id" validate:"required,uuid"`
	Status        string `json:"status" validate:"omitempty,oneof=watching completed on_hold dropped plan_to_watch"`
	Progress      *int   `json:"progress" validate:"omitempty,min=0"`
	TotalEpisodes *int   `json:"total_episodes" validate:"omitempty,min=1"`
	Rating        *int   `json:"rating" validate:"omitempty,min=0,max=100"`
}

// UpdateProgressBody - request to update progress
type UpdateProgressBody struct {
	Progress int     `json:"progress" validate:"required,min=0"`
	Status   *string `json:"status" validate:"omitempty,oneof=watching completed on_hold dropped"`
}

// HistoryFilters - query filters for history
type HistoryFilters struct {
	Status *string
	Type   *string // anime, movie, tv_show
	Limit  int32
	Offset int32
}

// WatchEntry - response DTO
type WatchEntry struct {
	ID            string  `json:"id"`
	TitleID       string  `json:"title_id"`
	TitleName     string  `json:"title_name"`
	TitleType     string  `json:"title_type"`
	PosterURL     *string `json:"poster_url,omitempty"`
	Status        string  `json:"status"`
	Progress      int     `json:"progress"`
	TotalEpisodes *int    `json:"total_episodes,omitempty"`
	Rating        *int    `json:"rating,omitempty"`
	Source        string  `json:"source"`
	LastWatchedAt *string `json:"last_watched_at,omitempty"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

// ImportResult - result of provider import
type ImportResult struct {
	Provider       string `json:"provider"`
	TotalFound     int    `json:"total_found"`
	NewEntries     int    `json:"new_entries"`
	UpdatedEntries int    `json:"updated_entries"`
	Errors         int    `json:"errors"`
}

// Domain errors
var (
	ErrTitleNotFound     = errors.New("title not found")
	ErrEntryNotFound     = errors.New("watch entry not found")
	ErrInvalidProgress   = errors.New("progress cannot exceed total episodes")
	ErrProviderNotLinked = errors.New("provider not linked to account")
)
