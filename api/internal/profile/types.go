package profile

import "time"

type UserProfile struct {
	ID                    string     `json:"id"`
	Email                 string     `json:"email"`
	Name                  string     `json:"name"`
	Nickname              *string    `json:"nickname,omitempty"`
	DisplayName           *string    `json:"display_name,omitempty"`
	PictureURL            *string    `json:"picture_url,omitempty"`
	ContentIntent         *string    `json:"content_intent,omitempty"`
	OnboardingCompletedAt *time.Time `json:"onboarding_completed_at,omitempty"`
}

type TasteMemoryItem struct {
	Type  string  `json:"type"`
	Value string  `json:"value"`
	Count int     `json:"count"`
	Score float32 `json:"score,omitempty"`
}

type TasteMemory struct {
	Categories map[string][]TasteMemoryItem `json:"categories"`
}

type ProviderConnection struct {
	Connected    bool       `json:"connected"`
	Username     *string    `json:"username,omitempty"`
	ConnectedAt  *time.Time `json:"connected_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	ProviderUser *string    `json:"provider_user_id,omitempty"`
}

type ProfileResponse struct {
	User        UserProfile                   `json:"user"`
	TasteMemory TasteMemory                   `json:"taste_memory"`
	Providers   map[string]ProviderConnection `json:"providers"`
	WatchStats  map[string]int64              `json:"watch_stats,omitempty"`
}
