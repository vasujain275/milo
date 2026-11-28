package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/crypto"
)

const attemptLifetime = 10 * time.Minute
const sessionLifetime = 30 * 24 * time.Hour

type Handler struct {
	db       *sql.DB
	config   Config
	crypt    *crypto.TokenEncryptor
	provider provider
	now      func() time.Time
}

func NewHandler(db *sql.DB, config Config) (*Handler, error) {
	if db == nil {
		return nil, errors.New("auth database is required")
	}
	if err := config.ValidateBase(); err != nil {
		return nil, err
	}
	enc, err := crypto.NewTokenEncryptor(config.TokenEncryptKey)
	if err != nil {
		return nil, err
	}
	return &Handler{db: db, config: config, crypt: enc, provider: provider{
		clientID: config.ClientID, secret: config.ClientSecret, redirect: config.RedirectURL, endpoints: officialEndpoints,
	}, now: time.Now}, nil
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handler) Instance(w http.ResponseWriter, r *http.Request) {
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM public.simkl_admin WHERE singleton)`).Scan(&exists); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"setup_required": !exists})
}

type createAttemptRequest struct {
	DeviceChallenge string `json:"device_challenge"`
	SetupCredential string `json:"setup_credential"`
}

type createAttemptResponse struct {
	AttemptID        string `json:"attempt_id"`
	AuthorizationURL string `json:"authorization_url"`
}

func (h *Handler) CreateAttempt(w http.ResponseWriter, r *http.Request) {
	var req createAttemptRequest
	if decodeBody(r, &req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	challenge, err := base64.RawURLEncoding.DecodeString(req.DeviceChallenge)
	if err != nil || len(challenge) != sha256.Size || base64.RawURLEncoding.EncodeToString(challenge) != req.DeviceChallenge {
		writeError(w, http.StatusBadRequest, "invalid_device_challenge")
		return
	}
	if err := h.cleanupAttempts(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	var adminExists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM public.simkl_admin WHERE singleton)`).Scan(&adminExists); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	mode := "login"
	if !adminExists {
		if len(h.config.SetupCredential) < 32 || subtle.ConstantTimeCompare([]byte(req.SetupCredential), []byte(h.config.SetupCredential)) != 1 {
			writeError(w, http.StatusForbidden, "setup_credential_invalid")
			return
		}
		mode = "setup"
	}
	id := uuid.New()
	state, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	stateSum := sha256.Sum256([]byte(state))
	authorizationURL, err := h.provider.authorizationURL(state, req.DeviceChallenge)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO public.auth_attempts (id,state_hash,device_challenge,mode,status,expires_at) VALUES ($1,$2,$3,$4,'pending',$5)`, id, stateSum[:], req.DeviceChallenge, mode, h.now().Add(attemptLifetime))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusCreated, createAttemptResponse{AttemptID: id.String(), AuthorizationURL: authorizationURL})
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	issuer := r.URL.Query().Get("iss")
	if state == "" {
		h.writeCallbackResult(w, false)
		return
	}
	stateSum := sha256.Sum256([]byte(state))
	if issuer != simklIssuer {
		h.denyPendingState(r.Context(), stateSum[:])
		h.writeCallbackResult(w, false)
		return
	}
	if providerError := r.URL.Query().Get("error"); providerError != "" {
		_, _ = h.db.ExecContext(r.Context(), `UPDATE public.auth_attempts SET status='denied',authorization_code_ciphertext=NULL WHERE state_hash=$1 AND status='pending' AND expires_at > now()`, stateSum[:])
		h.writeCallbackResult(w, false)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" || len(code) > 4096 {
		h.denyPendingState(r.Context(), stateSum[:])
		h.writeCallbackResult(w, false)
		return
	}
	ciphertext, _, err := h.crypt.Encrypt(code)
	if err != nil {
		h.writeCallbackResult(w, false)
		return
	}
	var mode, verifierCipher string
	err = h.db.QueryRowContext(r.Context(), `UPDATE public.auth_attempts SET status='callback_received', authorization_code_ciphertext=$1 WHERE state_hash=$2 AND status='pending' AND expires_at > now() RETURNING mode,COALESCE(device_verifier_ciphertext,'')`, ciphertext, stateSum[:]).Scan(&mode, &verifierCipher)
	if err != nil {
		h.writeCallbackResult(w, false)
		return
	}
	if mode == "recovery" {
		codeText, codeErr := h.crypt.Decrypt(ciphertext)
		verifier, verifierErr := h.crypt.Decrypt(verifierCipher)
		if codeErr != nil || verifierErr != nil || h.completeRecoveryCallback(r.Context(), stateSum[:], codeText, verifier) != nil {
			h.writeCallbackResult(w, false)
			return
		}
	}
	h.writeCallbackResult(w, true)
}

func (h *Handler) denyPendingState(ctx context.Context, stateHash []byte) {
	_, _ = h.db.ExecContext(ctx, `UPDATE public.auth_attempts SET status='denied',authorization_code_ciphertext=NULL WHERE state_hash=$1 AND status='pending' AND expires_at > now()`, stateHash)
}

func (h *Handler) completeRecoveryCallback(ctx context.Context, stateHash []byte, code, verifier string) error {
	var id uuid.UUID
	if err := h.db.QueryRowContext(ctx, `SELECT id FROM public.auth_attempts WHERE state_hash=$1 AND mode='recovery' AND status='callback_received'`, stateHash).Scan(&id); err != nil {
		return err
	}
	if _, err := h.db.ExecContext(ctx, `UPDATE public.auth_attempts SET status='processing' WHERE id=$1 AND status='callback_received'`, id); err != nil {
		return err
	}
	token, err := h.provider.exchange(ctx, code, verifier)
	if err != nil {
		h.finishAttempt(ctx, id, "denied")
		return err
	}
	userID, err := h.provider.identity(ctx, token.AccessToken)
	if err != nil {
		_ = h.provider.revoke(ctx, token.AccessToken)
		h.finishAttempt(ctx, id, "denied")
		return err
	}
	accessCipher, _, err := h.crypt.Encrypt(token.AccessToken)
	if err != nil {
		h.finishAttempt(ctx, id, "denied")
		return err
	}
	refreshCipher, _, err := h.crypt.Encrypt(token.RefreshToken)
	if err != nil {
		h.finishAttempt(ctx, id, "denied")
		return err
	}
	var oldAccessCipher string
	_ = h.db.QueryRowContext(ctx, `SELECT access_token_ciphertext FROM public.simkl_admin WHERE singleton`).Scan(&oldAccessCipher)
	if err := h.commitIdentity(ctx, id, "recovery", userID, accessCipher, refreshCipher, h.now().Add(time.Duration(token.ExpiresIn)*time.Second), ""); err != nil {
		h.finishAttempt(ctx, id, "denied")
		_ = h.provider.revoke(ctx, token.AccessToken)
		return err
	}
	if oldAccessCipher != "" {
		if oldAccess, err := h.crypt.Decrypt(oldAccessCipher); err == nil {
			_ = h.provider.revoke(ctx, oldAccess)
		}
	}
	return nil
}

func (h *Handler) BeginRecovery(ctx context.Context) (string, error) {
	if err := h.cleanupAttempts(ctx); err != nil {
		return "", err
	}
	verifier, err := randomURLToken(32)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	id := uuid.New()
	state, err := randomURLToken(32)
	if err != nil {
		return "", err
	}
	stateHash := sha256.Sum256([]byte(state))
	verifierCipher, _, err := h.crypt.Encrypt(verifier)
	if err != nil {
		return "", err
	}
	if _, err := h.db.ExecContext(ctx, `INSERT INTO public.auth_attempts (id,state_hash,device_challenge,device_verifier_ciphertext,mode,status,expires_at) VALUES ($1,$2,$3,$4,'recovery','pending',$5)`, id, stateHash[:], challenge, verifierCipher, h.now().Add(attemptLifetime)); err != nil {
		return "", err
	}
	return h.provider.authorizationURL(state, challenge)
}

func (h *Handler) WaitRecovery(ctx context.Context, output io.Writer) error {
	var id uuid.UUID
	if err := h.db.QueryRowContext(ctx, `SELECT id FROM public.auth_attempts WHERE mode='recovery' AND status IN ('pending','callback_received','processing') ORDER BY created_at DESC LIMIT 1`).Scan(&id); err != nil {
		return errors.New("recovery attempt was not created")
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		var status string
		var expires time.Time
		if err := h.db.QueryRowContext(ctx, `SELECT status,expires_at FROM public.auth_attempts WHERE id=$1`, id).Scan(&status, &expires); err != nil {
			return err
		}
		switch status {
		case "complete":
			_, _ = fmt.Fprintln(output, "Admin identity transferred. Sign in again from Milo.")
			return nil
		case "denied":
			return errors.New("SIMKL identity verification failed; the current admin remains unchanged")
		case "expired", "cancelled":
			return errors.New("recovery attempt expired; run milo admin-recover to retry")
		}
		if !h.now().Before(expires) {
			_, _ = h.db.ExecContext(ctx, `UPDATE public.auth_attempts SET status='expired',authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status IN ('pending','callback_received','processing')`, id)
			return errors.New("recovery attempt expired; run milo admin-recover to retry")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (h *Handler) writeCallbackResult(w http.ResponseWriter, ok bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	if ok {
		_, _ = w.Write([]byte("<!doctype html><title>Milo</title><p>Sign-in complete. Return to Milo.</p>"))
	} else {
		_, _ = w.Write([]byte("<!doctype html><title>Milo</title><p>Sign-in could not be completed. Return to Milo.</p>"))
	}
}

type completeRequest struct {
	DeviceVerifier string `json:"device_verifier"`
}

func (h *Handler) CompleteAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "attempt_gone")
		return
	}
	var req completeRequest
	if decodeBody(r, &req) != nil || len(req.DeviceVerifier) < 43 || len(req.DeviceVerifier) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	sum := sha256.Sum256([]byte(req.DeviceVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	tx, err := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	defer func() { _ = tx.Rollback() }()
	var storedChallenge, status, mode, codeCipher string
	var expiry time.Time
	err = tx.QueryRowContext(r.Context(), `SELECT device_challenge,status,mode,COALESCE(authorization_code_ciphertext,''),expires_at FROM public.auth_attempts WHERE id=$1 FOR UPDATE`, id).Scan(&storedChallenge, &status, &mode, &codeCipher, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if subtle.ConstantTimeCompare([]byte(challenge), []byte(storedChallenge)) != 1 {
		writeError(w, http.StatusUnauthorized, "attempt_binding_invalid")
		return
	}
	if !h.now().Before(expiry) {
		_, _ = tx.ExecContext(r.Context(), `UPDATE public.auth_attempts SET status='expired',authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1`, id)
		_ = tx.Commit()
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	if status == "pending" {
		_ = tx.Commit()
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
		return
	}
	if status != "callback_received" {
		if status == "denied" {
			writeError(w, http.StatusConflict, "auth_denied")
		} else if status == "processing" {
			writeError(w, http.StatusConflict, "attempt_conflict")
		} else {
			writeError(w, http.StatusGone, "attempt_gone")
		}
		return
	}
	_, _ = tx.ExecContext(r.Context(), `UPDATE public.auth_attempts SET status='processing' WHERE id=$1`, id)
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	code, err := h.crypt.Decrypt(codeCipher)
	if err != nil {
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusConflict, "auth_denied")
		return
	}
	token, err := h.provider.exchange(r.Context(), code, req.DeviceVerifier)
	if err != nil {
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusConflict, "auth_denied")
		return
	}
	accountID, err := h.provider.identity(r.Context(), token.AccessToken)
	if err != nil {
		_ = h.provider.revoke(r.Context(), token.AccessToken)
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusConflict, "auth_denied")
		return
	}
	accessCipher, _, err := h.crypt.Encrypt(token.AccessToken)
	if err != nil {
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	refreshCipher, _, err := h.crypt.Encrypt(token.RefreshToken)
	if err != nil {
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	sessionToken, err := randomURLToken(32)
	if err != nil {
		h.finishAttempt(r.Context(), id, "denied")
		writeError(w, http.StatusInternalServerError, "auth_unavailable")
		return
	}
	if err := h.commitIdentity(r.Context(), id, mode, accountID, accessCipher, refreshCipher, h.now().Add(time.Duration(token.ExpiresIn)*time.Second), sessionToken); err != nil {
		if errors.Is(err, errAccountConflict) {
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusConflict, "account_conflict")
			return
		} else if errors.Is(err, errAttemptGone) {
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusGone, "attempt_gone")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"session_token": sessionToken})
}

var errAccountConflict = errors.New("account conflict")
var errAttemptGone = errors.New("attempt expired or consumed")

func (h *Handler) commitIdentity(ctx context.Context, id uuid.UUID, mode string, userID int64, accessCipher, refreshCipher string, accessExpiry time.Time, rawSession string) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var attemptStatus string
	var attemptExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT status,expires_at FROM public.auth_attempts WHERE id=$1 FOR UPDATE`, id).Scan(&attemptStatus, &attemptExpiry)
	if err != nil || attemptStatus != "processing" {
		return errAttemptGone
	}
	if !h.now().Before(attemptExpiry) {
		_, _ = tx.ExecContext(ctx, `UPDATE public.auth_attempts SET status='expired',authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status='processing'`, id)
		if err := tx.Commit(); err != nil {
			return err
		}
		return errAttemptGone
	}
	// The permanent singleton row serializes first-admin claims, logins, and
	// recovery transfers even while simkl_admin is still empty.
	var schemaSingleton bool
	if err := tx.QueryRowContext(ctx, `SELECT singleton FROM public.milo_schema WHERE singleton FOR UPDATE`).Scan(&schemaSingleton); err != nil {
		return err
	}
	var currentID int64
	err = tx.QueryRowContext(ctx, `SELECT simkl_user_id FROM public.simkl_admin WHERE singleton FOR UPDATE`).Scan(&currentID)
	if errors.Is(err, sql.ErrNoRows) {
		if mode != "setup" {
			return errAccountConflict
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_admin (singleton,simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES (TRUE,$1,$2,$3,$4)`, userID, accessCipher, refreshCipher, accessExpiry); err != nil {
			return errAccountConflict
		}
	} else if err != nil {
		return err
	} else if mode == "recovery" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_admin SET simkl_user_id=$1,access_token_ciphertext=$2,refresh_token_ciphertext=$3,access_expires_at=$4,updated_at=now() WHERE singleton`, userID, accessCipher, refreshCipher, accessExpiry); err != nil {
			return err
		}
	} else if mode == "login" && currentID == userID {
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_admin SET access_token_ciphertext=$1,refresh_token_ciphertext=$2,access_expires_at=$3,updated_at=now() WHERE singleton`, accessCipher, refreshCipher, accessExpiry); err != nil {
			return err
		}
	} else {
		return errAccountConflict
	}
	if mode == "recovery" {
		_, err = tx.ExecContext(ctx, `UPDATE public.auth_attempts SET status='complete',simkl_user_id=$2,authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status='processing'`, id, userID)
	} else {
		tokenHash := sha256.Sum256([]byte(rawSession))
		_, err = tx.ExecContext(ctx, `INSERT INTO public.milo_sessions (token_hash,simkl_user_id,expires_at) VALUES ($1,$2,$3)`, tokenHash[:], userID, h.now().Add(sessionLifetime))
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE public.auth_attempts SET status='complete',simkl_user_id=$2,authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status='processing'`, id, userID)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (h *Handler) finishAttempt(ctx context.Context, id uuid.UUID, status string) {
	_, _ = h.db.ExecContext(ctx, `UPDATE public.auth_attempts SET status=$2,authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status='processing'`, id, status)
}

func (h *Handler) cleanupAttempts(ctx context.Context) error {
	_, err := h.db.ExecContext(ctx, `WITH expired AS (
		SELECT id FROM public.auth_attempts
		WHERE status IN ('pending','callback_received','processing') AND expires_at<=now()
		ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
	) UPDATE public.auth_attempts a SET status='expired',authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL FROM expired WHERE a.id=expired.id`)
	if err != nil {
		return err
	}
	_, err = h.db.ExecContext(ctx, `WITH old AS (
		SELECT id FROM public.auth_attempts
		WHERE status IN ('complete','denied','cancelled','expired') AND expires_at < now()-interval '1 day'
		ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
	) DELETE FROM public.auth_attempts a USING old WHERE a.id=old.id`)
	return err
}

func (h *Handler) DeleteAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	var req completeRequest
	if decodeBody(r, &req) != nil || req.DeviceVerifier == "" {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	sum := sha256.Sum256([]byte(req.DeviceVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	var stored string
	var expiry time.Time
	err = h.db.QueryRowContext(r.Context(), `SELECT device_challenge,expires_at FROM public.auth_attempts WHERE id=$1`, id).Scan(&stored, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if subtle.ConstantTimeCompare([]byte(challenge), []byte(stored)) != 1 {
		writeError(w, http.StatusUnauthorized, "attempt_binding_invalid")
		return
	}
	if !h.now().Before(expiry) {
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE public.auth_attempts SET status='cancelled',authorization_code_ciphertext=NULL,device_verifier_ciphertext=NULL WHERE id=$1 AND status IN ('pending','callback_received')`, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		writeError(w, http.StatusGone, "attempt_gone")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type sessionResponse struct {
	Role string `json:"role"`
}

func (h *Handler) Session(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return
	}
	sum := sha256.Sum256([]byte(token))
	var valid bool
	err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM public.milo_sessions s JOIN public.simkl_admin a ON a.simkl_user_id=s.simkl_user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now())`, sum[:]).Scan(&valid)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if !valid {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return
	}
	if err := h.validateProviderSession(r.Context(), sum[:]); err != nil {
		if errors.Is(err, errSessionInvalid) {
			writeError(w, http.StatusUnauthorized, "session_invalid")
		} else {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		}
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{Role: "admin"})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return
	}
	sum := sha256.Sum256([]byte(token))
	result, err := h.db.ExecContext(r.Context(), `UPDATE public.milo_sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, sum[:])
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		writeError(w, http.StatusUnauthorized, "session_invalid")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errSessionInvalid = errors.New("SIMKL session is invalid")

func (h *Handler) validateProviderSession(ctx context.Context, tokenHash []byte) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var adminUser int64
	var accessCipher, refreshCipher string
	var accessExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at FROM public.simkl_admin WHERE singleton FOR UPDATE`).Scan(&adminUser, &accessCipher, &refreshCipher, &accessExpiry)
	if err != nil {
		return err
	}
	var sessionUser int64
	var sessionExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,expires_at FROM public.milo_sessions WHERE token_hash=$1 AND revoked_at IS NULL FOR UPDATE`, tokenHash).Scan(&sessionUser, &sessionExpiry)
	if errors.Is(err, sql.ErrNoRows) {
		return errSessionInvalid
	}
	if err != nil {
		return err
	}
	if !h.now().Before(sessionExpiry) {
		return errSessionInvalid
	}
	if adminUser != sessionUser {
		_, _ = tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`)
		if err := tx.Commit(); err != nil {
			return err
		}
		return errSessionInvalid
	}
	accessToken, err := h.crypt.Decrypt(accessCipher)
	if err != nil {
		return err
	}
	if !accessExpiry.After(h.now().Add(2 * time.Minute)) {
		refreshToken, err := h.crypt.Decrypt(refreshCipher)
		if err != nil {
			return err
		}
		newToken, refreshErr := h.provider.refresh(ctx, refreshToken)
		if refreshErr != nil {
			if isProviderUnauthorized(refreshErr) {
				_, _ = tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`)
				if err := tx.Commit(); err != nil {
					return err
				}
				return errSessionInvalid
			}
			return refreshErr
		}
		accessToken = newToken.AccessToken
		newAccess, _, err := h.crypt.Encrypt(newToken.AccessToken)
		if err != nil {
			return err
		}
		newRefresh, _, err := h.crypt.Encrypt(newToken.RefreshToken)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE public.simkl_admin SET access_token_ciphertext=$1,refresh_token_ciphertext=$2,access_expires_at=$3,updated_at=now() WHERE singleton`, newAccess, newRefresh, h.now().Add(time.Duration(newToken.ExpiresIn)*time.Second))
		if err != nil {
			return err
		}
	}
	verifiedUser, verifyErr := h.provider.identity(ctx, accessToken)
	if verifyErr != nil {
		if isProviderUnauthorized(verifyErr) {
			_, _ = tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`)
			if err := tx.Commit(); err != nil {
				return err
			}
			return errSessionInvalid
		}
		return verifyErr
	}
	if verifiedUser != adminUser {
		_, _ = tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`)
		if err := tx.Commit(); err != nil {
			return err
		}
		return errSessionInvalid
	}
	return tx.Commit()
}

func isProviderUnauthorized(err error) bool {
	var statusErr providerHTTPError
	return errors.As(err, &statusErr) && (statusErr.status == http.StatusUnauthorized || statusErr.status == http.StatusForbidden || (statusErr.status == http.StatusBadRequest && statusErr.code == "invalid_grant"))
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.Decode(new(any)) == nil {
		return errors.New("multiple JSON values")
	}
	return nil
}

func bearerToken(r *http.Request) string {
	value := r.Header.Get("Authorization")
	if len(value) < 8 || !strings.EqualFold(value[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(value[7:])
}

func randomURLToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
