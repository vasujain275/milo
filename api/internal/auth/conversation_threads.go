package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

const (
	conversationThreadLifetime = 30 * 24 * time.Hour
	conversationRunLease       = 60 * time.Second
	conversationMaxThreads     = 50
	conversationMaxTurns       = 100
)

type createConversationThreadRequest struct {
	ThreadID string `json:"thread_id"`
}

type conversationThreadSummary struct {
	ThreadID  string     `json:"thread_id"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	LastTurn  *time.Time `json:"last_turn_at"`
	TurnCount int        `json:"turn_count"`
}

type savedConversationTurn struct {
	TurnID              string                        `json:"turn_id"`
	Text                string                        `json:"text"`
	State               string                        `json:"state"`
	Reply               string                        `json:"reply,omitempty"`
	Recommendations     []conversation.Recommendation `json:"recommendations"`
	CreatedAt           time.Time                     `json:"created_at"`
	CompletedAt         *time.Time                    `json:"completed_at,omitempty"`
	Proposal            *conversationProposalDTO      `json:"proposal,omitempty"`
	TasteProposal       *tasteProposalDTO             `json:"taste_proposal,omitempty"`
	NextPickState       string                        `json:"next_pick_state,omitempty"`
	NextPickSource      string                        `json:"next_pick_source,omitempty"`
	NextPickStatus      string                        `json:"next_pick_status,omitempty"`
	NextPickRequestID   string                        `json:"next_pick_request_id,omitempty"`
	modelOutputRedacted bool
}

type conversationThreadDetail struct {
	ThreadID  string                  `json:"thread_id"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
	Turns     []savedConversationTurn `json:"turns"`
}

type conversationRunKey struct {
	userID int64
	thread uuid.UUID
	turn   uuid.UUID
}

func (h *Handler) registerConversationRun(key conversationRunKey, cancel context.CancelFunc) {
	h.conversationRunMu.Lock()
	if h.conversationRuns == nil {
		h.conversationRuns = make(map[conversationRunKey]context.CancelFunc)
	}
	h.conversationRuns[key] = cancel
	h.conversationRunMu.Unlock()
}

func (h *Handler) unregisterConversationRun(key conversationRunKey) {
	h.conversationRunMu.Lock()
	delete(h.conversationRuns, key)
	h.conversationRunMu.Unlock()
}

func (h *Handler) cancelConversationRun(key conversationRunKey) {
	h.conversationRunMu.Lock()
	cancel := h.conversationRuns[key]
	h.conversationRunMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func persistCanceledConversationTurn(ctx context.Context, db *sql.DB, userID int64, threadID, turnID, generation uuid.UUID, requestJSON, requestHash []byte, runToken uuid.UUID, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE public.simkl_conversation_turns SET state='canceled',reply=NULL,recommendations=NULL,lease_until=NULL,completed_at=now(),updated_at=now(),run_token=$1 WHERE simkl_user_id=$2 AND thread_id=$3 AND turn_id=$4 AND state='pending'`, runToken, userID, threadID, turnID)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		inserted, insertErr := tx.ExecContext(ctx, `INSERT INTO public.simkl_conversation_turns(simkl_user_id,thread_id,turn_id,request_hash,request_json,state,run_token,completed_at) VALUES($1,$2,$3,$4,$5,'canceled',$6,now()) ON CONFLICT (simkl_user_id,thread_id,turn_id) DO NOTHING`, userID, threadID, turnID, requestHash, requestJSON, runToken)
		if insertErr != nil {
			return insertErr
		}
		insertedCount, countErr := inserted.RowsAffected()
		if countErr != nil {
			return countErr
		}
		if insertedCount == 1 {
			if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_conversation_threads SET turn_count=turn_count+1 WHERE simkl_user_id=$1 AND id=$2 AND generation=$3`, userID, threadID, generation); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_conversation_threads SET updated_at=$1,expires_at=$2 WHERE simkl_user_id=$3 AND id=$4 AND generation=$5`, now, now.Add(conversationThreadLifetime), userID, threadID, generation); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *Handler) cleanupConversationThreads(ctx context.Context, tx *sql.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx, `WITH expired AS (
		SELECT id FROM public.simkl_conversation_threads
		WHERE simkl_user_id=$1 AND expires_at <= now()
		ORDER BY expires_at LIMIT 100
	) DELETE FROM public.simkl_conversation_threads t USING expired e WHERE t.id=e.id`, userID)
	return err
}

func (h *Handler) CreateConversationThread(w http.ResponseWriter, r *http.Request) {
	var req createConversationThreadRequest
	if decodeBody(r, &req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	id, err := uuid.Parse(req.ThreadID)
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := h.cleanupConversationThreads(r.Context(), tx, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	var owner int64
	var generation uuid.UUID
	var created, updated time.Time
	var count int
	err = tx.QueryRowContext(r.Context(), `SELECT simkl_user_id,generation,created_at,updated_at,turn_count FROM public.simkl_conversation_threads WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &generation, &created, &updated, &count)
	if err == nil {
		if owner != userID {
			writeError(w, http.StatusNotFound, "conversation_thread_not_found")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, conversationThreadSummary{ThreadID: id.String(), CreatedAt: created, UpdatedAt: updated, TurnCount: count})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	var total int
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM public.simkl_conversation_threads WHERE simkl_user_id=$1`, userID).Scan(&total); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if total >= conversationMaxThreads {
		writeError(w, http.StatusConflict, "conversation_thread_limit")
		return
	}
	generation = uuid.New()
	err = tx.QueryRowContext(r.Context(), `INSERT INTO public.simkl_conversation_threads(id,simkl_user_id,generation,expires_at) VALUES($1,$2,$3,$4) RETURNING created_at,updated_at`, id, userID, generation, h.now().Add(conversationThreadLifetime)).Scan(&created, &updated)
	if err != nil {
		// The global UUID key may have been created by another owner concurrently.
		var claimed bool
		_ = h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM public.simkl_conversation_threads WHERE id=$1 AND simkl_user_id<>$2)`, id, userID).Scan(&claimed)
		if claimed {
			writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		} else {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		}
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, conversationThreadSummary{ThreadID: id.String(), CreatedAt: created, UpdatedAt: updated, TurnCount: 0})
}

func (h *Handler) ListConversationThreads(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := h.cleanupConversationThreads(r.Context(), tx, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT t.id,t.created_at,t.updated_at,t.turn_count,
		(SELECT max(x.created_at) FROM public.simkl_conversation_turns x WHERE x.simkl_user_id=t.simkl_user_id AND x.thread_id=t.id)
		FROM public.simkl_conversation_threads t WHERE t.simkl_user_id=$1 ORDER BY t.updated_at DESC,t.id LIMIT $2`, userID, conversationMaxThreads)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	items := make([]conversationThreadSummary, 0)
	for rows.Next() {
		var item conversationThreadSummary
		if err := rows.Scan(&item.ThreadID, &item.CreatedAt, &item.UpdatedAt, &item.TurnCount, &item.LastTurn); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	rows.Close()
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": items})
}

func (h *Handler) GetConversationThread(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	tx, userID, role, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var detail conversationThreadDetail
	var generation uuid.UUID
	err = tx.QueryRowContext(r.Context(), `SELECT id,created_at,updated_at,generation FROM public.simkl_conversation_threads WHERE simkl_user_id=$1 AND id=$2 AND expires_at>now()`, userID, id).Scan(&detail.ThreadID, &detail.CreatedAt, &detail.UpdatedAt, &generation)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT turn_id,request_json,request_json->>'text',state,COALESCE(reply,''),COALESCE(recommendations,'[]'::jsonb),created_at,completed_at FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 ORDER BY created_at,turn_id`, userID, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	detail.Turns = make([]savedConversationTurn, 0)
	savedRequests := make([]conversationTurnRequest, 0)
	for rows.Next() {
		var item savedConversationTurn
		var requestJSON, recommendations []byte
		if err := rows.Scan(&item.TurnID, &requestJSON, &item.Text, &item.State, &item.Reply, &recommendations, &item.CreatedAt, &item.CompletedAt); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if err := json.Unmarshal(recommendations, &item.Recommendations); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if item.Recommendations == nil {
			item.Recommendations = []conversation.Recommendation{}
		}
		var request conversationTurnRequest
		if json.Unmarshal(requestJSON, &request) == nil {
			request.threadID = id
			if _, isNextPick := request.nextPickIntent(); isNextPick && item.State == "completed" {
				item.NextPickState = nextPickState(item.Reply, item.Recommendations)
			}
			redactUnavailableModelTurn(&item, request, h.AIWorkflowsCapability())
		}
		detail.Turns = append(detail.Turns, item)
		savedRequests = append(savedRequests, request)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	rows.Close()
	replayCtx, cancelReplay := context.WithTimeout(r.Context(), tonightAIRequestTimeout)
	defer cancelReplay()
	replayRequest := r.WithContext(replayCtx)
	for i := range detail.Turns {
		turnID, parseErr := uuid.Parse(detail.Turns[i].TurnID)
		if parseErr != nil {
			writeError(w, 503, "conversation_unavailable")
			return
		}
		if err := h.redactRevokedTasteTurn(replayRequest, tx, userID, role, &detail.Turns[i], savedRequests[i]); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if !detail.Turns[i].modelOutputRedacted {
			detail.Turns[i].Proposal, err = h.conversationProposalForTurn(r, tx, userID, id, turnID)
			if err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
			detail.Turns[i].TasteProposal, err = h.tasteProposalForTurn(r, tx, userID, id, turnID, role)
			if err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	for i := range detail.Turns {
		if detail.Turns[i].modelOutputRedacted {
			continue
		}
		if _, isNextPick := savedRequests[i].nextPickIntent(); isNextPick && savedRequests[i].NextPickMode == "ai" {
			if err := h.applyConversationTonightReplay(replayRequest, userID, role, &detail.Turns[i], savedRequests[i]); err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, detail)
}

// redactUnavailableModelTurn uses the immutable request stored with the turn
// to identify model-derived output. Current consent flags must not change the
// provenance classification of an existing idempotent result.
func redactUnavailableModelTurn(item *savedConversationTurn, request conversationTurnRequest, capability AIWorkflowsCapability) {
	if item == nil || item.State != "completed" || capability == AIWorkflowsAvailable || !conversationRoute(request, true).RequiresModel {
		return
	}
	item.State = conversationStateForCapability(capability)
	item.Reply = ""
	item.Recommendations = []conversation.Recommendation{}
	item.Proposal = nil
	item.TasteProposal = nil
	item.NextPickState = ""
	item.modelOutputRedacted = true
}

func (h *Handler) DeleteConversationThread(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(r.Context(), `SELECT turn_id FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 AND state='pending'`, userID, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	var pending []uuid.UUID
	for rows.Next() {
		var turnID uuid.UUID
		if err := rows.Scan(&turnID); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		pending = append(pending, turnID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	rows.Close()
	result, err := tx.ExecContext(r.Context(), `DELETE FROM public.simkl_conversation_threads WHERE simkl_user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	for _, turnID := range pending {
		h.cancelConversationRun(conversationRunKey{userID: userID, thread: id, turn: turnID})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ConversationThreadTurn(w http.ResponseWriter, r *http.Request) {
	parentContext := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, conversationRequestLimit)
	threadID, err := uuid.Parse(chi.URLParam(r, "threadID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	var req conversationTurnRequest
	if decodeBody(r, &req) != nil || len(req.Context) != 0 {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	turnID, err := uuid.Parse(req.TurnID)
	if err != nil || turnID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	req.threadID = threadID
	if err := conversation.ValidateRequest(req.Request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if err := validateConversationTitleQuery(req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if err := validateDiscussionRequest(req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if err := validateNextPick(req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	route := conversationRoute(req, true)
	_, isNextPick := req.nextPickIntent()
	var tonightIntentStarted time.Time
	if req.NextPickMode == "ai" && isNextPick && route.Intent == instructionRecommendation {
		tonightIntentStarted = time.Now()
	}
	if route.RequiresModel && (h.conversation == nil || !h.conversationEnabled || !h.AIWorkflowsAvailable()) {
		capability := h.AIWorkflowsCapability()
		if req.NextPickMode == "ai" && isNextPick && route.Intent == instructionRecommendation {
			h.recommendationTelemetry.recordTonightAIRequest(string(capability), time.Since(tonightIntentStarted), 0, false, 0, 0, false, false)
		}
		writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: conversationStateForCapability(capability), Recommendations: []conversation.Recommendation{}})
		return
	}
	requestContext, cancelRequest := instructionRequestContext(r.Context(), route)
	if req.NextPickMode == "ai" && isNextPick {
		cancelRequest()
		requestContext, cancelRequest = context.WithTimeout(r.Context(), tonightAIRequestTimeout)
	}
	defer cancelRequest()
	r = r.WithContext(withInstructionReadBudget(requestContext))
	req.httpRequest = r

	tx, userID, role, accessToken, err := h.beginLibrarySession(r)
	if err != nil {
		if writeConversationCanceledIfDone(w, r) {
			return
		}
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if err := h.cleanupConversationThreads(r.Context(), tx, userID); err != nil {
		if writeConversationCanceledIfDone(w, r) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	var generation uuid.UUID
	var turnCount int
	if err := tx.QueryRowContext(r.Context(), `SELECT generation,turn_count FROM public.simkl_conversation_threads WHERE simkl_user_id=$1 AND id=$2 AND expires_at>now() FOR UPDATE`, userID, threadID).Scan(&generation, &turnCount); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	} else if err != nil {
		if writeConversationCanceledIfDone(w, r) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if req.NextPickMode == "ai" && isNextPick && h.TonightAICapability() != TonightAIAvailable {
		capability := h.TonightAICapability()
		if route.Intent == instructionRecommendation {
			h.recommendationTelemetry.recordTonightAIRequest(string(capability), time.Since(tonightIntentStarted), 0, false, 0, 0, false, false)
		}
		failed := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse(string(capability)), uuid.Nil)
		writeConversationState(w, http.StatusServiceUnavailable, failed)
		return
	}
	requestJSON, err := json.Marshal(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	hash := sha256.Sum256(requestJSON)
	runToken := uuid.New()
	var priorHash []byte
	var state string
	var lease sql.NullTime
	err = tx.QueryRowContext(r.Context(), `SELECT request_hash,state,lease_until FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3 FOR UPDATE`, userID, threadID, turnID).Scan(&priorHash, &state, &lease)
	var created bool
	if errors.Is(err, sql.ErrNoRows) {
		if turnCount >= conversationMaxTurns {
			writeError(w, http.StatusConflict, "conversation_turn_limit")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO public.simkl_conversation_turns(simkl_user_id,thread_id,turn_id,request_hash,request_json,state,lease_until) VALUES($1,$2,$3,$4,$5,'pending',$6)`, userID, threadID, turnID, hash[:], requestJSON, h.now().Add(conversationRunLease)); err != nil {
			writeError(w, http.StatusConflict, "conversation_turn_conflict")
			return
		}
		created = true
	} else if err != nil {
		if errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			_ = tx.Rollback()
			finalCtx, cancelFinal := context.WithTimeout(context.WithoutCancel(parentContext), 3*time.Second)
			finalizeErr := persistCanceledConversationTurn(finalCtx, h.db, userID, threadID, turnID, generation, requestJSON, hash[:], runToken, h.now())
			cancelFinal()
			if finalizeErr == nil {
				writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
				return
			}
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	} else {
		if !bytes.Equal(priorHash, hash[:]) {
			writeError(w, http.StatusConflict, "conversation_turn_conflict")
			return
		}
		if state != "pending" {
			var stored savedConversationTurn
			var recommendationJSON []byte
			stored.TurnID = turnID.String()
			stored.Text = req.Text
			stored.State = state
			if err := tx.QueryRowContext(r.Context(), `SELECT COALESCE(reply,''),COALESCE(recommendations,'[]'::jsonb),created_at,completed_at FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3`, userID, threadID, turnID).Scan(&stored.Reply, &recommendationJSON, &stored.CreatedAt, &stored.CompletedAt); err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
			_ = json.Unmarshal(recommendationJSON, &stored.Recommendations)
			if stored.Recommendations == nil {
				stored.Recommendations = []conversation.Recommendation{}
			}
			if err := h.redactRevokedTasteTurn(r, tx, userID, role, &stored, req); err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
			if _, isNextPick := req.nextPickIntent(); isNextPick && stored.State == "completed" {
				stored.NextPickState = nextPickState(stored.Reply, stored.Recommendations)
			}
			stored.Proposal, err = h.conversationProposalForTurn(r, tx, userID, threadID, turnID)
			if err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
			stored.TasteProposal, err = h.tasteProposalForTurn(r, tx, userID, threadID, turnID, role)
			if err != nil {
				writeError(w, 503, "conversation_unavailable")
				return
			}
			if err := tx.Commit(); err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
			// Revalidate the cached Tonight receipt after releasing the saved-turn
			// transaction. The validator opens short read transactions of its own.
			if req.NextPickMode == "ai" && isNextPick {
				if err := h.applyConversationTonightReplay(r, userID, role, &stored, req); err != nil {
					writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
					return
				}
			}
			if _, isNextPick := req.nextPickIntent(); isNextPick && stored.State == "completed" {
				stored.NextPickState = nextPickState(stored.Reply, stored.Recommendations)
			}
			writeJSON(w, http.StatusOK, stored)
			return
		}
		if lease.Valid && h.now().Before(lease.Time) {
			if err := tx.Commit(); err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"turn_id": turnID.String(), "state": "pending"})
			return
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_turns SET lease_until=$1,updated_at=now(),run_token=$2 WHERE simkl_user_id=$3 AND thread_id=$4 AND turn_id=$5 AND state='pending' AND lease_until<=now()`, h.now().Add(conversationRunLease), runToken, userID, threadID, turnID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		changed, _ := result.RowsAffected()
		if changed != 1 {
			writeError(w, http.StatusConflict, "conversation_busy")
			return
		}
	}
	finishTimedOutTurn := func() bool {
		if !errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			return false
		}
		_ = tx.Rollback()
		finalCtx, cancelFinal := context.WithTimeout(context.WithoutCancel(parentContext), 3*time.Second)
		finalizeErr := persistCanceledConversationTurn(finalCtx, h.db, userID, threadID, turnID, generation, requestJSON, hash[:], runToken, h.now())
		cancelFinal()
		if finalizeErr != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		} else {
			writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
		}
		return true
	}
	var library []libraryItem
	var signals = make(map[string]int)
	var taste []tasteSignal
	var feedback []directFeedbackSignal
	var tasteEnabled, libraryFresh bool
	var priorContext []model.Message
	_, isNextPick = req.nextPickIntent()
	needsAccountContext := (req.LibraryConsent || req.ContextConsent || (req.Discussion == nil && (h.config.RecommendationRankerEnabled || isNextPick))) && route.Intent != instructionClarify && route.Intent != instructionCancel && route.Intent != instructionUnsupported
	if needsAccountContext {
		err = runInstructionEvidence(r.Context(), func(ctx context.Context) error {
			if req.LibraryConsent {
				snapshot, readErr := readLibrarySnapshot(ctx, tx, userID)
				if readErr != nil {
					return readErr
				}
				library = snapshot.Items
				libraryFresh = librarySnapshotFresh(snapshot, h.now())
				req.discussionLibraryFresh = libraryFresh && discussionLibrarySnapshotFresh(snapshot.LastSuccessAt, h.now())
				for _, item := range library {
					if item.Status == "completed" || item.Status == "watching" {
						signals[item.Type]++
					}
				}
			}
			if req.Discussion == nil {
				if shouldLoadConversationTaste(req) && (h.config.RecommendationRankerEnabled || isNextPick) {
					loadedTaste, enabled, readErr := loadTasteSignals(r.WithContext(ctx), tx, userID, role)
					if readErr != nil {
						return readErr
					}
					taste, tasteEnabled = loadedTaste, enabled
				}
				if h.config.RecommendationRankerEnabled || isNextPick {
					loadedFeedback, readErr := loadDirectFeedbackSignals(ctx, tx, userID, h.now())
					if readErr != nil {
						return readErr
					}
					feedback = loadedFeedback
				}
			}
			if req.ContextConsent {
				tasteMemoryEnabled, tasteErr := requireTasteMemory(r.WithContext(ctx), tx, userID, role)
				if tasteErr != nil {
					return tasteErr
				}
				rows, queryErr := tx.QueryContext(ctx, `SELECT request_json,request_json->>'text',reply FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 AND state='completed' ORDER BY created_at DESC,turn_id DESC LIMIT 2`, userID, threadID)
				if queryErr != nil {
					return queryErr
				}
				var reversed []model.Message
				for rows.Next() {
					var text, reply string
					var previousJSON []byte
					if scanErr := rows.Scan(&previousJSON, &text, &reply); scanErr != nil {
						rows.Close()
						return scanErr
					}
					var previous conversationTurnRequest
					if json.Unmarshal(previousJSON, &previous) == nil && usesRevokedTasteMemory(previous, tasteMemoryEnabled) {
						continue
					}
					reversed = append(reversed, model.Message{Role: "user", Content: text}, model.Message{Role: "assistant", Content: reply})
				}
				if rowsErr := rows.Err(); rowsErr != nil {
					rows.Close()
					return rowsErr
				}
				rows.Close()
				for i := len(reversed) - 2; i >= 0; i -= 2 {
					priorContext = append(priorContext, reversed[i], reversed[i+1])
				}
			}
			return nil
		})
		if err != nil {
			if finishTimedOutTurn() {
				return
			}
			if parentContext.Err() != nil {
				writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
				return
			}
			if writeConversationCanceledIfDone(w, r) {
				return
			}
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	req.Context = priorContext
	if created {
		if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_threads SET turn_count=turn_count+1,updated_at=now(),expires_at=$1 WHERE simkl_user_id=$2 AND id=$3 AND generation=$4`, h.now().Add(conversationThreadLifetime), userID, threadID, generation); err != nil {
			if finishTimedOutTurn() {
				return
			}
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_turns SET run_token=$1 WHERE simkl_user_id=$2 AND thread_id=$3 AND turn_id=$4`, runToken, userID, threadID, turnID); err != nil {
			if finishTimedOutTurn() {
				return
			}
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_threads SET updated_at=now(),expires_at=$1 WHERE simkl_user_id=$2 AND id=$3 AND generation=$4`, h.now().Add(conversationThreadLifetime), userID, threadID, generation); err != nil {
		if finishTimedOutTurn() {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		if finishTimedOutTurn() {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if taste, ok := parseTasteStatement(req.Text); ok && req.NextPick == nil && !(req.Discussion != nil && discussionReaction(req.Text) != "") {
		h.completeTasteStatement(w, r, userID, role, threadID, turnID, generation, runToken, taste)
		return
	}
	key := conversationRunKey{userID: userID, thread: threadID, turn: turnID}
	ctx, cancel := context.WithCancel(r.Context())
	h.registerConversationRun(key, cancel)
	defer func() { cancel(); h.unregisterConversationRun(key) }()
	var graphPersisted bool
	var graphPersistedResult conversationResult
	var graphPersistedPayload any
	persistHook := func(persistCtx context.Context, result conversationResult) (conversationResult, error) {
		persisted, payload, err := h.persistCompletedConversationThreadTurn(persistCtx, r, userID, role, req, threadID, turnID, generation, runToken, result)
		if err != nil {
			return conversationResult{}, err
		}
		graphPersisted = true
		graphPersistedResult = persisted
		graphPersistedPayload = payload
		return persisted, nil
	}
	flowResult, flowErr := h.runConversationWithPersistence(ctx, userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, true, persistHook)
	if flowErr != nil {
		if errors.Is(flowErr, context.Canceled) || errors.Is(flowErr, context.DeadlineExceeded) {
			flowResult = conversationResult{Response: conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}
		} else if errors.Is(flowErr, conversation.ErrInvalidInput) {
			flowResult = conversationResult{Status: http.StatusBadRequest, Code: "invalid_conversation_request"}
		} else {
			flowResult = conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable, Code: "conversation_unavailable"}
		}
	}
	response, status, code := flowResult.Response, flowResult.Status, flowResult.Code
	if graphPersisted {
		if graphPersistedResult.Code != "" {
			writeError(w, graphPersistedResult.Status, graphPersistedResult.Code)
			return
		}
		writeJSON(w, graphPersistedResult.Status, graphPersistedPayload)
		return
	}
	if parentContext.Err() == nil && req.NextPickMode == "ai" && isNextPick && errors.Is(r.Context().Err(), context.DeadlineExceeded) {
		response = conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse("timeout"), uuid.Nil)
		status, code = http.StatusOK, ""
	}
	if code != "" {
		response = conversation.Response{State: "failed", Recommendations: []conversation.Recommendation{}}
		status = http.StatusOK
	}
	if response.State == "unavailable" || response.State == "disabled" || response.State == "failed" {
		response.State = "failed"
	}
	if parentContext.Err() != nil || (response.State == "canceled" && response.NextPickStatus != "timeout") {
		response = conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}
	}
	finalParent := r.Context()
	if errors.Is(parentContext.Err(), context.DeadlineExceeded) || (parentContext.Err() == nil && errors.Is(r.Context().Err(), context.DeadlineExceeded)) {
		// The user is still connected, but the AI request budget elapsed. Finish
		// the already-reserved turn with a short detached write context.
		finalParent = context.WithoutCancel(parentContext)
	}
	finalCtx, finalCancel := context.WithTimeout(finalParent, 3*time.Second)
	defer finalCancel()
	state = response.State
	if state != "completed" && state != "canceled" {
		state = "failed"
	}
	var persistedProposal *conversationProposalDTO
	if state == "completed" && response.Proposal != nil {
		candidate, proposalErr := proposalFromAction(response.Proposal)
		if proposalErr == nil {
			persistedProposal = &candidate
		} else {
			response.Proposal = nil
		}
	}
	finalTx, txErr := h.db.BeginTx(finalCtx, nil)
	if txErr != nil {
		writeError(w, 503, "conversation_unavailable")
		return
	}
	defer func() { _ = finalTx.Rollback() }()
	if response.NextPickStatus != "timeout" && response.NextPickStatus != "canceled" {
		if err := recheckNextPickTaste(r.WithContext(finalCtx), finalTx, userID, role, req, &response); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	state = response.State
	if state != "completed" && state != "canceled" {
		state = "failed"
	}
	var reply any
	if state == "completed" {
		reply = response.Reply
	}
	var recommendations []byte
	if state == "completed" {
		recommendations, _ = json.Marshal(response.Recommendations)
	}
	finalize, err := finalTx.ExecContext(finalCtx, `UPDATE public.simkl_conversation_turns SET state=$1,reply=$2,recommendations=$3,lease_until=NULL,run_token=NULL,updated_at=now(),completed_at=now() WHERE simkl_user_id=$4 AND thread_id=$5 AND turn_id=$6 AND run_token=$7 AND state='pending' AND EXISTS(SELECT 1 FROM public.simkl_conversation_threads t WHERE t.simkl_user_id=$4 AND t.id=$5 AND t.generation=$8) AND EXISTS(SELECT 1 FROM public.milo_sessions s WHERE s.simkl_user_id=$4 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.token_hash=$9) AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=$4) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=$4 AND m.status='active'))`, state, reply, recommendations, userID, threadID, turnID, runToken, generation, sessionHashForRequest(r))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	finalized, err := finalize.RowsAffected()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if finalized == 1 && state == "completed" && response.NextPickSource != "ai" && len(response.Recommendations) > 0 {
		fingerprint := sha256.Sum256([]byte(uuid.NewString()))
		if err := persistConversationImpression(finalCtx, finalTx, userID, role, fingerprint[:], response.Recommendations); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		recommendations, err = json.Marshal(response.Recommendations)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if _, err := finalTx.ExecContext(finalCtx, `UPDATE public.simkl_conversation_turns SET recommendations=$1 WHERE simkl_user_id=$2 AND thread_id=$3 AND turn_id=$4 AND state='completed'`, recommendations, userID, threadID, turnID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	if finalized == 1 && persistedProposal != nil {
		target, _ := json.Marshal(persistedProposal.Target)
		_, err = finalTx.ExecContext(finalCtx, `INSERT INTO public.simkl_conversation_proposals(simkl_user_id,thread_id,turn_id,id,session_hash,action,target,state,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,'pending',$8)`, userID, threadID, turnID, persistedProposal.ID, sessionHashForRequest(r), persistedProposal.Action, target, h.now().Add(conversationProposalLifetime))
		if err != nil {
			writeError(w, 503, "conversation_unavailable")
			return
		}
		persistedProposal.ExpiresAt = h.now().Add(conversationProposalLifetime)
	}
	if finalized == 0 {
		var stored savedConversationTurn
		var recommendationJSON []byte
		stored.TurnID = turnID.String()
		if err := finalTx.QueryRowContext(finalCtx, `SELECT c.state,COALESCE(c.reply,''),COALESCE(c.recommendations,'[]'::jsonb),c.created_at,c.completed_at FROM public.simkl_conversation_turns c JOIN public.simkl_conversation_threads t ON t.simkl_user_id=c.simkl_user_id AND t.id=c.thread_id AND t.generation=$4 AND t.expires_at>now() WHERE c.simkl_user_id=$1 AND c.thread_id=$2 AND c.turn_id=$3 AND EXISTS(SELECT 1 FROM public.milo_sessions s WHERE s.simkl_user_id=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.token_hash=$5) AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=$1) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=$1 AND m.status='active'))`, userID, threadID, turnID, generation, sessionHashForRequest(r)).Scan(&stored.State, &stored.Reply, &recommendationJSON, &stored.CreatedAt, &stored.CompletedAt); errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "conversation_thread_not_found")
			return
		} else if err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if err := json.Unmarshal(recommendationJSON, &stored.Recommendations); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if stored.Recommendations == nil {
			stored.Recommendations = []conversation.Recommendation{}
		}
		if stored.State == "completed" {
			stored.Proposal, err = h.conversationProposalForTurn(r, finalTx, userID, threadID, turnID)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
				return
			}
		}
		if err := finalTx.Commit(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		if stored.State != "completed" {
			stored.Reply = ""
			stored.Recommendations = []conversation.Recommendation{}
		}
		if stored.State == "pending" {
			writeJSON(w, http.StatusAccepted, map[string]any{"turn_id": turnID.String(), "state": "pending"})
			return
		}
		if _, isNextPick := req.nextPickIntent(); isNextPick && stored.State == "completed" {
			stored.NextPickState = nextPickState(stored.Reply, stored.Recommendations)
		}
		writeJSON(w, http.StatusOK, stored)
		return
	}
	if err := finalTx.Commit(); err != nil {
		writeError(w, 503, "conversation_unavailable")
		return
	}
	var storedState string
	if err := h.db.QueryRowContext(finalCtx, `SELECT state FROM public.simkl_conversation_turns WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3`, userID, threadID, turnID).Scan(&storedState); err != nil {
		writeError(w, http.StatusNotFound, "conversation_thread_not_found")
		return
	}
	if storedState != state {
		writeJSON(w, http.StatusOK, map[string]any{"turn_id": turnID.String(), "state": storedState, "reply": "", "recommendations": []conversation.Recommendation{}})
		return
	}
	response.State = state
	result := map[string]any{"turn_id": turnID.String(), "state": response.State, "reply": response.Reply, "recommendations": response.Recommendations, "proposal": persistedProposal}
	if response.NextPickSource != "" {
		result["next_pick_source"] = response.NextPickSource
	}
	if response.NextPickStatus != "" {
		result["next_pick_status"] = response.NextPickStatus
	}
	if response.NextPickRequestID != "" {
		result["next_pick_request_id"] = response.NextPickRequestID
	}
	if _, isNextPick := req.nextPickIntent(); isNextPick && response.State == "completed" {
		result["next_pick_state"] = nextPickState(response.Reply, response.Recommendations)
	}
	writeJSON(w, status, result)
}

// persistCompletedConversationThreadTurn is called by the ordinary-chat graph's
// PersistTurn node after output validation. The reservation transaction has
// already committed before model work, so this transaction is short and never
// encloses a provider call.
func (h *Handler) persistCompletedConversationThreadTurn(ctx context.Context, r *http.Request, userID int64, role string, req conversationTurnRequest, threadID, turnID, generation, runToken uuid.UUID, result conversationResult) (conversationResult, any, error) {
	response := result.Response
	if response.State != "completed" {
		return conversationResult{}, nil, errors.New("saved conversation persistence requires a completed response")
	}
	finalCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	finalRequest := r.WithContext(finalCtx)
	var persistedProposal *conversationProposalDTO
	if response.Proposal != nil {
		candidate, err := proposalFromAction(response.Proposal)
		if err != nil {
			response.Proposal = nil
		} else {
			persistedProposal = &candidate
		}
	}

	tx, err := h.db.BeginTx(finalCtx, nil)
	if err != nil {
		return conversationResult{}, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recheckNextPickTaste(finalRequest, tx, userID, role, req, &response); err != nil {
		return conversationResult{}, nil, err
	}
	recommendations, err := json.Marshal(response.Recommendations)
	if err != nil {
		return conversationResult{}, nil, err
	}
	fingerprint := sha256.Sum256([]byte(uuid.NewString()))
	finalize, err := tx.ExecContext(finalCtx, `UPDATE public.simkl_conversation_turns SET state='completed',reply=$1,recommendations=$2,lease_until=NULL,run_token=NULL,updated_at=now(),completed_at=now() WHERE simkl_user_id=$3 AND thread_id=$4 AND turn_id=$5 AND run_token=$6 AND state='pending' AND EXISTS(SELECT 1 FROM public.simkl_conversation_threads t WHERE t.simkl_user_id=$3 AND t.id=$4 AND t.generation=$7) AND EXISTS(SELECT 1 FROM public.milo_sessions s WHERE s.simkl_user_id=$3 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.token_hash=$8) AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=$3) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=$3 AND m.status='active'))`, response.Reply, recommendations, userID, threadID, turnID, runToken, generation, sessionHashForRequest(finalRequest))
	if err != nil {
		return conversationResult{}, nil, err
	}
	finalized, err := finalize.RowsAffected()
	if err != nil {
		return conversationResult{}, nil, err
	}
	if finalized == 1 && response.NextPickSource != "ai" && len(response.Recommendations) > 0 {
		if err := persistConversationImpression(finalCtx, tx, userID, role, fingerprint[:], response.Recommendations); err != nil {
			return conversationResult{}, nil, err
		}
		recommendations, err = json.Marshal(response.Recommendations)
		if err != nil {
			return conversationResult{}, nil, err
		}
		if _, err := tx.ExecContext(finalCtx, `UPDATE public.simkl_conversation_turns SET recommendations=$1 WHERE simkl_user_id=$2 AND thread_id=$3 AND turn_id=$4 AND state='completed'`, recommendations, userID, threadID, turnID); err != nil {
			return conversationResult{}, nil, err
		}
	}
	if finalized == 1 && persistedProposal != nil {
		target, _ := json.Marshal(persistedProposal.Target)
		expiresAt := h.now().Add(conversationProposalLifetime)
		if _, err = tx.ExecContext(finalCtx, `INSERT INTO public.simkl_conversation_proposals(simkl_user_id,thread_id,turn_id,id,session_hash,action,target,state,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,'pending',$8)`, userID, threadID, turnID, persistedProposal.ID, sessionHashForRequest(finalRequest), persistedProposal.Action, target, expiresAt); err != nil {
			return conversationResult{}, nil, err
		}
		persistedProposal.ExpiresAt = expiresAt
	}
	if finalized == 0 {
		var stored savedConversationTurn
		var recommendationJSON []byte
		stored.TurnID = turnID.String()
		if err := tx.QueryRowContext(finalCtx, `SELECT c.state,COALESCE(c.reply,''),COALESCE(c.recommendations,'[]'::jsonb),c.created_at,c.completed_at FROM public.simkl_conversation_turns c JOIN public.simkl_conversation_threads t ON t.simkl_user_id=c.simkl_user_id AND t.id=c.thread_id AND t.generation=$4 AND t.expires_at>now() WHERE c.simkl_user_id=$1 AND c.thread_id=$2 AND c.turn_id=$3 AND EXISTS(SELECT 1 FROM public.milo_sessions s WHERE s.simkl_user_id=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.token_hash=$5) AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=$1) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=$1 AND m.status='active'))`, userID, threadID, turnID, generation, sessionHashForRequest(finalRequest)).Scan(&stored.State, &stored.Reply, &recommendationJSON, &stored.CreatedAt, &stored.CompletedAt); errors.Is(err, sql.ErrNoRows) {
			return conversationResult{Status: http.StatusNotFound, Code: "conversation_thread_not_found"}, nil, nil
		} else if err != nil {
			return conversationResult{}, nil, err
		}
		if err := json.Unmarshal(recommendationJSON, &stored.Recommendations); err != nil {
			return conversationResult{}, nil, err
		}
		if stored.Recommendations == nil {
			stored.Recommendations = []conversation.Recommendation{}
		}
		if stored.State == "completed" {
			stored.Proposal, err = h.conversationProposalForTurn(finalRequest, tx, userID, threadID, turnID)
			if err != nil {
				return conversationResult{}, nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			return conversationResult{}, nil, err
		}
		if stored.State != "completed" {
			stored.Reply = ""
			stored.Recommendations = []conversation.Recommendation{}
		}
		if stored.State == "pending" {
			return conversationResult{Response: conversation.Response{State: stored.State}, Status: http.StatusAccepted}, map[string]any{"turn_id": turnID.String(), "state": "pending"}, nil
		}
		if _, isNextPick := req.nextPickIntent(); isNextPick && stored.State == "completed" {
			stored.NextPickState = nextPickState(stored.Reply, stored.Recommendations)
		}
		return conversationResult{Response: conversation.Response{State: stored.State, Reply: stored.Reply, Recommendations: stored.Recommendations}, Status: http.StatusOK}, stored, nil
	}
	if err := tx.Commit(); err != nil {
		return conversationResult{}, nil, err
	}
	response.State = "completed"
	payload := map[string]any{"turn_id": turnID.String(), "state": response.State, "reply": response.Reply, "recommendations": response.Recommendations, "proposal": persistedProposal}
	if response.NextPickSource != "" {
		payload["next_pick_source"] = response.NextPickSource
	}
	if response.NextPickStatus != "" {
		payload["next_pick_status"] = response.NextPickStatus
	}
	if response.NextPickRequestID != "" {
		payload["next_pick_request_id"] = response.NextPickRequestID
	}
	if _, isNextPick := req.nextPickIntent(); isNextPick {
		payload["next_pick_state"] = nextPickState(response.Reply, response.Recommendations)
	}
	return conversationResult{Response: response, Status: http.StatusOK}, payload, nil
}

func (h *Handler) redactRevokedTasteTurn(r *http.Request, tx *sql.Tx, userID int64, role string, item *savedConversationTurn, request conversationTurnRequest) error {
	if item == nil || item.State != "completed" {
		return nil
	}
	pick, ok := request.nextPickIntent()
	if !ok || !pick.UseTasteProfile {
		return nil
	}
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil {
		return err
	}
	if enabled {
		return nil
	}
	item.Reply = nextPickUncertainReply
	item.Recommendations = []conversation.Recommendation{}
	item.NextPickState = "uncertain"
	return nil
}

func (h *Handler) applyConversationTonightReplay(r *http.Request, userID int64, role string, item *savedConversationTurn, request conversationTurnRequest) error {
	if item == nil || item.State != "completed" {
		return nil
	}
	if _, ok := request.nextPickIntent(); !ok || request.NextPickMode != "ai" {
		return nil
	}
	response, status := h.conversationTonightReplay(r.Context(), r, request, userID, role)
	requestID, _ := conversationTonightRequestID(request, userID)
	item.NextPickSource = ""
	item.NextPickRequestID = requestID.String()
	item.NextPickStatus = status
	if status == "success" {
		mapped := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, response, requestID)
		item.Reply = mapped.Reply
		item.Recommendations = mapped.Recommendations
		item.NextPickSource = mapped.NextPickSource
		item.NextPickStatus = mapped.NextPickStatus
		item.NextPickState = nextPickState(item.Reply, item.Recommendations)
		return nil
	}
	item.Recommendations = []conversation.Recommendation{}
	failed := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse(status), requestID)
	item.Reply = failed.Reply
	item.NextPickStatus = status
	item.NextPickState = nextPickState(item.Reply, item.Recommendations)
	return nil
}

func usesRevokedTasteMemory(request conversationTurnRequest, enabled bool) bool {
	pick, ok := request.nextPickIntent()
	return !enabled && ok && pick.UseTasteProfile
}

func (h *Handler) CancelConversationThreadTurn(w http.ResponseWriter, r *http.Request) {
	threadID, threadErr := uuid.Parse(chi.URLParam(r, "threadID"))
	turnID, turnErr := uuid.Parse(chi.URLParam(r, "turnID"))
	if threadErr != nil || turnErr != nil {
		writeError(w, http.StatusNotFound, "conversation_turn_not_found")
		return
	}
	tx, userID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_conversation_turns SET state='canceled',lease_until=NULL,run_token=NULL,reply=NULL,recommendations=NULL,updated_at=now(),completed_at=now() WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3 AND state='pending' AND EXISTS(SELECT 1 FROM public.simkl_conversation_threads t WHERE t.simkl_user_id=$1 AND t.id=$2 AND t.expires_at>now())`, userID, threadID, turnID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	var state string
	if changed == 0 {
		if err := tx.QueryRowContext(r.Context(), `SELECT state FROM public.simkl_conversation_turns x JOIN public.simkl_conversation_threads t ON t.id=x.thread_id AND t.simkl_user_id=x.simkl_user_id WHERE x.simkl_user_id=$1 AND x.thread_id=$2 AND x.turn_id=$3 AND t.expires_at>now()`, userID, threadID, turnID).Scan(&state); errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "conversation_turn_not_found")
			return
		} else if err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	} else {
		state = "canceled"
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if state == "canceled" {
		h.cancelConversationRun(conversationRunKey{userID: userID, thread: threadID, turn: turnID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"turn_id": turnID.String(), "state": state})
}

func validateConversationTitleQuery(req conversationTurnRequest) error {
	query := strings.TrimSpace(req.TitleQuery)
	if req.Discussion != nil && (query != "" || req.TitleType != "") {
		return conversation.ErrInvalidInput
	}
	if query != "" && (len(query) < 2 || len(query) > 120 || (req.TitleType != "" && !validSearchType(req.TitleType))) {
		return conversation.ErrInvalidInput
	}
	if query == "" && req.TitleType != "" {
		return conversation.ErrInvalidInput
	}
	return nil
}

func sessionHashForRequest(r *http.Request) []byte {
	hash, err := librarySessionHash(r)
	if err != nil {
		return make([]byte, 32)
	}
	return hash
}
