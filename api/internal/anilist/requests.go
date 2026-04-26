package anilist

// MediaSearchRequest captures media search filters.
type MediaSearchRequest struct {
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
	AdultPolicy    string   `json:"adult_policy,omitempty"`
}

// MediaRequest fetches a single media entry by AniList or MAL ID.
type MediaRequest struct {
	Type        string `json:"type"`
	ID          *int   `json:"id,omitempty"`
	IDMal       *int   `json:"idMal,omitempty"`
	AdultPolicy string `json:"adult_policy,omitempty"`
}

// BrowseRequest captures broad browse filters.
type BrowseRequest struct {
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
	AdultPolicy    string   `json:"adult_policy,omitempty"`
}

// CharacterSearchRequest captures character search filters.
type CharacterSearchRequest struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

// CharacterRequest fetches a single character by ID.
type CharacterRequest struct {
	ID int `json:"id"`
}

// StaffSearchRequest captures staff search filters.
type StaffSearchRequest struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

// StaffRequest fetches a single staff member by ID.
type StaffRequest struct {
	ID int `json:"id"`
}

// StudioSearchRequest captures studio search filters.
type StudioSearchRequest struct {
	Query   string `json:"query,omitempty"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

// StudioRequest fetches a single studio by ID.
type StudioRequest struct {
	ID int `json:"id"`
}

// PublicUserListRequest snapshots a public user list.
type PublicUserListRequest struct {
	Username string `json:"username,omitempty"`
	UserID   *int   `json:"user_id,omitempty"`
	Type     string `json:"type"`
	Status   string `json:"status,omitempty"`
	Limit    int    `json:"limit"`
}
