package onboarding

import (
	"errors"
	"time"
)

type ContentIntent string

const (
	ContentIntentWesternOnly ContentIntent = "western_only"
	ContentIntentAnimeOnly   ContentIntent = "anime_only"
	ContentIntentMixed       ContentIntent = "mixed"
)

var (
	ErrContentIntentRequired = errors.New("content intent required before completing onboarding")
	ErrAniListRequired       = errors.New("anilist connection required before completing anime-enabled onboarding")
)

// Question types
type QuestionType string

const (
	QuestionTypeSingleChoice QuestionType = "single_choice"
	QuestionTypeMovieGrid    QuestionType = "movie_grid"
	QuestionTypeMultiChip    QuestionType = "multi_chip"
)

// QuizQuestion represents a single quiz question
type QuizQuestion struct {
	ID          string       `json:"id"`
	Type        QuestionType `json:"type"`
	Prompt      string       `json:"prompt"`
	MiloMessage string       `json:"milo_message"`
	Options     []Option     `json:"options,omitempty"`
	Genre       string       `json:"genre,omitempty"` // For movie_grid questions
	MinSelect   int          `json:"min_select,omitempty"`
	MaxSelect   int          `json:"max_select,omitempty"`
}

type Option struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Icon        string `json:"icon,omitempty"`
	Description string `json:"description,omitempty"`
}

// ContentOption for onboarding content grids.
type ContentOption struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	ContentType string `json:"content_type"`
	Title       string `json:"title"`
	PosterURL   string `json:"poster_url"`
	Year        int    `json:"year"`
}

// Request/Response types
type GetQuestionsResponse struct {
	Questions []QuizQuestion `json:"questions"`
}

type GetContentOptionsRequest struct {
	Genre         string        `json:"genre"`
	ContentIntent ContentIntent `json:"content_intent"`
}

type GetContentOptionsResponse struct {
	Items []ContentOption `json:"items"`
}

type PosterItem struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	ContentType string `json:"content_type"`
	Title       string `json:"title"`
	PosterURL   string `json:"poster_url"`
}

type GetPosterFeedResponse struct {
	Items []PosterItem `json:"items"`
}

type QuizAnswer struct {
	QuestionID string   `json:"question_id"`
	Values     []string `json:"values"` // Array to support multi-select
}

type SubmitQuizRequest struct {
	Nickname string       `json:"nickname"`
	Answers  []QuizAnswer `json:"answers"`
}

type SubmitQuizResponse struct {
	Success     bool      `json:"success"`
	Message     string    `json:"message"`
	CompletedAt time.Time `json:"completed_at"`
}

type OnboardingStatusResponse struct {
	Completed     bool           `json:"completed"`
	CompletedAt   *time.Time     `json:"completed_at,omitempty"`
	Nickname      *string        `json:"nickname,omitempty"`
	ContentIntent *ContentIntent `json:"content_intent,omitempty"`
}

type SetNicknameRequest struct {
	Nickname string `json:"nickname"`
}

type SetIntentRequest struct {
	ContentIntent ContentIntent `json:"content_intent"`
}

type SetIntentResponse struct {
	ContentIntent ContentIntent `json:"content_intent"`
}
