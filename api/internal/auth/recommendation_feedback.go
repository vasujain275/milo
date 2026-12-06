package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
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

type feedbackMutationRequest struct {
	RequestID   string  `json:"request_id"`
	MediaType   string  `json:"media_type"`
	SimklItemID string  `json:"simkl_item_id"`
	Action      string  `json:"action,omitempty"`
	Reason      *string `json:"reason,omitempty"`
}

type feedbackReadResponse struct {
	CandidateImpressionID string    `json:"candidate_impression_id"`
	MediaType             string    `json:"media_type"`
	SimklItemID           string    `json:"simkl_item_id"`
	Action                string    `json:"action"`
	Reason                *string   `json:"reason,omitempty"`
	Scope                 string    `json:"scope"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
	ExpiresAt             time.Time `json:"expires_at"`
}

type feedbackRevisionResponse struct {
	RequestID             string    `json:"request_id"`
	CandidateImpressionID string    `json:"candidate_impression_id"`
	Operation             string    `json:"operation"`
	Action                string    `json:"action"`
	Scope                 string    `json:"scope"`
	UpdatedAt             time.Time `json:"updated_at"`
	ExpiresAt             time.Time `json:"expires_at"`
}

type feedbackFingerprint struct {
	Operation string  `json:"operation"`
	Candidate string  `json:"candidate_impression_id"`
	MediaType string  `json:"media_type"`
	ItemID    int64   `json:"simkl_item_id"`
	Action    string  `json:"action,omitempty"`
	Reason    *string `json:"reason,omitempty"`
}

type feedbackReceipt struct {
	Operation string          `json:"operation"`
	Response  json.RawMessage `json:"response"`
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_feedback_requests WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	fingerprint, err := h.feedbackRequestFingerprint("post", candidateID, req.MediaType, itemID, req.Action, req.Reason)
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if replay, found, err := feedbackRequestReceipt(ctx, tx, userID, requestID, fingerprint); err != nil {
		writeFeedbackReceiptError(w, err)
		return
	} else if found {
		if replay.Operation != "post" {
			writeError(w, http.StatusConflict, "feedback_request_conflict")
			return
		}
		if err := tx.Commit(); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		var response recommendationFeedbackResponse
		if json.Unmarshal(replay.Response, &response) != nil {
			writeFeedbackUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	var priorCandidate uuid.UUID
	var priorMedia, priorAction, priorScope string
	var priorItem int64
	var priorReason sql.NullString
	var priorExpiry, priorParentExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT f.candidate_impression_id,f.media_type,f.simkl_item_id,f.action,f.reason,f.scope,f.expires_at,i.expires_at
FROM public.simkl_recommendation_feedback f
JOIN public.simkl_tonight_impression_cards c ON c.simkl_user_id=f.simkl_user_id AND c.id=f.candidate_impression_id
JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
WHERE f.simkl_user_id=$1 AND f.request_id=$2`, userID, requestID).Scan(&priorCandidate, &priorMedia, &priorItem, &priorAction, &priorReason, &priorScope, &priorExpiry, &priorParentExpiry)
	if err == nil {
		if priorCandidate != candidateID || priorMedia != req.MediaType || priorItem != itemID || priorAction != req.Action || priorReason.Valid != (req.Reason != nil) || priorReason.Valid && priorReason.String != *req.Reason {
			writeError(w, http.StatusConflict, "feedback_request_conflict")
			return
		}
		response := recommendationFeedbackResponse{RequestID: requestID.String(), CandidateImpressionID: candidateID.String(), Action: priorAction, Scope: priorScope, ExpiresAt: priorExpiry.UTC()}
		if err := insertFeedbackReceipt(ctx, tx, userID, requestID, candidateID, "post", fingerprint, response, priorParentExpiry); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		if err := tx.Commit(); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, response)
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
	response := recommendationFeedbackResponse{RequestID: requestID.String(), CandidateImpressionID: candidateID.String(), Action: req.Action, Scope: scope, ExpiresAt: expiresAt}
	if err := insertFeedbackReceipt(ctx, tx, userID, requestID, candidateID, "post", fingerprint, response, parentExpiry); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if err := tx.Commit(); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) GetRecommendationFeedback(w http.ResponseWriter, r *http.Request) {
	candidateID, err := uuid.Parse(chi.URLParam(r, "candidate_impression_id"))
	mediaType := r.URL.Query().Get("media_type")
	itemID, itemErr := strconv.ParseInt(r.URL.Query().Get("simkl_item_id"), 10, 64)
	if err != nil || candidateID == uuid.Nil || !recommendationMediaType(mediaType) || itemErr != nil || itemID <= 0 || strconv.FormatInt(itemID, 10) != r.URL.Query().Get("simkl_item_id") {
		writeError(w, http.StatusBadRequest, "invalid_feedback")
		return
	}
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var response feedbackReadResponse
	var reason sql.NullString
	err = tx.QueryRowContext(r.Context(), `SELECT f.media_type,f.simkl_item_id,f.action,f.reason,f.scope,f.created_at,f.updated_at,f.expires_at
FROM public.simkl_recommendation_feedback f
JOIN public.simkl_tonight_impression_cards c ON c.simkl_user_id=f.simkl_user_id AND c.id=f.candidate_impression_id
JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
WHERE f.simkl_user_id=$1 AND f.candidate_impression_id=$2 AND f.media_type=$3 AND f.simkl_item_id=$4 AND c.media_type=$3 AND c.simkl_item_id=$4
AND f.expires_at>now() AND i.expires_at>now()`, userID, candidateID, mediaType, itemID).Scan(&response.MediaType, &itemID, &response.Action, &reason, &response.Scope, &response.CreatedAt, &response.UpdatedAt, &response.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "feedback_impression_not_found")
		return
	}
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	response.CandidateImpressionID = candidateID.String()
	response.SimklItemID = strconv.FormatInt(itemID, 10)
	if reason.Valid {
		response.Reason = &reason.String
	}
	if err := tx.Commit(); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) ReviseRecommendationFeedback(w http.ResponseWriter, r *http.Request) {
	h.mutateRecommendationFeedback(w, r, "revise")
}

func (h *Handler) DeleteRecommendationFeedback(w http.ResponseWriter, r *http.Request) {
	h.mutateRecommendationFeedback(w, r, "delete")
}

func decodeFeedbackMutation(w http.ResponseWriter, r *http.Request, operation string) (feedbackMutationRequest, uuid.UUID, uuid.UUID, int64, error) {
	var req feedbackMutationRequest
	r.Body = http.MaxBytesReader(w, r.Body, feedbackRequestLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return req, uuid.Nil, uuid.Nil, 0, err
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF || containsJSONNull(value) {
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
	candidateID, err := uuid.Parse(chi.URLParam(r, "candidate_impression_id"))
	if err != nil || candidateID == uuid.Nil || !recommendationMediaType(req.MediaType) {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid candidate identity")
	}
	itemID, err := strconv.ParseInt(req.SimklItemID, 10, 64)
	if err != nil || itemID <= 0 || strconv.FormatInt(itemID, 10) != req.SimklItemID {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid SIMKL item id")
	}
	if operation == "revise" {
		if req.Action != "loved" && req.Action != "not_for_me" && req.Action != "not_tonight" {
			return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid action")
		}
		if req.Reason != nil && (req.Action != "not_for_me" || !validFeedbackReason(*req.Reason)) {
			return req, uuid.Nil, uuid.Nil, 0, errors.New("invalid reason")
		}
	} else if req.Action != "" || req.Reason != nil {
		return req, uuid.Nil, uuid.Nil, 0, errors.New("delete body contains action")
	}
	req.RequestID = requestID.String()
	return req, requestID, candidateID, itemID, nil
}

func (h *Handler) mutateRecommendationFeedback(w http.ResponseWriter, r *http.Request, operation string) {
	req, requestID, candidateID, itemID, err := decodeFeedbackMutation(w, r, operation)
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_feedback_requests WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	fingerprint, err := h.feedbackRequestFingerprint(operation, candidateID, req.MediaType, itemID, req.Action, req.Reason)
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if replay, found, err := feedbackRequestReceipt(ctx, tx, userID, requestID, fingerprint); err != nil {
		writeFeedbackReceiptError(w, err)
		return
	} else if found {
		if replay.Operation != operation {
			writeError(w, http.StatusConflict, "feedback_request_conflict")
			return
		}
		if err := tx.Commit(); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		if operation == "delete" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var response feedbackRevisionResponse
		if json.Unmarshal(replay.Response, &response) != nil {
			writeFeedbackUnavailable(w)
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	var cardMedia string
	var cardItem int64
	var parentControls []byte
	var parentExpiry time.Time
	var source string
	err = tx.QueryRowContext(ctx, `SELECT c.media_type,c.simkl_item_id,i.source,i.controls,i.expires_at
FROM public.simkl_tonight_impression_cards c JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id
WHERE c.simkl_user_id=$1 AND c.id=$2 AND i.expires_at>now()`, userID, candidateID).Scan(&cardMedia, &cardItem, &source, &parentControls, &parentExpiry)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (cardMedia != req.MediaType || cardItem != itemID) {
		writeError(w, http.StatusNotFound, "feedback_impression_not_found")
		return
	}
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	var oldRequest uuid.UUID
	var oldMedia, oldAction, oldScope string
	var oldItem int64
	var oldReason sql.NullString
	var expiresAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT request_id,media_type,simkl_item_id,action,reason,scope,expires_at
FROM public.simkl_recommendation_feedback WHERE simkl_user_id=$1 AND candidate_impression_id=$2 AND expires_at>now() FOR UPDATE`, userID, candidateID).Scan(&oldRequest, &oldMedia, &oldItem, &oldAction, &oldReason, &oldScope, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "feedback_impression_not_found")
		return
	}
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if oldMedia != req.MediaType || oldItem != itemID {
		writeError(w, http.StatusNotFound, "feedback_impression_not_found")
		return
	}
	// Preserve exact POST retries from rows created before mutation receipts existed.
	oldReasonPtr := (*string)(nil)
	if oldReason.Valid {
		oldReasonPtr = &oldReason.String
	}
	legacyFingerprint, err := h.feedbackRequestFingerprint("post", candidateID, oldMedia, oldItem, oldAction, oldReasonPtr)
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	legacyResponse := recommendationFeedbackResponse{RequestID: oldRequest.String(), CandidateImpressionID: candidateID.String(), Action: oldAction, Scope: oldScope, ExpiresAt: expiresAt.UTC()}
	legacyResponseJSON, err := json.Marshal(legacyResponse)
	if err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_recommendation_feedback_requests(simkl_user_id,request_id,candidate_impression_id,operation,request_fingerprint,response,expires_at)
VALUES($1,$2,$3,'post',$4,$5::jsonb,$6) ON CONFLICT (simkl_user_id,request_id) DO NOTHING`, userID, oldRequest, candidateID, legacyFingerprint, legacyResponseJSON, parentExpiry); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	if operation == "delete" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_recommendation_feedback_requests(simkl_user_id,request_id,candidate_impression_id,operation,request_fingerprint,response,expires_at) VALUES($1,$2,$3,'delete',$4,'{}',$5)`, userID, requestID, candidateID, fingerprint, parentExpiry); err != nil {
			writeFeedbackMutationConflict(w, err)
			return
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_recommendation_feedback WHERE simkl_user_id=$1 AND candidate_impression_id=$2`, userID, candidateID); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		if err := tx.Commit(); err != nil {
			writeFeedbackUnavailable(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var controls struct {
		Together bool `json:"together"`
	}
	if source == "tonight" && json.Unmarshal(parentControls, &controls) != nil {
		writeFeedbackUnavailable(w)
		return
	}
	scope := "solo"
	if source == "tonight" && controls.Together {
		scope = "group_session"
	}
	updatedAt := h.now().UTC()
	expiresAt = parentExpiry
	if (req.Action == "not_tonight" || scope == "group_session") && updatedAt.Add(24*time.Hour).Before(expiresAt) {
		expiresAt = updatedAt.Add(24 * time.Hour)
	}
	var resultUpdatedAt, resultExpiry time.Time
	err = tx.QueryRowContext(ctx, `UPDATE public.simkl_recommendation_feedback SET request_id=$3,action=$4,reason=$5,scope=$6,updated_at=$7,expires_at=$8 WHERE simkl_user_id=$1 AND candidate_impression_id=$2 RETURNING updated_at,expires_at`, userID, candidateID, requestID, req.Action, feedbackReason(req.Reason), scope, updatedAt, expiresAt).Scan(&resultUpdatedAt, &resultExpiry)
	if err != nil {
		writeFeedbackMutationConflict(w, err)
		return
	}
	response := feedbackRevisionResponse{RequestID: requestID.String(), CandidateImpressionID: candidateID.String(), Operation: "revise", Action: req.Action, Scope: scope, UpdatedAt: resultUpdatedAt.UTC(), ExpiresAt: resultExpiry.UTC()}
	if err := insertFeedbackReceipt(ctx, tx, userID, requestID, candidateID, "revise", fingerprint, response, parentExpiry); err != nil {
		writeFeedbackMutationConflict(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeFeedbackUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) feedbackRequestFingerprint(operation string, candidate uuid.UUID, media string, item int64, action string, reason *string) ([]byte, error) {
	return tonightFingerprint(h.config.TokenEncryptKey, "recommendation-feedback-"+operation, feedbackFingerprint{Operation: operation, Candidate: candidate.String(), MediaType: media, ItemID: item, Action: action, Reason: reason})
}

func feedbackRequestReceipt(ctx context.Context, tx *sql.Tx, userID int64, requestID uuid.UUID, fingerprint []byte) (feedbackReceipt, bool, error) {
	var receipt feedbackReceipt
	var stored []byte
	err := tx.QueryRowContext(ctx, `SELECT operation,request_fingerprint,response FROM public.simkl_recommendation_feedback_requests WHERE simkl_user_id=$1 AND request_id=$2 AND expires_at>now()`, userID, requestID).Scan(&receipt.Operation, &stored, &receipt.Response)
	if errors.Is(err, sql.ErrNoRows) {
		return receipt, false, nil
	}
	if err != nil {
		return receipt, false, err
	}
	if !bytes.Equal(stored, fingerprint) {
		return receipt, false, errFeedbackRequestConflict
	}
	return receipt, true, nil
}

var errFeedbackRequestConflict = errors.New("feedback request conflict")

func insertFeedbackReceipt(ctx context.Context, tx *sql.Tx, userID int64, requestID, candidate uuid.UUID, operation string, fingerprint []byte, response any, expiry time.Time) error {
	responseJSON, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.simkl_recommendation_feedback_requests(simkl_user_id,request_id,candidate_impression_id,operation,request_fingerprint,response,expires_at) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7)`, userID, requestID, candidate, operation, fingerprint, responseJSON, expiry)
	return err
}

func writeFeedbackMutationConflict(w http.ResponseWriter, err error) {
	var state interface{ SQLState() string }
	if errors.As(err, &state) && state.SQLState() == "23505" {
		writeError(w, http.StatusConflict, "feedback_request_conflict")
		return
	}
	writeFeedbackUnavailable(w)
}

func writeFeedbackReceiptError(w http.ResponseWriter, err error) {
	if errors.Is(err, errFeedbackRequestConflict) {
		writeError(w, http.StatusConflict, "feedback_request_conflict")
		return
	}
	writeFeedbackUnavailable(w)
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
