//go:build integration

package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
)

func TestAdminRecoveryCLIWithLocalTLSProvider(t *testing.T) {
	db := recoveryTestDatabase(t)
	if _, err := db.Exec(`INSERT INTO public.simkl_admin (singleton,simkl_user_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES (true,111,'old-access-cipher','old-refresh-cipher',now()+interval '1 day')`); err != nil {
		t.Fatal(err)
	}
	oldTokenHash := sha256.Sum256([]byte("old-milo-session"))
	if _, err := db.Exec(`INSERT INTO public.milo_sessions (token_hash,simkl_user_id,expires_at) VALUES ($1,111,now()+interval '1 day')`, oldTokenHash[:]); err != nil {
		t.Fatal(err)
	}

	var tokenCalls, identityCalls int
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			tokenCalls++
			if r.Method != http.MethodPost || r.ParseForm() != nil || r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code") != "recovery-fixture-code" || len(r.Form.Get("code_verifier")) < 43 {
				http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
				return
			}
			username, password, ok := r.BasicAuth()
			if !ok || username != "recovery-client" || password != "recovery-secret" {
				http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600,"scope":"media:read media:write"}`)
		case "/users/settings":
			identityCalls++
			if r.Header.Get("Authorization") != "Bearer new-access" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"account":{"id":222}}`)
		case "/oauth/revoke":
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()

	caPath := t.TempDir() + "/provider-ca.pem"
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: provider.TLS.Certificates[0].Certificate[0]}), 0o600); err != nil {
		t.Fatal(err)
	}
	config := auth.Config{
		ClientID: "recovery-client", ClientSecret: "recovery-secret",
		RedirectURL:     "https://milo.test/api/v1/auth/simkl/callback",
		TokenEncryptKey: strings.Repeat("k", 32),
	}
	handler, err := auth.NewHandlerForTest(db, config, provider.URL, provider.URL, caPath)
	if err != nil {
		t.Fatal(err)
	}

	output := &recoveryOutput{chunks: make(chan string, 8)}
	done := make(chan error, 1)
	go func() { done <- runAdminRecoveryFlow(handler, strings.NewReader("yes\n"), output) }()
	for range 3 { // explanation, confirmation prompt, and URL heading
		if got := readRecoveryOutput(t, output.chunks); got == "" {
			t.Fatal("CLI emitted an empty prompt line")
		}
	}
	authorizationURL := strings.TrimSpace(readRecoveryOutput(t, output.chunks))
	authURL, err := url.Parse(authorizationURL)
	if err != nil || authURL.Scheme != "https" || authURL.Host == "" || authURL.Path != "/oauth/authorize" || authURL.Query().Get("client_id") != config.ClientID || authURL.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("recovery CLI authorization URL is invalid (parse error: %v)", err)
	}
	callbackURL, err := url.Parse(config.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	callbackQuery := callbackURL.Query()
	callbackQuery.Set("code", "recovery-fixture-code")
	callbackQuery.Set("state", authURL.Query().Get("state"))
	callbackQuery.Set("iss", "https://simkl.com")
	callbackURL.RawQuery = callbackQuery.Encode()
	callback := httptest.NewRecorder()
	handler.Callback(callback, httptest.NewRequest(http.MethodGet, callbackURL.String(), nil))
	if callback.Code != http.StatusOK || !strings.Contains(callback.Body.String(), "SIMKL approved access") {
		t.Fatalf("operator callback status/body = %d %q", callback.Code, callback.Body.String())
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("approved recovery command failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("recovery CLI did not finish polling after callback")
	}
	if got := strings.TrimSpace(readRecoveryOutput(t, output.chunks)); got != "Admin identity transferred. Sign in again from Milo." {
		t.Fatalf("CLI completion output = %q", got)
	}
	var adminID int64
	if err := db.QueryRow(`SELECT simkl_user_id FROM public.simkl_admin WHERE singleton`).Scan(&adminID); err != nil || adminID != 222 {
		t.Fatalf("transferred admin ID = %d (err=%v), want 222", adminID, err)
	}
	var sessions, attempts int
	if err := db.QueryRow(`SELECT count(*) FROM public.milo_sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions after transfer = %d (err=%v), want 0", sessions, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.auth_attempts WHERE mode='recovery' AND status='complete'`).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("completed recovery attempts = %d (err=%v), want 1", attempts, err)
	}
	if tokenCalls != 1 || identityCalls != 1 {
		t.Fatalf("local TLS provider calls: token=%d identity=%d, want 1 each", tokenCalls, identityCalls)
	}
}

type recoveryOutput struct{ chunks chan string }

func (w *recoveryOutput) Write(p []byte) (int, error) {
	w.chunks <- string(p)
	return len(p), nil
}

func readRecoveryOutput(t *testing.T, chunks <-chan string) string {
	t.Helper()
	select {
	case line := <-chunks:
		return line
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for recovery CLI output")
		return ""
	}
}

func recoveryTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	adminURL := os.Getenv("MILO_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.Ping(); err != nil {
		admin.Close()
		t.Fatalf("connect to disposable PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	databaseName := fmt.Sprintf("milo_recovery_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE "` + databaseName + `"`); err != nil {
		t.Fatalf("create isolated recovery database: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(`DROP DATABASE IF EXISTS "` + databaseName + `" WITH (FORCE)`) })
	databaseURL, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	databaseURL.Path = "/" + databaseName
	db, err := sql.Open("pgx", databaseURL.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := postgres.PrepareSchema(ctx, db, true); err != nil {
		t.Fatalf("prepare isolated recovery database: %v", err)
	}
	return db
}
