package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

const tasteProposalLifetime = 2 * time.Minute

type tasteProposalDTO struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	Scope         string    `json:"scope"`
	Key           string    `json:"key"`
	Value         string    `json:"value"`
	Polarity      string    `json:"polarity"`
	PreviousValue *string   `json:"previous_value,omitempty"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type tasteStatement struct {
	kind, value, previous, polarity string
}

var (
	explicitTastePattern   = regexp.MustCompile(`(?i)^i (?:love|like|enjoy|prefer) (.+?)[.!?]?$`)
	avoidTastePattern      = regexp.MustCompile(`(?i)^i (?:hate|avoid|dislike|do not like|don't like) (.+?)[.!?]?$`)
	inferredTastePattern   = regexp.MustCompile(`(?i)^(?:maybe i like|i think i like|i might like) (.+?)[.!?]?$`)
	correctionTastePattern = regexp.MustCompile(`(?i)^i (?:like|love|enjoy) (.+?), but i prefer (.+?)[.!?]?$`)
	temporaryTastePattern  = regexp.MustCompile(`(?i)\b(?:not tonight|for tonight|just tonight|for now|this time only)\b`)
	anchoredTastePattern   = regexp.MustCompile(`(?i)^i (?:love|like|enjoy|prefer|hate|avoid|dislike|do not like|don't like)\b`)
)

var tasteGenreAliases = map[string]string{
	"mystery": "mysteries", "mysteries": "mysteries", "slow mystery": "slow mysteries", "slow mysteries": "slow mysteries",
	"fair-play mystery": "fair-play mysteries", "fair-play mysteries": "fair-play mysteries", "fair play mysteries": "fair-play mysteries",
	"science fiction": "science fiction", "sci-fi": "science fiction", "scifi": "science fiction", "fantasy": "fantasy", "comedy": "comedy",
	"horror": "horror", "thriller": "thriller", "thrillers": "thriller", "romance": "romance", "drama": "drama", "crime": "crime",
	"documentary": "documentary", "documentaries": "documentary", "animation": "animation", "anime": "anime", "action": "action",
	"adventure": "adventure", "history": "history", "biography": "biography", "western": "western", "war": "war", "musical": "musical",
}

func parseTasteStatement(text string) (tasteStatement, bool) {
	text = strings.TrimSpace(text)
	if temporaryTastePattern.MatchString(text) && anchoredTastePattern.MatchString(text) {
		return tasteStatement{kind: "temporary"}, true
	}
	if strings.HasSuffix(text, "?") && (anchoredTastePattern.MatchString(text) || strings.Contains(strings.ToLower(text), "maybe i like ") || strings.Contains(strings.ToLower(text), "i think i like ") || strings.Contains(strings.ToLower(text), "i might like ")) {
		return tasteStatement{kind: "clarification"}, true
	}
	if match := correctionTastePattern.FindStringSubmatch(text); match != nil {
		previous, oldOK := normalizeTasteGenre(match[1])
		value, newOK := normalizeTasteGenre(match[2])
		if oldOK && newOK {
			return tasteStatement{kind: "correction", previous: previous, value: value, polarity: "like"}, true
		}
		return tasteStatement{kind: "clarification"}, true
	}
	for _, candidate := range []struct {
		pattern        *regexp.Regexp
		kind, polarity string
	}{{explicitTastePattern, "explicit", "like"}, {avoidTastePattern, "explicit", "avoid"}, {inferredTastePattern, "inferred", "like"}} {
		if match := candidate.pattern.FindStringSubmatch(text); match != nil {
			value, ok := normalizeTasteGenre(match[1])
			if !ok {
				return tasteStatement{kind: "clarification"}, true
			}
			return tasteStatement{kind: candidate.kind, value: value, polarity: candidate.polarity}, true
		}
	}
	if anchoredTastePattern.MatchString(text) {
		return tasteStatement{kind: "clarification"}, true
	}
	return tasteStatement{}, false
}

func normalizeTasteGenre(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.Trim(value, " \t.,!?;:")
	canonical, ok := tasteGenreAliases[value]
	return canonical, ok
}

func (h *Handler) tasteProposalForTurn(r *http.Request, tx *sql.Tx, userID int64, threadID, turnID uuid.UUID, role string) (*tasteProposalDTO, error) {
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil || !enabled {
		return nil, err
	}
	item, err := scanTasteProposal(tx.QueryRowContext(r.Context(), `SELECT id,kind,scope,preference_key,value,polarity,previous_value,expires_at FROM public.simkl_taste_proposals WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3 AND state='pending'`, userID, threadID, turnID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !h.now().Before(item.ExpiresAt) {
		_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND id=$2 AND state='pending'`, userID, item.ID)
		return nil, err
	}
	return &item, nil
}

type tasteProposalScanner interface{ Scan(...any) error }

func scanTasteProposal(s tasteProposalScanner) (tasteProposalDTO, error) {
	var item tasteProposalDTO
	var previous sql.NullString
	err := s.Scan(&item.ID, &item.Kind, &item.Scope, &item.Key, &item.Value, &item.Polarity, &previous, &item.ExpiresAt)
	if previous.Valid {
		item.PreviousValue = &previous.String
	}
	return item, err
}

func (h *Handler) completeTasteStatement(w http.ResponseWriter, r *http.Request, userID int64, role string, threadID, turnID, generation, runToken uuid.UUID, text string) bool {
	ctx := r.Context()
	var tx *sql.Tx
	var errorCode string
	result, err := runTasteProposalFlow(ctx, text, tasteProposalFlowHooks{
		detectProposalIntent: func(_ context.Context, text string) (tasteStatement, bool, error) {
			statement, matched := parseTasteStatement(text)
			return statement, matched, nil
		},
		extractAllowlistedCandidate: func(_ context.Context, statement tasteStatement) (tasteProposalCandidate, bool, error) {
			candidate, ok := extractAllowlistedTasteCandidate(statement)
			return candidate, ok, nil
		},
		validateSourceAndConsent: func(ctx context.Context, candidate tasteProposalCandidate) (tasteProposalValidation, error) {
			var err error
			tx, err = h.db.BeginTx(ctx, nil)
			if err != nil {
				errorCode = "taste_preferences_unavailable"
				return tasteProposalValidation{}, err
			}
			table := "simkl_members"
			if role == "admin" {
				table = "simkl_admin"
			}
			validation := tasteProposalValidation{Candidate: candidate}
			if err := tx.QueryRowContext(ctx, `SELECT taste_memory_enabled FROM public.`+table+` WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&validation.Enabled); err != nil {
				errorCode = "taste_preferences_unavailable"
				return tasteProposalValidation{}, err
			}
			if validation.Enabled && candidate.Statement.kind == "correction" {
				var id string
				err := tx.QueryRowContext(ctx, `SELECT id::text FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND scope='all' AND preference_key='genre' AND value=$2 AND polarity='like' FOR UPDATE`, userID, candidate.Statement.previous).Scan(&id)
				if errors.Is(err, sql.ErrNoRows) {
					return validation, nil
				}
				if err != nil {
					errorCode = "taste_preferences_unavailable"
					return tasteProposalValidation{}, err
				}
				validation.CorrectionSourceFound = true
				validation.CorrectionPreference = &id
			}
			return validation, nil
		},
		presentProposal: func(ctx context.Context, validation tasteProposalValidation) error {
			defer func() { _ = tx.Rollback() }()
			statement := validation.Candidate.Statement
			reply := "Taste Memory is off. Turn it on in settings if you want me to remember preferences you confirm."
			var proposal *tasteProposalDTO
			if validation.Enabled {
				switch statement.kind {
				case "temporary":
					reply = "Got it. I won’t save that as a preference."
				case "clarification":
					reply = "I’m not sure which specific genre or style you mean. Could you name one?"
				case "correction":
					if !validation.CorrectionSourceFound {
						reply = "I don’t see that active preference to update. Check Taste Memory or tell me what you want to save."
					} else {
						proposal, reply, errorCode = createTasteProposal(ctx, tx, h.now(), userID, threadID, turnID, statement, validation.CorrectionPreference)
					}
				default:
					proposal, reply, errorCode = createTasteProposal(ctx, tx, h.now(), userID, threadID, turnID, statement, nil)
				}
			}
			if errorCode != "" {
				return errors.New("taste proposal persistence failed")
			}
			result, err := tx.ExecContext(ctx, `UPDATE public.simkl_conversation_turns SET state='completed',reply=$1,recommendations='[]'::jsonb,lease_until=NULL,run_token=NULL,updated_at=now(),completed_at=now() WHERE simkl_user_id=$2 AND thread_id=$3 AND turn_id=$4 AND run_token=$5 AND state='pending' AND EXISTS(SELECT 1 FROM public.simkl_conversation_threads t WHERE t.simkl_user_id=$2 AND t.id=$3 AND t.generation=$6) AND EXISTS(SELECT 1 FROM public.milo_sessions s WHERE s.simkl_user_id=$2 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.token_hash=$7)`, reply, userID, threadID, turnID, runToken, generation, sessionHashForRequest(r))
			if err != nil {
				errorCode = "conversation_unavailable"
				return err
			}
			changed, err := result.RowsAffected()
			if err != nil {
				errorCode = "conversation_unavailable"
				return err
			}
			if changed != 1 {
				errorCode = "conversation_turn_conflict"
				return errors.New("conversation turn claim was lost")
			}
			if err := tx.Commit(); err != nil {
				errorCode = "conversation_unavailable"
				return err
			}
			responseBody := map[string]any{"turn_id": turnID.String(), "state": "completed", "reply": reply, "recommendations": []any{}}
			if proposal != nil {
				responseBody["taste_proposal"] = proposal
			}
			writeJSON(w, 200, responseBody)
			return nil
		},
	})
	if err != nil {
		if tx != nil {
			_ = tx.Rollback()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
		} else if errorCode != "" {
			writeError(w, http.StatusServiceUnavailable, errorCode)
		} else {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		}
		return true
	}
	return result.Handled
}

func createTasteProposal(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, threadID, turnID uuid.UUID, statement tasteStatement, preferenceID *string) (*tasteProposalDTO, string, string) {
	id := uuid.New()
	expires := now.Add(tasteProposalLifetime)
	_, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_taste_proposals(id,simkl_user_id,thread_id,turn_id,kind,scope,preference_key,value,polarity,previous_value,preference_id,state,expires_at) VALUES($1,$2,$3,$4,$5,'all','genre',$6,$7,NULLIF($8,''),$9,'pending',$10)`, id, userID, threadID, turnID, statement.kind, statement.value, statement.polarity, statement.previous, preferenceID, expires)
	if err != nil {
		return nil, "", "conversation_unavailable"
	}
	proposal := &tasteProposalDTO{ID: id.String(), Kind: statement.kind, Scope: "all", Key: "genre", Value: statement.value, Polarity: statement.polarity, ExpiresAt: expires}
	if statement.previous != "" {
		previous := statement.previous
		proposal.PreviousValue = &previous
	}
	reply := "I can remember that preference after you confirm."
	if statement.kind == "inferred" {
		reply = "Would you like me to remember this preference? Confirm to save it."
	} else if statement.kind == "correction" {
		reply = "I can update that preference after you confirm."
	}
	return proposal, reply, ""
}

func (h *Handler) ConfirmTasteProposal(w http.ResponseWriter, r *http.Request) {
	h.runTasteProposalAction(w, r, true)
}
func (h *Handler) CancelTasteProposal(w http.ResponseWriter, r *http.Request) {
	h.runTasteProposalAction(w, r, false)
}

func (h *Handler) runTasteProposalAction(w http.ResponseWriter, r *http.Request, confirm bool) {
	threadID, threadErr := uuid.Parse(chi.URLParam(r, "threadID"))
	id, idErr := uuid.Parse(chi.URLParam(r, "proposalID"))
	if threadErr != nil || idErr != nil {
		writeError(w, 404, "taste_proposal_not_found")
		return
	}
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	// Establish that this proposal belongs to the authenticated owner and thread
	// without reading its content. Consent is checked before loading preference data.
	var exists bool
	err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM public.simkl_taste_proposals WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3)`, userID, threadID, id).Scan(&exists)
	if err != nil {
		writeError(w, 503, "taste_preferences_unavailable")
		return
	}
	if !exists {
		writeError(w, 404, "taste_proposal_not_found")
		return
	}
	var enabled bool
	if enabled, err = requireTasteMemory(r, tx, userID, role); err != nil {
		writeError(w, 503, "taste_preferences_unavailable")
		return
	}
	if !enabled {
		writeError(w, 403, "taste_memory_disabled")
		return
	}
	var kind, scope, key, value, polarity, state string
	var previous, prefID sql.NullString
	var expires time.Time
	err = tx.QueryRowContext(r.Context(), `SELECT kind,COALESCE(scope,''),COALESCE(preference_key,''),COALESCE(value,''),COALESCE(polarity,''),previous_value,preference_id::text,state,expires_at FROM public.simkl_taste_proposals WHERE simkl_user_id=$1 AND thread_id=$2 AND id=$3 FOR UPDATE`, userID, threadID, id).Scan(&kind, &scope, &key, &value, &polarity, &previous, &prefID, &state, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "taste_proposal_not_found")
		return
	}
	if err != nil {
		writeError(w, 503, "taste_preferences_unavailable")
		return
	}
	if state == "saved" {
		if err := tx.Commit(); err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		writeJSON(w, 200, map[string]string{"state": "saved"})
		return
	}
	if state == "cancelled" {
		if !confirm {
			if err := tx.Commit(); err != nil {
				writeError(w, 503, "taste_preferences_unavailable")
				return
			}
			writeJSON(w, 200, map[string]string{"state": "cancelled"})
			return
		}
		writeError(w, 409, "taste_proposal_cancelled")
		return
	}
	if !h.now().Before(expires) {
		if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND id=$2`, userID, id); err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		writeError(w, 409, "taste_proposal_expired")
		return
	}
	if !confirm {
		_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND id=$2 AND state='pending'`, userID, id)
		if err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		writeJSON(w, 200, map[string]string{"state": "cancelled"})
		return
	}
	ownerCol := "member_user_id"
	ownerValue := any(userID)
	if role == "admin" {
		ownerCol = "admin_user_id"
	}
	source := "user_explicit"
	if kind == "inferred" {
		source = "confirmed_inference"
	}
	if kind == "correction" {
		source = "user_correction"
	}
	if kind == "correction" {
		if !prefID.Valid || !previous.Valid {
			writeError(w, 409, "taste_preference_stale")
			return
		}
		var sourceID string
		err = tx.QueryRowContext(r.Context(), `SELECT id::text FROM public.simkl_taste_preferences WHERE id=$1 AND simkl_user_id=$2 AND scope=$3 AND preference_key=$4 AND polarity=$5 AND value=$6 FOR UPDATE`, prefID.String, userID, scope, key, polarity, previous.String).Scan(&sourceID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, 409, "taste_preference_stale")
			return
		}
		if err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		var destinationID string
		err = tx.QueryRowContext(r.Context(), `SELECT id::text FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND scope=$2 AND preference_key=$3 AND value=$4 AND id<>$5 FOR UPDATE`, userID, scope, key, value, sourceID).Scan(&destinationID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		staleSource := false
		if errors.Is(err, sql.ErrNoRows) {
			var result sql.Result
			result, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_preferences SET value=$1,polarity=$2,hard=CASE WHEN $2='like' THEN false ELSE hard END,source='user_correction',confidence=NULL,updated_at=now() WHERE id=$3 AND simkl_user_id=$4 AND scope=$5 AND preference_key=$6 AND polarity=$7 AND value=$8`, value, polarity, sourceID, userID, scope, key, polarity, previous.String)
			if err == nil {
				var affected int64
				affected, err = result.RowsAffected()
				staleSource = err == nil && affected != 1
			}
		} else {
			// Keep the existing destination row (and ID), and remove the corrected
			// source fact. The user's confirmed correction determines its polarity.
			_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_preferences SET polarity=$1,hard=CASE WHEN $1='like' THEN false ELSE hard END,source='user_correction',confidence=NULL,updated_at=now() WHERE id=$2 AND simkl_user_id=$3 AND scope=$4 AND preference_key=$5 AND value=$6`, polarity, destinationID, userID, scope, key, value)
			if err == nil {
				var deleted int64
				var result sql.Result
				result, err = tx.ExecContext(r.Context(), `DELETE FROM public.simkl_taste_preferences WHERE id=$1 AND simkl_user_id=$2 AND scope=$3 AND preference_key=$4 AND polarity=$5 AND value=$6`, sourceID, userID, scope, key, polarity, previous.String)
				if err == nil {
					deleted, err = result.RowsAffected()
					staleSource = err == nil && deleted != 1
				}
			}
		}
		if staleSource {
			writeError(w, 409, "taste_preference_stale")
			return
		}
		if err != nil {
			writeTastePreferenceError(w, err)
			return
		}
	} else {
		var exists bool
		if err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND scope=$2 AND preference_key=$3 AND value=$4 AND polarity=$5)`, userID, scope, key, value, polarity).Scan(&exists); err != nil {
			writeError(w, 503, "taste_preferences_unavailable")
			return
		}
		if !exists {
			id := uuid.New()
			var adminID, memberID any
			if ownerCol == "admin_user_id" {
				adminID = ownerValue
			} else {
				memberID = ownerValue
			}
			var confidence any
			if source == "confirmed_inference" {
				confidence = 0.7
			}
			_, err = tx.ExecContext(r.Context(), `INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,admin_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, userID, adminID, memberID, scope, key, value, polarity, source, confidence)
			if err != nil {
				writeTastePreferenceError(w, err)
				return
			}
		}
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='saved',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND id=$2 AND state='pending'`, userID, id)
	if err != nil {
		writeError(w, 503, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, 503, "taste_preferences_unavailable")
		return
	}
	writeJSON(w, 200, map[string]string{"state": "saved"})
}
