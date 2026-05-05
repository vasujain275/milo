package onboarding

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
	service *Service
	logger  *logging.Logger
}

func NewHandler(service *Service, logger *logging.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// GetQuestions returns the taste quiz questions
func (h *Handler) GetQuestions(w http.ResponseWriter, r *http.Request) {
	questions := h.service.GetQuestions()
	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    GetQuestionsResponse{Questions: questions},
	})
}

func (h *Handler) GetPosterFeed(w http.ResponseWriter, r *http.Request) {
	intent := ContentIntent(r.URL.Query().Get("intent"))
	if intent == "" {
		intent = ContentIntentMixed
	}
	if !isValidContentIntent(intent) {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{Success: false, Error: "intent must be western_only, anime_only, or mixed"})
		return
	}

	limit := 24
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil || parsedLimit <= 0 {
			utils.WriteJSON(w, http.StatusBadRequest, utils.Response{Success: false, Error: "limit must be a positive integer"})
			return
		}
		if parsedLimit > 60 {
			parsedLimit = 60
		}
		limit = parsedLimit
	}

	items, err := h.service.GetPosterFeed(r.Context(), intent, limit)
	if err != nil {
		h.logger.Error("failed to get onboarding poster feed", "error", err, "intent", intent, "limit", limit)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{Success: false, Error: "Failed to fetch onboarding posters"})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    GetPosterFeedResponse{Items: items},
	})
}

// GetStatus returns the user's onboarding status
func (h *Handler) GetStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteJSON(w, http.StatusUnauthorized, utils.Response{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	status, err := h.service.GetOnboardingStatus(r.Context(), userID)
	if err != nil {
		h.logger.Error("failed to get onboarding status", "error", err, "user_id", userID)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to get onboarding status",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    status,
	})
}

// SubmitQuiz handles quiz submission
func (h *Handler) SubmitQuiz(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteJSON(w, http.StatusUnauthorized, utils.Response{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req SubmitQuizRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Invalid request body",
		})
		return
	}

	resp, err := h.service.SubmitQuiz(r.Context(), userID, &req)
	if err != nil {
		switch {
		case errors.Is(err, ErrContentIntentRequired):
			utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
				Success: false,
				Error:   "Choose a content intent before completing onboarding",
			})
		case errors.Is(err, ErrAniListRequired):
			utils.WriteJSON(w, http.StatusConflict, utils.Response{
				Success: false,
				Error:   "AniList connection required before completing anime-enabled onboarding",
			})
		default:
			h.logger.Error("failed to submit quiz", "error", err, "user_id", userID)
			utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
				Success: false,
				Error:   "Failed to save quiz responses",
			})
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    resp,
	})
}

// SetNickname updates the user's nickname
func (h *Handler) SetNickname(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteJSON(w, http.StatusUnauthorized, utils.Response{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req SetNicknameRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Invalid request body",
		})
		return
	}

	if req.Nickname == "" {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Nickname cannot be empty",
		})
		return
	}

	if err := h.service.SetNickname(r.Context(), userID, req.Nickname); err != nil {
		h.logger.Error("failed to set nickname", "error", err, "user_id", userID)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to update nickname",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    map[string]string{"message": "Nickname updated"},
	})
}

// GetContentOptions returns intent-specific content options for onboarding quiz grids.
// Required query param: ?content_intent=western_only|anime_only|mixed
func (h *Handler) GetContentOptions(w http.ResponseWriter, r *http.Request) {
	genre := chi.URLParam(r, "genre")
	if genre == "" {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Genre parameter is required",
		})
		return
	}

	intent := ContentIntent(r.URL.Query().Get("content_intent"))
	if !isValidContentIntent(intent) {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "content_intent is required and must be western_only, anime_only, or mixed",
		})
		return
	}

	contentTypes := []string{"movies", "series"}
	if intent == ContentIntentAnimeOnly {
		contentTypes = []string{"anime"}
	} else if intent == ContentIntentMixed {
		contentTypes = []string{"movies", "series", "anime"}
	}

	options, err := h.service.GetMixedContentOptions(r.Context(), genre, intent, contentTypes)
	if err != nil {
		h.logger.Error("failed to get content options", "error", err, "genre", genre, "intent", intent, "types", contentTypes)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to fetch content options",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    GetContentOptionsResponse{Items: options},
	})
}

// SetIntent persists the user's onboarding intent
func (h *Handler) SetIntent(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteJSON(w, http.StatusUnauthorized, utils.Response{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req SetIntentRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{Success: false, Error: "Invalid request body"})
		return
	}
	if !isValidContentIntent(req.ContentIntent) {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{Success: false, Error: "Invalid content_intent"})
		return
	}
	if err := h.service.SetContentIntent(r.Context(), userID, req.ContentIntent); err != nil {
		h.logger.Error("failed to set content intent", "error", err, "user_id", userID)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to update content intent",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    SetIntentResponse{ContentIntent: req.ContentIntent},
	})
}

func isValidContentIntent(intent ContentIntent) bool {
	switch intent {
	case ContentIntentWesternOnly, ContentIntentAnimeOnly, ContentIntentMixed:
		return true
	default:
		return false
	}
}
