package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type tastePreferenceRequest struct {
	Scope        string `json:"scope"`
	Key          string `json:"key"`
	Value        string `json:"value"`
	Polarity     string `json:"polarity"`
	Hard         *bool  `json:"hard,omitempty"`
	Source       string `json:"source"`
	EvidenceType string `json:"evidence_type,omitempty"`
	EvidenceID   *int64 `json:"evidence_id,omitempty"`
}

type tastePreference struct {
	ID           string    `json:"id"`
	Scope        string    `json:"scope"`
	Key          string    `json:"key"`
	Value        string    `json:"value"`
	Polarity     string    `json:"polarity"`
	Hard         bool      `json:"hard"`
	Source       string    `json:"source"`
	EvidenceType *string   `json:"evidence_type"`
	EvidenceID   *int64    `json:"evidence_id"`
	Confidence   *float64  `json:"confidence"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const tastePreferenceLimit = 100

type tasteMemoryRequest struct {
	Enabled *bool `json:"enabled"`
}

func (h *Handler) TasteMemory(w http.ResponseWriter, r *http.Request) {
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	table := "simkl_members"
	if role == "admin" {
		table = "simkl_admin"
	}
	var enabled bool
	if r.Method == http.MethodPut {
		var req tasteMemoryRequest
		if decodeTasteBody(w, r, &req) != nil || req.Enabled == nil {
			writeError(w, http.StatusBadRequest, "invalid_taste_memory")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE public.`+table+` SET taste_memory_enabled=$1 WHERE simkl_user_id=$2`, *req.Enabled, userID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
			return
		}
		if !*req.Enabled {
			if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND state='pending'`, userID); err != nil {
				writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
				return
			}
		}
		enabled = *req.Enabled
	} else if err := tx.QueryRowContext(r.Context(), `SELECT taste_memory_enabled FROM public.`+table+` WHERE simkl_user_id=$1`, userID).Scan(&enabled); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": enabled})
}

func decodeTasteBody(w http.ResponseWriter, r *http.Request, req any) error {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(req); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("multiple JSON values")
	}
	return nil
}

func requireTasteMemory(r *http.Request, tx *sql.Tx, userID int64, role string) (bool, error) {
	table := "simkl_members"
	if role == "admin" {
		table = "simkl_admin"
	}
	var enabled bool
	err := tx.QueryRowContext(r.Context(), `SELECT taste_memory_enabled FROM public.`+table+` WHERE simkl_user_id=$1`, userID).Scan(&enabled)
	return enabled, err
}

func loadTasteSignals(r *http.Request, tx *sql.Tx, userID int64, role string) ([]tasteSignal, bool, error) {
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil || !enabled {
		return nil, enabled, err
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT id::text,scope,preference_key,value,polarity,hard,source,confidence FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND preference_key='genre' ORDER BY created_at,id LIMIT $2`, userID, tastePreferenceLimit)
	if err != nil {
		return nil, enabled, err
	}
	defer rows.Close()
	signals := make([]tasteSignal, 0)
	for rows.Next() {
		var signal tasteSignal
		var confidence sql.NullFloat64
		if err := rows.Scan(&signal.EvidenceID, &signal.Scope, &signal.Kind, &signal.Value, &signal.Polarity, &signal.Hard, &signal.Source, &confidence); err != nil {
			return nil, enabled, err
		}
		signal.Weight = 1
		if signal.Source == "confirmed_inference" {
			signal.Weight = 0.7
			if confidence.Valid {
				signal.Weight *= confidence.Float64
			}
		}
		signals = append(signals, signal)
	}
	return signals, enabled, rows.Err()
}

func (h *Handler) TastePreferences(w http.ResponseWriter, r *http.Request) {
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if !enabled {
		writeError(w, http.StatusForbidden, "taste_memory_disabled")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT id,scope,preference_key,value,polarity,hard,source,evidence_type,evidence_id,confidence,created_at,updated_at FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 ORDER BY created_at,id`, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	defer rows.Close()
	preferences := make([]tastePreference, 0)
	for rows.Next() {
		preference, err := scanTastePreference(rows)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
			return
		}
		preferences = append(preferences, preference)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, preferences)
}

func (h *Handler) CreateTastePreference(w http.ResponseWriter, r *http.Request) {
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if !enabled {
		writeError(w, http.StatusForbidden, "taste_memory_disabled")
		return
	}
	var req tastePreferenceRequest
	if decodeTasteBody(w, r, &req) != nil || !normalizeTastePreference(&req) {
		writeError(w, http.StatusBadRequest, "invalid_taste_preference")
		return
	}
	var count int
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=$1`, userID).Scan(&count); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if count >= tastePreferenceLimit {
		writeError(w, http.StatusConflict, "taste_preference_limit_reached")
		return
	}
	id := uuid.New()
	var adminUserID, memberUserID any
	if role == "admin" {
		adminUserID = userID
	} else {
		memberUserID = userID
	}
	preference, scanErr := scanTastePreference(tx.QueryRowContext(r.Context(), `INSERT INTO public.simkl_taste_preferences (id,simkl_user_id,admin_user_id,member_user_id,scope,preference_key,value,polarity,hard,source,evidence_type,evidence_id) VALUES ($1,$2,$3,$4,$5,$6,lower(btrim($7)),$8,COALESCE($9,false),$10,NULLIF($11,''),$12) RETURNING id,scope,preference_key,value,polarity,hard,source,evidence_type,evidence_id,confidence,created_at,updated_at`, id, userID, adminUserID, memberUserID, req.Scope, req.Key, req.Value, req.Polarity, req.Hard, req.Source, req.EvidenceType, req.EvidenceID))
	if scanErr != nil {
		writeTastePreferenceError(w, scanErr)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, preference)
}

func (h *Handler) UpdateTastePreference(w http.ResponseWriter, r *http.Request) {
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	enabled, err := requireTasteMemory(r, tx, userID, role)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if !enabled {
		writeError(w, http.StatusForbidden, "taste_memory_disabled")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	var req tastePreferenceRequest
	if err != nil || decodeTasteBody(w, r, &req) != nil || !normalizeTastePreference(&req) {
		writeError(w, http.StatusBadRequest, "invalid_taste_preference")
		return
	}
	preference, scanErr := scanTastePreference(tx.QueryRowContext(r.Context(), `UPDATE public.simkl_taste_preferences SET scope=$3,preference_key=$4,value=lower(btrim($5)),polarity=$6,hard=CASE WHEN $10::boolean IS NOT NULL THEN $10 ELSE hard AND $3=scope AND $4=preference_key AND lower(btrim($5))=value AND $6='avoid' AND $4='genre' END,source=$7,evidence_type=NULLIF($8,''),evidence_id=$9,confidence=NULL,updated_at=now() WHERE id=$1 AND simkl_user_id=$2 RETURNING id,scope,preference_key,value,polarity,hard,source,evidence_type,evidence_id,confidence,created_at,updated_at`, id, userID, req.Scope, req.Key, req.Value, req.Polarity, req.Source, req.EvidenceType, req.EvidenceID, req.Hard))
	if errors.Is(scanErr, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "taste_preference_not_found")
		return
	}
	if scanErr != nil {
		writeTastePreferenceError(w, scanErr)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND state='pending'`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, preference)
}

func (h *Handler) DeleteTastePreference(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_taste_preference")
		return
	}
	result, err := tx.ExecContext(r.Context(), `DELETE FROM public.simkl_taste_preferences WHERE id=$1 AND simkl_user_id=$2`, id, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "taste_preference_not_found")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND state='pending'`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteTastePreferences(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM public.simkl_taste_preferences WHERE simkl_user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_taste_proposals SET state='cancelled',scope=NULL,preference_key=NULL,value=NULL,polarity=NULL,previous_value=NULL,preference_id=NULL,updated_at=now() WHERE simkl_user_id=$1 AND state='pending'`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type tastePreferenceScanner interface {
	Scan(...any) error
}

func scanTastePreference(scanner tastePreferenceScanner) (tastePreference, error) {
	var preference tastePreference
	var evidenceType sql.NullString
	var evidenceID sql.NullInt64
	var confidence sql.NullFloat64
	err := scanner.Scan(&preference.ID, &preference.Scope, &preference.Key, &preference.Value, &preference.Polarity, &preference.Hard, &preference.Source, &evidenceType, &evidenceID, &confidence, &preference.CreatedAt, &preference.UpdatedAt)
	if err != nil {
		return tastePreference{}, err
	}
	if evidenceType.Valid {
		preference.EvidenceType = &evidenceType.String
	}
	if evidenceID.Valid {
		preference.EvidenceID = &evidenceID.Int64
	}
	if confidence.Valid {
		preference.Confidence = &confidence.Float64
	}
	return preference, nil
}

func normalizeTastePreference(req *tastePreferenceRequest) bool {
	req.Scope = strings.TrimSpace(strings.ToLower(req.Scope))
	req.Key = strings.TrimSpace(strings.ToLower(req.Key))
	req.Value = strings.ToLower(strings.TrimSpace(req.Value))
	req.Polarity = strings.TrimSpace(strings.ToLower(req.Polarity))
	req.Source = strings.TrimSpace(req.Source)
	req.EvidenceType = strings.TrimSpace(strings.ToLower(req.EvidenceType))
	if len([]rune(req.Value)) == 0 || len([]rune(req.Value)) > 80 || strings.ContainsRune(req.Value, '\x00') {
		return false
	}
	for _, char := range req.Value {
		if unicode.IsControl(char) {
			return false
		}
	}
	if req.Scope != "all" && req.Scope != "movie" && req.Scope != "show" && req.Scope != "anime" {
		return false
	}
	if req.Key != "genre" && req.Key != "tone" && req.Key != "pacing" && req.Key != "runtime" && req.Key != "language" && req.Key != "format" {
		return false
	}
	if req.Polarity != "like" && req.Polarity != "avoid" {
		return false
	}
	if req.Hard != nil && *req.Hard && (req.Key != "genre" || req.Polarity != "avoid") {
		return false
	}
	if req.Source != "user_explicit" && req.Source != "user_correction" {
		return false
	}
	if req.EvidenceType == "" && req.EvidenceID == nil {
		return true
	}
	return (req.EvidenceType == "movie" || req.EvidenceType == "show" || req.EvidenceType == "anime") && req.EvidenceID != nil && *req.EvidenceID > 0
}

func writeTastePreferenceError(w http.ResponseWriter, err error) {
	var state interface{ SQLState() string }
	if errors.As(err, &state) && state.SQLState() == "23505" {
		writeError(w, http.StatusConflict, "taste_preference_conflict")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "taste_preferences_unavailable")
}
