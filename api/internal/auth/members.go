package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type inviteListItem struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"`
}

func (h *Handler) lookupInvite(ctx context.Context, code string) (string, string) {
	if len(code) < 40 || len(code) > 64 {
		return "", "invalid"
	}
	sum := sha256.Sum256([]byte(code))
	var id, status string
	var expiry time.Time
	err := h.db.QueryRowContext(ctx, `SELECT id,status,expires_at FROM public.simkl_invites WHERE code_hash=$1`, sum[:]).Scan(&id, &status, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "invalid"
	}
	if err != nil {
		return "", "unavailable"
	}
	if status == "revoked" {
		return "", "revoked"
	}
	if status == "used" {
		return "", "used"
	}
	if !h.now().Before(expiry) {
		return "", "expired"
	}
	return id, "active"
}

func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return false
	}
	sum := sha256.Sum256([]byte(token))
	var userID int64
	var role string
	err := h.db.QueryRowContext(r.Context(), `SELECT s.simkl_user_id,CASE WHEN a.simkl_user_id IS NOT NULL THEN 'admin' ELSE 'member' END FROM public.milo_sessions s LEFT JOIN public.simkl_admin a ON a.simkl_user_id=s.simkl_user_id LEFT JOIN public.simkl_members m ON m.simkl_user_id=s.simkl_user_id AND m.status='active' WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND (a.simkl_user_id IS NOT NULL OR m.simkl_user_id IS NOT NULL)`, sum[:]).Scan(&userID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return false
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return false
	}
	if role != "admin" {
		writeError(w, http.StatusForbidden, "admin_required")
		return false
	}
	if err := h.validateProviderSession(r.Context(), sum[:]); err != nil {
		if errors.Is(err, errSessionInvalid) {
			writeError(w, http.StatusUnauthorized, "session_invalid")
		} else {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		}
		return false
	}
	_ = userID
	return true
}

func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id,expires_at,CASE WHEN status='active' AND expires_at<=now() THEN 'expired' ELSE status END FROM public.simkl_invites ORDER BY created_at DESC,id`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	defer rows.Close()
	items := make([]inviteListItem, 0)
	for rows.Next() {
		var item inviteListItem
		if err := rows.Scan(&item.ID, &item.ExpiresAt, &item.Status); err != nil {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": items})
}

func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	code, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	id := uuid.New()
	expires := h.now().Add(inviteLifetime)
	sum := sha256.Sum256([]byte(code))
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var singleton bool
	if err := tx.QueryRowContext(r.Context(), `SELECT singleton FROM public.milo_schema WHERE singleton FOR UPDATE`).Scan(&singleton); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	var recent int
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM public.simkl_invites WHERE created_at>now()-interval '1 hour'`).Scan(&recent); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if recent >= 20 {
		writeError(w, http.StatusTooManyRequests, "invite_rate_limited")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO public.simkl_invites (id,code_hash,status,expires_at) VALUES ($1,$2,'active',$3)`, id, sum[:], expires); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id.String(), "code": code, "expires_at": expires})
}

func (h *Handler) RevokeInvite(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "invite_not_found")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE public.simkl_invites SET status='revoked',revoked_at=now() WHERE id=$1 AND status='active' AND expires_at>now()`, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		writeError(w, http.StatusNotFound, "invite_not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT simkl_user_id::text,name,status FROM public.simkl_members ORDER BY created_at,simkl_user_id`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	defer rows.Close()
	type member struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	items := make([]member, 0)
	for rows.Next() {
		var item member
		if err := rows.Scan(&item.ID, &item.Name, &item.Status); err != nil {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": items})
}

func (h *Handler) RevokeMember(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}
	userID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || userID <= 0 {
		writeError(w, http.StatusNotFound, "member_not_found")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var adminID int64
	if err := tx.QueryRowContext(r.Context(), `SELECT simkl_user_id FROM public.simkl_admin WHERE singleton FOR UPDATE`).Scan(&adminID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	var accessCipher string
	err = tx.QueryRowContext(r.Context(), `SELECT COALESCE(access_token_ciphertext,'') FROM public.simkl_members WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&accessCipher)
	if errors.Is(err, sql.ErrNoRows) || userID == adminID {
		writeError(w, http.StatusNotFound, "member_not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,taste_memory_enabled=FALSE,revoked_at=now(),updated_at=now() WHERE simkl_user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM public.milo_sessions WHERE simkl_user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM public.simkl_taste_preferences WHERE simkl_user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM public.simkl_conversation_threads WHERE simkl_user_id=$1`, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if accessCipher != "" {
		if access, err := h.crypt.Decrypt(accessCipher); err == nil {
			_ = h.provider.revoke(r.Context(), access)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
