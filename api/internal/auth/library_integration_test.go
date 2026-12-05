//go:build integration

package auth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAutomaticLibraryRefreshUsesTierCadenceAndSkipsIdentityValidationPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 894, 895, 896)
	fixture.accounts[895] = libraryAccount{activity: "2026-01-01T00:00:00Z"}
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return base }

	first := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[895])
	var empty librarySnapshot
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &empty) != nil || len(empty.Items) != 0 || empty.LastSuccessAt == nil || empty.LastAttemptAt == nil || empty.AutoRefreshAt == nil {
		t.Fatalf("automatic first import = %d %s; want fresh empty snapshot with persisted cadence", first.Code, first.Body.String())
	}
	if counts := fixture.counts(895); counts["users/settings"] != 0 || counts["activities"] != 1 {
		t.Fatalf("automatic first import request counts = %#v; want one activity read without identity validation", counts)
	}
	secondFirst := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[895])
	if secondFirst.Code != http.StatusOK || fixture.counts(895)["activities"] != 1 {
		t.Fatalf("automatic first import was not coalesced by persisted cadence: %d %s counts=%#v", secondFirst.Code, secondFirst.Body.String(), fixture.counts(895))
	}
	fixture.failNext("activities", 896, http.StatusServiceUnavailable)
	failedFirst := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[896])
	var failedBody struct {
		Snapshot librarySnapshot `json:"snapshot"`
	}
	if failedFirst.Code != http.StatusServiceUnavailable || json.Unmarshal(failedFirst.Body.Bytes(), &failedBody) != nil || failedBody.Snapshot.LastSuccessAt != nil || failedBody.Snapshot.LastAttemptAt == nil || failedBody.Snapshot.AutoRefreshAt == nil || !failedBody.Snapshot.AutoRefreshAt.Equal(base.Add(30*time.Minute)) {
		t.Fatalf("failed automatic first import = %d %s; want persisted attempt cadence", failedFirst.Code, failedFirst.Body.String())
	}
	blockedFirstRetry := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[896])
	if blockedFirstRetry.Code != http.StatusTooManyRequests || fixture.counts(896)["activities"] != 1 {
		t.Fatalf("failed automatic first import retried too soon: %d %s counts=%#v", blockedFirstRetry.Code, blockedFirstRetry.Body.String(), fixture.counts(896))
	}
	h.now = func() time.Time { return base.Add(30 * time.Minute) }
	dueFirstRetry := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[896])
	if dueFirstRetry.Code != http.StatusOK || fixture.counts(896)["activities"] != 2 {
		t.Fatalf("failed automatic first import did not retry at cadence: %d %s counts=%#v", dueFirstRetry.Code, dueFirstRetry.Body.String(), fixture.counts(896))
	}
	h.now = func() time.Time { return base }

	seed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[894])
	if seed.Code != http.StatusOK {
		t.Fatalf("explicit seed import = %d %s", seed.Code, seed.Body.String())
	}
	var tier string
	if err := db.QueryRow(`SELECT account_tier FROM public.simkl_library_sync WHERE simkl_user_id=894`).Scan(&tier); err != nil || tier != "free" {
		t.Fatalf("validated SIMKL tier = %q, %v; want persisted free", tier, err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_sync SET account_tier='vip' WHERE simkl_user_id=894`); err != nil {
		t.Fatal(err)
	}
	before := fixture.counts(894)
	h.now = func() time.Time { return base.Add(4*time.Minute + 59*time.Second) }
	tooSoon := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[894])
	if tooSoon.Code != http.StatusOK {
		t.Fatalf("early automatic refresh = %d %s", tooSoon.Code, tooSoon.Body.String())
	}
	if got := fixture.counts(894); got["users/settings"] != before["users/settings"] || got["activities"] != before["activities"] {
		t.Fatalf("ineligible automatic refresh called SIMKL: before=%#v after=%#v", before, got)
	}

	h.now = func() time.Time { return base.Add(5 * time.Minute) }
	due := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[894])
	if due.Code != http.StatusOK {
		t.Fatalf("due automatic refresh = %d %s", due.Code, due.Body.String())
	}
	if got := fixture.counts(894); got["users/settings"] != before["users/settings"] || got["activities"] != before["activities"]+1 {
		t.Fatalf("due automatic refresh did not make only the activity read: before=%#v after=%#v", before, got)
	}

	h.now = func() time.Time { return base.Add(10 * time.Minute) }
	fixture.failNext("activities", 894, http.StatusTooManyRequests)
	limited := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[894])
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "2" {
		t.Fatalf("automatic provider 429 = %d %#v %s", limited.Code, limited.Header(), limited.Body.String())
	}
	var retrySnapshot librarySnapshot
	if err := json.Unmarshal(limited.Body.Bytes(), &retrySnapshot); err != nil || retrySnapshot.RetryAt == nil || retrySnapshot.LastAttemptAt == nil {
		t.Fatalf("automatic 429 omitted persisted retry/attempt timestamps: %v %#v", err, retrySnapshot)
	}
	activitiesAfterLimit := fixture.counts(894)["activities"]
	h.now = func() time.Time { return base.Add(10*time.Minute + time.Second) }
	blocked := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh?automatic=true", tokens[894])
	if blocked.Code != http.StatusTooManyRequests || fixture.counts(894)["activities"] != activitiesAfterLimit {
		t.Fatalf("automatic retry was not suppressed: %d %s counts=%#v", blocked.Code, blocked.Body.String(), fixture.counts(894))
	}
}

func TestLibrarySyncPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 801, 802)

	first := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if first.Code != http.StatusOK {
		t.Fatalf("initial refresh status=%d body=%s", first.Code, first.Body.String())
	}
	var snapshot librarySnapshot
	if err := json.Unmarshal(first.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Items) == 0 || snapshot.Items[0].Poster == nil || *snapshot.Items[0].Poster != "https://simkl.in/posters/01/FixturePoster_m.jpg" {
		t.Fatalf("cached poster projection = %#v", snapshot.Items)
	}
	for _, internalField := range []string{"last_watched_at", "next_watch_marker", "next_watch_state", "next_watch_numbering"} {
		if strings.Contains(first.Body.String(), `"`+internalField+`"`) {
			t.Fatalf("library response exposed internal Next Up field %q: %s", internalField, first.Body.String())
		}
	}
	if len(snapshot.Items) != 1 || snapshot.Items[0].ID != "80101" || snapshot.Items[0].Type != "show" || snapshot.LastSuccessAt == nil || snapshot.LastAttemptAt == nil {
		t.Fatalf("unexpected initial snapshot: %#v", snapshot)
	}
	if counts := fixture.counts(801); counts["activities"] != 1 || counts["all-items/shows"] != 1 || counts["all-items/movies"] != 1 || counts["all-items/anime"] != 1 {
		t.Fatalf("unexpected initial sync request counts: %#v", counts)
	}

	unchanged := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if unchanged.Code != http.StatusOK {
		t.Fatalf("unchanged refresh status=%d body=%s", unchanged.Code, unchanged.Body.String())
	}
	if counts := fixture.counts(801); counts["all-items/shows"] != 1 || counts["activities"] != 2 {
		t.Fatalf("unchanged refresh fetched projection: %#v", counts)
	}

	if secondRefresh := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[802]); secondRefresh.Code != http.StatusOK {
		t.Fatalf("second account refresh = %d %s", secondRefresh.Code, secondRefresh.Body.String())
	}
	second := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[802])
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), `"id":"80201"`) || strings.Contains(second.Body.String(), `"id":"80101"`) {
		t.Fatalf("second account received another account's library: %d %s", second.Code, second.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,revoked_at=now() WHERE simkl_user_id=802`); err != nil {
		t.Fatal(err)
	}
	if revoked := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[802]); revoked.Code != http.StatusUnauthorized {
		t.Fatalf("revoked member library status=%d body=%s", revoked.Code, revoked.Body.String())
	}

	fixture.updateAccount(801, "2026-01-02T00:00:00Z", 80102)
	fixture.failNext("all-items/movies", 801, http.StatusServiceUnavailable)
	failed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	var transientFailure struct {
		Snapshot librarySnapshot `json:"snapshot"`
	}
	if failed.Code != http.StatusServiceUnavailable || failed.Header().Get("Retry-After") != "2" || json.Unmarshal(failed.Body.Bytes(), &transientFailure) != nil || transientFailure.Snapshot.RetryAt == nil {
		t.Fatalf("partial refresh failure = %d %s", failed.Code, failed.Body.String())
	}
	if got := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[801]); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"id":"80101"`) || strings.Contains(got.Body.String(), `"id":"80102"`) {
		t.Fatalf("failed sync changed cached projection: %d %s", got.Code, got.Body.String())
	}
	activitiesBeforeBlocked := fixture.counts(801)["activities"]
	blocked := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("transient 503 retry was not suppressed: %d %#v %s", blocked.Code, blocked.Header(), blocked.Body.String())
	}
	if got := fixture.counts(801)["activities"]; got != activitiesBeforeBlocked {
		t.Fatalf("retry suppression called SIMKL activities: before=%d after=%d", activitiesBeforeBlocked, got)
	}
	h.now = func() time.Time { return time.Now().Add(3 * time.Second) }
	fixture.failNext("activities", 801, http.StatusTooManyRequests)
	limited := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "2" || !strings.Contains(limited.Body.String(), `"id":"80101"`) {
		t.Fatalf("429 response did not preserve cache/retry hint: %d %#v %s", limited.Code, limited.Header(), limited.Body.String())
	}
	activitiesAfterLimit := fixture.counts(801)["activities"]
	blockedBy429 := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if blockedBy429.Code != http.StatusTooManyRequests || blockedBy429.Header().Get("Retry-After") == "" {
		t.Fatalf("429 retry was not suppressed: %d %#v %s", blockedBy429.Code, blockedBy429.Header(), blockedBy429.Body.String())
	}
	if got := fixture.counts(801)["activities"]; got != activitiesAfterLimit {
		t.Fatalf("429 retry suppression called SIMKL activities: before=%d after=%d", activitiesAfterLimit, got)
	}
	h.now = func() time.Time { return time.Now().Add(6 * time.Second) }
	fixture.updateAccount(801, "2026-01-03T00:00:00Z", 0)
	fixture.mu.Lock()
	account := fixture.accounts[801]
	account.removedAt = "2026-01-03T00:00:00Z"
	fixture.accounts[801] = account
	fixture.mu.Unlock()
	removed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[801])
	if removed.Code != http.StatusOK || !strings.Contains(removed.Body.String(), `"items":[]`) {
		t.Fatalf("removed item reconciliation = %d %s", removed.Code, removed.Body.String())
	}
}

func TestLibraryNullActivityCursorKeepsFirstSnapshotUncachedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 808)
	fixture.setActivitiesNull(808, true)

	first := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"id":"80801"`) {
		t.Fatalf("null-activity initial snapshot = %d %s", first.Code, first.Body.String())
	}
	var cursor sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=808`).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if cursor.Valid {
		t.Fatalf("null activity cursor became %s", cursor.Time)
	}

	fixture.setActivitiesNull(808, false)
	fixture.updateAccount(808, "2026-01-02T00:00:00Z", 80802)
	second := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), `"id":"80802"`) {
		t.Fatalf("first timestamped sync = %d %s", second.Code, second.Body.String())
	}
	if got := fixture.counts(808)["all-items/shows"]; got != 2 {
		t.Fatalf("first timestamped sync requests=%d, want another full shows snapshot", got)
	}
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=808`).Scan(&cursor); err != nil || !cursor.Valid {
		t.Fatalf("timestamped activity cursor = %v, %v", cursor, err)
	}
	storedCursor := cursor.Time
	fixture.setActivitiesNull(808, true)
	third := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	if third.Code != http.StatusOK || !strings.Contains(third.Body.String(), `"id":"80802"`) {
		t.Fatalf("established null-activity refresh = %d %s", third.Code, third.Body.String())
	}
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=808`).Scan(&cursor); err != nil || !cursor.Valid || !cursor.Time.Equal(storedCursor) {
		t.Fatalf("established null activity changed cursor: before=%s after=%v err=%v", storedCursor, cursor, err)
	}
	if got := fixture.counts(808)["all-items/shows"]; got != 2 {
		t.Fatalf("established null activity refreshed projection %d times, want no third pull", got)
	}
}

func TestLibraryMaxItemsFallbackPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 803, 804)
	fixture.splitOnMax[803] = true
	fixture.splitOnMax[804] = true
	fixture.failNext("all-items/shows/completed", 804, http.StatusServiceUnavailable)

	response := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[803])
	if response.Code != http.StatusOK {
		t.Fatalf("large initial refresh status=%d body=%s", response.Code, response.Body.String())
	}
	var snapshot librarySnapshot
	if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Items) != len(libraryStatuses("shows")) || snapshot.LastSuccessAt == nil {
		t.Fatalf("split initial snapshot incomplete: items=%#v last_success_at=%v", snapshot.Items, snapshot.LastSuccessAt)
	}
	for _, status := range libraryStatuses("shows") {
		if got := fixture.counts(803)["all-items/shows/"+status]; got != 1 {
			t.Errorf("status %s pull count=%d, want 1", status, got)
		}
	}

	failed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[804])
	if failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed split refresh status=%d body=%s", failed.Code, failed.Body.String())
	}
	var failure struct {
		Snapshot librarySnapshot `json:"snapshot"`
	}
	if err := json.Unmarshal(failed.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.Snapshot.LastSuccessAt != nil || len(failure.Snapshot.Items) != 0 {
		t.Fatalf("partial split pull advanced cursor or projection: %#v", failure.Snapshot)
	}
	var cursor sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=804`).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if cursor.Valid {
		t.Fatalf("failed split pull advanced activity cursor to %s", cursor.Time)
	}
}

func TestLibraryDocumentedQuotaProfilesPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	profiles := readLibraryQuotaProfiles(t)
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 805, 806, 807)
	userIDs := map[string]int64{"free": 805, "pro": 806, "vip": 807}
	now := time.Now().UTC()
	h.now = func() time.Time { return now }

	for tier, userID := range userIDs {
		limit, ok := profiles[tier]
		if !ok {
			t.Fatalf("fixture has no documented quota for %s", tier)
		}
		// A complete initial refresh makes four sync requests (activities plus the
		// three media lists). Seed exactly that remaining budget without generating
		// hundreds or thousands of requests in the test.
		fixture.setQuotaBudget(userID, limit, limit-4)
		response := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[userID])
		if response.Code != http.StatusOK {
			t.Fatalf("%s below-cap refresh = %d %s", tier, response.Code, response.Body.String())
		}
		if got := fixture.quotaUsed(userID); got != limit {
			t.Fatalf("%s fixture budget after valid refresh=%d, want cap %d", tier, got, limit)
		}

		// Change the upstream view after the successful snapshot. At the cap, the
		// fixture returns a provider 429; the API must preserve the old projection.
		fixture.updateAccount(userID, "2026-01-02T00:00:00Z", userID*100+2)
		limited := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[userID])
		var cached librarySnapshot
		if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "2" || json.Unmarshal(limited.Body.Bytes(), &cached) != nil {
			t.Fatalf("%s at-cap refresh = %d %#v %s", tier, limited.Code, limited.Header(), limited.Body.String())
		}
		if len(cached.Items) != 1 || cached.Items[0].ID != strconv.FormatInt(userID*100+1, 10) || cached.RetryAt == nil {
			t.Fatalf("%s at-cap response changed cached snapshot: %#v", tier, cached)
		}

		requestsAtCap := fixture.counts(userID)["activities"]
		suppressed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[userID])
		if suppressed.Code != http.StatusTooManyRequests || suppressed.Header().Get("Retry-After") == "" {
			t.Fatalf("%s repeat sync was not cooldown-suppressed: %d %#v %s", tier, suppressed.Code, suppressed.Header(), suppressed.Body.String())
		}
		if got := fixture.counts(userID)["activities"]; got != requestsAtCap {
			t.Fatalf("%s cooldown suppression called provider: before=%d after=%d", tier, requestsAtCap, got)
		}
		read := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[userID])
		if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"id":"`+strconv.FormatInt(userID*100+1, 10)+`"`) || strings.Contains(read.Body.String(), `"id":"`+strconv.FormatInt(userID*100+2, 10)+`"`) {
			t.Fatalf("%s cached read changed after quota denial: %d %s", tier, read.Code, read.Body.String())
		}
	}
}

func readLibraryQuotaProfiles(t *testing.T) map[string]int {
	t.Helper()
	data, err := os.ReadFile("../../../docs/fixtures/simkl/sync.json")
	if err != nil {
		t.Fatalf("read SIMKL sync fixture metadata: %v", err)
	}
	var fixture struct {
		Quota struct {
			Limits map[string]int `json:"documented_daily_limits"`
		} `json:"quota"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatalf("decode SIMKL sync fixture metadata: %v", err)
	}
	return fixture.Quota.Limits
}

func testingDatabaseURL() string { return strings.TrimSpace(os.Getenv("MILO_TEST_DATABASE_URL")) }

func libraryTestHandler(t *testing.T, db *sql.DB, fixture *libraryFixture, ids ...int64) (*Handler, map[int64]string) {
	t.Helper()
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32)}
	return libraryTestHandlerWithConfig(t, db, fixture, config, ids...)
}

func libraryTestHandlerWithConfig(t *testing.T, db *sql.DB, fixture *libraryFixture, config Config, ids ...int64) (*Handler, map[int64]string) {
	t.Helper()
	h, err := NewHandler(db, config)
	if err != nil {
		t.Fatal(err)
	}
	h.provider.client = fixture.server.Client()
	h.provider.endpoints.settings = fixture.server.URL + "/users/settings"
	h.provider.apiBase = fixture.server.URL
	tokens := make(map[int64]string, len(ids))
	for _, id := range ids {
		token := fmt.Sprintf("library-session-%d", id)
		tokens[id] = token
		access := fmt.Sprintf("access-%d", id)
		accessCipher, _, err := h.crypt.Encrypt(access)
		if err != nil {
			t.Fatal(err)
		}
		refreshCipher, _, err := h.crypt.Encrypt("refresh-" + strconv.FormatInt(id, 10))
		if err != nil {
			t.Fatal(err)
		}
		inviteID := uuid.New()
		if _, err := db.Exec(`INSERT INTO public.simkl_invites(id,code_hash,status,expires_at) VALUES($1,$2,'used',now()+interval '1 day')`, inviteID, []byte(strconv.FormatInt(id, 10))); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_members(simkl_user_id,name,access_token_ciphertext,refresh_token_ciphertext,access_expires_at,status,invite_id) VALUES($1,$2,$3,$4,now()+interval '1 day','active',$5)`, id, strconv.FormatInt(id, 10), accessCipher, refreshCipher, inviteID); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(token))
		if _, err := db.Exec(`INSERT INTO public.milo_sessions(token_hash,simkl_user_id,expires_at) VALUES($1,$2,now()+interval '1 day')`, sum[:], id); err != nil {
			t.Fatal(err)
		}
		fixture.accounts[id] = libraryAccount{activity: "2026-01-01T00:00:00Z", itemID: id*100 + 1}
		fixture.tokens[access] = id
	}
	return h, tokens
}

func libraryRequest(h *Handler, method, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	if method == http.MethodGet {
		h.Library(w, r)
	} else {
		h.RefreshLibrary(w, r)
	}
	return w
}

type libraryAccount struct {
	activity  string
	itemID    int64
	removedAt string
	watched   bool
	status    string
}

type libraryFixture struct {
	server               *httptest.Server
	mu                   sync.Mutex
	accounts             map[int64]libraryAccount
	tokens               map[string]int64
	countsByAccount      map[int64]map[string]int
	fail                 map[string]int
	delay                map[string]time.Duration
	historyApplyThenFail map[int64]int
	splitOnMax           map[int64]bool
	quotaBudgets         map[int64]libraryQuotaBudget
	activitiesNull       map[int64]bool
}

type libraryQuotaBudget struct {
	limit int
	used  int
}

func newLibraryFixture(t *testing.T) *libraryFixture {
	t.Helper()
	f := &libraryFixture{accounts: map[int64]libraryAccount{}, tokens: map[string]int64{}, countsByAccount: map[int64]map[string]int{}, fail: map[string]int{}, delay: map[string]time.Duration{}, historyApplyThenFail: map[int64]int{}, splitOnMax: map[int64]bool{}, quotaBudgets: map[int64]libraryQuotaBudget{}, activitiesNull: map[int64]bool{}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *libraryFixture) serve(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.mu.Lock()
	userID := f.tokens[token]
	if userID > 0 && r.URL.Path == "/users/settings" {
		f.countsByAccount[userID] = ensureCounts(f.countsByAccount[userID])
		f.countsByAccount[userID]["users/settings"]++
	}
	if userID > 0 && r.URL.Path != "/users/settings" {
		key := strings.TrimPrefix(r.URL.Path, "/sync/")
		if key == "all-items/shows" || key == "all-items/movies" || key == "all-items/anime" {
			key += ""
		}
		f.countsByAccount[userID] = ensureCounts(f.countsByAccount[userID])
		f.countsByAccount[userID][key]++
		if budget, ok := f.quotaBudgets[userID]; ok {
			if budget.used >= budget.limit {
				f.mu.Unlock()
				w.Header().Set("Retry-After", "2")
				writeFlowJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
				return
			}
			budget.used++
			f.quotaBudgets[userID] = budget
		}
		if status := f.fail[strconv.FormatInt(userID, 10)+":"+key]; status != 0 {
			delete(f.fail, strconv.FormatInt(userID, 10)+":"+key)
			f.mu.Unlock()
			if status == http.StatusTooManyRequests || status == http.StatusInternalServerError || status == http.StatusBadGateway || status == http.StatusServiceUnavailable {
				w.Header().Set("Retry-After", "2")
			}
			writeFlowJSON(w, status, map[string]string{"error": "fixture_failure"})
			return
		}
	}
	account := f.accounts[userID]
	delay := f.delay[strconv.FormatInt(userID, 10)+":"+strings.TrimPrefix(r.URL.Path, "/sync/")]
	delete(f.delay, strconv.FormatInt(userID, 10)+":"+strings.TrimPrefix(r.URL.Path, "/sync/"))
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if userID == 0 {
		writeFlowJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}
	switch {
	case r.URL.Path == "/users/settings":
		writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": userID, "type": "free"}})
	case r.URL.Path == "/sync/activities":
		f.mu.Lock()
		activitiesNull := f.activitiesNull[userID]
		f.mu.Unlock()
		if activitiesNull {
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": nil, "tv_shows": map[string]string{}, "movies": map[string]string{}, "anime": map[string]string{}})
			return
		}
		showActivities := map[string]string{}
		if account.removedAt != "" {
			showActivities["removed_from_list"] = account.removedAt
		}
		writeFlowJSON(w, http.StatusOK, map[string]any{"all": account.activity, "tv_shows": showActivities, "movies": map[string]string{}, "anime": map[string]string{}})
	case r.URL.Path == "/sync/history":
		var request struct {
			Shows []json.RawMessage `json:"shows"`
			Anime []json.RawMessage `json:"anime"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Shows)+len(request.Anime) != 1 {
			writeFlowJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_history"})
			return
		}
		f.mu.Lock()
		account.watched = true
		f.accounts[userID] = account
		failAfterApply := f.historyApplyThenFail[userID]
		delete(f.historyApplyThenFail, userID)
		f.mu.Unlock()
		if failAfterApply != 0 {
			writeFlowJSON(w, failAfterApply, map[string]string{"error": "fixture_lost_response"})
			return
		}
		writeFlowJSON(w, http.StatusCreated, map[string]any{"added": map[string]any{"episodes": 1}, "not_found": map[string]any{"shows": []any{}, "movies": []any{}, "episodes": []any{}}})
	case r.URL.Path == "/sync/add-to-list":
		var request map[string][]struct {
			To  string `json:"to"`
			IDs struct {
				Simkl int64 `json:"simkl"`
			} `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeFlowJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_add_to_list"})
			return
		}
		if movies := request["movies"]; len(movies) == 1 {
			writeFlowJSON(w, http.StatusOK, map[string]any{"added": map[string]any{"movies": []any{map[string]any{"to": movies[0].To, "ids": map[string]int64{"simkl": movies[0].IDs.Simkl}}}}, "not_found": map[string]any{"movies": []any{}}})
			return
		}
		if shows := request["shows"]; len(shows) == 1 {
			writeFlowJSON(w, http.StatusOK, map[string]any{"added": map[string]any{"shows": []any{map[string]any{"type": "show", "to": shows[0].To, "ids": map[string]int64{"simkl": shows[0].IDs.Simkl}}}}, "not_found": map[string]any{"shows": []any{}}})
			return
		}
		if anime := request["anime"]; len(anime) == 1 {
			writeFlowJSON(w, http.StatusOK, map[string]any{"added": map[string]any{"shows": []any{map[string]any{"type": "show", "to": anime[0].To, "ids": map[string]int64{"simkl": anime[0].IDs.Simkl}}}}, "not_found": map[string]any{"shows": []any{}}})
			return
		}
		writeFlowJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_add_to_list"})
	case strings.HasPrefix(r.URL.Path, "/sync/all-items/"):
		mediaPath := strings.TrimPrefix(r.URL.Path, "/sync/all-items/")
		mediaParts := strings.Split(mediaPath, "/")
		media := mediaParts[0]
		if userID == 803 || userID == 804 {
			if media == "shows" && len(mediaParts) == 1 && f.splitOnMax[userID] {
				writeFlowJSON(w, http.StatusBadRequest, map[string]any{"error": "max_items", "code": http.StatusBadRequest, "message": "Too many items"})
				return
			}
			if media == "shows" && len(mediaParts) == 2 {
				statuses := libraryStatuses(media)
				for index, status := range statuses {
					if mediaParts[1] != status {
						continue
					}
					id := account.itemID*100 + int64(index+1)
					row := map[string]any{"show": map[string]any{"title": "Fixture split " + status, "ids": map[string]int64{"simkl": id}}, "status": status}
					writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{row}})
					return
				}
				writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{}})
				return
			}
		}
		if media != "shows" || account.itemID == 0 {
			writeFlowJSON(w, http.StatusOK, map[string]any{media: []any{}})
			return
		}
		entity := "show"
		if media == "movies" {
			entity = "movie"
		}
		if r.URL.Query().Get("extended") == "simkl_ids_only" {
			writeFlowJSON(w, http.StatusOK, map[string]any{media: []any{map[string]any{entity: map[string]any{"ids": map[string]int64{"simkl": account.itemID}}}}})
		} else {
			status := account.status
			if status == "" {
				status = "watching"
			}
			row := map[string]any{entity: map[string]any{"title": "Fixture " + media, "poster": "01/FixturePoster", "ids": map[string]int64{"simkl": account.itemID}}, "status": status, "last_watched_at": "2026-01-01T00:00:00Z", "next_to_watch": "S01E01"}
			if r.URL.Query().Get("next_watch_info") == "yes" {
				row["next_to_watch_info"] = map[string]any{"title": "Fixture Episode", "season": 1, "episode": 1, "date": "2026-01-02"}
			}
			if r.URL.Query().Get("include_all_episodes") == "original" {
				var watchedAt any
				if account.watched {
					watchedAt = "2026-01-02T00:00:00Z"
				}
				row["seasons"] = []any{map[string]any{"number": 1, "episodes": []any{map[string]any{"number": 1, "watched_at": watchedAt}}}}
			}
			writeFlowJSON(w, http.StatusOK, map[string]any{media: []any{row}})
		}
	default:
		http.NotFound(w, r)
	}
}

func ensureCounts(m map[string]int) map[string]int {
	if m == nil {
		return map[string]int{}
	}
	return m
}

func (f *libraryFixture) counts(id int64) map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	copy := map[string]int{}
	for k, v := range f.countsByAccount[id] {
		copy[k] = v
	}
	return copy
}

func (f *libraryFixture) failNext(key string, id int64, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[strconv.FormatInt(id, 10)+":"+key] = status
}

func (f *libraryFixture) delayNext(key string, id int64, delay time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay[strconv.FormatInt(id, 10)+":"+key] = delay
}

func (f *libraryFixture) setQuotaBudget(id int64, limit, used int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quotaBudgets[id] = libraryQuotaBudget{limit: limit, used: used}
}

func (f *libraryFixture) quotaUsed(id int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.quotaBudgets[id].used
}

func (f *libraryFixture) updateAccount(id int64, activity string, itemID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts[id] = libraryAccount{activity: activity, itemID: itemID}
}

func (f *libraryFixture) setStatus(id int64, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	account := f.accounts[id]
	account.status = status
	f.accounts[id] = account
}

func (f *libraryFixture) setActivitiesNull(id int64, value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activitiesNull[id] = value
}
