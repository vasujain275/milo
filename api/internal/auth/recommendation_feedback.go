package auth

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const feedbackRequestLimit = 4 << 10

type recommendationFeedbackRequest struct {
	RequestID             string  `json:"request_id"`
	CandidateImpressionID string  `json:"candidate_impression_id"`
	MediaType             string  `json:"media_type"`
	SimklItemID           string  `json:"simkl_item_id"`
	Action                string  `json:"action"`
	Reason                *string `json:"reason,omitempty"`
}

type recommendationFeedbackResponse struct {
	RequestID             string    `json:"request_id"`
	CandidateImpressionID string    `json:"candidate_impression_id"`
	Action                string    `json:"action"`
	Scope                 string    `json:"scope"`
	ExpiresAt             time.Time `json:"expires_at"`
}

func decodeRecommendationFeedback(w http.ResponseWriter, r *http.Request) (recommendationFeedbackRequest, uuid.UUID, uuid.UUID, int64, error) {
	var req recommendationFeedbackRequest
	r.Body = http.MaxBytesReader(w, r.Body, feedbackRequestLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return req, uuid.Nil, uuid.Nil, 0, err
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&value); err != nil {
		return req, uuid.Nil, uuid.Nil, 0, err
	}
	if decoder.Decode(new(any)) != io.EOF || containsJSONNull(value) {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid JSON body")
	}
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&req); err != nil {
		return req, uuid.Nil, uuid.Nil, 0, err
	}
	requestID, err := uuid.Parse(req.RequestID)
	if err != nil || requestID == uuid.Nil {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid request id")
	}
	candidateID, err := uuid.Parse(req.CandidateImpressionID)
	if err != nil || candidateID == uuid.Nil || !recommendationMediaType(req.MediaType) {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid candidate identity")
	}
	itemID, err := strconv.ParseInt(req.SimklItemID, 10, 64)
	if err != nil || itemID <= 0 || strconv.FormatInt(itemID, 10) != req.SimklItemID {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid SIMKL item id")
	}
	if req.Action != "loved" && req.Action != "not_for_me" && req.Action != "not_tonight" {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid action")
	}
	if req.Reason != nil {
		if req.Action != "not_for_me" || !validFeedbackReason(*req.Reason) {
			return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid reason")
		}
	}
	req.RequestID, req.CandidateImpressionID = requestID.String(), candidateID.String()
	return req, requestID, candidateID, itemID, nil
}

func validFeedbackReason(reason string) bool {
	switch reason {
	case "too_slow", "too_dark", "too_long", "wrong_mood", "not_my_genre":
		return true
	default:
		return false
	}
}

func (h *Handler) SubmitRecommendationFeedback(w http.ResponseWriter, r *http.Request) {
	req, requestID, candidateID, itemID, err := decodeRecommendationFeedback(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_feedback")
		return
	}
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	ctx := r.Context()
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_feedback WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	var priorCandidate uuid.UUID
	var priorMedia, priorAction, priorScope string
	var priorItem int64
	var priorReason sql.NullString
	var priorExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT candidate_impression_id,media_type,simkl_item_id,action,reason,scope,expires_at FROM public.simkl_recommendation_feedback WHERE simkl_user_id=$1 AND request_id=$2`, userID, requestID).Scan(&priorCandidate, &priorMedia, &priorItem, &priorAction, &priorReason, &priorScope, &priorExpiry)
	if err == nil {
		if priorCandidate != candidateID || priorMedia != req.MediaType || priorItem != itemID || priorAction != req.Action || priorReason.Valid != (req.Reason != nil) || priorReason.Valid && priorReason.String != *req.Reason {
			writeError(w, http.StatusConflict, "feedback_request_conflict")
			return
		}
		if err := tx.Commit(); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, recommendationFeedbackResponse{RequestID: requestID.String(), CandidateImpressionID: candidateID.String(), Action: priorAction, Scope: priorScope, ExpiresAt: priorExpiry.UTC()})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeFeedbackUnavailable(w)
		return
	}
	var cardMedia, source string
	var cardItem int64
	var controls []byte
	var parentExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT c.media_type,c.simkl_item_id,i.source,i.controls,i.expires_at FROM public.simkl_tonight_impression_cards c JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id WHERE c.simkl_user_id=$1 AND c.id=$2 AND i.expires_at>now()`, userID, candidateID).Scan(&cardMedia, &cardItem, &source, &controls, &parentExpiry)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (cardMedia != req.MediaType || cardItem != itemID) {
		writeError(w, http.StatusNotFound, "feedback_impression_not_found")
		return
	}
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	var parentControls struct {
		Together bool `json:"together"`
	}
	if source == "tonight" {
		if err := json.Unmarshal(controls, &parentControls); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
	}
	scope := "solo"
	if source == "tonight" && parentControls.Together {
		scope = "group_session"
	}
	expiresAt := parentExpiry.UTC()
	if req.Action == "not_tonight" || scope == "group_session" {
		capExpiry := h.now().UTC().Add(24 * time.Hour)
		if capExpiry.Before(expiresAt) {
			expiresAt = capExpiry
		}
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO public.simkl_recommendation_feedback (simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,reason,scope,created_at,expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now(),$9) RETURNING expires_at`, userID, requestID, candidateID, req.MediaType, itemID, req.Action, feedbackReason(req.Reason), scope, expiresAt).Scan(&expiresAt)
	if err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "23505" {
			writeError(w, http.StatusConflict, "feedback_already_exists")
			return
		}
		writeFeedbackUnavailable(w)
		return
	}
	expiresAt = expiresAt.UTC()
	if err := tx.Commit(); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, recommendationFeedbackResponse{RequestID: requestID.String(), CandidateImpressionID: candidateID.String(), Action: req.Action, Scope: scope, ExpiresAt: expiresAt})
}

func feedbackReason(reason *string) any {
	if reason == nil {
		return nil
	}
	return *reason
}

func writeFeedbackUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "feedback_unavailable")
}
