package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

const conversationProposalLifetime = 2 * time.Minute

type proposalReservedExecutionKey struct{}

func withProposalReservedExecution(ctx context.Context, operationID string) context.Context {
	return context.WithValue(ctx, proposalReservedExecutionKey{}, operationID)
}

func proposalReservedExecution(ctx context.Context, operationID string) bool {
	return proposalReservedExecutionID(ctx) == operationID && operationID != ""
}

func proposalReservedExecutionID(ctx context.Context) string {
	reserved, _ := ctx.Value(proposalReservedExecutionKey{}).(string)
	return reserved
}

type conversationProposalTarget struct {
	Type          string  `json:"type"`
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Year          *int    `json:"year,omitempty"`
	Status        string  `json:"status,omitempty"`
	CurrentStatus *string `json:"current_status"`
	Numbering     string  `json:"numbering,omitempty"`
	Season        *int    `json:"season,omitempty"`
	Number        int     `json:"number,omitempty"`
	EpisodeTitle  string  `json:"episode_title,omitempty"`
}

type conversationProposalDTO struct {
	ID          string                     `json:"id"`
	State       string                     `json:"state"`
	Action      string                     `json:"action"`
	Target      conversationProposalTarget `json:"target"`
	ExpiresAt   time.Time                  `json:"expires_at"`
	OperationID *string                    `json:"operation_id,omitempty"`
	Outcome     json.RawMessage            `json:"outcome,omitempty"`
}

func proposalFromAction(proposal *conversation.ActionProposal) (conversationProposalDTO, error) {
	if proposal == nil || proposal.Candidate.ID == "" || proposal.Offer.Action == "" {
		return conversationProposalDTO{}, errors.New("invalid action proposal")
	}
	target := conversationProposalTarget{Type: proposal.Candidate.Type, ID: proposal.Candidate.ID, Title: proposal.Candidate.Title, Year: proposal.Candidate.Year, Status: proposal.Offer.Status, CurrentStatus: proposal.Offer.CurrentStatus, Numbering: proposal.Offer.Numbering, Season: proposal.Offer.Season, Number: proposal.Offer.Number, EpisodeTitle: proposal.Offer.EpisodeTitle}
	if target.ActionInvalid() {
		return conversationProposalDTO{}, errors.New("invalid action proposal target")
	}
	return conversationProposalDTO{ID: uuid.NewString(), State: "pending", Action: proposal.Offer.Action, Target: target}, nil
}

func (t conversationProposalTarget) ActionInvalid() bool {
	if t.Type != "movie" && t.Type != "show" && t.Type != "anime" {
		return true
	}
	if len(t.ID) == 0 || len(t.ID) > 20 {
		return true
	}
	if t.Title == "" || len(t.Title) > 200 {
		return true
	}
	return false
}

func (h *Handler) loadConversationProposal(r *http.Request, tx *sql.Tx, userID int64, id uuid.UUID, lock bool) (conversationProposalDTO, []byte, error) {
	query := `SELECT id,state,action,target,session_hash,expires_at,operation_id,outcome FROM public.simkl_conversation_proposals WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3`
	if lock {
		query += ` FOR UPDATE`
	}
	var item conversationProposalDTO
	var target, sessionHash, outcome []byte
	var operationID sql.NullString
	threadID, err := uuid.Parse(chi.URLParam(r, "threadID"))
	if err != nil {
		return item, nil, sql.ErrNoRows
	}
	err = tx.QueryRowContext(r.Context(), query, userID, threadID, id).Scan(&item.ID, &item.State, &item.Action, &target, &sessionHash, &item.ExpiresAt, &operationID, &outcome)
	if err != nil {
		return item, nil, err
	}
	if err := json.Unmarshal(target, &item.Target); err != nil {
		return item, nil, err
	}
	if operationID.Valid {
		item.OperationID = &operationID.String
	}
	if len(outcome) > 0 && string(outcome) != "null" {
		item.Outcome = outcome
	}
	return item, sessionHash, nil
}

func (h *Handler) GetConversationProposal(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "proposalID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	item, hash, err := h.loadConversationProposal(r, tx, userID, id, false)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if !bytes.Equal(hash, sessionHashForRequest(r)) {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	if !h.AIWorkflowsAvailable() {
		h.writeConversationProposalCapabilityError(w)
		return
	}
	if item.State == "pending" && !h.now().Before(item.ExpiresAt) {
		if _, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='expired',updated_at=now() WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3 AND state='pending'`, userID, chi.URLParam(r, "threadID"), id); err != nil {
			writeError(w, 503, "conversation_unavailable")
			return
		}
		item.State = "expired"
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) conversationProposalForTurn(r *http.Request, tx *sql.Tx, userID int64, threadID, turnID uuid.UUID) (*conversationProposalDTO, error) {
	var id uuid.UUID
	err := tx.QueryRowContext(r.Context(), `SELECT id FROM public.simkl_conversation_proposals WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3`, userID, threadID, turnID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item, hash, err := h.loadConversationProposal(r, tx, userID, id, false)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(hash, sessionHashForRequest(r)) {
		return nil, nil
	}
	if item.State == "pending" && !h.now().Before(item.ExpiresAt) {
		if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='expired',updated_at=now() WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3 AND state='pending'`, userID, threadID, turnID); err != nil {
			return nil, err
		}
		item.State = "expired"
	}
	return &item, nil
}

func (h *Handler) ConfirmConversationProposal(w http.ResponseWriter, r *http.Request) {
	h.runConversationProposalAction(w, r, "confirm")
}
func (h *Handler) VerifyConversationProposal(w http.ResponseWriter, r *http.Request) {
	h.runConversationProposalAction(w, r, "verify")
}
func (h *Handler) RetryConversationProposal(w http.ResponseWriter, r *http.Request) {
	h.runConversationProposalAction(w, r, "retry")
}
func (h *Handler) CancelConversationProposal(w http.ResponseWriter, r *http.Request) {
	h.runConversationProposalAction(w, r, "cancel")
}

func (h *Handler) runConversationProposalAction(w http.ResponseWriter, r *http.Request, action string) {
	id, err := uuid.Parse(chi.URLParam(r, "proposalID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	item, sessionHash, err := h.loadConversationProposal(r, tx, userID, id, true)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if !bytes.Equal(sessionHash, sessionHashForRequest(r)) {
		writeError(w, http.StatusNotFound, "conversation_proposal_not_found")
		return
	}
	if action == "cancel" {
		if item.State == "pending" && h.now().Before(item.ExpiresAt) {
			item.State = "canceled"
			_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='canceled',updated_at=now() WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3 AND state='pending'`, userID, chi.URLParam(r, "threadID"), id)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
		} else if item.State == "pending" {
			item.State = "expired"
			_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='expired',updated_at=now() WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3 AND state='pending'`, userID, chi.URLParam(r, "threadID"), id)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, conversationProposalReceipt(item))
		return
	}
	newlyReserved := false
	if action == "confirm" {
		if item.State == "pending" {
			if !h.AIWorkflowsAvailable() {
				h.writeConversationProposalCapabilityError(w)
				return
			}
			consented, consentErr := h.conversationProposalTurnHadLibraryConsent(r, tx, userID, id)
			if consentErr != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
			if !consented {
				writeError(w, http.StatusConflict, "conversation_proposal_consent_required")
				return
			}
			if !h.now().Before(item.ExpiresAt) {
				item.State = "expired"
				_, _ = tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='expired',updated_at=now() WHERE simkl_user_id=$1 AND id=$2 AND state='pending'`, userID, id)
				if err := tx.Commit(); err != nil {
					writeError(w, 503, "conversation_unavailable")
					return
				}
				writeJSON(w, 200, item)
				return
			}
			op := uuid.NewString()
			reservedID, reserved, reserveErr := reserveConversationProposalOperation(r.Context(), tx, userID, item, op)
			if reserveErr != nil {
				if errors.Is(reserveErr, errWatchlistConflict) {
					writeError(w, http.StatusConflict, "conversation_proposal_conflict")
				} else {
					writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				}
				return
			}
			op = reservedID.String()
			item.OperationID = &op
			item.State = "claimed"
			if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state='claimed',operation_id=$1,updated_at=now() WHERE simkl_user_id=$2 AND thread_id=$3 AND id=$4 AND state='pending'`, op, userID, chi.URLParam(r, "threadID"), id); err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
			newlyReserved = reserved
		} else if item.State != "claimed" && item.State != "confirmed" {
			if err := tx.Commit(); err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
			writeJSON(w, 200, h.conversationProposalResponseItem(item))
			return
		}
	}
	if action != "confirm" && item.State != "claimed" && item.State != "confirmed" {
		writeError(w, http.StatusConflict, "conversation_proposal_not_actionable")
		return
	}
	if action == "retry" && item.State != "claimed" && item.State != "confirmed" {
		writeError(w, http.StatusConflict, "conversation_proposal_not_retryable")
		return
	}
	if action == "retry" {
		var prior map[string]any
		if len(item.Outcome) == 0 || json.Unmarshal(item.Outcome, &prior) != nil || prior["can_retry"] != true {
			writeError(w, http.StatusConflict, "conversation_proposal_not_retryable")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 503, "conversation_unavailable")
		return
	}
	callAction := action
	if action == "confirm" {
		if newlyReserved {
			callAction = "submit"
		} else {
			callAction = "verify"
		}
	}
	status, body := h.dispatchConversationProposal(r, item, callAction, newlyReserved)
	if len(body) == 0 {
		body = []byte(`{}`)
	}
	var outcome map[string]any
	_ = json.Unmarshal(body, &outcome)
	state, _ := outcome["state"].(string)
	if action == "confirm" && (state == "accepted" || state == "already_set" || state == "already_watched" || state == "rejected") {
		item.State = "confirmed"
	}
	item.Outcome = body
	if _, err := h.db.ExecContext(r.Context(), `UPDATE public.simkl_conversation_proposals SET state=$1,outcome=$2,updated_at=now() WHERE simkl_user_id=$3 AND thread_id=$4 AND id=$5 AND state IN ('claimed','confirmed')`, item.State, body, userID, chi.URLParam(r, "threadID"), id); err != nil {
		writeError(w, 503, "conversation_unavailable")
		return
	}
	responseItem := h.conversationProposalResponseItem(item)
	writeJSON(w, status, map[string]any{"proposal": responseItem, "outcome": json.RawMessage(body)})
}

func (h *Handler) conversationProposalResponseItem(item conversationProposalDTO) any {
	if h.AIWorkflowsAvailable() {
		return item
	}
	return conversationProposalReceipt(item)
}

func (h *Handler) writeConversationProposalCapabilityError(w http.ResponseWriter) {
	status := h.AIWorkflowsCapability()
	writeError(w, http.StatusServiceUnavailable, "ai_workflows_"+string(status))
}

func (h *Handler) conversationProposalTurnHadLibraryConsent(r *http.Request, tx *sql.Tx, userID int64, proposalID uuid.UUID) (bool, error) {
	var consent bool
	err := tx.QueryRowContext(r.Context(), `SELECT COALESCE((t.request_json->>'library_consent')::boolean,FALSE)
		FROM public.simkl_conversation_proposals p
		JOIN public.simkl_conversation_turns t ON t.simkl_user_id=p.simkl_user_id AND t.thread_id=p.thread_id AND t.turn_id=p.turn_id
		WHERE p.simkl_user_id=$1 AND p.thread_id=$2 AND p.id=$3`, userID, chi.URLParam(r, "threadID"), proposalID).Scan(&consent)
	return consent, err
}

func conversationProposalReceipt(item conversationProposalDTO) map[string]any {
	receipt := map[string]any{"id": item.ID, "state": item.State, "expires_at": item.ExpiresAt}
	if item.OperationID != nil {
		receipt["operation_id"] = *item.OperationID
	}
	return receipt
}

func reserveConversationProposalOperation(ctx context.Context, tx *sql.Tx, userID int64, p conversationProposalDTO, proposedID string) (uuid.UUID, bool, error) {
	proposed, err := uuid.Parse(proposedID)
	if err != nil {
		return uuid.Nil, false, errWatchlistConflict
	}
	itemID, err := parsePositiveSimklID(p.Target.ID)
	if err != nil {
		return uuid.Nil, false, errWatchlistConflict
	}
	if p.Action == "watchlist" {
		if !validWatchlistStatus(p.Target.Type, p.Target.Status) {
			return uuid.Nil, false, errWatchlistConflict
		}
		var expected any
		if p.Target.CurrentStatus != nil {
			if !validWatchlistStatus(p.Target.Type, *p.Target.CurrentStatus) {
				return uuid.Nil, false, errWatchlistConflict
			}
			expected = *p.Target.CurrentStatus
		}
		var existing storedWatchlistOperation
		err = scanWatchlistOperation(tx.QueryRowContext(ctx, `SELECT id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,actual_status,state,retry_at,verified_unset_at FROM public.simkl_watchlist_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND state IN ('submitting','accepted','retryable','temporarily_unavailable','uncertain') FOR UPDATE`, userID, p.Target.Type, itemID), &existing)
		if err == nil {
			wanted := p.Target.CurrentStatus
			if existing.requested != p.Target.Status || !nullableStringEqual(existing.expected, wanted) {
				return uuid.Nil, false, errWatchlistConflict
			}
			return existing.id, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, false, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO public.simkl_watchlist_operations(id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,state) VALUES($1,$2,$3,$4,$5,$6,'submitting')`, proposed, userID, p.Target.Type, itemID, p.Target.Status, expected)
		if err != nil {
			return uuid.Nil, false, err
		}
		return proposed, true, nil
	}
	if p.Action != "episode_watched" || !validWatchedEpisodeRequest(watchedEpisodeRequest{Type: p.Target.Type, ID: p.Target.ID, Numbering: p.Target.Numbering, Season: p.Target.Season, Number: p.Target.Number, Action: "submit"}) {
		return uuid.Nil, false, errWatchlistConflict
	}
	var season any
	if p.Target.Season != nil {
		season = *p.Target.Season
	}
	var existing uuid.UUID
	err = tx.QueryRowContext(ctx, `SELECT id FROM public.simkl_episode_operations WHERE simkl_user_id=$1 AND media_type=$2 AND simkl_item_id=$3 AND numbering=$4 AND COALESCE(season,0)=COALESCE($5::integer,0) AND episode_number=$6 FOR UPDATE`, userID, p.Target.Type, itemID, p.Target.Numbering, season, p.Target.Number).Scan(&existing)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.simkl_episode_operations(id,simkl_user_id,media_type,simkl_item_id,numbering,season,episode_number,state) VALUES($1,$2,$3,$4,$5,$6,$7,'uncertain')`, proposed, userID, p.Target.Type, itemID, p.Target.Numbering, season, p.Target.Number)
	if err != nil {
		return uuid.Nil, false, err
	}
	return proposed, true, nil
}

func parsePositiveSimklID(value string) (int64, error) {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != value {
		return 0, errors.New("invalid SIMKL id")
	}
	return parsed, nil
}

func (h *Handler) dispatchConversationProposal(r *http.Request, p conversationProposalDTO, action string, reserved bool) (int, []byte) {
	var body []byte
	var path string
	if p.Action == "watchlist" {
		path = "/api/v1/watchlist/operations"
		expected := any(nil)
		if p.Target.CurrentStatus != nil {
			expected = *p.Target.CurrentStatus
		}
		body, _ = json.Marshal(watchlistOperationRequest{OperationID: *p.OperationID, Action: action, Type: p.Target.Type, ID: p.Target.ID, Status: p.Target.Status, ExpectedStatus: rawJSONForAction(action, expected)})
	} else {
		path = "/api/v1/episodes/watched"
		body, _ = json.Marshal(watchedEpisodeRequest{Type: p.Target.Type, ID: p.Target.ID, Numbering: p.Target.Numbering, Season: p.Target.Season, Number: p.Target.Number, Action: action})
	}
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	request = request.WithContext(r.Context())
	if reserved && p.OperationID != nil {
		request = request.WithContext(withProposalReservedExecution(request.Context(), *p.OperationID))
	}
	if header := r.Header.Get("Authorization"); header != "" {
		request.Header.Set("Authorization", header)
	}
	request.Header.Set("Content-Type", "application/json")
	routeCtx := chi.NewRouteContext()
	if p.Action == "watchlist" {
		routeCtx.URLParams.Add("operationID", *p.OperationID)
	}
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeCtx))
	recorder := httptest.NewRecorder()
	if p.Action == "watchlist" {
		h.WatchlistOperation(recorder, request)
	} else {
		h.WatchEpisode(recorder, request)
	}
	return recorder.Code, recorder.Body.Bytes()
}

func rawJSONForAction(action string, value any) json.RawMessage {
	if action != "submit" {
		return nil
	}
	data, _ := json.Marshal(value)
	return data
}
