package discover

import "time"

type FeedResponse struct {
	FeedID      string    `json:"feed_id"`
	FeedVersion string    `json:"feed_version"`
	GeneratedAt string    `json:"generated_at"`
	ExpiresAt   string    `json:"expires_at"`
	IsStale     bool      `json:"is_stale"`
	Sections    []Section `json:"sections"`
}

type Section struct {
	SectionID   string `json:"section_id"`
	SectionType string `json:"section_type"`
	Title       string `json:"title"`
	Narration   string `json:"narration"`
	Cards       []Card `json:"cards"`
}

type Card struct {
	UnifiedTitleID   string   `json:"unified_title_id"`
	TitleType        string   `json:"title_type"`
	CanonicalName    string   `json:"canonical_name"`
	PosterURL        string   `json:"poster_url"`
	Year             int      `json:"year"`
	ShortRationale   string   `json:"short_rationale"`
	MatchedSignals   []string `json:"matched_signals"`
	AvailableActions []string `json:"available_actions"`
}

const (
	ActionAddToWatchlist = "add_to_watchlist"
	ActionMarkWatched    = "mark_watched"
	ActionHide           = "hide"
	ActionBlockTitle     = "block_title"
	ActionMoreLikeThis   = "more_like_this"
	ActionLessLikeThis   = "less_like_this"
)

type ActionRequest struct {
	ActionType     string `json:"action_type"`
	UnifiedTitleID string `json:"unified_title_id"`
	FeedID         string `json:"feed_id"`
	SectionID      string `json:"section_id"`
}

type ActionResponse struct {
	ActionID       string     `json:"action_id"`
	ActionType     string     `json:"action_type"`
	UnifiedTitleID string     `json:"unified_title_id"`
	FeedID         string     `json:"feed_id"`
	SectionID      string     `json:"section_id"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	Persisted      bool       `json:"persisted"`
}
