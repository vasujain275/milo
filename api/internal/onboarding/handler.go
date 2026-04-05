package onboarding

import (
	"net/http"
	"strings"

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
		h.logger.Error("failed to submit quiz", "error", err, "user_id", userID)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to save quiz responses",
		})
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

// GetMovieOptions returns movie/TV/anime options for content grid questions
// Supports multiple types via comma-separated query param: ?types=movies,series,anime
func (h *Handler) GetMovieOptions(w http.ResponseWriter, r *http.Request) {
	genre := chi.URLParam(r, "genre")
	if genre == "" {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Genre parameter is required",
		})
		return
	}

	// Get content types from query parameter
	// Support both "type" (single, backward compat) and "types" (comma-separated)
	typesParam := r.URL.Query().Get("types")
	if typesParam == "" {
		typesParam = r.URL.Query().Get("type")
	}
	if typesParam == "" {
		typesParam = "movies"
	}

	// Parse comma-separated types
	contentTypes := parseContentTypes(typesParam)
	if len(contentTypes) == 0 {
		utils.WriteJSON(w, http.StatusBadRequest, utils.Response{
			Success: false,
			Error:   "Invalid content types. Must include 'movies', 'series', or 'anime'",
		})
		return
	}

	options, err := h.service.GetMixedContentOptions(r.Context(), genre, contentTypes)
	if err != nil {
		h.logger.Error("failed to get content options", "error", err, "genre", genre, "types", contentTypes)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to fetch content options",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    GetMovieOptionsResponse{Movies: options},
	})
}

// parseContentTypes parses comma-separated content types and validates them
func parseContentTypes(param string) []string {
	validTypes := map[string]bool{"movies": true, "series": true, "anime": true}
	var types []string

	for _, t := range strings.Split(param, ",") {
		t = strings.TrimSpace(t)
		if validTypes[t] {
			types = append(types, t)
		}
	}
	return types
}

// MarkProviderConnectionsShown marks the provider connections as shown for the user
func (h *Handler) MarkProviderConnectionsShown(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteJSON(w, http.StatusUnauthorized, utils.Response{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	if err := h.service.MarkProviderConnectionsShown(r.Context(), userID); err != nil {
		h.logger.Error("failed to mark provider connections as shown", "error", err, "user_id", userID)
		utils.WriteJSON(w, http.StatusInternalServerError, utils.Response{
			Success: false,
			Error:   "Failed to update provider connections status",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    map[string]string{"message": "Provider connections marked as shown"},
	})
}
