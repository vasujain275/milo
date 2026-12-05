package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestMemberInviteLifecyclePostgres(t *testing.T) {
	if testing.Short() || os.Getenv("MILO_TEST_DATABASE_URL") == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newFlowProvider(t)
	fixture.enqueueAccounts(301, 402, 402, 404, 405, 403, 402, 402, 402)
	h := flowHandler(t, db, fixture)

	adminAttempt := createFlowAttempt(t, h, flowVerifier)
	adminCallback := fixture.getAuthorizationCallback(t, adminAttempt.AuthorizationURL)
	callbackFlow(h, adminCallback.RawQuery)
	adminResult := completeFlow(h, adminAttempt.AttemptID, flowVerifier)
	if adminResult.Code != http.StatusOK {
		t.Fatalf("initial admin completion status = %d (%s)", adminResult.Code, adminResult.Body.String())
	}
	adminToken := decodeSessionToken(t, adminResult)

	issued := createInviteFlow(t, h, adminToken)
	if issued.Code != http.StatusCreated {
		t.Fatalf("issue invite status = %d (%s)", issued.Code, issued.Body.String())
	}
	var invite struct {
		ID        string `json:"id"`
		Code      string `json:"code"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(issued.Body.Bytes(), &invite); err != nil || invite.ID == "" || invite.Code == "" {
		t.Fatalf("invalid invite response: %#v err=%v", invite, err)
	}
	listed := listInvitesFlow(h, adminToken)
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), invite.Code) {
		t.Fatalf("invite listing status/body exposed code: %d %s", listed.Code, listed.Body.String())
	}
	if got := createMemberFlowAttemptResult(h, flowVerifier, "not-a-real-invite-code-value"); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_invalid") {
		t.Fatalf("unknown invite response = %d %s", got.Code, got.Body.String())
	}

	memberAttempt := createMemberFlowAttempt(t, h, flowVerifier, invite.Code)
	memberCallback := fixture.getAuthorizationCallback(t, memberAttempt.AuthorizationURL)
	callbackFlow(h, memberCallback.RawQuery)
	usedAttempt := createMemberFlowAttempt(t, h, flowVerifier, invite.Code)
	usedCallback := fixture.getAuthorizationCallback(t, usedAttempt.AuthorizationURL)
	callbackFlow(h, usedCallback.RawQuery)
	fixture.blockIdentityUntilTwo()
	type completion struct {
		attempt string
		result  *httptest.ResponseRecorder
	}
	completed := make(chan completion, 2)
	var wait sync.WaitGroup
	for _, attemptID := range []string{memberAttempt.AttemptID, usedAttempt.AttemptID} {
		wait.Add(1)
		go func(id string) {
			defer wait.Done()
			completed <- completion{attempt: id, result: completeFlow(h, id, flowVerifier)}
		}(attemptID)
	}
	wait.Wait()
	close(completed)
	var memberResult *httptest.ResponseRecorder
	conflicts := 0
	for result := range completed {
		if result.result.Code == http.StatusOK {
			memberResult = result.result
		} else if result.result.Code == http.StatusForbidden && strings.Contains(result.result.Body.String(), "invite_used") {
			conflicts++
		} else {
			t.Errorf("concurrent invite redemption = %d %s", result.result.Code, result.result.Body.String())
		}
	}
	if memberResult == nil || conflicts != 1 {
		t.Fatalf("concurrent invite redemption winner=%v conflicts=%d", memberResult != nil, conflicts)
	}
	memberToken := decodeSessionToken(t, memberResult)
	if got := flowSession(h, memberToken); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"role":"member"`) {
		t.Fatalf("member session = %d %s", got.Code, got.Body.String())
	}
	var inviteStatus, memberStatus, memberName string
	var storedAccess, storedRefresh sql.NullString
	if err := db.QueryRow(`SELECT status FROM public.simkl_invites WHERE id=$1`, invite.ID).Scan(&inviteStatus); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT status,name,access_token_ciphertext,refresh_token_ciphertext FROM public.simkl_members WHERE simkl_user_id=402`).Scan(&memberStatus, &memberName, &storedAccess, &storedRefresh); err != nil {
		t.Fatal(err)
	}
	if inviteStatus != "used" || memberStatus != "active" || memberName != "402" || !storedAccess.Valid || !storedRefresh.Valid {
		t.Fatalf("redemption state invite=%q member=%q name=%q tokens=%v/%v", inviteStatus, memberStatus, memberName, storedAccess.Valid, storedRefresh.Valid)
	}

	if got := createMemberFlowAttemptResult(h, flowVerifier, invite.Code); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_used") {
		t.Fatalf("used invite create response = %d %s", got.Code, got.Body.String())
	}

	// A pending OAuth attempt cannot redeem an invite that an administrator revoked meanwhile.
	revokedInviteResponse := createInviteFlow(t, h, adminToken)
	var revokedInvite struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(revokedInviteResponse.Body.Bytes(), &revokedInvite); err != nil || revokedInvite.ID == "" || revokedInvite.Code == "" {
		t.Fatalf("revoked invite response: %s (%v)", revokedInviteResponse.Body.String(), err)
	}
	revokedPending := createMemberFlowAttempt(t, h, flowVerifier, revokedInvite.Code)
	revokedCallback := fixture.getAuthorizationCallback(t, revokedPending.AuthorizationURL)
	callbackFlow(h, revokedCallback.RawQuery)
	if got := revokeInviteFlow(h, adminToken, revokedInvite.ID); got.Code != http.StatusNoContent {
		t.Fatalf("revoke pending invite status = %d %s", got.Code, got.Body.String())
	}
	if got := completeFlow(h, revokedPending.AttemptID, flowVerifier); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_revoked") {
		t.Fatalf("pending revoked invite completion = %d %s", got.Code, got.Body.String())
	}
	if got := createMemberFlowAttemptResult(h, flowVerifier, revokedInvite.Code); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_revoked") {
		t.Fatalf("revoked invite create response = %d %s", got.Code, got.Body.String())
	}

	// Expiration is rechecked at completion, even if authorization started while the invite was active.
	expiredInviteResponse := createInviteFlow(t, h, adminToken)
	var expiredInvite struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(expiredInviteResponse.Body.Bytes(), &expiredInvite); err != nil || expiredInvite.ID == "" || expiredInvite.Code == "" {
		t.Fatalf("expired invite response: %s (%v)", expiredInviteResponse.Body.String(), err)
	}
	expiredPending := createMemberFlowAttempt(t, h, flowVerifier, expiredInvite.Code)
	expiredCallback := fixture.getAuthorizationCallback(t, expiredPending.AuthorizationURL)
	callbackFlow(h, expiredCallback.RawQuery)
	if _, err := db.Exec(`UPDATE public.simkl_invites SET expires_at=now()-interval '1 second' WHERE id=$1`, expiredInvite.ID); err != nil {
		t.Fatal(err)
	}
	if got := completeFlow(h, expiredPending.AttemptID, flowVerifier); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_expired") {
		t.Fatalf("pending expired invite completion = %d %s", got.Code, got.Body.String())
	}
	if got := createMemberFlowAttemptResult(h, flowVerifier, expiredInvite.Code); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "invite_expired") {
		t.Fatalf("expired invite create response = %d %s", got.Code, got.Body.String())
	}

	// A new SIMKL account cannot sign up without an invite, before any membership exists.
	noInviteNew := createMemberFlowAttempt(t, h, flowVerifier, "")
	noInviteNewCallback := fixture.getAuthorizationCallback(t, noInviteNew.AuthorizationURL)
	callbackFlow(h, noInviteNewCallback.RawQuery)
	if got := completeFlow(h, noInviteNew.AttemptID, flowVerifier); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "invite_required") {
		t.Fatalf("new account login without invite = %d %s", got.Code, got.Body.String())
	}

	// Active members can reconnect without another invite.
	login := createMemberFlowAttempt(t, h, flowVerifier, "")
	loginCallback := fixture.getAuthorizationCallback(t, login.AuthorizationURL)
	callbackFlow(h, loginCallback.RawQuery)
	loginResult := completeFlow(h, login.AttemptID, flowVerifier)
	if loginResult.Code != http.StatusOK {
		t.Fatalf("active member login status = %d (%s)", loginResult.Code, loginResult.Body.String())
	}
	oldToken := decodeSessionToken(t, loginResult)

	if got := listMembersFlow(h, memberToken); got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "admin_required") {
		t.Fatalf("member accessed admin route: %d %s", got.Code, got.Body.String())
	}
	for _, preference := range []struct {
		userID int64
		owner  string
		value  string
	}{{402, "member_user_id", "member taste"}, {301, "admin_user_id", "admin taste"}} {
		query := `INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,` + preference.owner + `,scope,preference_key,value,polarity,source) VALUES($1,$2,$2,'all','tone',$3,'like','user_explicit')`
		if _, err := db.Exec(query, uuid.New(), preference.userID, preference.value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=402`); err != nil {
		t.Fatal(err)
	}
	revoked := revokeMemberFlow(h, adminToken, "402")
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke member status = %d (%s)", revoked.Code, revoked.Body.String())
	}
	for _, token := range []string{memberToken, oldToken} {
		if got := flowSession(h, token); got.Code != http.StatusUnauthorized {
			t.Errorf("member session after revoke = %d %s", got.Code, got.Body.String())
		}
	}
	if err := db.QueryRow(`SELECT access_token_ciphertext,refresh_token_ciphertext FROM public.simkl_members WHERE simkl_user_id=402`).Scan(&storedAccess, &storedRefresh); err != nil {
		t.Fatal(err)
	}
	if storedAccess.Valid || storedRefresh.Valid {
		t.Fatal("member provider credentials remain after revocation")
	}
	var tasteMemoryEnabled bool
	if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_members WHERE simkl_user_id=402`).Scan(&tasteMemoryEnabled); err != nil || tasteMemoryEnabled {
		t.Fatalf("member revocation retained taste memory setting: enabled=%v err=%v", tasteMemoryEnabled, err)
	}
	var memberPreferences, adminPreferences int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=402`).Scan(&memberPreferences); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=301`).Scan(&adminPreferences); err != nil {
		t.Fatal(err)
	}
	if memberPreferences != 0 || adminPreferences != 1 {
		t.Fatalf("member revoke left preferences member=%d admin=%d, want 0/1", memberPreferences, adminPreferences)
	}
	if got := revokeMemberFlow(h, adminToken, "402"); got.Code != http.StatusNoContent {
		t.Fatalf("repeated member revocation should be idempotent: %d %s", got.Code, got.Body.String())
	}

	// Revoked accounts cannot silently re-enroll; an explicit fresh invite is required.
	noInvite := createMemberFlowAttempt(t, h, flowVerifier, "")
	noInviteCallback := fixture.getAuthorizationCallback(t, noInvite.AuthorizationURL)
	callbackFlow(h, noInviteCallback.RawQuery)
	if got := completeFlow(h, noInvite.AttemptID, flowVerifier); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "invite_required") {
		t.Fatalf("revoked member login without invite = %d %s", got.Code, got.Body.String())
	}
	issuedAgain := createInviteFlow(t, h, adminToken)
	var inviteAgain struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(issuedAgain.Body.Bytes(), &inviteAgain); err != nil || inviteAgain.Code == "" {
		t.Fatalf("second invite response: %s (%v)", issuedAgain.Body.String(), err)
	}
	reenroll := createMemberFlowAttempt(t, h, flowVerifier, inviteAgain.Code)
	reenrollCallback := fixture.getAuthorizationCallback(t, reenroll.AuthorizationURL)
	callbackFlow(h, reenrollCallback.RawQuery)
	if got := completeFlow(h, reenroll.AttemptID, flowVerifier); got.Code != http.StatusOK {
		t.Fatalf("explicit reinvite response = %d %s", got.Code, got.Body.String())
	}
	if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_members WHERE simkl_user_id=402`).Scan(&tasteMemoryEnabled); err != nil || tasteMemoryEnabled {
		t.Fatalf("member re-enrollment retained prior taste memory setting: enabled=%v err=%v", tasteMemoryEnabled, err)
	}
}

func decodeSessionToken(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var value struct {
		Token string `json:"session_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || value.Token == "" {
		t.Fatalf("decode session response %s: %v", response.Body.String(), err)
	}
	return value.Token
}

func createInviteFlow(t *testing.T, h *Handler, adminToken string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/admin/invites", nil)
	r.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	h.CreateInvite(w, r)
	return w
}

func listInvitesFlow(h *Handler, adminToken string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/admin/invites", nil)
	r.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	h.ListInvites(w, r)
	return w
}

func revokeInviteFlow(h *Handler, token, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodDelete, "/admin/invites/"+id, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	h.RevokeInvite(w, r)
	return w
}

func listMembersFlow(h *Handler, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/admin/members", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ListMembers(w, r)
	return w
}

func revokeMemberFlow(h *Handler, token, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodDelete, "/admin/members/"+id, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	w := httptest.NewRecorder()
	h.RevokeMember(w, r)
	return w
}

func createMemberFlowAttempt(t *testing.T, h *Handler, verifier, inviteCode string) flowAttempt {
	t.Helper()
	w := createMemberFlowAttemptResult(h, verifier, inviteCode)
	if w.Code != http.StatusCreated {
		t.Fatalf("create member attempt status = %d (%s)", w.Code, w.Body.String())
	}
	var result flowAttempt
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func createMemberFlowAttemptResult(h *Handler, verifier, inviteCode string) *httptest.ResponseRecorder {
	challenge := sha256.Sum256([]byte(verifier))
	value := map[string]string{"device_challenge": base64.RawURLEncoding.EncodeToString(challenge[:])}
	if inviteCode != "" {
		value["invite_code"] = inviteCode
	}
	body, _ := json.Marshal(value)
	r := httptest.NewRequest(http.MethodPost, "/auth/attempts", strings.NewReader(string(body)))
	w := httptest.NewRecorder()
	h.CreateAttempt(w, r)
	return w
}
