package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

const (
	flowClientID     = "milo-auth-flow-test"
	flowClientSecret = "milo-auth-flow-test-secret"
	flowRedirect     = "https://milo.test/api/v1/auth/simkl/callback"
	flowVerifier     = "a-device-verifier-with-at-least-forty-three-characters"
)

// These integration checks create/drop a unique database in an explicitly
// supplied disposable PostgreSQL cluster. Their provider is a local TLS server.
func TestAuthFlowsPostgres(t *testing.T) {
	if os.Getenv("MILO_TEST_DATABASE_URL") == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	t.Run("state PKCE and replay", testStatePKCEAndReplay)
	t.Run("concurrent first claim", testConcurrentFirstClaim)
	t.Run("recovery retry and session invalidation", testRecoveryRetryAndSessionInvalidation)
	t.Run("refresh serialization and revoked provider", testRefreshSerializationAndRevocation)
}

func testStatePKCEAndReplay(t *testing.T) {
	db := flowDatabase(t)
	fixture := newFlowProvider(t)
	fixture.enqueueAccounts(123456)
	h := flowHandler(t, db, fixture)

	attempt := createFlowAttempt(t, h, flowVerifier)
	location := fixture.getAuthorizationCallback(t, attempt.AuthorizationURL)
	callback := url.Values{}
	callback.Set("code", location.Query().Get("code"))
	callback.Set("state", "wrong-state")
	callback.Set("iss", simklIssuer)
	if got := callbackFlow(h, callback.Encode()).Body.String(); !strings.Contains(got, "could not") {
		t.Fatalf("wrong-state callback result = %q", got)
	}
	if got := flowAttemptStatus(t, db, attempt.AttemptID); got != "pending" {
		t.Fatalf("wrong-state callback changed attempt status to %q", got)
	}
	if got := callbackFlow(h, location.RawQuery).Body.String(); !strings.Contains(got, "SIMKL approved access") {
		t.Fatalf("valid callback result = %q", got)
	}

	wrongPKCE := completeFlow(h, attempt.AttemptID, strings.Repeat("z", 48))
	if wrongPKCE.Code != http.StatusUnauthorized {
		t.Fatalf("wrong PKCE status = %d, want 401 (%s)", wrongPKCE.Code, wrongPKCE.Body.String())
	}
	if got := flowAttemptStatus(t, db, attempt.AttemptID); got != "callback_received" {
		t.Fatalf("wrong PKCE changed attempt status to %q", got)
	}

	completed := completeFlow(h, attempt.AttemptID, flowVerifier)
	if completed.Code != http.StatusOK {
		t.Fatalf("completion status = %d, want 200 (%s)", completed.Code, completed.Body.String())
	}
	var session struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(completed.Body.Bytes(), &session); err != nil || session.SessionToken == "" {
		t.Fatalf("decode session response: token=%q err=%v", session.SessionToken, err)
	}
	if replay := completeFlow(h, attempt.AttemptID, flowVerifier); replay.Code != http.StatusGone {
		t.Fatalf("replayed completion status = %d, want 410", replay.Code)
	}
	if got := fixture.exchangeCount(); got != 1 {
		t.Fatalf("provider exchange count = %d, want 1", got)
	}
	if result := flowSession(h, session.SessionToken); result.Code != http.StatusOK {
		t.Fatalf("new Milo session status = %d, want 200", result.Code)
	}
}

func testConcurrentFirstClaim(t *testing.T) {
	db := flowDatabase(t)
	fixture := newFlowProvider(t)
	fixture.enqueueAccounts(111, 222)
	fixture.blockIdentityUntilTwo()
	h := flowHandler(t, db, fixture)
	first := createFlowAttempt(t, h, flowVerifier)
	firstCallback := fixture.getAuthorizationCallback(t, first.AuthorizationURL)
	if got := callbackFlow(h, firstCallback.RawQuery).Code; got != http.StatusOK {
		t.Fatalf("first callback status = %d", got)
	}
	second := createFlowAttempt(t, h, flowVerifier)
	secondCallback := fixture.getAuthorizationCallback(t, second.AuthorizationURL)
	if got := callbackFlow(h, secondCallback.RawQuery).Code; got != http.StatusOK {
		t.Fatalf("second callback status = %d", got)
	}

	responses := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for _, attemptID := range []string{first.AttemptID, second.AttemptID} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			responses <- completeFlow(h, id, flowVerifier)
		}(attemptID)
	}
	wg.Wait()
	close(responses)
	successes, conflicts := 0, 0
	for response := range responses {
		switch response.Code {
		case http.StatusOK:
			successes++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("concurrent completion status = %d (%s), want 200 or 409", response.Code, response.Body.String())
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent claims: successes=%d conflicts=%d, provider identities=%d exchanges=%d, attempt statuses=%s/%s; want exactly one 200 and one 409",
			successes, conflicts, fixture.identityArrivalCount(), fixture.exchangeCount(),
			flowAttemptStatus(t, db, first.AttemptID), flowAttemptStatus(t, db, second.AttemptID))
	}
	if got := fixture.identityArrivalCount(); got != 2 {
		t.Fatalf("provider identity requests under concurrent claim = %d, want 2", got)
	}
	var admins, sessions int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_admin`).Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.milo_sessions`).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if admins != 1 || sessions != 1 {
		t.Fatalf("concurrent claim left admins=%d sessions=%d; want 1 each", admins, sessions)
	}
}

func testRecoveryRetryAndSessionInvalidation(t *testing.T) {
	db := flowDatabase(t)
	fixture := newFlowProvider(t)
	fixture.enqueueAccounts(300)
	h := flowHandler(t, db, fixture)
	initial := createFlowAttempt(t, h, flowVerifier)
	initialCallback := fixture.getAuthorizationCallback(t, initial.AuthorizationURL)
	callbackFlow(h, initialCallback.RawQuery)
	completed := completeFlow(h, initial.AttemptID, flowVerifier)
	if completed.Code != http.StatusOK {
		t.Fatalf("initial setup status = %d (%s)", completed.Code, completed.Body.String())
	}
	var initialSession struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(completed.Body.Bytes(), &initialSession); err != nil {
		t.Fatal(err)
	}
	if got := flowSession(h, initialSession.SessionToken).Code; got != http.StatusOK {
		t.Fatalf("old admin session status = %d", got)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,admin_user_id,scope,preference_key,value,polarity,source) VALUES($1,300,300,'all','genre','mystery','like','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_admin SET taste_memory_enabled=TRUE WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	oldAdminImpression := uuid.New()
	oldAdminCandidate := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,admin_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,expires_at)
VALUES($1,300,300,$2,decode(repeat('ab',32),'hex'),'{}','{}',false,now()+interval '30 days')`, oldAdminImpression, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,300,$2,'movie',900,0,'{}')`, oldAdminCandidate, oldAdminImpression); err != nil {
		t.Fatal(err)
	}
	incomingInvite := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_invites(id,code_hash,status,expires_at) VALUES($1,$2,'used',now()+interval '1 day')`, incomingInvite, []byte("recovery-member")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_members(simkl_user_id,name,status,invite_id,access_token_ciphertext,refresh_token_ciphertext,access_expires_at) VALUES(400,'incoming member','active',$1,'member-access','member-refresh',now()+interval '1 day')`, incomingInvite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,400,400,'all','tone','somber','avoid','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=400`); err != nil {
		t.Fatal(err)
	}
	threadID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_conversation_threads(id,simkl_user_id,generation,expires_at) VALUES($1,400,$2,now()+interval '1 day')`, threadID, uuid.New()); err != nil {
		t.Fatal(err)
	}

	// A failed identity check must leave the old admin and its Milo session intact.
	fixture.enqueueAccounts(0)
	recoveryURL, err := h.BeginRecovery(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	failedCallback := fixture.getAuthorizationCallback(t, recoveryURL)
	if got := callbackFlow(h, failedCallback.RawQuery).Body.String(); !strings.Contains(got, "could not") {
		t.Fatalf("failed recovery callback result = %q", got)
	}
	if got := flowAdminID(t, db); got != 300 {
		t.Fatalf("failed recovery changed admin identity to %d", got)
	}
	var impressionCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=300`).Scan(&impressionCount); err != nil || impressionCount != 1 {
		t.Fatalf("failed recovery changed old admin impressions: count=%d err=%v", impressionCount, err)
	}
	if got := flowSession(h, initialSession.SessionToken).Code; got != http.StatusOK {
		t.Fatalf("old session stopped working after failed recovery: %d", got)
	}
	var savedPreferences int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (300,400)`).Scan(&savedPreferences); err != nil || savedPreferences != 2 {
		t.Fatalf("failed recovery changed taste preferences: count=%d err=%v", savedPreferences, err)
	}
	if _, err := db.Exec(`CREATE FUNCTION public.fail_recovery_member_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected member update failure'; END $$; CREATE TRIGGER fail_recovery_member_update BEFORE UPDATE ON public.simkl_members FOR EACH ROW WHEN (OLD.simkl_user_id=400) EXECUTE FUNCTION public.fail_recovery_member_update()`); err != nil {
		t.Fatal(err)
	}
	fixture.enqueueAccounts(400)
	failingURL, err := h.BeginRecovery(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	failingCallback := fixture.getAuthorizationCallback(t, failingURL)
	if got := callbackFlow(h, failingCallback.RawQuery).Body.String(); !strings.Contains(got, "could not") {
		t.Fatalf("recovery with injected member update failure = %q", got)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_recovery_member_update ON public.simkl_members; DROP FUNCTION public.fail_recovery_member_update()`); err != nil {
		t.Fatal(err)
	}
	if got := flowAdminID(t, db); got != 300 {
		t.Fatalf("failed member update changed admin identity to %d", got)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (300,400)`).Scan(&savedPreferences); err != nil || savedPreferences != 2 {
		t.Fatalf("failed member update changed taste preferences: count=%d err=%v", savedPreferences, err)
	}
	var threads int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_conversation_threads WHERE simkl_user_id=400`).Scan(&threads); err != nil || threads != 1 {
		t.Fatalf("failed member update changed incoming threads: count=%d err=%v", threads, err)
	}

	// Seed a session for the replacement identity to ensure transfer invalidates
	// every extant Milo session, including one already associated with that ID.
	newSessionToken := "preexisting-new-admin-session"
	newSessionHash := sha256.Sum256([]byte(newSessionToken))
	if _, err := db.Exec(`INSERT INTO public.milo_sessions (token_hash,simkl_user_id,expires_at) VALUES ($1,400,now()+interval '1 day')`, newSessionHash[:]); err != nil {
		t.Fatal(err)
	}
	fixture.enqueueAccounts(400)
	retryURL, err := h.BeginRecovery(context.Background())
	if err != nil {
		t.Fatalf("retry recovery after failed attempt: %v", err)
	}
	successfulCallback := fixture.getAuthorizationCallback(t, retryURL)
	memberTx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = memberTx.Rollback() }()
	var lockedMember int64
	if err := memberTx.QueryRow(`SELECT simkl_user_id FROM public.simkl_members WHERE simkl_user_id=400 FOR UPDATE`).Scan(&lockedMember); err != nil {
		t.Fatal(err)
	}
	recoveryResult := make(chan *httptest.ResponseRecorder, 1)
	go func() { recoveryResult <- callbackFlow(h, successfulCallback.RawQuery) }()
	waitForRecoveryMemberUpdateLock(t, db)
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (300,400)`).Scan(&savedPreferences); err != nil || savedPreferences != 2 {
		t.Fatalf("recovery purged preferences before acquiring member lock: count=%d err=%v", savedPreferences, err)
	}
	if _, err := memberTx.Exec(`UPDATE public.simkl_members SET access_token_ciphertext='refreshed-access',refresh_token_ciphertext='refreshed-refresh',access_expires_at=now()+interval '2 days' WHERE simkl_user_id=400`); err != nil {
		t.Fatal(err)
	}
	if _, err := memberTx.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,400,400,'all','pacing','deliberate','like','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := memberTx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := (<-recoveryResult).Body.String(); !strings.Contains(got, "SIMKL approved access") {
		t.Fatalf("successful recovery callback result = %q", got)
	}
	if got := flowAdminID(t, db); got != 400 {
		t.Fatalf("recovery admin identity = %d, want 400", got)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE id=$1`, oldAdminImpression).Scan(&impressionCount); err != nil || impressionCount != 0 {
		t.Fatalf("successful recovery retained old admin impression: count=%d err=%v", impressionCount, err)
	}
	var sessions int
	if err := db.QueryRow(`SELECT count(*) FROM public.milo_sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("recovery left %d sessions (err=%v), want none", sessions, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (300,400)`).Scan(&savedPreferences); err != nil || savedPreferences != 0 {
		t.Fatalf("successful recovery left %d old/incoming taste preferences (err=%v)", savedPreferences, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_conversation_threads WHERE simkl_user_id IN (300,400)`).Scan(&threads); err != nil || threads != 0 {
		t.Fatalf("successful recovery left %d old/incoming threads (err=%v)", threads, err)
	}
	var tasteMemoryEnabled bool
	if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_admin WHERE singleton`).Scan(&tasteMemoryEnabled); err != nil || tasteMemoryEnabled {
		t.Fatalf("recovery retained prior owner's taste memory setting: enabled=%v err=%v", tasteMemoryEnabled, err)
	}
	if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_members WHERE simkl_user_id=400`).Scan(&tasteMemoryEnabled); err != nil || tasteMemoryEnabled {
		t.Fatalf("recovery retained incoming account's member taste memory setting: enabled=%v err=%v", tasteMemoryEnabled, err)
	}
	for label, token := range map[string]string{"old admin": initialSession.SessionToken, "replacement admin": newSessionToken} {
		if got := flowSession(h, token).Code; got != http.StatusUnauthorized {
			t.Errorf("%s session status after transfer = %d, want 401", label, got)
		}
	}
}

func testRefreshSerializationAndRevocation(t *testing.T) {
	db := flowDatabase(t)
	fixture := newFlowProvider(t)
	fixture.enqueueAccounts(505)
	h := flowHandler(t, db, fixture)
	attempt := createFlowAttempt(t, h, flowVerifier)
	location := fixture.getAuthorizationCallback(t, attempt.AuthorizationURL)
	callbackFlow(h, location.RawQuery)
	completed := completeFlow(h, attempt.AttemptID, flowVerifier)
	if completed.Code != http.StatusOK {
		t.Fatalf("setup completion status = %d", completed.Code)
	}
	if _, err := db.Exec(`UPDATE public.simkl_admin SET taste_memory_enabled=TRUE WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	var session struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(completed.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_admin SET access_expires_at=now()+interval '1 minute'`); err != nil {
		t.Fatal(err)
	}

	const parallel = 4
	responses := make(chan int, parallel)
	var wg sync.WaitGroup
	for i := 0; i < parallel; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses <- flowSession(h, session.SessionToken).Code
		}()
	}
	wg.Wait()
	close(responses)
	for status := range responses {
		if status != http.StatusOK {
			t.Errorf("session status during concurrent refresh = %d, want 200", status)
		}
	}
	if got := fixture.refreshCount(); got != 1 {
		t.Fatalf("refresh calls under concurrency = %d, want 1", got)
	}
	var refreshCipher string
	if err := db.QueryRow(`SELECT refresh_token_ciphertext FROM public.simkl_admin WHERE singleton`).Scan(&refreshCipher); err != nil {
		t.Fatal(err)
	}
	refreshToken, err := h.crypt.Decrypt(refreshCipher)
	if err != nil || refreshToken != "fixture-refresh-505" {
		t.Fatalf("stored refresh token after refresh = %q, err=%v", refreshToken, err)
	}
	var tasteMemoryEnabled bool
	if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_admin WHERE singleton`).Scan(&tasteMemoryEnabled); err != nil || !tasteMemoryEnabled {
		t.Fatalf("credential refresh changed taste memory setting: enabled=%v err=%v", tasteMemoryEnabled, err)
	}

	fixture.setIdentityUnauthorized(true)
	if got := flowSession(h, session.SessionToken).Code; got != http.StatusUnauthorized {
		t.Fatalf("revoked SIMKL identity session status = %d, want 401", got)
	}
	var sessions int
	if err := db.QueryRow(`SELECT count(*) FROM public.milo_sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("revoked SIMKL identity left %d Milo sessions (err=%v)", sessions, err)
	}
}

type flowAttempt struct {
	AttemptID        string `json:"attempt_id"`
	AuthorizationURL string `json:"authorization_url"`
}

func createFlowAttempt(t *testing.T, h *Handler, verifier string) flowAttempt {
	t.Helper()
	challenge := sha256.Sum256([]byte(verifier))
	body, _ := json.Marshal(map[string]string{
		"device_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]),
		"setup_credential": strings.Repeat("s", 40),
	})
	recorder := httptest.NewRecorder()
	h.CreateAttempt(recorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body))))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create attempt status = %d (%s)", recorder.Code, recorder.Body.String())
	}
	var result flowAttempt
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func completeFlow(h *Handler, id, verifier string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"device_verifier": verifier})
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	recorder := httptest.NewRecorder()
	h.CompleteAttempt(recorder, r)
	return recorder
}

func callbackFlow(h *Handler, rawQuery string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	h.Callback(recorder, httptest.NewRequest(http.MethodGet, "/callback?"+rawQuery, nil))
	return recorder
}

func waitForRecoveryMemberUpdateLock(t *testing.T, db *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var blocked bool
		if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%UPDATE public.simkl_members SET status=%')`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("recovery did not block while acquiring the incoming member row")
}

func flowSession(h *Handler, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/session", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	h.Session(recorder, r)
	return recorder
}

func flowAttemptStatus(t *testing.T, db *sql.DB, id string) string {
	t.Helper()
	var status string
	if err := db.QueryRow(`SELECT status FROM public.auth_attempts WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func flowAdminID(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT simkl_user_id FROM public.simkl_admin WHERE singleton`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func flowHandler(t *testing.T, db *sql.DB, fixture *flowProvider) *Handler {
	t.Helper()
	h, err := NewHandler(db, Config{
		ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect,
		TokenEncryptKey: strings.Repeat("k", 32), SetupCredential: strings.Repeat("s", 40),
	})
	if err != nil {
		t.Fatal(err)
	}
	h.provider.endpoints = providerEndpoints{
		authorize: fixture.server.URL + "/oauth/authorize",
		token:     fixture.server.URL + "/oauth/token",
		settings:  fixture.server.URL + "/users/settings",
		revoke:    fixture.server.URL + "/oauth/revoke",
	}
	h.provider.client = fixture.client
	return h
}

func flowDatabase(t *testing.T) *sql.DB {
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
	databaseName := "milo_auth_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(`CREATE DATABASE "` + databaseName + `"`); err != nil {
		t.Fatalf("create isolated auth database: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(`DROP DATABASE IF EXISTS "` + databaseName + `" WITH (FORCE)`) })
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + databaseName
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(12)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("connect to isolated auth database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := postgres.PrepareSchema(context.Background(), db, true); err != nil {
		t.Fatalf("prepare isolated auth database: %v", err)
	}
	return db
}

type flowCode struct {
	challenge string
	accountID int64
}

type flowProvider struct {
	server *httptest.Server
	client *http.Client

	mu                   sync.Mutex
	nextAccounts         []int64
	codes                map[string]flowCode
	accessAccounts       map[string]int64
	refreshAccounts      map[string]int64
	sequence             int
	exchanges            int
	refreshes            int
	identityUnauthorized bool
	identityBarrier      chan struct{}
	identityArrivals     int
}

func newFlowProvider(t *testing.T) *flowProvider {
	t.Helper()
	f := &flowProvider{
		codes: map[string]flowCode{}, accessAccounts: map[string]int64{}, refreshAccounts: map[string]int64{},
	}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.serveHTTP))
	f.client = f.server.Client()
	f.client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	t.Cleanup(f.server.Close)
	return f
}

func (f *flowProvider) serveHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/oauth/authorize":
		f.authorize(w, r)
	case "/oauth/token":
		f.token(w, r)
	case "/users/settings":
		f.settings(w, r)
	case "/oauth/revoke":
		f.revoke(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *flowProvider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != flowClientID || q.Get("redirect_uri") != flowRedirect || q.Get("response_type") != "code" || q.Get("scope") != simklScopes || q.Get("code_challenge_method") != "S256" || q.Get("state") == "" {
		http.Error(w, `{"error":"invalid_authorization_request"}`, http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.sequence++
	code := fmt.Sprintf("fixture-code-%d", f.sequence)
	accountID := int64(123456)
	if len(f.nextAccounts) > 0 {
		accountID, f.nextAccounts = f.nextAccounts[0], f.nextAccounts[1:]
	}
	f.codes[code] = flowCode{challenge: q.Get("code_challenge"), accountID: accountID}
	f.mu.Unlock()
	callback, err := url.Parse(flowRedirect)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusInternalServerError)
		return
	}
	params := callback.Query()
	params.Set("code", code)
	params.Set("state", q.Get("state"))
	params.Set("iss", simklIssuer)
	callback.RawQuery = params.Encode()
	w.Header().Set("Location", callback.String())
	w.WriteHeader(http.StatusFound)
}

func (f *flowProvider) token(w http.ResponseWriter, r *http.Request) {
	if !f.validClient(r) {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil || r.Form.Get("redirect_uri") != flowRedirect {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sequence++
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		code := r.Form.Get("code")
		expected, ok := f.codes[code]
		delete(f.codes, code) // failed exchanges also consume the code
		if !ok {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		challenge := base64.RawURLEncoding.EncodeToString(sum[:])
		if challenge != expected.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		f.exchanges++
		access := fmt.Sprintf("fixture-access-%d", f.sequence)
		refresh := fmt.Sprintf("fixture-refresh-%d", expected.accountID)
		f.accessAccounts[access] = expected.accountID
		f.refreshAccounts[refresh] = expected.accountID
		writeFlowJSON(w, http.StatusOK, map[string]any{
			"access_token": access, "refresh_token": refresh, "expires_in": 604800,
			"scope": simklScopes, "token_type": "bearer",
		})
	case "refresh_token":
		accountID, ok := f.refreshAccounts[r.Form.Get("refresh_token")]
		if !ok {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		f.refreshes++
		access := fmt.Sprintf("fixture-refresh-access-%d", f.sequence)
		refresh := r.Form.Get("refresh_token")
		f.accessAccounts[access] = accountID
		writeFlowJSON(w, http.StatusOK, map[string]any{
			"access_token": access, "refresh_token": refresh, "expires_in": 604800,
			"scope": simklScopes, "token_type": "bearer",
		})
	default:
		http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
	}
}

func (f *flowProvider) settings(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	barrier := f.identityBarrier
	if barrier != nil {
		f.identityArrivals++
		if f.identityArrivals == 2 {
			close(barrier)
		}
	}
	unauthorized := f.identityUnauthorized
	accountID := f.accessAccounts[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	f.mu.Unlock()
	if barrier != nil {
		select {
		case <-barrier:
		case <-time.After(8 * time.Second):
		}
	}
	if unauthorized || accountID == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"invalid_token"}`)
		return
	}
	writeFlowJSON(w, http.StatusOK, map[string]any{
		"user":    map[string]string{"name": "fixture"},
		"account": map[string]any{"id": accountID, "type": "free"},
	})
}

func (f *flowProvider) revoke(w http.ResponseWriter, r *http.Request) {
	if !f.validClient(r) {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	_ = r.ParseForm()
	writeFlowJSON(w, http.StatusOK, map[string]any{})
}

func (f *flowProvider) validClient(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	return ok && id == flowClientID && secret == flowClientSecret
}

func (f *flowProvider) enqueueAccounts(ids ...int64) {
	f.mu.Lock()
	f.nextAccounts = append(f.nextAccounts, ids...)
	f.mu.Unlock()
}

func (f *flowProvider) blockIdentityUntilTwo() {
	f.mu.Lock()
	f.identityBarrier = make(chan struct{})
	f.identityArrivals = 0
	f.mu.Unlock()
}

func (f *flowProvider) setIdentityUnauthorized(value bool) {
	f.mu.Lock()
	f.identityUnauthorized = value
	f.mu.Unlock()
}

func (f *flowProvider) exchangeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exchanges
}

func (f *flowProvider) refreshCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshes
}

func (f *flowProvider) identityArrivalCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.identityArrivals
}

func (f *flowProvider) getAuthorizationCallback(t *testing.T, authorizationURL string) *url.URL {
	t.Helper()
	response, err := f.client.Get(authorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusFound {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("provider authorize status = %d (%s)", response.StatusCode, body)
	}
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Host != "milo.test" || location.Path != "/api/v1/auth/simkl/callback" || location.Query().Get("iss") != simklIssuer {
		t.Fatalf("provider callback location = %s", location)
	}
	return location
}

func writeFlowJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
