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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
	"github.com/vasujain275/milo/internal/crypto"
)

const attemptLifetime = 10 * time.Minute
const sessionLifetime = 30 * 24 * time.Hour
const inviteLifetime = 24 * time.Hour

type Handler struct {
	db                      *sql.DB
	config                  Config
	crypt                   *crypto.TokenEncryptor
	provider                provider
	speech                  speechClient
	conversation            *conversation.Service
	conversationEnabled     bool
	recommendationTelemetry RecommendationTelemetry
	conversationRunMu       sync.Mutex
	conversationRuns        map[conversationRunKey]context.CancelFunc
	tonightAIMu             sync.Mutex
	tonightAIRequests       map[int64][]time.Time
	tonightAIInstanceStarts []time.Time
	speechMu                sync.Mutex
	speechByAccount         map[int64]*speechAccountLimit
	catalogMu               sync.Mutex
	catalogCache            map[string]catalogCacheEntry
	discoveryMu             sync.Mutex
	discovery               discoveryState
	now                     func() time.Time
}

// DrainRecommendationTelemetry returns and resets process-local recommendation counters.
func (h *Handler) DrainRecommendationTelemetry() []RecommendationTelemetrySnapshot {
	return h.recommendationTelemetry.Drain()
}

type AIWorkflowsCapability string

const (
	AIWorkflowsDisabled      AIWorkflowsCapability = "disabled"
	AIWorkflowsMisconfigured AIWorkflowsCapability = "misconfigured"
	AIWorkflowsAvailable     AIWorkflowsCapability = "available"
)

func (h *Handler) AIWorkflowsCapability() AIWorkflowsCapability {
	if !h.config.AIWorkflowsEnabled {
		return AIWorkflowsDisabled
	}
	if h.conversation == nil || !h.conversationEnabled {
		return AIWorkflowsMisconfigured
	}
	return AIWorkflowsAvailable
}

func (h *Handler) AIWorkflowsAvailable() bool {
	return h.AIWorkflowsCapability() == AIWorkflowsAvailable
}

type TonightAICapability string

const (
	TonightAIDisabled      TonightAICapability = "disabled"
	TonightAIMisconfigured TonightAICapability = "misconfigured"
	TonightAIAvailable     TonightAICapability = "available"
)

func (h *Handler) TonightAICapability() TonightAICapability {
	if !h.config.TonightAIEnabled {
		return TonightAIDisabled
	}
	if h.conversation == nil || !h.conversation.Enabled() || !h.conversationEnabled {
		return TonightAIMisconfigured
	}
	return TonightAIAvailable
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
	h := &Handler{db: db, config: config, crypt: enc, provider: provider{
		clientID: config.ClientID, secret: config.ClientSecret, redirect: config.RedirectURL, endpoints: officialEndpoints,
	}, now: time.Now, speechByAccount: make(map[int64]*speechAccountLimit), catalogCache: make(map[string]catalogCacheEntry), discovery: newDiscoveryState()}
	h.speech = newSpeechClient(config)
	conversationClient, err := model.New(model.Config{Provider: config.ConversationProvider, APIKey: config.ConversationAPIKey, Endpoint: config.ConversationEndpoint, Model: config.ConversationModel})
	if err != nil {
		return nil, err
	}
	h.conversation = conversation.New(conversationClient)
	h.conversationEnabled = config.ConversationProvider != "" && config.ConversationProvider != "disabled"
	return h, nil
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
	conversationMode := h.config.ConversationProvider
	if conversationMode == "" {
		conversationMode = "disabled"
	}
	writeJSON(w, http.StatusOK, map[string]any{"setup_required": !exists, "speech": h.speech.mode, "conversation": conversationMode, "ai_workflows": h.AIWorkflowsCapability(), "tonight_ai": h.TonightAICapability()})
}

type createAttemptRequest struct {
	DeviceChallenge string `json:"device_challenge"`
	SetupCredential string `json:"setup_credential"`
	InviteCode      string `json:"invite_code"`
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
	if req.SetupCredential != "" && req.InviteCode != "" {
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
	var inviteID any
	if !adminExists {
		if req.InviteCode != "" {
			writeError(w, http.StatusForbidden, "invite_invalid")
			return
		}
		if len(h.config.SetupCredential) < 32 || subtle.ConstantTimeCompare([]byte(req.SetupCredential), []byte(h.config.SetupCredential)) != 1 {
			writeError(w, http.StatusForbidden, "setup_credential_invalid")
			return
		}
		mode = "setup"
	} else if req.InviteCode != "" {
		id, status := h.lookupInvite(r.Context(), req.InviteCode)
		if status == "unavailable" {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		if status != "active" {
			writeError(w, http.StatusForbidden, "invite_"+status)
			return
		}
		inviteID = id
		mode = "invite"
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
	if inviteID != nil {
		tx, txErr := h.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if txErr != nil {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		defer func() { _ = tx.Rollback() }()
		var inviteStatus string
		var inviteExpiry time.Time
		txErr = tx.QueryRowContext(r.Context(), `SELECT status,expires_at FROM public.simkl_invites WHERE id=$1 FOR UPDATE`, inviteID).Scan(&inviteStatus, &inviteExpiry)
		if txErr != nil {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		if inviteStatus == "revoked" {
			writeError(w, http.StatusForbidden, "invite_revoked")
			return
		}
		if inviteStatus == "used" {
			writeError(w, http.StatusForbidden, "invite_used")
			return
		}
		if !h.now().Before(inviteExpiry) {
			writeError(w, http.StatusForbidden, "invite_expired")
			return
		}
		var recent int
		if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM public.auth_attempts WHERE invite_id=$1 AND created_at>now()-interval '1 hour'`, inviteID).Scan(&recent); err != nil {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
			return
		}
		if recent >= 10 {
			writeError(w, http.StatusTooManyRequests, "invite_rate_limited")
			return
		}
		_, txErr = tx.ExecContext(r.Context(), `INSERT INTO public.auth_attempts (id,state_hash,device_challenge,mode,status,expires_at,invite_id) VALUES ($1,$2,$3,$4,'pending',$5,$6)`, id, stateSum[:], req.DeviceChallenge, mode, h.now().Add(attemptLifetime), inviteID)
		if txErr == nil {
			txErr = tx.Commit()
		}
		err = txErr
	} else {
		_, err = h.db.ExecContext(r.Context(), `INSERT INTO public.auth_attempts (id,state_hash,device_challenge,mode,status,expires_at,invite_id) VALUES ($1,$2,$3,$4,'pending',$5,$6)`, id, stateSum[:], req.DeviceChallenge, mode, h.now().Add(attemptLifetime), inviteID)
	}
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
	var oldMemberAccess string
	_ = h.db.QueryRowContext(ctx, `SELECT COALESCE(access_token_ciphertext,'') FROM public.simkl_members WHERE simkl_user_id=$1`, userID).Scan(&oldMemberAccess)
	if err := h.commitIdentity(ctx, id, "recovery", userID, "", accessCipher, refreshCipher, h.now().Add(time.Duration(token.ExpiresIn)*time.Second), ""); err != nil {
		h.finishAttempt(ctx, id, "denied")
		_ = h.provider.revoke(ctx, token.AccessToken)
		return err
	}
	if oldAccessCipher != "" {
		if oldAccess, err := h.crypt.Decrypt(oldAccessCipher); err == nil {
			_ = h.provider.revoke(ctx, oldAccess)
		}
	}
	if oldMemberAccess != "" {
		if oldAccess, err := h.crypt.Decrypt(oldMemberAccess); err == nil {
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
	result := callbackFailurePage
	if ok {
		result = callbackSuccessPage
	}
	_, _ = io.WriteString(w, result)
}

const callbackPageStyles = `
<style>
:root{color-scheme:dark;font-family:Inter,"Segoe UI",sans-serif;background:#0e0e0e;color:#fff;font-synthesis:none;text-rendering:optimizeLegibility;-webkit-font-smoothing:antialiased}
*{box-sizing:border-box}
body{min-height:100vh;margin:0;display:grid;place-items:center;padding:24px;background:radial-gradient(ellipse at 50% 40%,#182335 0%,#101114 35%,#0e0e0e 70%)}
main{width:min(100%,440px);padding:48px 36px 40px;text-align:center;border:1px solid #292a2d;border-radius:28px;background:linear-gradient(160deg,#171819eF,#111213f5);box-shadow:0 32px 100px #0009;animation:arrive .65s cubic-bezier(.2,.8,.2,1) both}
.wordmark{margin:0 0 42px;font-size:20px;font-weight:700;letter-spacing:.15em}.dot{color:#4ade80}
.mark{width:76px;height:76px;margin:0 auto 25px;display:grid;place-items:center;border:1px solid #84adff55;border-radius:50%;color:#84adff;background:radial-gradient(circle,#84adff20,#84adff05 68%);box-shadow:0 0 42px #84adff15;animation:glow 2.8s ease-in-out infinite alternate}
.mark svg{width:33px;height:33px}
.failure .mark{border-color:#ff9c8255;color:#ff9c82;background:radial-gradient(circle,#ff9c8218,#ff9c8205 68%);box-shadow:0 0 42px #ff9c8212}
h1{margin:0;font-size:25px;font-weight:650;letter-spacing:-.035em;line-height:1.25}
.message{margin:12px 0 0;color:#adadad;font-size:15px;line-height:1.65}
.return{display:flex;align-items:center;justify-content:center;gap:10px;margin:29px 0 0;color:#d7e3ff;font-size:14px;font-weight:600}
.return svg{width:18px;height:18px;color:#84adff}
.hint{margin:12px 0 0;color:#929292;font-size:13px;line-height:1.55}
@keyframes arrive{from{opacity:0;transform:translateY(10px)}to{opacity:1;transform:translateY(0)}}
@keyframes glow{from{filter:brightness(.85)}to{filter:brightness(1.15)}}
@media(max-width:480px){main{padding:39px 24px 32px;border-radius:24px}.wordmark{margin-bottom:35px}h1{font-size:23px}}
@media(prefers-reduced-motion:reduce){*,*::before,*::after{animation-duration:.01ms!important;animation-iteration-count:1!important;scroll-behavior:auto!important;transition-duration:.01ms!important}}
</style>`

const callbackSuccessPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="theme-color" content="#0e0e0e"><title>SIMKL approved · Milo</title>` + callbackPageStyles + `</head>
<body><main aria-labelledby="title"><p class="wordmark">milo<span class="dot">.</span></p>
<div class="mark" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="m6 12.5 4 4 8-9" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg></div>
<h1 id="title">SIMKL approved access</h1><p class="message">Milo is finishing your sign-in.</p>
<div class="return"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M12 5v14m-6-6 6 6 6-6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg><span>Switch back to Milo</span></div>
<p class="hint">Your account will connect when sign-in finishes in the app.</p></main></body></html>`

const callbackFailurePage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="theme-color" content="#0e0e0e"><title>Sign-in incomplete · Milo</title>` + callbackPageStyles + `</head>
<body><main class="failure" aria-labelledby="title"><p class="wordmark">milo<span class="dot">.</span></p>
<div class="mark" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M12 8v5m0 3.5v.01M10.3 3.9 2.7 17a2 2 0 0 0 1.7 3h15.2a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg></div>
<h1 id="title">Sign-in could not be completed</h1><p class="message">Milo couldn’t confirm your SIMKL sign-in.</p>
<p class="hint">Return to Milo and try signing in again.</p></main></body></html>`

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
	var inviteID sql.NullString
	var expiry time.Time
	err = tx.QueryRowContext(r.Context(), `SELECT device_challenge,status,mode,COALESCE(authorization_code_ciphertext,''),expires_at,invite_id::text FROM public.auth_attempts WHERE id=$1 FOR UPDATE`, id).Scan(&storedChallenge, &status, &mode, &codeCipher, &expiry, &inviteID)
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
	if err := h.commitIdentity(r.Context(), id, mode, accountID, inviteID.String, accessCipher, refreshCipher, h.now().Add(time.Duration(token.ExpiresIn)*time.Second), sessionToken); err != nil {
		if errors.Is(err, errAccountConflict) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusConflict, "account_conflict")
			return
		} else if errors.Is(err, errInviteRequired) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusConflict, "invite_required")
			return
		} else if errors.Is(err, errInviteInvalid) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusForbidden, "invite_invalid")
			return
		} else if errors.Is(err, errInviteExpired) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusForbidden, "invite_expired")
			return
		} else if errors.Is(err, errInviteUsed) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusForbidden, "invite_used")
			return
		} else if errors.Is(err, errInviteRevoked) {
			h.finishAttempt(r.Context(), id, "denied")
			_ = h.provider.revoke(r.Context(), token.AccessToken)
			writeError(w, http.StatusForbidden, "invite_revoked")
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
var errInviteRequired = errors.New("invite required")
var errInviteInvalid = errors.New("invite invalid")
var errInviteExpired = errors.New("invite expired")
var errInviteUsed = errors.New("invite used")
var errInviteRevoked = errors.New("invite revoked")

func (h *Handler) commitIdentity(ctx context.Context, id uuid.UUID, mode string, userID int64, inviteID, accessCipher, refreshCipher string, accessExpiry time.Time, rawSession string) error {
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
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,taste_memory_enabled=FALSE,revoked_at=now(),updated_at=now() WHERE simkl_user_id=$1`, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_conversation_threads WHERE simkl_user_id IN ($1,$2)`, currentID, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_taste_preferences WHERE simkl_user_id IN ($1,$2)`, currentID, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.milo_sessions WHERE simkl_user_id=$1`, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`); err != nil {
			return err
		}
		// Impression rows are identity-owned and must be removed before replacing the admin key.
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1`, currentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_admin SET simkl_user_id=$1,access_token_ciphertext=$2,refresh_token_ciphertext=$3,access_expires_at=$4,taste_memory_enabled=FALSE,updated_at=now() WHERE singleton`, userID, accessCipher, refreshCipher, accessExpiry); err != nil {
			return err
		}
	} else if mode == "login" && currentID == userID {
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_admin SET access_token_ciphertext=$1,refresh_token_ciphertext=$2,access_expires_at=$3,updated_at=now() WHERE singleton`, accessCipher, refreshCipher, accessExpiry); err != nil {
			return err
		}
	} else if mode == "login" {
		var memberStatus string
		var memberID int64
		err := tx.QueryRowContext(ctx, `SELECT simkl_user_id,status FROM public.simkl_members WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&memberID, &memberStatus)
		if errors.Is(err, sql.ErrNoRows) || memberStatus != "active" {
			return errInviteRequired
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_members SET access_token_ciphertext=$2,refresh_token_ciphertext=$3,access_expires_at=$4,updated_at=now() WHERE simkl_user_id=$1 AND status='active'`, userID, accessCipher, refreshCipher, accessExpiry); err != nil {
			return err
		}
	} else if mode == "invite" {
		if inviteID == "" || currentID == userID {
			return errAccountConflict
		}
		inviteUUID, parseErr := uuid.Parse(inviteID)
		if parseErr != nil {
			return errInviteInvalid
		}
		var inviteStatus string
		var inviteExpiry time.Time
		err := tx.QueryRowContext(ctx, `SELECT status,expires_at FROM public.simkl_invites WHERE id=$1 FOR UPDATE`, inviteUUID).Scan(&inviteStatus, &inviteExpiry)
		if errors.Is(err, sql.ErrNoRows) {
			return errInviteInvalid
		}
		if err != nil {
			return err
		}
		if inviteStatus == "revoked" {
			return errInviteRevoked
		}
		if inviteStatus == "used" {
			return errInviteUsed
		}
		if !h.now().Before(inviteExpiry) {
			return errInviteExpired
		}
		var existingStatus string
		err = tx.QueryRowContext(ctx, `SELECT status FROM public.simkl_members WHERE simkl_user_id=$1 FOR UPDATE`, userID).Scan(&existingStatus)
		if err == nil && existingStatus == "active" {
			return errAccountConflict
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if existingStatus == "revoked" {
			_, err = tx.ExecContext(ctx, `UPDATE public.simkl_members SET name=$2,status='active',access_token_ciphertext=$3,refresh_token_ciphertext=$4,access_expires_at=$5,invite_id=$6,revoked_at=NULL,taste_memory_enabled=FALSE,updated_at=now() WHERE simkl_user_id=$1`, userID, strconv.FormatInt(userID, 10), accessCipher, refreshCipher, accessExpiry, inviteUUID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO public.simkl_members (simkl_user_id,name,access_token_ciphertext,refresh_token_ciphertext,access_expires_at,status,invite_id) VALUES ($1,$2,$3,$4,$5,'active',$6)`, userID, strconv.FormatInt(userID, 10), accessCipher, refreshCipher, accessExpiry, inviteUUID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_invites SET status='used',used_at=now(),used_by=$2 WHERE id=$1 AND status='active' AND expires_at>now()`, inviteUUID, userID); err != nil {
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
	var role string
	err := h.db.QueryRowContext(r.Context(), `SELECT CASE WHEN EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=s.simkl_user_id) THEN 'admin' ELSE 'member' END FROM public.milo_sessions s WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND (EXISTS(SELECT 1 FROM public.simkl_admin a WHERE a.simkl_user_id=s.simkl_user_id) OR EXISTS(SELECT 1 FROM public.simkl_members m WHERE m.simkl_user_id=s.simkl_user_id AND m.status='active'))`, sum[:]).Scan(&role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "session_invalid")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	var validationErr error
	if role == "admin" {
		validationErr = h.validateProviderSession(r.Context(), sum[:])
	} else {
		validationErr = h.validateMemberProviderSession(r.Context(), sum[:])
	}
	if validationErr != nil {
		if errors.Is(validationErr, errSessionInvalid) {
			writeError(w, http.StatusUnauthorized, "session_invalid")
		} else {
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		}
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{Role: role})
}

func (h *Handler) validateMemberProviderSession(ctx context.Context, tokenHash []byte) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var userID int64
	var status, accessCipher, refreshCipher string
	var accessExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT simkl_user_id,status,COALESCE(access_token_ciphertext,''),COALESCE(refresh_token_ciphertext,''),COALESCE(access_expires_at,now()) FROM public.simkl_members WHERE simkl_user_id=(SELECT simkl_user_id FROM public.milo_sessions WHERE token_hash=$1) FOR UPDATE`, tokenHash).Scan(&userID, &status, &accessCipher, &refreshCipher, &accessExpiry)
	if errors.Is(err, sql.ErrNoRows) || status != "active" {
		return errSessionInvalid
	}
	if err != nil {
		return err
	}
	var sessionExpiry time.Time
	err = tx.QueryRowContext(ctx, `SELECT expires_at FROM public.milo_sessions WHERE token_hash=$1 AND simkl_user_id=$2 AND revoked_at IS NULL FOR UPDATE`, tokenHash, userID).Scan(&sessionExpiry)
	if errors.Is(err, sql.ErrNoRows) || !h.now().Before(sessionExpiry) {
		return errSessionInvalid
	}
	if err != nil {
		return err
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
				return h.invalidateMemberTx(ctx, tx, userID)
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
		if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_members SET access_token_ciphertext=$2,refresh_token_ciphertext=$3,access_expires_at=$4,updated_at=now() WHERE simkl_user_id=$1 AND status='active'`, userID, newAccess, newRefresh, h.now().Add(time.Duration(newToken.ExpiresIn)*time.Second)); err != nil {
			return err
		}
	}
	verified, err := h.provider.identityDetails(ctx, accessToken)
	if err != nil {
		if isProviderUnauthorized(err) {
			return h.invalidateMemberTx(ctx, tx, userID)
		}
		return err
	}
	if verified.ID != userID {
		return h.invalidateMemberTx(ctx, tx, userID)
	}
	if err := saveLibraryAccountTier(ctx, tx, userID, verified.AccountType); err != nil {
		return err
	}
	return tx.Commit()
}

func saveLibraryAccountTier(ctx context.Context, tx *sql.Tx, userID int64, tier string) error {
	if tier != "free" && tier != "pro" && tier != "vip" {
		tier = "unknown"
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_library_sync(simkl_user_id,account_tier) VALUES($1,$2) ON CONFLICT(simkl_user_id) DO UPDATE SET account_tier=EXCLUDED.account_tier,updated_at=now()`, userID, tier)
	return err
}

func (h *Handler) invalidateMemberTx(ctx context.Context, tx *sql.Tx, userID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,taste_memory_enabled=FALSE,revoked_at=now(),updated_at=now() WHERE simkl_user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.milo_sessions WHERE simkl_user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_taste_preferences WHERE simkl_user_id=$1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return errSessionInvalid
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
	verifiedUser, verifyErr := h.provider.identityDetails(ctx, accessToken)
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
	if verifiedUser.ID != adminUser {
		_, _ = tx.ExecContext(ctx, `DELETE FROM public.milo_sessions`)
		if err := tx.Commit(); err != nil {
			return err
		}
		return errSessionInvalid
	}
	if err := saveLibraryAccountTier(ctx, tx, adminUser, verifiedUser.AccountType); err != nil {
		return err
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
