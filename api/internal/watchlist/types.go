package watchlist

// Entry is the read-only watchlist DTO.
type Entry struct {
	ID             string  `json:"id" yaml:"id"`
	UnifiedTitleID string  `json:"unified_title_id" yaml:"unified_title_id"`
	TitleName      string  `json:"title_name" yaml:"title_name"`
	TitleType      string  `json:"title_type" yaml:"title_type"`
	PosterURL      *string `json:"poster_url,omitempty" yaml:"poster_url,omitempty"`
	Priority       int32   `json:"priority" yaml:"priority"`
	Notes          *string `json:"notes,omitempty" yaml:"notes,omitempty"`
	Source         string  `json:"source" yaml:"source"`
	AddedAt        string  `json:"added_at" yaml:"added_at"`
	CreatedAt      string  `json:"created_at" yaml:"created_at"`
	UpdatedAt      string  `json:"updated_at" yaml:"updated_at"`
}
